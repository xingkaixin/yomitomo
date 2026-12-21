import { randomUUID } from 'node:crypto';
import type { ArticleRecord, ArticleUpsertPatch } from '@yomitomo/shared';
import type {
  ArticleBatchImportItemProgress,
  ArticleBatchImportProgressEvent,
  ArticleImportResult,
} from '../../ipc-contract';
import {
  isSourceImportError,
  MAX_BULK_URL_IMPORT_COUNT,
  SourceImportError,
} from '../../ipc/article-import-boundary';
import {
  articleRecordFromUrl,
  cancelArticleImport,
  isArticleImportCanceledError,
  isArticleImportChallengeRecord,
  normalizeImportUrl,
} from './article-import';
import {
  canceledArticleSourceImport,
  importArticleSource,
  type ArticleSourceImportRepository,
} from './article-source-import';

export const DEFAULT_ARTICLE_BATCH_CONCURRENCY = 2;
export const MAX_ARTICLE_BATCH_CONCURRENCY = 3;

export type ArticleBatchImportEntryInput = {
  url: string;
  title?: string;
};

export type ArticleBatchImportManagerDeps = {
  concurrency?: number;
  readInlineImages: () => Promise<boolean>;
  persistArticle: (
    record: ArticleRecord,
    options: {
      isDuplicate: (existing: ArticleRecord | null) => boolean;
      mergeExistingArticle: (next: ArticleRecord, existing: ArticleRecord) => ArticleRecord;
    },
  ) => Promise<ArticleImportResult>;
  fetchArticleRecord?: (
    url: string,
    options: { inlineImages: boolean; requestId: string },
  ) => Promise<ArticleRecord>;
  cancelFetch?: (requestId: string) => boolean;
  onProgress?: (event: ArticleBatchImportProgressEvent) => void;
  onArticlePatched?: (patch: ArticleUpsertPatch) => void;
  logError?: (event: string, error: unknown, data?: Record<string, unknown>) => void;
};

type BatchState = {
  batchId: string;
  status: 'running' | 'completed' | 'canceled';
  items: ArticleBatchImportItemProgress[];
  canceled: boolean;
  activeRequestIds: Set<string>;
  runPromise: Promise<void> | null;
};

export type ArticleBatchImportManager = {
  startBatch: (entries: readonly ArticleBatchImportEntryInput[]) => ArticleBatchImportProgressEvent;
  cancelBatch: (batchId: string) => boolean;
  retryFailed: (batchId: string) => ArticleBatchImportProgressEvent | null;
  cancelAll: () => void;
  getBatchSnapshot: (batchId: string) => ArticleBatchImportProgressEvent | null;
  waitForBatch: (batchId: string) => Promise<void>;
};

