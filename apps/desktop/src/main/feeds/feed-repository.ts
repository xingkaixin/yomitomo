import { and, desc, eq, like, or, sql } from 'drizzle-orm';
import {
  makeId,
  type FeedEntry,
  type FeedEntryListQuery,
  type FeedEntryListResult,
  type FeedEntryStatus,
  type FeedOpmlImportResult,
  type FeedSubscription,
  type FeedSummaryCounts,
} from '@yomitomo/shared';
import { feedEntries, feedSubscriptions } from '../db/schema';
import { getDatabase, type StoreDatabase } from '../store/store-db';
import type { ParsedOpmlFeedItem } from './feed-opml';
import type { ParsedFeedItem } from './feed-parser';

export type StoredFeedSubscriptionMeta = {
  id: string;
  feedUrl: string;
  title: string;
  etag?: string;
  lastModified?: string;
  pollIntervalMinutes: number;
  enabled: boolean;
  lastFetchedAt?: string;
};

export type UpsertFeedSubscriptionInput = {
  feedUrl: string;
  siteUrl?: string;
  title: string;
  folder?: string;
  description?: string;
  iconUrl?: string;
  etag?: string;
  lastModified?: string;
  pollIntervalMinutes?: number;
};

export type UpdateFeedSubscriptionInput = {
  id: string;
  title?: string;
  folder?: string | null;
  enabled?: boolean;
  pollIntervalMinutes?: number;
};

export type MarkAllReadFilter = {
  subscriptionId?: string;
  folder?: string;
};

const DEFAULT_POLL_INTERVAL_MINUTES = 30;
const MIN_POLL_INTERVAL_MINUTES = 5;
const MAX_POLL_INTERVAL_MINUTES = 24 * 60;
const DEFAULT_ENTRY_LIMIT = 200;

export function clampPollIntervalMinutes(value?: number): number {
  if (typeof value !== 'number' || !Number.isFinite(value)) {
    return DEFAULT_POLL_INTERVAL_MINUTES;
  }
  return Math.min(
    MAX_POLL_INTERVAL_MINUTES,
    Math.max(MIN_POLL_INTERVAL_MINUTES, Math.round(value)),
  );
}

export function listFeedSubscriptions(db: StoreDatabase = getDatabase()): FeedSubscription[] {
  const rows = db
    .select()
    .from(feedSubscriptions)
    .orderBy(feedSubscriptions.folder, feedSubscriptions.title)
    .all();

  const unreadRows = db
    .select({
      subscriptionId: feedEntries.subscriptionId,
      count: sql<number>`count(*)`,
    })
    .from(feedEntries)
    .where(eq(feedEntries.status, 'unread'))
    .groupBy(feedEntries.subscriptionId)
    .all();

  const unreadBySub = new Map<string, number>();
  for (const row of unreadRows) {
    unreadBySub.set(row.subscriptionId, row.count || 0);
  }

  return rows.map((row) => mapSubscriptionRow(row, unreadBySub.get(row.id) ?? 0));
}

export function listFeedSubscriptionsForRefresh(
  subscriptionId?: string,
  db: StoreDatabase = getDatabase(),
): StoredFeedSubscriptionMeta[] {
  const rows = subscriptionId
    ? db.select().from(feedSubscriptions).where(eq(feedSubscriptions.id, subscriptionId)).all()
    : db.select().from(feedSubscriptions).where(eq(feedSubscriptions.enabled, true)).all();

  return rows.map((row) => ({
    id: row.id,
    feedUrl: row.feedUrl,
    title: row.title,
    etag: row.etag ?? undefined,
    lastModified: row.lastModified ?? undefined,
    pollIntervalMinutes: row.pollIntervalMinutes,
    enabled: row.enabled,
    lastFetchedAt: row.lastFetchedAt ?? undefined,
  }));
}

export function getFeedSubscriptionByUrl(
  feedUrl: string,
  db: StoreDatabase = getDatabase(),
): FeedSubscription | null {
  const row = db
    .select()
    .from(feedSubscriptions)
    .where(eq(feedSubscriptions.feedUrl, feedUrl))
    .get();
  if (!row) return null;
  const unreadRow = db
    .select({ count: sql<number>`count(*)` })
    .from(feedEntries)
    .where(and(eq(feedEntries.subscriptionId, row.id), eq(feedEntries.status, 'unread')))
    .get();
  return mapSubscriptionRow(row, Number(unreadRow?.count) || 0);
}

export function getFeedSubscriptionById(
  id: string,
  db: StoreDatabase = getDatabase(),
): FeedSubscription | null {
  const row = db.select().from(feedSubscriptions).where(eq(feedSubscriptions.id, id)).get();
  if (!row) return null;
  const unreadRow = db
    .select({ count: sql<number>`count(*)` })
    .from(feedEntries)
    .where(and(eq(feedEntries.subscriptionId, row.id), eq(feedEntries.status, 'unread')))
    .get();
  return mapSubscriptionRow(row, Number(unreadRow?.count) || 0);
}

