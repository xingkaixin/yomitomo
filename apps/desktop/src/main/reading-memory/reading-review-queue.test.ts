import { createHash, randomUUID } from 'node:crypto';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import type {
  ReadingMemorySemanticStatus,
  ReadingReviewAssetRef,
  ReadingReviewDecision,
} from '@yomitomo/shared';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const paths = vi.hoisted(() => ({ userData: '' }));
vi.mock('electron', () => ({
  app: { getPath: () => paths.userData },
  ipcMain: { handle: vi.fn(), on: vi.fn() },
}));
vi.mock('../native/sqlite', async () => {
  const { default: SQLiteDatabase } = await import('better-sqlite3');
  return { loadSQLiteDatabase: () => SQLiteDatabase };
});
vi.mock('../app/logger', () => ({ logInfo: vi.fn(), logError: vi.fn() }));

import * as schema from '../db/schema';
import { closeDatabase, getDatabase, getSqliteExecutor } from '../store/store-db';
import { runReadingMemoryEvidenceProjectionBatch } from './reading-memory-evidence-projection-batch';
import {
  materializeReadingEvidenceCandidates,
  readReadingEvidenceProjectionStatus,
  searchReadingEvidence,
} from './reading-memory-evidence-search';
import { readStoredAnnotationThreadSources } from './reading-memory-evidence-source';
import {
  readingMemoryModelRelease,
  readingMemoryModelVectorDimension,
} from './reading-memory-model-manifest';
import {
  readMissingReadingMemoryVectors,
  writeReadingMemoryVectors,
} from './reading-memory-vector-store';
import { readReadingReviewProjectionFolds } from './reading-review-projection';
import { createReadingReviewQueue } from './reading-review-queue';
import { readReadingReviewAsset } from './reading-review-source';
import { appendReadingReview } from './reading-review-store';

const library = { kind: 'library' } as const;
const model = {
  modelVersion: readingMemoryModelRelease.internalId,
  dimension: readingMemoryModelVectorDimension,
};

beforeEach(async () => {
  closeDatabase();
  paths.userData = await mkdtemp(join(tmpdir(), 'yomitomo-review-queue-'));
});
afterEach(async () => {
  vi.restoreAllMocks();
  closeDatabase();
  await rm(paths.userData, { recursive: true, force: true });
  paths.userData = '';
});

