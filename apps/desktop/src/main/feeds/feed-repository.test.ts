import SQLiteDatabase from 'better-sqlite3';
import { drizzle } from 'drizzle-orm/better-sqlite3';
import { describe, expect, it } from 'vitest';
import { migrations } from '../db/migrations';
import * as schema from '../db/schema';
import type { StoreDatabase } from '../store/store-db';
import {
  createFeedSubscription,
  deleteFeedSubscription,
  getFeedSummaryCounts,
  importOpmlFeedItems,
  listFeedEntries,
  listFeedSubscriptions,
  markAllFeedEntriesRead,
  recordFeedFetchSuccess,
  updateFeedEntryStatus,
} from './feed-repository';

function createTestFeedDb(): { sqlite: SQLiteDatabase.Database; db: StoreDatabase } {
  const sqlite = new SQLiteDatabase(':memory:');
  const initial = migrations.find((item) => item.id === '0001_initial');
  const feedMigration = migrations.find(
    (item) => item.id === '0079_feed_subscriptions_and_entries',
  );
  if (!initial || !feedMigration) {
    throw new Error('Required migrations not found');
  }
  sqlite.exec(initial.sql);
  sqlite.exec(feedMigration.sql);
  const db = drizzle(sqlite, { schema }) as unknown as StoreDatabase;
  return { sqlite, db };
}

describe('feed-repository', () => {
  it('stores subscriptions and deduplicated entries without touching the articles table', () => {
    const { sqlite, db } = createTestFeedDb();
    try {
      const { subscription, alreadySubscribed } = createFeedSubscription(
        {
          feedUrl: 'https://example.org/rss.xml',
          siteUrl: 'https://example.org',
          title: 'Example Engineering',
          folder: 'Engineering',
        },
        db,
      );
      expect(alreadySubscribed).toBe(false);

      const first = recordFeedFetchSuccess(
        {
          subscriptionId: subscription.id,
          etag: '"etag-1"',
          items: [
            {
              entryKey: 'post-1',
              url: 'https://example.org/1',
              title: 'First Post',
              summary: 'Summary 1',
              publishedAt: '2026-12-10T10:00:00.000Z',
            },
            {
              entryKey: 'post-2',
              url: 'https://example.org/2',
              title: 'Second Post',
              summary: 'Summary 2',
              publishedAt: '2026-12-11T10:00:00.000Z',
            },
          ],
        },
        db,
      );
      expect(first.newEntryCount).toBe(2);

      // Re-ingesting the same guid must not duplicate entries
      const second = recordFeedFetchSuccess(
        {
          subscriptionId: subscription.id,
          etag: '"etag-2"',
          items: [
            {
              entryKey: 'post-1',
              url: 'https://example.org/1',
              title: 'First Post Updated',
              summary: 'Summary 1',
            },
          ],
        },
        db,
      );
      expect(second.newEntryCount).toBe(0);

      expect(getFeedSummaryCounts(db)).toEqual({ unread: 2, saved: 0, dismissed: 0 });
      const articleCount = sqlite.prepare('SELECT count(*) as count FROM articles').get() as {
        count: number;
      };
      expect(articleCount.count).toBe(0);
    } finally {
      sqlite.close();
    }
  });

  it('tracks dismiss, save linkage, mark-all-read, search, and cascade delete', () => {
    const { sqlite, db } = createTestFeedDb();
    try {
      const { subscription } = createFeedSubscription(
        {
          feedUrl: 'https://craft.example.org/atom.xml',
          title: 'Craft Weekly',
          folder: 'Design',
        },
        db,
      );
      recordFeedFetchSuccess(
        {
          subscriptionId: subscription.id,
          items: [
            {
              entryKey: 'a',
              url: 'https://craft.example.org/a',
              title: 'Typography Systems',
              summary: 'Serif rhythm',
            },
            {
              entryKey: 'b',
              url: 'https://craft.example.org/b',
              title: 'Grid Proportions',
              summary: 'Three-column spacing',
            },
          ],
        },
        db,
      );

      const listed = listFeedEntries({ status: 'unread', search: 'Typography' }, db);
      expect(listed.entries).toHaveLength(1);
      const entryA = listed.entries[0];

      // Dismiss entry A
      const dismissed = updateFeedEntryStatus(entryA.id, 'dismissed', undefined, db);
      expect(dismissed.entry.status).toBe('dismissed');
      expect(dismissed.counts).toEqual({ unread: 1, saved: 0, dismissed: 1 });

      // Save entry A with linked article ID (requires existing articles row per FK constraint)
      sqlite
        .prepare(
          `INSERT INTO articles (id, url, canonical_url, title, content_hash, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
        )
        .run(
          'article-123',
          'https://craft.example.org/a',
          'https://craft.example.org/a',
          'Typography Systems',
          'hash-123',
          '2026-12-10T00:00:00.000Z',
          '2026-12-10T00:00:00.000Z',
        );
      const saved = updateFeedEntryStatus(entryA.id, 'saved', 'article-123', db);
      expect(saved.entry.status).toBe('saved');
      expect(saved.entry.savedArticleId).toBe('article-123');
      expect(saved.counts).toEqual({ unread: 1, saved: 1, dismissed: 0 });

      // Mark remaining unread entries read in Design folder
      const marked = markAllFeedEntriesRead({ folder: 'Design' }, db);
      expect(marked.updatedCount).toBe(1);
      expect(marked.counts).toEqual({ unread: 0, saved: 1, dismissed: 1 });

      // Delete subscription cascades entries
      deleteFeedSubscription(subscription.id, db);
      expect(listFeedSubscriptions(db)).toHaveLength(0);
      expect(getFeedSummaryCounts(db)).toEqual({ unread: 0, saved: 0, dismissed: 0 });
    } finally {
      sqlite.close();
    }
  });

  it('imports OPML items idempotently and reports duplicate/invalid counts', () => {
    const { sqlite, db } = createTestFeedDb();
    try {
      const first = importOpmlFeedItems(
        [
          {
            feedUrl: 'https://one.example.org/rss.xml',
            title: 'Feed One',
            folder: 'Tech',
          },
          {
            feedUrl: 'https://two.example.org/rss.xml',
            title: 'Feed Two',
          },
        ],
        1,
        db,
      );
      expect(first.importedCount).toBe(2);
      expect(first.skippedDuplicateCount).toBe(0);
      expect(first.invalidCount).toBe(1);

      const second = importOpmlFeedItems(
        [
          {
            feedUrl: 'https://one.example.org/rss.xml',
            title: 'Feed One Duplicate',
          },
        ],
        0,
        db,
      );
      expect(second.importedCount).toBe(0);
      expect(second.skippedDuplicateCount).toBe(1);
      expect(listFeedSubscriptions(db)).toHaveLength(2);
    } finally {
      sqlite.close();
    }
  });
});
