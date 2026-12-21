import { errorMessage, type FeedRefreshError, type FeedRefreshResult } from '@yomitomo/shared';
import { readDatabaseLifecycle, withDatabaseLease } from '../store/store-db';
import { fetchFeedConditional, type FeedFetchFn } from './feed-fetcher';
import type { StoredFeedSubscriptionMeta } from './feed-repository';

const MAX_CONCURRENT_FEED_FETCHES = 3;

export type FeedSyncPersistence = {
  listFeedSubscriptionsForRefresh: (subscriptionId?: string) => StoredFeedSubscriptionMeta[];
  recordFeedFetchSuccess: typeof import('./feed-repository').recordFeedFetchSuccess;
  recordFeedFetchNotModified: typeof import('./feed-repository').recordFeedFetchNotModified;
  recordFeedFetchError: typeof import('./feed-repository').recordFeedFetchError;
};

export type FeedRefreshInput = {
  persistence: FeedSyncPersistence;
  subscriptionId?: string;
  onlyDue?: boolean;
  signal?: AbortSignal;
  fetchFn?: FeedFetchFn;
  nowMs?: number;
};

let feedSyncQueue: Promise<void> = Promise.resolve();

function enqueueFeedSync<T>(task: () => Promise<T>): Promise<T> {
  const result = feedSyncQueue.then(task);
  feedSyncQueue = result.then(
    () => undefined,
    () => undefined,
  );
  return result;
}

export function refreshFeedSubscriptions(input: FeedRefreshInput): Promise<FeedRefreshResult> {
  return enqueueFeedSync(() => runFeedRefresh(input));
}

async function runFeedRefresh(input: FeedRefreshInput): Promise<FeedRefreshResult> {
  if (input.signal?.aborted) {
    throw new DOMException('Feed refresh aborted', 'AbortError');
  }

  const { subscriptions, databaseGeneration } = await withDatabaseLease(async () => ({
    databaseGeneration: readDatabaseLifecycle().generation,
    subscriptions: input.persistence.listFeedSubscriptionsForRefresh(input.subscriptionId),
  }));

  const nowMs = input.nowMs ?? Date.now();
  const targets = input.onlyDue
    ? subscriptions.filter((sub) => isSubscriptionDueForPoll(sub, nowMs))
    : subscriptions;

  if (targets.length === 0) {
    return {
      refreshedCount: 0,
      newEntryCount: 0,
      skippedCount: 0,
      errors: [],
    };
  }

  let refreshedCount = 0;
  let newEntryCount = 0;
  let skippedCount = 0;
  const errors: FeedRefreshError[] = [];

  await runWithPerHostLimit(targets, MAX_CONCURRENT_FEED_FETCHES, async (sub) => {
    if (input.signal?.aborted) return;
    try {
      const result = await fetchFeedConditional(sub.feedUrl, {
        etag: sub.etag,
        lastModified: sub.lastModified,
        signal: input.signal,
        fetchFn: input.fetchFn,
      });

      await withDatabaseLease(async () => {
        if (readDatabaseLifecycle().generation !== databaseGeneration) return;
        if (result.status === 'not-modified') {
          input.persistence.recordFeedFetchNotModified({
            subscriptionId: sub.id,
            etag: result.etag,
            lastModified: result.lastModified,
          });
          skippedCount += 1;
          return;
        }
        const recorded = input.persistence.recordFeedFetchSuccess({
          subscriptionId: sub.id,
          etag: result.etag,
          lastModified: result.lastModified,
          title: result.feed.title,
          siteUrl: result.feed.siteUrl,
          description: result.feed.description,
          items: result.feed.items,
        });
        refreshedCount += 1;
        newEntryCount += recorded.newEntryCount;
      });
    } catch (error) {
      if (input.signal?.aborted) return;
      const message = errorMessage(error) || 'FEED_REFRESH_FAILED';
      errors.push({
        subscriptionId: sub.id,
        title: sub.title,
        error: message,
      });
      await withDatabaseLease(async () => {
        if (readDatabaseLifecycle().generation !== databaseGeneration) return;
        input.persistence.recordFeedFetchError(sub.id, message);
      }).catch(() => undefined);
    }
  });

  return {
    refreshedCount,
    newEntryCount,
    skippedCount,
    errors,
  };
}

export function isSubscriptionDueForPoll(
  sub: Pick<StoredFeedSubscriptionMeta, 'enabled' | 'lastFetchedAt' | 'pollIntervalMinutes'>,
  nowMs: number,
): boolean {
  if (!sub.enabled) return false;
  if (!sub.lastFetchedAt) return true;
  const lastMs = Date.parse(sub.lastFetchedAt);
  if (!Number.isFinite(lastMs)) return true;
  return nowMs - lastMs >= sub.pollIntervalMinutes * 60 * 1000;
}

/**
 * Limits both total concurrency and per-host concurrency (at most 1 in-flight request per host)
 * so polling many feeds on the same blog platform never bursts a single server.
 */
async function runWithPerHostLimit(
  subscriptions: StoredFeedSubscriptionMeta[],
  maxConcurrency: number,
  worker: (subscription: StoredFeedSubscriptionMeta) => Promise<void>,
): Promise<void> {
  const pending = [...subscriptions];
  const activeHosts = new Set<string>();
  const inFlight = new Set<Promise<void>>();

  const hostOf = (feedUrl: string) => {
    try {
      return new URL(feedUrl).hostname.toLowerCase();
    } catch {
      return feedUrl;
    }
  };

  while (pending.length > 0 || inFlight.size > 0) {
    while (inFlight.size < maxConcurrency && pending.length > 0) {
      const nextIndex = pending.findIndex((sub) => !activeHosts.has(hostOf(sub.feedUrl)));
      if (nextIndex === -1) break;
      const [next] = pending.splice(nextIndex, 1);
      const host = hostOf(next.feedUrl);
      activeHosts.add(host);
      const task = worker(next).finally(() => {
        activeHosts.delete(host);
        inFlight.delete(task);
      });
      inFlight.add(task);
    }
    if (inFlight.size > 0) {
      await Promise.race(inFlight);
    }
  }
}