describe('reading review queue', () => {
  it('derives the oldest 64 raw judgments without revealing their text or requiring projections', async () => {
    const fixture = createFixture();
    for (let index = 0; index < 70; index += 1) fixture.add(`comment-${index}`, 100 - index);
    const queue = await fixture.readQueue();
    expect(queue.items.map((item) => item.asset.assetId)).toEqual(
      Array.from({ length: 64 }, (_, index) => `comment-${index}`),
    );
    expect(queue.coverage).toEqual({
      eligibleAssetCount: 70,
      timeCandidateCount: 64,
      semanticCandidateCount: 0,
      recentEvidenceCount: 0,
    });
    expect(queue.mode).toBe('time');
    expect(JSON.stringify(queue)).not.toContain('UNREVEALED');
    expect(queue.items[0]?.quote).toBe('Necessary source context comment-0');
    expect(queue.projection.coverage.projectedAssetCount).toBe(0);
  });

  it('uses the current valid review date instead of the original formation date', async () => {
    const fixture = createFixture();
    const old = fixture.add('old', 100);
    fixture.add('unreviewed', 50);
    fixture.review(old, 'need_evidence', '');
    const queue = await fixture.readQueue();
    expect(queue.items.map((item) => item.asset.assetId)).toEqual(['unreviewed', 'old']);
    expect(queue.items[1]?.lastReviewedAt).not.toBeNull();
  });

  it('uses only current local vectors to weakly promote nearby dates', async () => {
    const fixture = createFixture();
    const oldest = fixture.add('oldest', 10);
    const related = fixture.add('related', 9);
    const recent = fixture.add('recent', 1);
    fixture.vector(oldest, 1);
    fixture.vector(related, 0);
    fixture.vector(recent, 0);
    const pending = fixture.readQueue();
    fixture.semanticAvailable = true;
    const switched = await pending;
    expect(switched.mode).toBe('time');
    expect(switched.semantic.queryModelVersion).toBe(model.modelVersion);
    const semantic = await fixture.readQueue();
    expect(semantic.items[0]?.asset.assetId).toBe('related');
    expect(semantic.mode).toBe('semantic');
    fixture.semanticAvailable = false;
    const time = await fixture.readQueue();
    expect(time.items[0]?.asset.assetId).toBe('oldest');
    expect(time.mode).toBe('time');
    expect(time.coverage.semanticCandidateCount).toBe(0);
  });

  it('batches review queries and skips pending comments and unpublished annotations', async () => {
    const fixture = createFixture();
    const reviewedCount = 120;
    const reviewedAnnotationIds: string[] = [];
    const expectedOrder: Array<{ id: string; evidenceId: string; dueAt: number }> = [];

    for (let index = 0; index < reviewedCount; index += 1) {
      const id = `reviewed-${String(index).padStart(3, '0')}`;
      const ref = fixture.add(id, 300 - index);
      const saved = fixture.review(ref, 'still_agree', `Updated answer ${index}`);
      reviewedAnnotationIds.push(ref.annotationId);
      expectedOrder.push({
        id,
        evidenceId: `reading_evidence_comment:${id}`,
        dueAt: Date.parse(saved.event.createdAt),
      });
    }

    const publishedDistillation = fixture.addDistillation('distillation-published', {
      status: 'published',
      content: 'Published distillation judgment',
      daysAgo: 400,
    });
    expectedOrder.push({
      id: publishedDistillation.assetId,
      evidenceId: `reading_evidence_distillation:${publishedDistillation.assetId}`,
      dueAt: Date.parse(
        readReadingReviewAsset(fixture.executor, publishedDistillation)!.base.formedAt,
      ),
    });

    for (let index = 0; index < 80; index += 1) {
      fixture.addPendingComment(`pending-${String(index).padStart(3, '0')}`);
      fixture.addDistillation(`distillation-unpublished-${String(index).padStart(3, '0')}`, {
        status: 'unpublished',
        content: 'Unpublished draft',
        daysAgo: 500,
      });
    }

    expectedOrder.sort(
      (left, right) =>
        left.dueAt - right.dueAt ||
        (left.evidenceId < right.evidenceId ? -1 : left.evidenceId > right.evidenceId ? 1 : 0),
    );

    const preparedSql: string[] = [];
    const originalPrepare = fixture.executor.prepare.bind(fixture.executor);
    vi.spyOn(fixture.executor, 'prepare').mockImplementation((sql: string) => {
      preparedSql.push(sql);
      return originalPrepare(sql);
    });

    const queue = await fixture.readQueue();
    const queueReviewQueries = preparedSql.filter((sql) =>
      sql.includes('reading_memory_reviews'),
    ).length;

    expect(queue.coverage.eligibleAssetCount).toBe(reviewedCount + 1);
    expect(queue.coverage.timeCandidateCount).toBe(64);
    expect(queue.items.map((item) => item.asset.assetId)).toEqual(
      expectedOrder.slice(0, 64).map((entry) => entry.id),
    );
    // 121 eligible assets span 2 scan batches + 1 verification batch (<= 4 queries, not 120+).
    expect(queueReviewQueries).toBeLessThanOrEqual(4);

    preparedSql.length = 0;
    const folds = readReadingReviewProjectionFolds(fixture.executor, reviewedAnnotationIds);
    const foldReviewQueries = preparedSql.filter((sql) =>
      sql.includes('reading_memory_reviews'),
    ).length;

    expect(folds.size).toBe(reviewedCount);
    // 1 DISTINCT lookup + 2 batched review queries for 120 assets.
    expect(foldReviewQueries).toBeLessThanOrEqual(4);
    for (let index = 0; index < reviewedCount; index += 1) {
      const id = `reviewed-${String(index).padStart(3, '0')}`;
      const fold = folds.get(`annotation-${id}`)?.get(`reading_evidence_comment:${id}`);
      expect(fold?.latestReview?.decision).toBe('still_agree');
      expect(fold?.content).toBe(`UNREVEALED judgment ${id}`);
    }
  });

  it('continues pagination when a full page of SQL rows yields no projectable assets', async () => {
    const fixture = createFixture();
    for (let index = 0; index < 65; index += 1) {
      fixture.addNonParticipatingAiComment(`ai-${String(index).padStart(3, '0')}`);
    }
    fixture.add('user-after-ai', 20);

    const queue = await fixture.readQueue();
    expect(queue.coverage.eligibleAssetCount).toBe(1);
    expect(queue.items.map((item) => item.asset.assetId)).toEqual(['user-after-ai']);
  });
});

