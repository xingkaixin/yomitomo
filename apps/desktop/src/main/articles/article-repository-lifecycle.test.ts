import { DatabaseSync } from 'node:sqlite';
import SQLiteDatabase from 'better-sqlite3';
import { drizzle } from 'drizzle-orm/better-sqlite3';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Annotation, ArticleRecord, Comment, ReadingMemoryEntry } from '@yomitomo/shared';
import { migrations } from '../db/migrations';
import * as schema from '../db/schema';
import { getDatabase, type StoreDatabase } from '../store/store-db';

const storeDbState = vi.hoisted(() => ({
  database: null as StoreDatabase | null,
  executor: null as ReadingMemorySqliteExecutor | null,
}));

vi.mock('../store/store-db', () => ({
  getDatabase: () => {
    if (!storeDbState.database) throw new Error('test database is not configured');
    return storeDbState.database;
  },
  getSqliteExecutor: () => {
    if (!storeDbState.executor) throw new Error('test executor is not configured');
    return storeDbState.executor;
  },
}));

import {
  backfillArticleAnnotationMemoryEntries,
  backfillStoredArticleAnnotationMemoryEntries,
} from './article-annotation-memory';
import {
  deleteAnnotationRowsWithMemoryLifecycle,
  deleteArticleRowsWithMemoryLifecycle,
  deleteCommentRowsWithMemoryLifecycle,
} from './article-repository-lifecycle';
import { saveArticleRows } from './article-row-writes';
import {
  appendReadingMemoryEntries,
  readReadingMemoryEntries,
  searchReadingMemoryEntries,
  type ReadingMemorySqliteExecutor,
} from '../reading-memory/reading-memory-store';
import { readReadingMemoryProjectionJobs } from '../reading-memory/reading-memory-projection-job-store';

