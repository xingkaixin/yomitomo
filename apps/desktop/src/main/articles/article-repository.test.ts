import { describe, expect, it } from 'vitest';
import SQLiteDatabase from 'better-sqlite3';
import { drizzle } from 'drizzle-orm/better-sqlite3';
import { computeReadingActivityDays, computeReadingStats } from '@yomitomo/core';
import * as schema from '../db/schema';
import type { StoreDatabase } from '../store/store-db';
import { readArticleLibraryListRows } from './article-library-queries';
import { readArticleStatsSummaryRows, readReadingStatsSnapshot } from './article-stats';
import { readArticleActivityDates, readArticleSummaryCounts } from './article-summary-counts';

describe('article repository summaries', () => {
  it('filters library pages by source metadata search', () => {
    const result = readArticleLibraryListRows(sqliteRepositoryDatabase(), {
      source: 'web',
      query: 'alpha',
      page: 1,
      pageSize: 10,
    });

    expect(result.totalCount).toBe(1);
    expect(result.articles.map((article) => article.id)).toEqual(['sqlite_alpha']);
  });

  it('reads per-event activity dates that agree with summary counts', () => {
    const database = summaryCountsSqliteDatabase(1, 10);

    const counts = readArticleSummaryCounts(database).get('article_0');
    const dates = readArticleActivityDates(database).get('article_0');

    expect({
      annotationCount: dates?.annotations.length,
      thoughtCount: dates?.thoughts.length,
      discussionCommentCount: dates?.discussionComments.length,
      aiCommentCount: dates?.aiComments.length,
      distillationCount: dates?.distillations.length,
    }).toEqual(counts);
    expect(dates?.discussionComments.toSorted()).toEqual([
      ...Array.from({ length: 10 }, () => '2026-06-04T00:01:00.000Z'),
      '2026-06-04T00:02:00.000Z',
      '2026-06-04T00:02:00.000Z',
    ]);
  });

  it('matches computeReadingStats and computeReadingActivityDays across edge cases', () => {
    // 2026-06-04 is a Thursday (Monday of that week is 2026-06-01).
    const now = new Date(2026, 5, 4, 15, 0, 0, 0);
    const localIso = (year: number, monthIndex: number, day: number, hour = 10) =>
      new Date(year, monthIndex, day, hour, 0, 0, 0).toISOString();

    const database = statsSnapshotTestDatabase((sqlite) => {
      const insertArticle = sqlite.prepare(
        `INSERT INTO articles (
          id, url, canonical_url, source_type, title, content_hash, created_at, updated_at
        ) VALUES (?, ?, ?, 'web', ?, ?, ?, ?)`,
      );
      const insertAnnotation = sqlite.prepare(
        `INSERT INTO annotations (
          id, article_id, author, created_at, updated_at,
          distillation_status, distillation_published_at, distillation_updated_at,
          distillation_review_sessions
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
      );
      const insertComment = sqlite.prepare(
        `INSERT INTO comments (id, annotation_id, author, created_at, reply_to)
         VALUES (?, ?, ?, ?, ?)`,
      );

      // Article 1: old article updated today; has old annotation with distillation published today.
      insertArticle.run(
        'art_1',
        'https://example.com/1',
        'https://example.com/1',
        'Article 1',
        'hash_1',
        localIso(2025, 11, 15),
        localIso(2026, 5, 4, 9),
      );
      // Article 2: updated earlier this week (Monday).
      insertArticle.run(
        'art_2',
        'https://example.com/2',
        'https://example.com/2',
        'Article 2',
        'hash_2',
        localIso(2026, 4, 1),
        localIso(2026, 5, 1, 8),
      );
      // Article 3: outside 70-day window.
      insertArticle.run(
        'art_3',
        'https://example.com/3',
        'https://example.com/3',
        'Article 3',
        'hash_3',
        localIso(2026, 0, 10),
        localIso(2026, 0, 12),
      );

      // Annotation 1: created outside window, published distillation today (publishedAt).
      insertAnnotation.run(
        'ann_1',
        'art_1',
        'user',
        localIso(2026, 0, 15),
        localIso(2026, 0, 16),
        'published',
        localIso(2026, 5, 4, 11),
        localIso(2026, 5, 3, 11),
        JSON.stringify([
          {
            messages: [
              { author: 'ai', createdAt: localIso(2026, 5, 4, 12) },
              { author: 'user', createdAt: localIso(2026, 5, 4, 12) },
              { author: 'ai', createdAt: localIso(2026, 0, 20) },
              { author: 'ai' },
            ],
          },
        ]),
      );
      // Annotation 2: created this week, distillation falls back to distillationUpdatedAt.
      insertAnnotation.run(
        'ann_2',
        'art_2',
        'user',
        localIso(2026, 5, 2, 10),
        localIso(2026, 5, 2, 11),
        'published',
        null,
        localIso(2026, 5, 2, 14),
        null,
      );
      // Annotation 3: created within 70-day window before this week, distillation falls back to updatedAt.
      insertAnnotation.run(
        'ann_3',
        'art_2',
        'user',
        localIso(2026, 4, 10, 10),
        localIso(2026, 4, 12, 10),
        'published',
        '',
        '',
        null,
      );
      // Annotation 4: created today, distillation falls back to createdAt; plus draft annotation 5.
      insertAnnotation.run(
        'ann_4',
        'art_1',
        'user',
        localIso(2026, 5, 4, 13),
        '',
        'published',
        null,
        null,
        null,
      );
      insertAnnotation.run(
        'ann_5',
        'art_3',
        'user',
        localIso(2026, 0, 12, 10),
        localIso(2026, 0, 12, 10),
        'draft',
        localIso(2026, 5, 4, 13),
        null,
        null,
      );

      // Comments on ann_4: two comments with same author+createdAt (only first is primary and excluded).
      const ann4CreatedAt = localIso(2026, 5, 4, 13);
      insertComment.run('c_primary_1', 'ann_4', 'user', ann4CreatedAt, null);
      insertComment.run('c_primary_dup', 'ann_4', 'user', ann4CreatedAt, null);
      insertComment.run('c_ai_reply', 'ann_4', 'ai', localIso(2026, 5, 4, 14), 'c_primary_1');
      // Comment on ann_2 this week (reply).
      insertComment.run('c_week_reply', 'ann_2', 'user', localIso(2026, 5, 2, 15), 'root');
      // Old comment outside window.
      insertComment.run('c_old_primary', 'ann_5', 'user', localIso(2026, 0, 12, 10), null);
      insertComment.run('c_old_ai', 'ann_5', 'ai', localIso(2026, 0, 12, 11), 'c_old_primary');
    });

    const summaries = readArticleStatsSummaryRows(database);
    const snapshot = readReadingStatsSnapshot(database, { days: 70, now });

    expect(snapshot.stats).toEqual(computeReadingStats(summaries, now));
    expect(snapshot.activityDays).toEqual(computeReadingActivityDays(summaries, 70, now));
    expect(snapshot.activityStartDate).toBe('2025-12-15');

    // Empty database returns zeroed totals and today's local date key.
    const emptySnapshot = readReadingStatsSnapshot(statsSnapshotTestDatabase(), { days: 70, now });
    expect(emptySnapshot.stats.total).toEqual({
      articles: 0,
      annotations: 0,
      thoughts: 0,
      comments: 0,
      aiComments: 0,
      distillations: 0,
    });
    expect(emptySnapshot.activityDays).toHaveLength(70);
    expect(emptySnapshot.activityStartDate).toBe('2026-06-04');
  });

  it('keeps serialized reading stats snapshot size O(1) as library grows from 50 to 500 articles', () => {
    const now = new Date('2026-06-04T12:00:00.000Z');
    const buildLibrary = (articleCount: number) =>
      statsSnapshotTestDatabase((sqlite) => {
        const insertArticle = sqlite.prepare(
          `INSERT INTO articles (
            id, url, canonical_url, source_type, title, content_hash, created_at, updated_at
          ) VALUES (?, ?, ?, 'web', ?, ?, ?, ?)`,
        );
        const insertAnnotation = sqlite.prepare(
          `INSERT INTO annotations (
            id, article_id, author, created_at, updated_at, distillation_status
          ) VALUES (?, ?, 'user', ?, ?, ?)`,
        );
        const insertComment = sqlite.prepare(
          `INSERT INTO comments (id, annotation_id, author, created_at, reply_to)
           VALUES (?, ?, ?, ?, ?)`,
        );
        sqlite.transaction(() => {
          for (let i = 0; i < articleCount; i += 1) {
            const dayOffset = i % 120;
            const ts = new Date(now.getTime() - dayOffset * 24 * 60 * 60 * 1000).toISOString();
            const articleId = `art_${i}`;
            insertArticle.run(
              articleId,
              `https://example.com/${articleId}`,
              `https://example.com/${articleId}`,
              `Article ${i}`,
              `hash_${i}`,
              ts,
              ts,
            );
            for (let j = 0; j < 10; j += 1) {
              const annId = `${articleId}_ann_${j}`;
              insertAnnotation.run(annId, articleId, ts, ts, j === 0 ? 'published' : null);
              if (j < 4) {
                insertComment.run(`${annId}_c`, annId, j % 2 === 0 ? 'user' : 'ai', ts, null);
              }
            }
          }
        })();
      });

    const smallBytes = Buffer.byteLength(
      JSON.stringify(readReadingStatsSnapshot(buildLibrary(50), { now })),
    );
    const largeBytes = Buffer.byteLength(
      JSON.stringify(readReadingStatsSnapshot(buildLibrary(500), { now })),
    );

    expect(smallBytes).toBeLessThan(15_000);
    expect(largeBytes).toBeLessThan(15_000);
    expect(Math.abs(largeBytes - smallBytes)).toBeLessThan(500);
  });
});