describe('reviewed evidence projection', () => {
  it.each(['still_agree', 'changed', 'need_evidence'] as const)(
    'invalidates old evidence and reprojects the current %s judgment without changing its identity',
    (decision) => {
      const fixture = createFixture();
      const ref = fixture.add('reviewed');
      fixture.vector(ref, 0);
      const [before] = readStoredAnnotationThreadSources(fixture.executor, [ref.annotationId]);
      const candidate = {
        id: `reading_evidence_comment:${ref.assetId}`,
        articleId: ref.articleId,
        targetId: ref.annotationId,
        sourceVersion: before.sourceVersion,
      };
      const saved = fixture.review(
        ref,
        decision,
        decision === 'need_evidence' ? '' : 'My independent new answer',
      );
      const [after] = readStoredAnnotationThreadSources(fixture.executor, [ref.annotationId]);
      expect(after?.sourceVersion).not.toBe(before?.sourceVersion);
      expect(materializeReadingEvidenceCandidates(fixture.executor, [candidate], library)).toEqual(
        [],
      );
      fixture.project();
      const query = decision === 'changed' ? 'independent new answer' : 'UNREVEALED judgment';
      const result = searchReadingEvidence({ executor: fixture.executor, scope: library, query });
      expect(result.evidence).toEqual([
        expect.objectContaining({
          id: candidate.id,
          content:
            decision === 'changed' ? 'My independent new answer' : 'UNREVEALED judgment reviewed',
          review: { decision, reviewedAt: saved.event.createdAt },
        }),
      ]);
      expect(
        fixture.executor.prepare('SELECT content FROM comments WHERE id = ?').get(ref.assetId),
      ).toEqual({ content: 'UNREVEALED judgment reviewed' });
      expect(
        fixture.executor
          .prepare('SELECT count(*) AS count FROM reading_memory_evidence_entries')
          .get(),
      ).toEqual({ count: 2 });
    },
  );
});

