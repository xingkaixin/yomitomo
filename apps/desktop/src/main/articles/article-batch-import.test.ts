import type { ArticleRecord, ArticleUpsertPatch } from '@yomitomo/shared';
import { describe, expect, it, vi } from 'vitest';
import { SourceImportError } from '../../ipc/article-import-boundary';
import { createArticleBatchImportManager } from './article-batch-import';

function fakeArticle(id: string, url: string, title: string): ArticleRecord {
  return {
    id,
    title,
    url,
    sourceType: 'web',
    contentHtml: '<p>content</p>',
    excerpt: 'content',
    createdAt: '2026-01-01T00:00:00.000Z',
    updatedAt: '2026-01-01T00:00:00.000Z',
    annotations: [],
    readingProgress: 0,
  } as unknown as ArticleRecord;
}

describe('createArticleBatchImportManager', () => {
  it('enforces bounded concurrency, reports duplicate/imported/failed, and retries only failed items', async () => {
    let activeWorkers = 0;
    let maxObservedConcurrency = 0;
    const fetchedUrls: string[] = [];
    let failUrl2 = true;

    const onProgress = vi.fn();
    const onArticlePatched = vi.fn();

    const manager = createArticleBatchImportManager({
      concurrency: 2,
      readInlineImages: async () => false,
      fetchArticleRecord: async (url) => {
        fetchedUrls.push(url);
        activeWorkers += 1;
        maxObservedConcurrency = Math.max(maxObservedConcurrency, activeWorkers);
        await new Promise((resolve) => setTimeout(resolve, 10));
        activeWorkers -= 1;

        if (url === 'https://example.com/2' && failUrl2) {
          throw new SourceImportError('ARTICLE_IMPORT_TIMEOUT');
        }
        return fakeArticle(`id_${url}`, url, `Title for ${url}`);
      },
      persistArticle: async (record) => {
        if (record.url === 'https://example.com/3') {
          return { status: 'duplicate', article: record };
        }
        return {
          status: 'imported',
          article: record,
          patch: { type: 'article-upsert', article: record } as unknown as ArticleUpsertPatch,
        };
      },
      onProgress,
      onArticlePatched,
    });

    const initial = manager.startBatch([
      { url: 'https://example.com/1' },
      { url: 'https://example.com/2' },
      { url: 'https://example.com/3' },
      { url: 'https://example.com/4' },
    ]);

    expect(initial.total).toBe(4);
    await manager.waitForBatch(initial.batchId);

    const finished = manager.getBatchSnapshot(initial.batchId);
    expect(maxObservedConcurrency).toBeLessThanOrEqual(2);
    expect(finished?.status).toBe('completed');
    expect(finished?.imported).toBe(2);
    expect(finished?.duplicate).toBe(1);
    expect(finished?.failed).toBe(1);
    expect(onArticlePatched).toHaveBeenCalledTimes(2);

    // Retrying failed items must reprocess ONLY the failed entry (https://example.com/2).
    fetchedUrls.length = 0;
    failUrl2 = false;
    const retried = manager.retryFailed(initial.batchId);
    expect(retried?.status).toBe('running');
    await manager.waitForBatch(initial.batchId);

    const afterRetry = manager.getBatchSnapshot(initial.batchId);
    expect(fetchedUrls).toEqual(['https://example.com/2']);
    expect(afterRetry?.status).toBe('completed');
    expect(afterRetry?.imported).toBe(3);
    expect(afterRetry?.duplicate).toBe(1);
    expect(afterRetry?.failed).toBe(0);
  });

  it('cancels active and pending URLs cleanly when cancelBatch is called', async () => {
    const cancelFetch = vi.fn<(requestId: string) => boolean>(() => true);
    const pendingResolvers = new Map<string, () => void>();

    const manager = createArticleBatchImportManager({
      concurrency: 1,
      readInlineImages: async () => false,
      fetchArticleRecord: async (url, { requestId }) => {
        await new Promise<void>((resolve) => {
          pendingResolvers.set(requestId, resolve);
        });
        return fakeArticle(`id_${url}`, url, url);
      },
      cancelFetch: (requestId) => {
        cancelFetch(requestId);
        pendingResolvers.get(requestId)?.();
        return true;
      },
      persistArticle: async (record) => ({
        status: 'imported',
        article: record,
        patch: { type: 'article-upsert', article: record } as unknown as ArticleUpsertPatch,
      }),
    });

    const initial = manager.startBatch([
      { url: 'https://example.com/a' },
      { url: 'https://example.com/b' },
      { url: 'https://example.com/c' },
    ]);

    // Wait until the first worker starts fetching.
    await vi.waitFor(() => expect(pendingResolvers.size).toBe(1));

    expect(manager.cancelBatch(initial.batchId)).toBe(true);
    await manager.waitForBatch(initial.batchId);

    const snapshot = manager.getBatchSnapshot(initial.batchId);
    expect(cancelFetch).toHaveBeenCalledOnce();
    expect(snapshot?.status).toBe('canceled');
    expect(snapshot?.canceled).toBe(3);
    expect(snapshot?.imported).toBe(0);
  });
});