describe('article memory lifecycle', () => {
  afterEach(() => {
    storeDbState.database = null;
    storeDbState.executor = null;
    vi.restoreAllMocks();
  });

  it.each(['comment', 'annotation', 'article'] as const)(
    'deletes every review version with the actual %s asset',
    (kind) => {
      const database = lifecycleDatabase();
      insertAnnotation(database, 'annotation_1');
      insertComment(database, 'annotation_1', 'comment_1');
      insertComment(database, 'annotation_1', 'reply', 'comment_1');
      insertAssetReview(database, 'old-comment', 'comment', 'comment_1');
      insertAssetReview(database, 'new-comment', 'comment', 'comment_1', 'version-2');
      insertAssetReview(database, 'reply', 'comment', 'reply');
      insertAssetReview(database, 'distillation', 'distillation', 'annotation_1');

      if (kind === 'article') deleteArticleRowsWithMemoryLifecycle(database, 'article_1');
      else if (kind === 'annotation')
        deleteAnnotationRowsWithMemoryLifecycle(database, {
          articleId: 'article_1',
          annotationId: 'annotation_1',
        });
      else
        deleteCommentRowsWithMemoryLifecycle(database, {
          articleId: 'article_1',
          annotationId: 'annotation_1',
          commentId: 'comment_1',
        });

      expect(database.prepare('SELECT id FROM reading_memory_reviews ORDER BY id').all()).toEqual(
        kind === 'comment' ? [{ id: 'distillation' }] : [],
      );
      expect(countRows(database, 'comments')).toBe(0);
    },
  );

  it('preserves unchanged revisions and history during full replacement, deleting only removed assets', async () => {
    const database = articleRowsDatabase();
    const retained = annotationComment({ id: 'retained' });
    const original = articleRecord({
      annotations: [
        annotation({
          comments: [retained, annotationComment({ id: 'removed' })],
          distillation: { status: 'published', content: 'published' },
        }),
        annotation({
          id: 'removed-annotation',
          comments: [],
          distillation: { status: 'published', content: 'another published asset' },
        }),
      ],
    });
    await saveArticleRows(original);
    insertAssetReview(database, 'keep-comment', 'comment', 'retained');
    insertAssetReview(database, 'remove-comment', 'comment', 'removed');
    insertAssetReview(database, 'remove-distillation', 'distillation', 'annotation_1');
    insertAssetReview(
      database,
      'remove-annotation',
      'distillation',
      'removed-annotation',
      'version-1',
      'removed-annotation',
    );
    const revisions = database.prepare('SELECT id, asset_revision FROM comments ORDER BY id').all();
    const distillation = database
      .prepare('SELECT distillation_revision FROM annotations WHERE id = ?')
      .get('annotation_1');

    await saveArticleRows({ ...original, title: 'metadata changed' });

    expect(database.prepare('SELECT id, asset_revision FROM comments ORDER BY id').all()).toEqual(
      revisions,
    );
    expect(
      database
        .prepare('SELECT distillation_revision FROM annotations WHERE id = ?')
        .get('annotation_1'),
    ).toEqual(distillation);
    expect(countRows(database, 'reading_memory_reviews')).toBe(4);

    await saveArticleRows(articleRecord({ annotations: [annotation({ comments: [retained] })] }));

    expect(database.prepare('SELECT id FROM reading_memory_reviews').all()).toEqual([
      { id: 'keep-comment' },
    ]);
    expect(database.prepare('SELECT id, asset_revision FROM comments').all()).toEqual(
      revisions.filter((row) => recordField(row, 'id') === 'retained'),
    );
  });

  it.each(['comment', 'annotation'] as const)(
    'rolls back %s deletion when original review cleanup fails',
    (kind) => {
      const database = lifecycleDatabase();
      insertAnnotation(database, 'annotation_1');
      insertComment(database, 'annotation_1', 'comment_1');
      insertAssetReview(database, 'review', 'comment', 'comment_1');
      database.exec(
        "CREATE TRIGGER fail_review_cleanup BEFORE DELETE ON reading_memory_reviews BEGIN SELECT RAISE(ABORT, 'review cleanup failure'); END;",
      );
      const remove = () =>
        kind === 'comment'
          ? deleteCommentRowsWithMemoryLifecycle(database, {
              articleId: 'article_1',
              annotationId: 'annotation_1',
              commentId: 'comment_1',
            })
          : deleteAnnotationRowsWithMemoryLifecycle(database, {
              articleId: 'article_1',
              annotationId: 'annotation_1',
            });

      expect(remove).toThrow('review cleanup failure');
      expect(countRows(database, 'annotations')).toBe(1);
      expect(countRows(database, 'comments')).toBe(1);
      expect(countRows(database, 'reading_memory_reviews')).toBe(1);
      expect(countRows(database, 'reading_memory_projection_jobs')).toBe(0);
    },
  );

  it('removes all indexed text for a deleted article even after an older client reuses rowids', () => {
    const database = lifecycleDatabase();
    insertArticle(database, 'article_2');
    appendReadingMemoryEntries(
      [memoryEntry(), memoryEntry({ id: 'entry_2', articleId: 'article_2' })],
      database,
    );
    insertProjection(database);
    database.exec(`
DELETE FROM reading_memory_entry_fts;
INSERT INTO reading_memory_entry_fts (entry_id, article_id, search_text) VALUES
  ('entry_2', 'article_2', 'kept'),
  ('entry_1', 'article_1', 'original'),
  ('entry_1', 'article_1', 'duplicate'),
  ('missing', 'article_1', 'orphan');
`);

    deleteArticleRowsWithMemoryLifecycle(database, 'article_1');

    expect(database.prepare('SELECT id FROM articles').all()).toEqual([{ id: 'article_2' }]);
    expect(database.prepare('SELECT id FROM reading_memory_entries').all()).toEqual([
      { id: 'entry_2' },
    ]);
    expect(countRows(database, 'reading_memory_projections')).toBe(0);
    expect(database.prepare('SELECT search_text FROM reading_memory_entry_fts').all()).toEqual([
      { search_text: 'kept' },
    ]);
  });

  it('deletes article collection memberships and pins with the article', () => {
    const database = lifecycleDatabase();
    insertCollectionReferences(database, 'article_1');

    deleteArticleRowsWithMemoryLifecycle(database, 'article_1');

    expect(countRows(database, 'collection_members')).toBe(0);
    expect(countRows(database, 'library_pins')).toBe(0);
  });

  it('soft-deletes annotation source memory without touching original summaries', () => {
    const database = lifecycleDatabase();
    insertAnnotation(database, 'annotation_1');
    appendReadingMemoryEntries(
      [
        memoryEntry({
          id: 'annotation_memory_annotation_1',
          kind: 'trace',
          sourceType: 'annotation',
          sourceId: 'annotation_1',
          sourceAnnotationId: 'annotation_1',
          payload: { items: [traceItem('annotation source memory')] },
        }),
        memoryEntry({
          id: 'other_annotation_projection',
          kind: 'trace',
          sourceType: 'annotation',
          sourceId: 'annotation_1',
          sourceAnnotationId: 'annotation_1',
          payload: { items: [traceItem('independent retained memory')] },
        }),
        memoryEntry({
          id: 'original_summary',
          sourceType: 'original_text',
          payload: { summary: 'original summary memory', keyTerms: ['original'] },
        }),
      ],
      database,
    );

    const result = deleteAnnotationRowsWithMemoryLifecycle(database, {
      articleId: 'article_1',
      annotationId: 'annotation_1',
      deletedAt: '2026-05-26T01:00:00.000Z',
    });

    expect(result).toEqual({ deletedAnnotationCount: 1, deletedMemoryCount: 1 });
    expect(countRows(database, 'annotations')).toBe(0);
    expect(
      readReadingMemoryEntries({ articleId: 'article_1', executor: database }).map(
        (entry) => entry.id,
      ),
    ).toEqual(['original_summary', 'other_annotation_projection']);
    expect(
      readReadingMemoryEntries({
        articleId: 'article_1',
        includeDeleted: true,
        executor: database,
      }).find((entry) => entry.id === 'annotation_memory_annotation_1')?.deletedAt,
    ).toBe('2026-05-26T01:00:00.000Z');
    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: 'annotation',
        executor: database,
      }).map((entry) => entry.id),
    ).toEqual(['other_annotation_projection']);
    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: 'original',
        executor: database,
      }).map((entry) => entry.id),
    ).toEqual(['original_summary']);
    expect(readReadingMemoryProjectionJobs(database, 1)[0]).toMatchObject({
      targetId: 'annotation_1',
      articleId: 'article_1',
      operation: 'delete',
    });
  });

  it('soft-deletes comment source memory without deleting annotation memory', () => {
    const database = lifecycleDatabase();
    insertAnnotation(database, 'annotation_1');
    insertComment(database, 'annotation_1', 'comment_1');
    insertComment(database, 'annotation_1', 'reply_1', 'comment_1');
    insertComment(database, 'annotation_1', 'reply_2', 'reply_1');
    insertComment(database, 'annotation_1', 'sibling_1');
    appendReadingMemoryEntries(
      [
        memoryEntry({
          id: 'comment_memory_comment_1',
          kind: 'trace',
          sourceType: 'comment',
          sourceId: 'comment_1',
          sourceCommentId: 'comment_1',
          payload: { items: [traceItem('comment source memory')] },
        }),
        memoryEntry({
          id: 'annotation_memory_annotation_1',
          kind: 'trace',
          sourceType: 'annotation',
          sourceId: 'annotation_1',
          sourceAnnotationId: 'annotation_1',
          payload: { items: [traceItem('annotation source memory')] },
        }),
        memoryEntry({
          id: 'comment_memory_reply_1',
          kind: 'trace',
          sourceType: 'comment',
          sourceId: 'reply_1',
          sourceCommentId: 'reply_1',
          payload: { items: [traceItem('reply source memory')] },
        }),
        memoryEntry({
          id: 'comment_memory_reply_2',
          kind: 'trace',
          sourceType: 'comment',
          sourceId: 'reply_2',
          sourceCommentId: 'reply_2',
          payload: { items: [traceItem('nested reply source memory')] },
        }),
        memoryEntry({
          id: 'comment_memory_sibling_1',
          kind: 'trace',
          sourceType: 'comment',
          sourceId: 'sibling_1',
          sourceCommentId: 'sibling_1',
          payload: { items: [traceItem('sibling source memory')] },
        }),
        memoryEntry({
          id: 'other_comment_projection',
          kind: 'trace',
          sourceType: 'comment',
          sourceId: 'comment_1',
          sourceCommentId: 'comment_1',
          payload: { items: [traceItem('independent comment memory')] },
        }),
      ],
      database,
    );

    const result = deleteCommentRowsWithMemoryLifecycle(database, {
      articleId: 'article_1',
      annotationId: 'annotation_1',
      commentId: 'comment_1',
      deletedAt: '2026-05-26T01:00:00.000Z',
    });

    expect(result).toEqual({ deletedCommentCount: 3, deletedMemoryCount: 3 });
    expect(commentIds(database)).toEqual(['sibling_1']);
    expect(
      readReadingMemoryEntries({ articleId: 'article_1', executor: database }).map(
        (entry) => entry.id,
      ),
    ).toEqual([
      'annotation_memory_annotation_1',
      'comment_memory_sibling_1',
      'other_comment_projection',
    ]);
    expect(readReadingMemoryProjectionJobs(database, 1)[0]).toMatchObject({
      targetId: 'annotation_1',
      articleId: 'article_1',
      operation: 'upsert',
    });
  });

  it('soft-deletes removed annotation memory during full article saves', async () => {
    const database = articleRowsDatabase();
    const removedAnnotation = annotation({
      id: 'annotation_removed',
      comments: [
        annotationComment({
          id: 'comment_removed',
          content: 'removed annotation comment memory',
        }),
      ],
    });

    await saveArticleRows(articleRecord({ annotations: [removedAnnotation] }));
    insertProjection(database);

    await saveArticleRows(
      articleRecord({
        annotations: [],
        updatedAt: '2026-05-26T01:00:00.000Z',
      }),
    );

    const activeMemoryIds = readReadingMemoryEntries({
      articleId: 'article_1',
      executor: database,
    }).map((entry) => entry.id);
    expect(activeMemoryIds).toEqual([]);
    expect(countRows(database, 'reading_memory_projections')).toBe(0);
    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: 'removed',
        executor: database,
      }),
    ).toEqual([]);
    expect(
      readReadingMemoryEntries({
        articleId: 'article_1',
        includeDeleted: true,
        executor: database,
      })
        .filter((entry) => entry.deletedAt)
        .map((entry) => ({
          id: entry.id,
          deletionReason: entry.deletionReason,
        })),
    ).toEqual([
      {
        id: 'annotation_memory_annotation_removed',
        deletionReason: 'annotation_deleted',
      },
      {
        id: 'comment_memory_comment_removed',
        deletionReason: 'annotation_deleted',
      },
    ]);
    expect(readReadingMemoryProjectionJobs(database, 1)[0]).toMatchObject({
      targetId: 'annotation_removed',
      articleId: 'article_1',
      operation: 'delete',
    });
  });

  it('rolls source rows and projection jobs back when an article write fails', async () => {
    const database = articleRowsDatabase();
    await saveArticleRows(
      articleRecord({
        annotations: [
          annotation({
            id: 'annotation_rolled_back',
            comments: [annotationComment({ id: 'comment_rolled_back', content: 'memory' })],
          }),
        ],
      }),
    );
    insertProjection(database);
    const memoryBefore = readReadingMemoryEntries({ articleId: 'article_1', executor: database });
    const projectionJobsBefore = readReadingMemoryProjectionJobs(database, 10);
    database.exec(`
      CREATE TRIGGER fail_annotation_insert
      BEFORE INSERT ON annotations
      BEGIN SELECT RAISE(ABORT, 'annotation insert failed'); END;
    `);

    await expect(
      saveArticleRows(
        articleRecord({
          annotations: [annotation({ id: 'annotation_new' })],
          updatedAt: '2026-05-26T02:00:00.000Z',
        }),
      ),
    ).rejects.toThrow('annotation insert failed');

    expect(readReadingMemoryEntries({ articleId: 'article_1', executor: database })).toEqual(
      memoryBefore,
    );
    expect(articleAnnotationIds(database, 'article_1')).toEqual(['annotation_rolled_back']);
    expect(readReadingMemoryProjectionJobs(database, 10)).toEqual(projectionJobsBefore);
  });

  it('backfills existing web annotations idempotently and leaves PDFs for lazy fill', () => {
    const database = lifecycleDatabase();
    insertArticle(database, 'web_article');
    insertArticle(database, 'pdf_article');
    const articles = [
      {
        id: 'web_article',
        sourceType: 'web' as const,
        annotations: [
          annotation({
            id: 'web_annotation',
            comments: [
              {
                id: 'web_comment',
                author: { kind: 'user', username: 'reader' },
                content: 'web comment memory',
                createdAt: '2026-05-26T00:10:00.000Z',
              },
            ],
          }),
        ],
      },
      {
        id: 'pdf_article',
        sourceType: 'pdf' as const,
        annotations: [
          annotation({
            id: 'pdf_annotation',
            comments: [
              {
                id: 'pdf_comment',
                author: { kind: 'user', username: 'reader' },
                content: 'pdf comment memory',
                createdAt: '2026-05-26T00:10:00.000Z',
              },
            ],
          }),
        ],
      },
    ];

    const first = backfillArticleAnnotationMemoryEntries(articles, database, { includePdf: false });
    const second = backfillArticleAnnotationMemoryEntries(articles, database, {
      includePdf: false,
    });

    expect(first).toEqual({ articleCount: 1, annotationCount: 1, entryCount: 2 });
    expect(second).toEqual({ articleCount: 1, annotationCount: 1, entryCount: 2 });
    expect(
      readReadingMemoryEntries({ articleId: 'web_article', executor: database }).map(
        (entry) => entry.id,
      ),
    ).toEqual(['annotation_memory_web_annotation', 'comment_memory_web_comment']);
    expect(readReadingMemoryEntries({ articleId: 'pdf_article', executor: database })).toEqual([]);

    const pdf = backfillArticleAnnotationMemoryEntries(articles, database, { includePdf: true });

    expect(pdf).toEqual({ articleCount: 2, annotationCount: 2, entryCount: 4 });
    expect(
      readReadingMemoryEntries({ articleId: 'pdf_article', executor: database }).map(
        (entry) => entry.id,
      ),
    ).toEqual(['annotation_memory_pdf_annotation', 'comment_memory_pdf_comment']);
  });

  it('backfills a large restored library without indexing unrequested PDFs', () => {
    const executor = articleRowsDatabase();
    const database = getDatabase();
    // A sparse library can exceed SQLite's 32,766 bind variables with just one eligible highlight.
    executor.exec(`
      WITH RECURSIVE library(n) AS (
        VALUES (1) UNION ALL SELECT n + 1 FROM library WHERE n < 40000
      )
      INSERT INTO articles (id, url, canonical_url, title, content_hash, created_at, updated_at)
      SELECT 'article_' || n, '', '', 'Paper ' || n, '', '2026-05-26', '2026-05-26' FROM library;
      UPDATE articles SET source_type = 'pdf' WHERE id = 'article_2';
    `);
    insertAnnotation(executor, 'web_annotation');
    insertComment(executor, 'web_annotation', 'web_comment');
    insertAnnotation(executor, 'pdf_annotation', 'article_2');
    insertComment(executor, 'pdf_annotation', 'pdf_comment');

    expect(backfillStoredArticleAnnotationMemoryEntries(database, executor)).toEqual({
      articleCount: 1,
      annotationCount: 1,
      entryCount: 2,
    });
    expect(
      searchReadingMemoryEntries({ articleId: 'article_1', query: 'comment', executor }).map(
        (entry) => entry.sourceCommentId,
      ),
    ).toEqual(['web_comment']);
    expect(readReadingMemoryEntries({ articleId: 'article_2', executor })).toEqual([]);

    const pdf = backfillStoredArticleAnnotationMemoryEntries(database, executor, {
      includePdf: true,
      articleIds: ['article_2'],
    });
    expect(pdf).toEqual({ articleCount: 1, annotationCount: 1, entryCount: 2 });
    expect(
      readReadingMemoryEntries({ articleId: 'article_2', executor }).map((entry) => entry.id),
    ).toEqual(['annotation_memory_pdf_annotation', 'comment_memory_pdf_comment']);
  });
});