export function getFeedSummaryCounts(db: StoreDatabase = getDatabase()): FeedSummaryCounts {
  const rows = db
    .select({
      status: feedEntries.status,
      count: sql<number>`count(*)`,
    })
    .from(feedEntries)
    .groupBy(feedEntries.status)
    .all();

  const counts: FeedSummaryCounts = { unread: 0, saved: 0, dismissed: 0 };
  for (const row of rows) {
    const count = row.count || 0;
    if (row.status === 'unread') counts.unread = count;
    else if (row.status === 'saved') counts.saved = count;
    else if (row.status === 'dismissed') counts.dismissed = count;
  }
  return counts;
}

export function createFeedSubscription(
  input: UpsertFeedSubscriptionInput,
  db: StoreDatabase = getDatabase(),
): { subscription: FeedSubscription; alreadySubscribed: boolean } {
  const existing = getFeedSubscriptionByUrl(input.feedUrl, db);
  if (existing) {
    return { subscription: existing, alreadySubscribed: true };
  }

  const now = new Date().toISOString();
  const id = makeId('feed');
  const folder = input.folder?.trim() || null;

  db.insert(feedSubscriptions)
    .values({
      id,
      feedUrl: input.feedUrl,
      siteUrl: input.siteUrl ?? null,
      title: input.title.trim() || input.feedUrl,
      folder,
      description: input.description ?? null,
      iconUrl: input.iconUrl ?? null,
      etag: input.etag ?? null,
      lastModified: input.lastModified ?? null,
      pollIntervalMinutes: clampPollIntervalMinutes(input.pollIntervalMinutes),
      enabled: true,
      lastFetchedAt: null,
      lastError: null,
      createdAt: now,
      updatedAt: now,
    })
    .run();

  const created = getFeedSubscriptionById(id, db);
  if (!created) throw new Error('FEED_SUBSCRIPTION_CREATE_FAILED');
  return { subscription: created, alreadySubscribed: false };
}

export function updateFeedSubscription(
  input: UpdateFeedSubscriptionInput,
  db: StoreDatabase = getDatabase(),
): FeedSubscription {
  const existing = db
    .select()
    .from(feedSubscriptions)
    .where(eq(feedSubscriptions.id, input.id))
    .get();
  if (!existing) throw new Error('FEED_SUBSCRIPTION_NOT_FOUND');

  const now = new Date().toISOString();
  db.update(feedSubscriptions)
    .set({
      title: input.title !== undefined ? input.title.trim() || existing.title : existing.title,
      folder: input.folder === undefined ? existing.folder : input.folder?.trim() || null,
      enabled: input.enabled !== undefined ? input.enabled : existing.enabled,
      pollIntervalMinutes:
        input.pollIntervalMinutes !== undefined
          ? clampPollIntervalMinutes(input.pollIntervalMinutes)
          : existing.pollIntervalMinutes,
      updatedAt: now,
    })
    .where(eq(feedSubscriptions.id, input.id))
    .run();

  const updated = getFeedSubscriptionById(input.id, db);
  if (!updated) throw new Error('FEED_SUBSCRIPTION_NOT_FOUND');
  return updated;
}

export function deleteFeedSubscription(id: string, db: StoreDatabase = getDatabase()): void {
  db.delete(feedSubscriptions).where(eq(feedSubscriptions.id, id)).run();
}

export function recordFeedFetchSuccess(
  input: {
    subscriptionId: string;
    etag?: string;
    lastModified?: string;
    title?: string;
    siteUrl?: string;
    description?: string;
    items: ParsedFeedItem[];
  },
  db: StoreDatabase = getDatabase(),
): { newEntryCount: number } {
  const now = new Date().toISOString();
  let newEntryCount = 0;

  db.transaction((tx) => {
    const existing = tx
      .select()
      .from(feedSubscriptions)
      .where(eq(feedSubscriptions.id, input.subscriptionId))
      .get();
    if (!existing) return;

    tx.update(feedSubscriptions)
      .set({
        etag: input.etag ?? existing.etag,
        lastModified: input.lastModified ?? existing.lastModified,
        siteUrl: input.siteUrl ?? existing.siteUrl,
        description: input.description ?? existing.description,
        lastFetchedAt: now,
        lastError: null,
        updatedAt: now,
      })
      .where(eq(feedSubscriptions.id, input.subscriptionId))
      .run();

    for (const item of input.items) {
      const inserted = tx
        .insert(feedEntries)
        .values({
          id: makeId('fentry'),
          subscriptionId: input.subscriptionId,
          entryKey: item.entryKey,
          url: item.url ?? null,
          title: item.title,
          author: item.author ?? null,
          summary: item.summary ?? null,
          contentHtml: item.contentHtml ?? null,
          publishedAt: item.publishedAt ?? now,
          status: 'unread',
          savedArticleId: null,
          createdAt: now,
          updatedAt: now,
        })
        .onConflictDoNothing({
          target: [feedEntries.subscriptionId, feedEntries.entryKey],
        })
        .run();
      if (inserted.changes > 0) {
        newEntryCount += 1;
      }
    }
  });

  return { newEntryCount };
}

