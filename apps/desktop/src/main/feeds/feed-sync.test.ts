import { describe, expect, it, vi } from 'vitest';
import { fetchFeedConditional } from './feed-fetcher';
import { isSubscriptionDueForPoll, refreshFeedSubscriptions } from './feed-sync';
import type { StoredFeedSubscriptionMeta } from './feed-repository';

vi.mock('../store/store-db', () => ({
  readDatabaseLifecycle: () => ({ generation: 1 }),
  withDatabaseLease: async <T>(task: () => Promise<T>) => task(),
}));

describe('feed-fetcher and feed-sync', () => {
  it('sends conditional ETag/If-Modified-Since headers and skips parsing on 304', async () => {
    let seenHeaders: Headers | undefined;
    const result = await fetchFeedConditional('https://example.org/rss.xml', {
      etag: '"v1"',
      lastModified: 'Tue, 10 Dec 2026 09:00:00 GMT',
      fetchFn: async (_url, init) => {
        seenHeaders = new Headers(init?.headers);
        return new Response(null, {
          status: 304,
          headers: { etag: '"v1"' },
        });
      },
    });

    expect(seenHeaders?.get('if-none-match')).toBe('"v1"');
    expect(seenHeaders?.get('if-modified-since')).toBe('Tue, 10 Dec 2026 09:00:00 GMT');
    expect(result).toEqual({
      status: 'not-modified',
      finalUrl: 'https://example.org/rss.xml',
      etag: '"v1"',
      lastModified: 'Tue, 10 Dec 2026 09:00:00 GMT',
    });
  });

  it('blocks private IP and redirect SSRF targets', async () => {
    await expect(
      fetchFeedConditional('http://127.0.0.1:8080/rss.xml', {
        fetchFn: async () => new Response('should not be called'),
      }),
    ).rejects.toThrow('FEED_URL_BLOCKED');

    await expect(
      fetchFeedConditional('https://example.org/rss.xml', {
        fetchFn: async () =>
          new Response(null, {
            status: 302,
            headers: { location: 'http://169.254.169.254/latest/meta-data/' },
          }),
      }),
    ).rejects.toThrow('FEED_URL_BLOCKED');
  });

  it('isolates per-feed errors and counts 304 skips during batch refresh', async () => {
    const subs: StoredFeedSubscriptionMeta[] = [
      {
        id: 'sub-ok',
        feedUrl: 'https://ok.example.org/feed.json',
        title: 'OK Feed',
        pollIntervalMinutes: 60,
        enabled: true,
      },
      {
        id: 'sub-304',
        feedUrl: 'https://cached.example.org/rss.xml',
        title: 'Cached Feed',
        etag: '"abc"',
        pollIntervalMinutes: 60,
        enabled: true,
      },
      {
        id: 'sub-fail',
        feedUrl: 'https://broken.example.org/rss.xml',
        title: 'Broken Feed',
        pollIntervalMinutes: 60,
        enabled: true,
      },
    ];

    const recordedErrors: Array<{ id: string; error: string }> = [];
    const result = await refreshFeedSubscriptions({
      persistence: {
        listFeedSubscriptionsForRefresh: () => subs,
        recordFeedFetchSuccess: () => ({ newEntryCount: 2 }),
        recordFeedFetchNotModified: () => undefined,
        recordFeedFetchError: (id, error) => {
          recordedErrors.push({ id, error });
        },
      },
      fetchFn: async (url) => {
        const href = typeof url === 'string' ? url : url instanceof URL ? url.href : url.url;
        if (href.includes('ok.example.org')) {
          return new Response(
            JSON.stringify({
              version: 'https://jsonfeed.org/version/1.1',
              title: 'OK Feed',
              items: [{ id: '1', title: 'Hello', url: 'https://ok.example.org/1' }],
            }),
            { status: 200, headers: { 'content-type': 'application/feed+json' } },
          );
        }
        if (href.includes('cached.example.org')) {
          return new Response(null, { status: 304, headers: { etag: '"abc"' } });
        }
        return new Response('Server Error', { status: 500 });
      },
    });

    expect(result.refreshedCount).toBe(1);
    expect(result.newEntryCount).toBe(2);
    expect(result.skippedCount).toBe(1);
    expect(result.errors).toHaveLength(1);
    expect(result.errors[0].subscriptionId).toBe('sub-fail');
    expect(recordedErrors).toHaveLength(1);
  });

  it('correctly evaluates whether a subscription is due for background polling', () => {
    const nowMs = Date.parse('2026-12-15T12:00:00.000Z');
    expect(
      isSubscriptionDueForPoll(
        { enabled: false, pollIntervalMinutes: 30, lastFetchedAt: undefined },
        nowMs,
      ),
    ).toBe(false);
    expect(
      isSubscriptionDueForPoll(
        { enabled: true, pollIntervalMinutes: 30, lastFetchedAt: undefined },
        nowMs,
      ),
    ).toBe(true);
    expect(
      isSubscriptionDueForPoll(
        { enabled: true, pollIntervalMinutes: 60, lastFetchedAt: '2026-12-15T11:30:00.000Z' },
        nowMs,
      ),
    ).toBe(false);
    expect(
      isSubscriptionDueForPoll(
        { enabled: true, pollIntervalMinutes: 60, lastFetchedAt: '2026-12-15T10:59:00.000Z' },
        nowMs,
      ),
    ).toBe(true);
  });
});