function articleAnnotationIds(executor: ReadingMemorySqliteExecutor, articleId: string) {
  return executor
    .prepare('SELECT id FROM annotations WHERE article_id = ? ORDER BY id')
    .all(articleId)
    .map((row) => String(recordField(row, 'id')));
}

function insertAssetReview(
  database: ReadingMemorySqliteExecutor,
  id: string,
  assetType: 'comment' | 'distillation',
  assetId: string,
  version = 'version-1',
  annotationId = 'annotation_1',
) {
  database
    .prepare(`
INSERT INTO reading_memory_reviews (
  id, article_id, annotation_id, asset_type, asset_id, asset_version,
  judgment_snapshot, judgment_digest, decision, created_at
) VALUES (?, 'article_1', ?, ?, ?, ?, 'original', 'digest', 'still_agree', '2026-08-30T00:00:00.000Z')
`)
    .run(id, annotationId, assetType, assetId, version);
}

function lifecycleDatabase(): ReadingMemorySqliteExecutor {
  const database = new DatabaseSync(':memory:');
  database.exec('PRAGMA foreign_keys = ON');
  for (const id of [
    '0001_initial',
    '0002_annotation_type_density',
    '0012_reading_intent',
    '0022_article_ebook_source',
    '0025_annotation_generation_fields',
    '0029_comment_review_label',
    '0035_reading_memory_tape',
    '0043_annotation_distillation',
    '0044_comment_assistant_progress',
    '0054_library_collections_pins',
    '0066_article_source_cleanup_tasks',
    '0067_reading_memory_projection_jobs',
    '0068_reading_memory_evidence',
    '0071_reading_memory_reviews',
    '0082_reading_memory_entry_fts_rows',
  ]) {
    const migration = migrations.find((item) => item.id === id);
    if (!migration) throw new Error(`missing migration ${id}`);
    database.exec(migration.sql);
  }
  const executor = memoryExecutor(database);
  insertArticle(executor, 'article_1');
  return executor;
}