export function recordFeedFetchNotModified(
  input: {
    subscriptionId: string;
    etag?: string;
    lastModified?: string;
  },
  db: StoreDatabase = getDatabase(),
): void {
  const now = new Date().toISOString();
  const existing = db
    .select()
    .from(feedSubscriptions)
    .where(eq(feedSubscriptions.id, input.subscriptionId))
    .get();
  if (!existing) return;

  db.update(feedSubscriptions)
    .set({
      etag: input.etag ?? existing.etag,
      lastModified: input.lastModified ?? existing.lastModified,
      lastFetchedAt: now,
      lastError: null,
      updatedAt: now,
    })
    .where(eq(feedSubscriptions.id, input.subscriptionId))
    .run();
}

export function recordFeedFetchError(
  subscriptionId: string,
  errorMessage: string,
  db: StoreDatabase = getDatabase(),
): void {
  const now = new Date().toISOString();
  db.update(feedSubscriptions)
    .set({
      lastFetchedAt: now,
      lastError: errorMessage.slice(0, 500),
      updatedAt: now,
    })
    .where(eq(feedSubscriptions.id, subscriptionId))
    .run();
}

export function listFeedEntries(
  query: FeedEntryListQuery,
  db: StoreDatabase = getDatabase(),
): FeedEntryListResult {
  const conditions = [eq(feedEntries.status, query.status)];

  if (query.subscriptionId) {
    conditions.push(eq(feedEntries.subscriptionId, query.subscriptionId));
  }
  if (query.folder) {
    conditions.push(eq(feedSubscriptions.folder, query.folder));
  }
  const search = query.search?.trim();
  if (search) {
    const pattern = `%${escapeLikePattern(search)}%`;
    const searchCondition = or(
      like(feedEntries.title, pattern),
      like(feedEntries.summary, pattern),
      like(feedEntries.author, pattern),
      like(feedSubscriptions.title, pattern),
    );
    if (searchCondition) conditions.push(searchCondition);
  }

  const limit = Math.min(500, Math.max(1, query.limit ?? DEFAULT_ENTRY_LIMIT));
  const offset = Math.max(0, query.offset ?? 0);

  const rows = db
    .select({
      entry: feedEntries,
      subscriptionTitle: feedSubscriptions.title,
      subscriptionFolder: feedSubscriptions.folder,
    })
    .from(feedEntries)
    .innerJoin(feedSubscriptions, eq(feedEntries.subscriptionId, feedSubscriptions.id))
    .where(and(...conditions))
    .orderBy(desc(sql`COALESCE(${feedEntries.publishedAt}, ${feedEntries.createdAt})`))
    .limit(limit)
    .offset(offset)
    .all();

  const entries: FeedEntry[] = rows.map((row) =>
    mapEntryRow(row.entry, row.subscriptionTitle, row.subscriptionFolder ?? undefined),
  );

  return {
    entries,
    counts: getFeedSummaryCounts(db),
  };
}

export function getFeedEntryById(
  entryId: string,
  db: StoreDatabase = getDatabase(),
): FeedEntry | null {
  const row = db
    .select({
      entry: feedEntries,
      subscriptionTitle: feedSubscriptions.title,
      subscriptionFolder: feedSubscriptions.folder,
    })
    .from(feedEntries)
    .innerJoin(feedSubscriptions, eq(feedEntries.subscriptionId, feedSubscriptions.id))
    .where(eq(feedEntries.id, entryId))
    .get();
  if (!row) return null;
  return mapEntryRow(row.entry, row.subscriptionTitle, row.subscriptionFolder ?? undefined);
}

export function updateFeedEntryStatus(
  entryId: string,
  status: FeedEntryStatus,
  savedArticleId?: string,
  db: StoreDatabase = getDatabase(),
): { entry: FeedEntry; counts: FeedSummaryCounts } {
  const existing = db.select().from(feedEntries).where(eq(feedEntries.id, entryId)).get();
  if (!existing) throw new Error('FEED_ENTRY_NOT_FOUND');

  const now = new Date().toISOString();
  db.update(feedEntries)
    .set({
      status,
      savedArticleId: savedArticleId !== undefined ? savedArticleId : existing.savedArticleId,
      updatedAt: now,
    })
    .where(eq(feedEntries.id, entryId))
    .run();

  const updated = getFeedEntryById(entryId, db);
  if (!updated) throw new Error('FEED_ENTRY_NOT_FOUND');
  return {
    entry: updated,
    counts: getFeedSummaryCounts(db),
  };
}

