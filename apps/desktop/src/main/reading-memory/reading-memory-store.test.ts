import { DatabaseSync } from 'node:sqlite';
import { describe, expect, it } from 'vitest';
import type { ReadingMemoryEntry } from '@yomitomo/shared';
import { migrations } from '../db/migrations';
import {
  appendReadingMemoryEntries,
  deleteReadingMemoryForArticle,
  readReadingMemoryEntries,
  searchReadingMemoryEntries,
  upsertReadingMemoryEntries,
  type ReadingMemorySqliteExecutor,
} from './reading-memory-store';

describe('reading memory store', () => {
  it('sanitizes mention and punctuation queries before FTS lookup', () => {
    const database = memoryDatabase();
    appendReadingMemoryEntries(
      [
        entry({
          id: 'mention_entry',
          kind: 'reader_signal',
          scope: 'reader',
          sourceType: 'comment',
          sourceCommentId: 'comment_1',
          payload: {
            source: 'comment',
            author: 'user',
            content: '@林知微 选择压力',
          },
        }),
      ],
      database,
    );

    expect(() =>
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: '@林知微：选择压力？',
        executor: database,
      }),
    ).not.toThrow();
    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: '@林知微：选择压力？',
        executor: database,
      }).map((item) => item.id),
    ).toEqual(['mention_entry']);
  });

  it('upserts deterministic entries and replaces stale FTS rows', () => {
    const database = memoryDatabase();
    insertProjection(database);

    upsertReadingMemoryEntries(
      [
        entry({
          id: 'annotation_memory_annotation_1',
          kind: 'reader_signal',
          scope: 'reader',
          sourceType: 'annotation',
          sourceAnnotationId: 'annotation_1',
          payload: { source: 'annotation', anchorExact: 'before topic' },
        }),
      ],
      database,
    );
    upsertReadingMemoryEntries(
      [
        entry({
          id: 'annotation_memory_annotation_1',
          kind: 'reader_signal',
          scope: 'reader',
          sourceType: 'annotation',
          sourceAnnotationId: 'annotation_1',
          payload: { source: 'annotation', anchorExact: 'after topic' },
          updatedAt: '2026-05-26T01:00:00.000Z',
        }),
      ],
      database,
    );

    const entries = readReadingMemoryEntries({ articleId: 'article_1', executor: database });
    expect(entries).toHaveLength(1);
    expect(entries[0]?.payload).toMatchObject({ anchorExact: 'after topic' });
    expect(countRows(database, 'reading_memory_projections')).toBe(0);
    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: 'before',
        executor: database,
      }),
    ).toEqual([]);
    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: 'after',
        executor: database,
      }).map((item) => item.id),
    ).toEqual(['annotation_memory_annotation_1']);
  });

  it('keeps sibling matches when an older client reuses FTS rowids', () => {
    const database = memoryDatabase();
    const first = entry({ id: 'first', payload: { summary: 'original' } });
    const second = entry({ id: 'second', payload: { summary: 'sibling' } });
    appendReadingMemoryEntries([first, second], database);

    // Older clients replace the searchable text in write order without recording new rowids.
    database.exec(`
DELETE FROM reading_memory_entry_fts;
INSERT INTO reading_memory_entry_fts (entry_id, article_id, kind, scope, search_text)
SELECT id, article_id, kind, scope, json_extract(payload, '$.summary')
FROM reading_memory_entries ORDER BY id DESC;
VACUUM;
`);
    upsertReadingMemoryEntries([{ ...first, payload: { summary: 'updated' } }], database);

    const search = (query: string) =>
      searchReadingMemoryEntries({ articleId: 'article_1', query, executor: database }).map(
        (item) => item.id,
      );
    expect(search('original')).toEqual([]);
    expect(search('updated')).toEqual(['first']);
    expect(search('sibling')).toEqual(['second']);
  });

  it('filters memory entries by current and other agent ids', () => {
    const database = memoryDatabase();
    appendReadingMemoryEntries(
      [
        entry({
          id: 'own_entry',
          scope: 'agent',
          agentId: 'agent_1',
          payload: { summary: 'own memory', keyTerms: ['shared'] },
        }),
        entry({
          id: 'other_entry',
          scope: 'agent',
          agentId: 'agent_2',
          payload: { summary: 'other memory', keyTerms: ['shared'] },
        }),
        entry({
          id: 'reader_entry',
          scope: 'reader',
          payload: { summary: 'reader memory', keyTerms: ['shared'] },
        }),
      ],
      database,
    );

    expect(
      readReadingMemoryEntries({
        articleId: 'article_1',
        agentId: 'agent_1',
        executor: database,
      }).map((item) => item.id),
    ).toEqual(['own_entry']);
    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: 'shared',
        excludeAgentId: 'agent_1',
        requireAgentId: true,
        executor: database,
      }).map((item) => item.id),
    ).toEqual(['other_entry']);
  });

  it('cleans entries, projections, and FTS rows for an article', () => {
    const database = memoryDatabase();
    appendReadingMemoryEntries(
      [
        entry({
          id: 'entry_1',
          payload: { summary: 'orphan candidate', keyTerms: ['orphan'] },
        }),
      ],
      database,
    );
    insertProjection(database);

    deleteReadingMemoryForArticle('article_1', database);

    expect(countRows(database, 'reading_memory_entries')).toBe(0);
    expect(countRows(database, 'reading_memory_projections')).toBe(0);
    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: 'orphan',
        executor: database,
      }),
    ).toEqual([]);
  });

  it('filters visibleRanges before SQL LIMIT in FTS and substring fallback', () => {
    const database = memoryDatabase();
    appendReadingMemoryEntries(
      [
        entry({
          id: 'future_high_score',
          textRange: { textStart: 200, textEnd: 260 },
          payload: {
            summary: 'compass compass compass 后章秘密线索',
            keyTerms: ['compass'],
          },
        }),
        entry({
          id: 'visible_low_score',
          textRange: { textStart: 10, textEnd: 40 },
          payload: { summary: 'compass 前章秘密线索', keyTerms: [] },
        }),
        entry({
          id: 'spanning_merged',
          textRange: { textStart: 40, textEnd: 60 },
          payload: { summary: 'bridge note', keyTerms: [] },
        }),
        entry({
          id: 'unlocated_entry',
          textRange: undefined,
          payload: {
            summary: 'compass 秘密线索 无定位',
            keyTerms: ['compass'],
          },
        }),
      ],
      database,
    );

    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: 'compass',
        limit: 1,
        executor: database,
      }).map((item) => item.id),
    ).toEqual(['future_high_score']);

    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: 'compass',
        limit: 1,
        visibleRanges: [{ textStart: 0, textEnd: 100 }],
        executor: database,
      }).map((item) => item.id),
    ).toEqual(['visible_low_score']);

    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: '秘密',
        fallbackToSubstring: true,
        limit: 1,
        visibleRanges: [{ textStart: 0, textEnd: 100 }],
        executor: database,
      }).map((item) => item.id),
    ).toEqual(['visible_low_score']);

    expect(
      readReadingMemoryEntries({
        articleId: 'article_1',
        visibleRanges: [
          { textStart: 0, textEnd: 50 },
          { textStart: 50, textEnd: 100 },
        ],
        executor: database,
      }).map((item) => item.id),
    ).toEqual(['spanning_merged', 'visible_low_score']);

    expect(
      readReadingMemoryEntries({
        articleId: 'article_1',
        visibleRanges: [],
        executor: database,
      }),
    ).toEqual([]);
    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: '秘密',
        fallbackToSubstring: true,
        visibleRanges: [],
        executor: database,
      }),
    ).toEqual([]);

    expect(
      readReadingMemoryEntries({
        articleId: 'article_1',
        visibleRanges: null,
        executor: database,
      }).map((item) => item.id),
    ).toEqual(['future_high_score', 'spanning_merged', 'unlocated_entry', 'visible_low_score']);
    expect(
      searchReadingMemoryEntries({
        articleId: 'article_1',
        query: 'compass',
        visibleRanges: null,
        executor: database,
      }).map((item) => item.id),
    ).toEqual(
      expect.arrayContaining(['future_high_score', 'unlocated_entry', 'visible_low_score']),
    );
  });
});

function memoryDatabase(): ReadingMemorySqliteExecutor {
  const database = new DatabaseSync(':memory:');
  database.exec('PRAGMA foreign_keys = ON');
  for (const id of [
    '0001_initial',
    '0035_reading_memory_tape',
    '0082_reading_memory_entry_fts_rows',
  ]) {
    const migration = migrations.find((item) => item.id === id);
    if (!migration) throw new Error(`missing migration ${id}`);
    database.exec(migration.sql);
  }
  insertArticle(database, 'article_1');
  return database;
}

function entry(overrides: Partial<ReadingMemoryEntry> = {}): ReadingMemoryEntry {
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

function countRows(database: ReadingMemorySqliteExecutor, table: string) {
  const row = database.prepare(`SELECT COUNT(*) AS count FROM ${table}`).get() as {
    count: number;
  };
  return row.count;
}