function articleRowsDatabase(): ReadingMemorySqliteExecutor {
  const sqlite = new SQLiteDatabase(':memory:');
  sqlite.pragma('foreign_keys = ON');
  for (const migration of migrations) {
    sqlite.exec(migration.sql);
  }

  const database = drizzle(sqlite, { schema });
  const executor: ReadingMemorySqliteExecutor = sqlite;
  storeDbState.database = database;
  storeDbState.executor = executor;
  return executor;
}

type WebArticleRecord = Extract<ArticleRecord, { sourceType: 'web' }>;

function articleRecord(overrides: Partial<WebArticleRecord> = {}): WebArticleRecord {
  return {
    id: 'article_1',
    url: 'https://example.com/book',
    canonicalUrl: 'https://example.com/book',
    sourceType: 'web',
    title: 'Book',
    byline: 'Author',
    excerpt: 'Excerpt',
    siteName: 'Example',
    contentHtml: '<p>目标句子</p>',
    contentHash: 'hash',
    annotations: [],
    createdAt: '2026-05-26T00:00:00.000Z',
    updatedAt: '2026-05-26T00:00:00.000Z',
    ...overrides,
  };
}

function memoryEntry(overrides: Partial<ReadingMemoryEntry> = {}): ReadingMemoryEntry {
  return {
    id: 'entry_1',
    articleId: 'article_1',
    kind: 'summary',
    scope: 'segment',
    visibility: 'default',
    payloadVersion: 1,
    chapterId: 'chapter_1',
    segmentId: 'segment_1',
    textRange: { textStart: 0, textEnd: 100 },
    sourceType: 'ai_task',
    sourceTaskId: 'task_1',
    sourceEntryIds: [],
    payload: {
      summary: 'memory topic',
      keyTerms: ['memory'],
    },
    createdAt: '2026-05-26T00:00:00.000Z',
    updatedAt: '2026-05-26T00:00:00.000Z',
    ...overrides,
  };
}