function sqliteRepositoryDatabase(): StoreDatabase {
  const sqlite = new SQLiteDatabase(':memory:');
  sqlite.exec(`
    CREATE TABLE articles (
      id TEXT PRIMARY KEY,
      url TEXT NOT NULL,
      canonical_url TEXT NOT NULL,
      source_type TEXT NOT NULL DEFAULT 'web',
      title TEXT NOT NULL,
      byline TEXT,
      excerpt TEXT,
      site_name TEXT,
      theme_color TEXT,
      content_hash TEXT NOT NULL,
      ebook_metadata TEXT,
      pdf_metadata TEXT,
      text_metadata TEXT,
      reading_progress TEXT,
      created_at TEXT NOT NULL,
      updated_at TEXT NOT NULL
    );
    CREATE TABLE annotations (
      id TEXT PRIMARY KEY,
      article_id TEXT NOT NULL,
      author TEXT NOT NULL,
      created_at TEXT NOT NULL,
      distillation_status TEXT,
      distillation_review_sessions TEXT
    );
    CREATE TABLE comments (
      id TEXT PRIMARY KEY,
      annotation_id TEXT NOT NULL,
      author TEXT NOT NULL,
      created_at TEXT NOT NULL,
      reply_to TEXT
    );
  `);
  sqlite
    .prepare(
      `INSERT INTO articles (
        id, url, canonical_url, source_type, title, byline, excerpt, site_name,
        theme_color, content_hash, ebook_metadata, pdf_metadata, reading_progress,
        created_at, updated_at
      ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
    )
    .run(
      'sqlite_alpha',
      'https://example.com/alpha',
      'https://example.com/alpha',
      'web',
      'Alpha article',
      null,
      null,
      null,
      null,
      'hash-alpha',
      null,
      null,
      null,
      '2026-06-06T00:00:00.000Z',
      '2026-06-06T00:00:00.000Z',
    );
  sqlite
    .prepare(
      `INSERT INTO articles (
        id, url, canonical_url, source_type, title, byline, excerpt, site_name,
        theme_color, content_hash, ebook_metadata, pdf_metadata, reading_progress,
        created_at, updated_at
      ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
    )
    .run(
      'sqlite_beta',
      'https://example.com/beta',
      'https://example.com/beta',
      'web',
      'Beta article',
      null,
      null,
      null,
      null,
      'hash-beta',
      null,
      null,
      null,
      '2026-06-05T00:00:00.000Z',
      '2026-06-05T00:00:00.000Z',
    );
  return drizzle(sqlite, { schema });
}

function summaryCountsSqliteDatabase(articleCount: number, annotationsPerArticle: number) {
  const sqlite = new SQLiteDatabase(':memory:');
  sqlite.exec(`
    CREATE TABLE annotations (
      id TEXT PRIMARY KEY,
      article_id TEXT NOT NULL,
      author TEXT NOT NULL,
      created_at TEXT NOT NULL,
      updated_at TEXT,
      distillation_status TEXT,
      distillation_published_at TEXT,
      distillation_updated_at TEXT,
      distillation_review_sessions TEXT
    );
    CREATE TABLE comments (
      id TEXT PRIMARY KEY,
      annotation_id TEXT NOT NULL,
      author TEXT NOT NULL,
      created_at TEXT NOT NULL,
      reply_to TEXT
    );
  `);
  const insertAnnotation = sqlite.prepare(
    `INSERT INTO annotations (
      id, article_id, author, created_at, distillation_status, distillation_review_sessions
    ) VALUES (?, ?, ?, ?, ?, ?)`,
  );
  const insertComment = sqlite.prepare(
    'INSERT INTO comments (id, annotation_id, author, created_at, reply_to) VALUES (?, ?, ?, ?, ?)',
  );
  sqlite.transaction(() => {
    for (let articleIndex = 0; articleIndex < articleCount; articleIndex += 1) {
      const articleId = `article_${articleIndex}`;
      for (let annotationIndex = 0; annotationIndex < annotationsPerArticle; annotationIndex += 1) {
        const annotationId = `${articleId}_annotation_${annotationIndex}`;
        const reviewSessions =
          annotationIndex % 7 === 0
            ? JSON.stringify([
                { messages: [{ author: 'ai' }, { author: 'user' }, { author: 'ai' }] },
              ])
            : null;
        insertAnnotation.run(
          annotationId,
          articleId,
          'user',
          '2026-06-04T00:00:00.000Z',
          annotationIndex % 5 === 0 ? 'published' : null,
          reviewSessions,
        );
        insertComment.run(
          `${annotationId}_comment_user`,
          annotationId,
          'user',
          '2026-06-04T00:00:00.000Z',
          null,
        );
        insertComment.run(
          `${annotationId}_comment_ai_reply`,
          annotationId,
          'ai',
          '2026-06-04T00:01:00.000Z',
          `${annotationId}_comment_user`,
        );
        if (annotationIndex % 9 === 0) {
          insertComment.run(
            `${annotationId}_comment_ai_top`,
            annotationId,
            'ai',
            '2026-06-04T00:02:00.000Z',
            null,
          );
        }
      }
    }
  })();
  return drizzle(sqlite, { schema });
}

function statsSnapshotTestDatabase(
  seed?: (sqlite: SQLiteDatabase.Database) => void,
): StoreDatabase {
  const sqlite = new SQLiteDatabase(':memory:');
  sqlite.exec(`
    CREATE TABLE articles (
      id TEXT PRIMARY KEY,
      url TEXT NOT NULL,
      canonical_url TEXT NOT NULL,
      source_type TEXT NOT NULL DEFAULT 'web',
      title TEXT NOT NULL,
      byline TEXT,
      excerpt TEXT,
      site_name TEXT,
      site_icon_url TEXT,
      theme_color TEXT,
      content_hash TEXT NOT NULL,
      ebook_metadata TEXT,
      pdf_metadata TEXT,
      text_metadata TEXT,
      reading_progress TEXT,
      reader_chat_state TEXT,
      created_at TEXT NOT NULL,
      updated_at TEXT NOT NULL
    );
    CREATE TABLE annotations (
      id TEXT PRIMARY KEY,
      article_id TEXT NOT NULL,
      author TEXT NOT NULL,
      created_at TEXT NOT NULL,
      updated_at TEXT NOT NULL,
      distillation_status TEXT,
      distillation_published_at TEXT,
      distillation_updated_at TEXT,
      distillation_review_sessions TEXT
    );
    CREATE TABLE comments (
      id TEXT PRIMARY KEY,
      annotation_id TEXT NOT NULL,
      author TEXT NOT NULL,
      created_at TEXT NOT NULL,
      reply_to TEXT
    );
  `);
  seed?.(sqlite);
  return drizzle(sqlite, { schema });
}