export function markAllFeedEntriesRead(
  filter: MarkAllReadFilter = {},
  db: StoreDatabase = getDatabase(),
): { updatedCount: number; counts: FeedSummaryCounts } {
  const now = new Date().toISOString();
  let updatedCount = 0;

  if (filter.subscriptionId) {
    const result = db
      .update(feedEntries)
      .set({ status: 'dismissed', updatedAt: now })
      .where(
        and(
          eq(feedEntries.status, 'unread'),
          eq(feedEntries.subscriptionId, filter.subscriptionId),
        ),
      )
      .run();
    updatedCount = result.changes;
  } else if (filter.folder) {
    const subRows = db
      .select({ id: feedSubscriptions.id })
      .from(feedSubscriptions)
      .where(eq(feedSubscriptions.folder, filter.folder))
      .all();
    db.transaction((tx) => {
      for (const sub of subRows) {
        const result = tx
          .update(feedEntries)
          .set({ status: 'dismissed', updatedAt: now })
          .where(and(eq(feedEntries.status, 'unread'), eq(feedEntries.subscriptionId, sub.id)))
          .run();
        updatedCount += result.changes;
      }
    });
  } else {
    const result = db
      .update(feedEntries)
      .set({ status: 'dismissed', updatedAt: now })
      .where(eq(feedEntries.status, 'unread'))
      .run();
    updatedCount = result.changes;
  }

  return {
    updatedCount,
    counts: getFeedSummaryCounts(db),
  };
}

export function importOpmlFeedItems(
  items: ParsedOpmlFeedItem[],
  invalidCount: number,
  db: StoreDatabase = getDatabase(),
): FeedOpmlImportResult {
  const now = new Date().toISOString();
  let importedCount = 0;
  let skippedDuplicateCount = 0;

  db.transaction((tx) => {
    for (const item of items) {
      const inserted = tx
        .insert(feedSubscriptions)
        .values({
          id: makeId('feed'),
          feedUrl: item.feedUrl,
          siteUrl: item.siteUrl ?? null,
          title: item.title,
          folder: item.folder?.trim() || null,
          description: null,
          iconUrl: null,
          etag: null,
          lastModified: null,
          pollIntervalMinutes: DEFAULT_POLL_INTERVAL_MINUTES,
          enabled: true,
          lastFetchedAt: null,
          lastError: null,
          createdAt: now,
          updatedAt: now,
        })
        .onConflictDoNothing({
          target: feedSubscriptions.feedUrl,
        })
        .run();
      if (inserted.changes > 0) {
        importedCount += 1;
      } else {
        skippedDuplicateCount += 1;
      }
    }
  });

  return {
    importedCount,
    skippedDuplicateCount,
    invalidCount,
    subscriptions: listFeedSubscriptions(db),
  };
}

function mapSubscriptionRow(
  row: typeof feedSubscriptions.$inferSelect,
  unreadCount: number,
): FeedSubscription {
  return {
    id: row.id,
    feedUrl: row.feedUrl,
    siteUrl: row.siteUrl ?? undefined,
    title: row.title,
    folder: row.folder ?? undefined,
    description: row.description ?? undefined,
    iconUrl: row.iconUrl ?? undefined,
    pollIntervalMinutes: row.pollIntervalMinutes,
    enabled: row.enabled,
    lastFetchedAt: row.lastFetchedAt ?? undefined,
    lastError: row.lastError ?? undefined,
    unreadCount,
    createdAt: row.createdAt,
    updatedAt: row.updatedAt,
  };
}

function mapEntryRow(
  row: typeof feedEntries.$inferSelect,
  subscriptionTitle: string,
  subscriptionFolder?: string,
): FeedEntry {
  const status: FeedEntryStatus =
    row.status === 'saved' || row.status === 'dismissed' ? row.status : 'unread';
  return {
    id: row.id,
    subscriptionId: row.subscriptionId,
    subscriptionTitle,
    subscriptionFolder,
    url: row.url ?? undefined,
    title: row.title,
    author: row.author ?? undefined,
    summary: row.summary ?? undefined,
    contentHtml: row.contentHtml ?? undefined,
    publishedAt: row.publishedAt ?? undefined,
    status,
    savedArticleId: row.savedArticleId ?? undefined,
    createdAt: row.createdAt,
    updatedAt: row.updatedAt,
  };
}

function escapeLikePattern(value: string): string {
  return value.replace(/[\\%_]/g, (match) => `\\${match}`);
}