function traceItem(content: string) {
  return {
    type: 'agent_observation' as const,
    content,
    evidenceAnchors: [],
    confidence: 'medium' as const,
    createdFromTask: 'chapter_segment_annotation',
  };
}

function insertArticle(database: ReadingMemorySqliteExecutor, id: string) {
  database
    .prepare(
      `
INSERT INTO articles (
  id,
  url,
  canonical_url,
  title,
  content_hash,
  created_at,
  updated_at
)
VALUES (?, 'https://example.com/book', 'https://example.com/book', 'Book', 'hash', ?, ?)
`,
    )
    .run(id, '2026-05-26T00:00:00.000Z', '2026-05-26T00:00:00.000Z');
}

function insertAnnotation(
  database: ReadingMemorySqliteExecutor,
  id: string,
  articleId = 'article_1',
) {
  database
    .prepare(
      `
INSERT INTO annotations (
  id,
  article_id,
  anchor,
  author,
  color,
  created_at,
  updated_at
)
VALUES (?, ?, '{"start":10,"end":14,"exact":"目标句子"}', 'user', '#f4c95d', ?, ?)
`,
    )
    .run(id, articleId, '2026-05-26T00:00:00.000Z', '2026-05-26T00:00:00.000Z');
}

function insertComment(
  database: ReadingMemorySqliteExecutor,
  annotationId: string,
  commentId: string,
  replyTo?: string,
) {
  database
    .prepare(
      `
INSERT INTO comments (
  id,
  annotation_id,
  author,
  content,
  created_at,
  reply_to
)
VALUES (?, ?, 'user', 'comment', ?, ?)
`,
    )
    .run(commentId, annotationId, '2026-05-26T00:00:00.000Z', replyTo || null);
}