export function createArticleBatchImportManager(
  deps: ArticleBatchImportManagerDeps,
): ArticleBatchImportManager {
  const concurrency = Math.max(
    1,
    Math.min(MAX_ARTICLE_BATCH_CONCURRENCY, deps.concurrency ?? DEFAULT_ARTICLE_BATCH_CONCURRENCY),
  );
  const fetchArticleRecord = deps.fetchArticleRecord ?? articleRecordFromUrl;
  const cancelFetch = deps.cancelFetch ?? cancelArticleImport;
  const batches = new Map<string, BatchState>();

  function snapshotOf(batch: BatchState): ArticleBatchImportProgressEvent {
    let imported = 0;
    let duplicate = 0;
    let failed = 0;
    let canceled = 0;
    for (const item of batch.items) {
      if (item.status === 'imported') imported += 1;
      else if (item.status === 'duplicate') duplicate += 1;
      else if (item.status === 'failed') failed += 1;
      else if (item.status === 'canceled') canceled += 1;
    }
    return {
      batchId: batch.batchId,
      status: batch.status,
      total: batch.items.length,
      completed: imported + duplicate + failed + canceled,
      imported,
      duplicate,
      failed,
      canceled,
      items: batch.items.map((item) => ({ ...item })),
    };
  }

  function emitProgress(batch: BatchState) {
    deps.onProgress?.(snapshotOf(batch));
  }

  function runQueuedItems(batch: BatchState) {
    const queueIndices: number[] = [];
    for (let i = 0; i < batch.items.length; i += 1) {
      if (batch.items[i].status === 'queued') {
        queueIndices.push(i);
      }
    }

    if (queueIndices.length === 0) {
      batch.status = batch.canceled ? 'canceled' : 'completed';
      emitProgress(batch);
      return Promise.resolve();
    }

    let cursor = 0;

    const run = async () => {
      let inlineImages = false;
      try {
        inlineImages = await deps.readInlineImages();
      } catch (error) {
        deps.logError?.('article_batch_import.read_settings_failed', error, {
          batchId: batch.batchId,
        });
      }

      const workerCount = Math.min(concurrency, queueIndices.length);
      const workers = Array.from({ length: workerCount }, async () => {
        while (true) {
          if (batch.canceled) return;
          const nextPos = cursor;
          if (nextPos >= queueIndices.length) return;
          cursor += 1;

          const itemIndex = queueIndices[nextPos];
          const item = batch.items[itemIndex];
          if (item.status !== 'queued') continue;

          if (batch.canceled) {
            item.status = 'canceled';
            emitProgress(batch);
            continue;
          }

          const requestId = `batch:${batch.batchId}:${item.id}:${randomUUID()}`;
          item.status = 'importing';
          delete item.errorCode;
          batch.activeRequestIds.add(requestId);
          emitProgress(batch);

          try {
            const record = await canceledArticleSourceImport(
              fetchArticleRecord(item.url, { inlineImages, requestId }),
              isArticleImportCanceledError,
            );
            batch.activeRequestIds.delete(requestId);

            if (!record || batch.canceled) {
              item.status = 'canceled';
              emitProgress(batch);
              continue;
            }

            const result = await deps.persistArticle(record, {
              isDuplicate: (article) =>
                Boolean(article && !isArticleImportChallengeRecord(article)),
              mergeExistingArticle: (next, existing) => ({
                ...next,
                id: existing.id,
                createdAt: existing.createdAt,
              }),
            });

            if (result.status === 'canceled') {
              item.status = 'canceled';
            } else if (result.status === 'duplicate') {
              item.status = 'duplicate';
              item.articleId = result.article.id;
              item.articleTitle = result.article.title;
            } else {
              item.status = 'imported';
              item.articleId = result.article.id;
              item.articleTitle = result.article.title;
              deps.onArticlePatched?.(result.patch);
            }
          } catch (error) {
            batch.activeRequestIds.delete(requestId);
            if (batch.canceled || isArticleImportCanceledError(error)) {
              item.status = 'canceled';
            } else {
              item.status = 'failed';
              item.errorCode = isSourceImportError(error)
                ? error.importCode
                : 'ARTICLE_IMPORT_REQUEST_FAILED';
              deps.logError?.('article_batch_import.item_failed', error, {
                batchId: batch.batchId,
                url: item.url,
              });
            }
          }

          emitProgress(batch);
        }
      });

      await Promise.all(workers);

      if (batch.canceled) {
        for (const item of batch.items) {
          if (item.status === 'queued') {
            item.status = 'canceled';
          }
        }
        batch.status = 'canceled';
      } else {
        batch.status = 'completed';
      }
      batch.runPromise = null;
      emitProgress(batch);
    };

    const runPromise = run();
    batch.runPromise = runPromise;
    return runPromise;
  }

  function startBatch(entries: readonly ArticleBatchImportEntryInput[]) {
    if (entries.length === 0) {
      throw new SourceImportError('BULK_IMPORT_EMPTY');
    }
    if (entries.length > MAX_BULK_URL_IMPORT_COUNT) {
      throw new SourceImportError('BULK_IMPORT_TOO_MANY_URLS');
    }

    const seen = new Set<string>();
    const items: ArticleBatchImportItemProgress[] = [];
    for (let i = 0; i < entries.length; i += 1) {
      const normalizedUrl = normalizeImportUrl(entries[i].url);
      if (seen.has(normalizedUrl)) continue;
      seen.add(normalizedUrl);
      const trimmedTitle = entries[i].title?.trim();
      items.push({
        id: `item_${i + 1}`,
        url: normalizedUrl,
        ...(trimmedTitle ? { title: trimmedTitle } : {}),
        status: 'queued',
      });
    }

    if (items.length === 0) {
      throw new SourceImportError('BULK_IMPORT_EMPTY');
    }

    const batchId = randomUUID();
    const batch: BatchState = {
      batchId,
      status: 'running',
      items,
      canceled: false,
      activeRequestIds: new Set(),
      runPromise: null,
    };
    batches.set(batchId, batch);

    const initialSnapshot = snapshotOf(batch);
    emitProgress(batch);
    void runQueuedItems(batch);
    return initialSnapshot;
  }

  function cancelBatch(batchId: string) {
    const batch = batches.get(batchId);
    if (!batch || batch.status !== 'running') return false;

    batch.canceled = true;
    for (const requestId of batch.activeRequestIds) {
      cancelFetch(requestId);
    }
    for (const item of batch.items) {
      if (item.status === 'queued') {
        item.status = 'canceled';
      }
    }
    emitProgress(batch);
    return true;
  }

  function retryFailed(batchId: string) {
    const batch = batches.get(batchId);
    if (!batch || batch.status === 'running') return null;

    let retried = 0;
    for (const item of batch.items) {
      if (item.status === 'failed') {
        item.status = 'queued';
        delete item.errorCode;
        retried += 1;
      }
    }

    if (retried === 0) return null;

    batch.canceled = false;
    batch.status = 'running';
    const snapshot = snapshotOf(batch);
    emitProgress(batch);
    void runQueuedItems(batch);
    return snapshot;
  }

  function cancelAll() {
    for (const batchId of batches.keys()) {
      cancelBatch(batchId);
    }
  }

  function getBatchSnapshot(batchId: string) {
    const batch = batches.get(batchId);
    return batch ? snapshotOf(batch) : null;
  }

  async function waitForBatch(batchId: string) {
    const batch = batches.get(batchId);
    if (batch?.runPromise) {
      await batch.runPromise;
    }
  }

  return {
    startBatch,
    cancelBatch,
    retryFailed,
    cancelAll,
    getBatchSnapshot,
    waitForBatch,
  };
}

export async function importSingleWebArticleUrl(options: {
  url: string;
  requestId?: string;
  readInlineImages: () => Promise<boolean>;
  withLease: <T>(operation: () => Promise<T>) => Promise<T>;
  repository: ArticleSourceImportRepository;
}): Promise<ArticleImportResult> {
  const inlineImages = await options.readInlineImages();
  const record = await canceledArticleSourceImport(
    articleRecordFromUrl(options.url, {
      inlineImages,
      requestId: options.requestId,
    }),
    isArticleImportCanceledError,
  );
  if (!record) return { status: 'canceled' };

  return options.withLease(() =>
    importArticleSource({
      record,
      repository: options.repository,
      isDuplicate: (article) => Boolean(article && !isArticleImportChallengeRecord(article)),
      mergeExistingArticle: (next, existing) => ({
        ...next,
        id: existing.id,
        createdAt: existing.createdAt,
      }),
    }),
  );
}