function createFixture() {
  const database = getDatabase();
  const executor = getSqliteExecutor();
  const queryModelVersion = (): string | null =>
    fixture.semanticAvailable ? model.modelVersion : null;
  const getStatus = vi.fn(async () => {
    const currentExecutor = getSqliteExecutor();
    const semantic: ReadingMemorySemanticStatus = {
      state: fixture.semanticAvailable ? 'available' : 'not_installed',
      modelVersion: model.modelVersion,
      queryModelVersion: queryModelVersion(),
      coverage: { indexedEntryCount: 0, eligibleEntryCount: 0 },
      indexingPaused: false,
    };
    return {
      projection: readReadingEvidenceProjectionStatus({
        executor: currentExecutor,
        scope: library,
      }),
      semantic,
    };
  });
  const fixture = {
    executor,
    semanticAvailable: false,
    readQueue: createReadingReviewQueue({
      semanticIndex: { getStatus, getQueryModelVersion: async () => queryModelVersion() },
    }),
    add: (id: string, daysAgo = 10): ReadingReviewAssetRef => {
      const createdAt = new Date(Date.now() - daysAgo * 86_400_000).toISOString();
      const articleId = `article-${id}`;
      const annotationId = `annotation-${id}`;
      database
        .insert(schema.articles)
        .values({
          id: articleId,
          url: `https://example.test/${id}`,
          canonicalUrl: `https://example.test/${id}`,
          sourceType: 'web',
          title: `Source ${id}`,
          contentHash: id,
          createdAt,
          updatedAt: createdAt,
        })
        .run();
      database
        .insert(schema.annotations)
        .values({
          id: annotationId,
          articleId,
          author: 'user',
          color: '#000000',
          anchor: {
            exact: `Necessary source context ${id}`,
            prefix: '',
            suffix: '',
            start: 0,
            end: 30,
          },
          createdAt,
          updatedAt: createdAt,
        })
        .run();
      database
        .insert(schema.comments)
        .values({
          id,
          annotationId,
          author: 'user',
          content: `UNREVEALED judgment ${id}`,
          createdAt,
        })
        .run();
      return { articleId, annotationId, assetType: 'comment', assetId: id };
    },
    addPendingComment: (id: string, daysAgo = 10) => {
      const createdAt = new Date(Date.now() - daysAgo * 86_400_000).toISOString();
      const articleId = `article-${id}`;
      const annotationId = `annotation-${id}`;
      database
        .insert(schema.articles)
        .values({
          id: articleId,
          url: `https://example.test/${id}`,
          canonicalUrl: `https://example.test/${id}`,
          sourceType: 'web',
          title: `Source ${id}`,
          contentHash: id,
          createdAt,
          updatedAt: createdAt,
        })
        .run();
      database
        .insert(schema.annotations)
        .values({
          id: annotationId,
          articleId,
          author: 'user',
          color: '#000000',
          anchor: {
            exact: `Pending context ${id}`,
            prefix: '',
            suffix: '',
            start: 0,
            end: 20,
          },
          createdAt,
          updatedAt: createdAt,
        })
        .run();
      database
        .insert(schema.comments)
        .values({
          id,
          annotationId,
          author: 'user',
          content: `Pending judgment ${id}`,
          pending: true,
          createdAt,
        })
        .run();
    },
    addNonParticipatingAiComment: (id: string, daysAgo = 10) => {
      const createdAt = new Date(Date.now() - daysAgo * 86_400_000).toISOString();
      const articleId = `article-${id}`;
      const annotationId = `annotation-${id}`;
      database
        .insert(schema.articles)
        .values({
          id: articleId,
          url: `https://example.test/${id}`,
          canonicalUrl: `https://example.test/${id}`,
          sourceType: 'web',
          title: `Source ${id}`,
          contentHash: id,
          createdAt,
          updatedAt: createdAt,
        })
        .run();
      database
        .insert(schema.annotations)
        .values({
          id: annotationId,
          articleId,
          author: 'ai',
          color: '#000000',
          anchor: {
            exact: `AI context ${id}`,
            prefix: '',
            suffix: '',
            start: 0,
            end: 15,
          },
          createdAt,
          updatedAt: createdAt,
        })
        .run();
      database
        .insert(schema.comments)
        .values({
          id,
          annotationId,
          author: 'ai',
          content: `AI comment ${id}`,
          createdAt,
        })
        .run();
    },
    addDistillation: (
      id: string,
      options: { status: 'published' | 'unpublished'; content: string; daysAgo?: number },
    ): ReadingReviewAssetRef => {
      const createdAt = new Date(Date.now() - (options.daysAgo ?? 10) * 86_400_000).toISOString();
      const articleId = `article-${id}`;
      database
        .insert(schema.articles)
        .values({
          id: articleId,
          url: `https://example.test/${id}`,
          canonicalUrl: `https://example.test/${id}`,
          sourceType: 'web',
          title: `Source ${id}`,
          contentHash: id,
          createdAt,
          updatedAt: createdAt,
        })
        .run();
      database
        .insert(schema.annotations)
        .values({
          id,
          articleId,
          author: 'user',
          color: '#000000',
          anchor: {
            exact: `Distillation context ${id}`,
            prefix: '',
            suffix: '',
            start: 0,
            end: 25,
          },
          distillationStatus: options.status,
          distillationContent: options.content,
          distillationPublishedAt: options.status === 'published' ? createdAt : null,
          createdAt,
          updatedAt: createdAt,
        })
        .run();
      return { articleId, annotationId: id, assetType: 'distillation', assetId: id };
    },
    project: () => {
      for (let attempt = 0; attempt < 10; attempt += 1) {
        const result = runReadingMemoryEvidenceProjectionBatch(executor, {
          jobLimit: 100,
          backfillLimit: 100,
        });
        if (!result.hasImmediateWork) return;
      }
      throw new Error('Projection did not settle');
    },
    vector: (ref: ReadingReviewAssetRef, axis: number) => {
      fixture.project();
      const entries = readMissingReadingMemoryVectors(executor, { ...model, limit: 100 }).filter(
        (entry) => entry.id === `reading_evidence_comment:${ref.assetId}`,
      );
      const vector = new Float32Array(model.dimension);
      vector[axis] = 1;
      expect(writeReadingMemoryVectors(executor, { ...model, entries, vectors: vector })).toBe(1);
    },
    review: (ref: ReadingReviewAssetRef, decision: ReadingReviewDecision, answer: string) => {
      const asset = readReadingReviewAsset(executor, ref);
      if (!asset) throw new Error('Missing review asset');
      return appendReadingReview(executor, {
        id: randomUUID(),
        asset: ref,
        assetVersion: asset.base.assetVersion,
        judgmentDigest: createHash('sha256').update(asset.current.content).digest('hex'),
        headReviewId: asset.current.latestReview?.id ?? null,
        decision,
        answer,
      });
    },
  };
  return fixture;
}