function insertProjection(database: ReadingMemorySqliteExecutor) {
  database
    .prepare(
      `
INSERT INTO reading_memory_projections (
  id,
  article_id,
  view_type,
  view_key,
  payload,
  source_entry_ids,
  updated_at
)
VALUES ('projection_1', 'article_1', 'legacy', 'article_1', '{}', '["entry_1"]', ?)
`,
    )
    .run('2026-05-26T00:00:00.000Z');
}

function insertCollectionReferences(database: ReadingMemorySqliteExecutor, articleId: string) {
  database
    .prepare(
      `
INSERT INTO collections (id, name, created_at, updated_at)
VALUES ('collection_1', '合集', ?, ?)
`,
    )
    .run('2026-05-26T00:00:00.000Z', '2026-05-26T00:00:00.000Z');
  database
    .prepare(
      `
INSERT INTO collection_members (collection_id, member_kind, member_id, added_at)
VALUES ('collection_1', 'article', ?, ?)
`,
    )
    .run(articleId, '2026-05-26T00:00:00.000Z');
  database
    .prepare(
      `
INSERT INTO library_pins (target_kind, target_id, pinned_at)
VALUES ('article', ?, ?)
`,
    )
    .run(articleId, '2026-05-26T00:00:00.000Z');
}

function annotation(overrides: Partial<Annotation> = {}): Annotation {
  return {
    id: 'annotation_1',
    anchor: {
      start: 10,
      end: 14,
      exact: '目标句子',
      prefix: '前文',
      suffix: '后文',
    },
    author: { kind: 'user', username: 'reader' },
    color: '#f4c95d',
    comments: [],
    createdAt: '2026-05-26T00:00:00.000Z',
    updatedAt: '2026-05-26T00:00:00.000Z',
    ...overrides,
  };
}

function annotationComment(overrides: Partial<Comment> = {}): Comment {
  return {
    id: 'comment_1',
    author: { kind: 'user', username: 'reader' },
    content: 'comment memory',
    createdAt: '2026-05-26T00:10:00.000Z',
    ...overrides,
  };
}

function countRows(database: ReadingMemorySqliteExecutor, table: string) {
  const count = recordField(
    database.prepare(`SELECT COUNT(*) AS count FROM ${table}`).get(),
    'count',
  );
  return typeof count === 'number' ? count : 0;
}

function commentIds(database: ReadingMemorySqliteExecutor) {
  return database
    .prepare('SELECT id FROM comments ORDER BY id')
    .all()
    .map((row) => recordField(row, 'id'));
}

function memoryExecutor(database: DatabaseSync): ReadingMemorySqliteExecutor {
  return {
    exec: (sql) => database.exec(sql),
    prepare: (sql) => {
      const statement = database.prepare(sql);
      return {
        run: (...values) => statement.run(...values),
        get: (...values) => statement.get(...values),
        all: (...values) => statement.all(...values),
      };
    },
  };
}

function recordField(input: unknown, field: string): unknown {
  return isRecord(input) ? input[field] : undefined;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
