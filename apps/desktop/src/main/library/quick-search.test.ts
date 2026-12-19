import SQLiteDatabase from 'better-sqlite3';
import { sql } from 'drizzle-orm';
import { drizzle } from 'drizzle-orm/better-sqlite3';
import { expect, it } from 'vitest';
import { migrations } from '../db/migrations';
import * as schema from '../db/schema';
import { buildSearchLibraryQuery, searchLibrary } from './quick-search';

function createTestDb() {
  const sqlite = new SQLiteDatabase(':memory:');
  sqlite.exec('PRAGMA foreign_keys = ON');
  for (const migration of migrations) sqlite.exec(migration.sql);
  return { sqlite, database: drizzle(sqlite, { schema }) };
}

it('finds saved originals after a changed review without returning drafts, AI or body matches', () => {
  const sqlite = new SQLiteDatabase(':memory:');
  for (const migration of migrations) sqlite.exec(migration.sql);
  const database = drizzle(sqlite, { schema });
  sqlite.exec(`
    insert into articles (id, url, canonical_url, title, source_type, content_hash, created_at, updated_at)
      values ('book', 'local', 'local', '原文', 'text', 'hash', '2026-01-01', '2026-09-01');
    insert into article_bodies (article_id, content_html) values ('book', '<p>100% 正文</p>');
    insert into annotations (id, article_id, anchor, author, color, created_at, updated_at,
                            distillation_status, distillation_content, distillation_published_at)
      values ('a', 'book', '{"exact":"100% 划线"}', 'user', 'red', '2026-01-01', '2026-05-01',
              'published', '100% 沉淀', '2026-03-01'),
             ('b', 'book', '{"exact":"1000"}', 'user', 'red', '2026-01-01', '2026-05-01',
              'unpublished', '100% 草稿', null);
    insert into comments (id, annotation_id, author, content, created_at) values
      ('mine', 'a', 'user', '保留我的 100% 原想法', '2026-02-01'),
      ('assistant', 'a', 'ai', '100% 助手', '2026-02-01');
    insert into reading_memory_reviews (id, article_id, annotation_id, asset_type, asset_id,
      asset_version, judgment_snapshot, judgment_digest, decision, answer, created_at)
      values ('review', 'book', 'a', 'comment', 'mine', 'v1', '保留我的 100% 原想法', 'hash',
              'changed', '100% 改判', '2026-04-01');
  `);
  expect(searchLibrary(database, ' 100% ')).toMatchObject([
    { kind: 'distillation', excerpt: '100% 沉淀', occurredAt: '2026-03-01' },
    { kind: 'thought', excerpt: '保留我的 100% 原想法', annotationId: 'a', sourceId: 'book' },
    { kind: 'highlight', excerpt: '100% 划线', occurredAt: '2026-01-01' },
  ]);
  sqlite.close();
});

it('keeps matching local, collection and synced identities distinct, including distant matches', () => {
  const sqlite = new SQLiteDatabase(':memory:');
  for (const migration of migrations) sqlite.exec(migration.sql);
  const database = drizzle(sqlite, { schema });
  sqlite.exec(`
    insert into articles (id, url, canonical_url, title, source_type, content_hash, created_at, updated_at)
      values ('1', 'local', 'local', 'Leaf', 'ebook', 'hash', '2026-01-01', '2026-01-01');
    insert into collections (id, name, created_at, updated_at)
      values ('1', 'Leaf collection', '2026-02-01', '2026-02-01');
    insert into weread_books (book_id, title, updated_at) values ('1', 'Leaf', '2026-03-01');
    insert into weread_highlights (bookmark_id, book_id, chapter_uid, mark_text, create_time)
      values ('h', '1', 2, '${'文'.repeat(200)}Leaf', 1767225600);
    insert into weread_thoughts (review_id, book_id, content, create_time)
      values ('t', '1', 'Leaf', 1767312000000);
  `);
  expect(searchLibrary(database, 'leaf')).toMatchObject([
    { source: 'weread', sourceId: '1' },
    { source: 'collection', sourceId: '1' },
    { source: 'ebook', sourceId: '1' },
    { source: 'weread', kind: 'thought', itemId: 't', occurredAt: '2026-01-02T00:00:00.000Z' },
    { source: 'weread', kind: 'highlight', itemId: 'h', excerpt: expect.stringContaining('Leaf') },
  ]);
  sqlite.close();
});

it('reflects insert, update, and delete trigger sync across buckets', () => {
  const { sqlite, database } = createTestDb();
  sqlite.exec(`
    insert into articles (id, url, canonical_url, title, byline, source_type, ebook_metadata, content_hash, created_at, updated_at)
      values ('a1', 'ebook:1', 'ebook:1', 'Old Title', 'Alice', 'ebook', '{"displayTitle":"Alpha Display"}', 'h1', '2026-01-01', '2026-01-05');
    insert into collections (id, name, created_at, updated_at)
      values ('c1', 'Alpha Folder', '2026-01-01', '2026-01-04');
    insert into weread_books (book_id, title, author, updated_at)
      values ('w1', 'Alpha Book', 'Bob', '2026-01-03');
    insert into weread_highlights (bookmark_id, book_id, chapter_uid, mark_text, create_time)
      values ('wh1', 'w1', 1, 'Alpha mark', 1767225600);
    insert into weread_thoughts (review_id, book_id, content, create_time)
      values ('wt1', 'w1', 'Alpha review', 1767312000);
    insert into annotations (id, article_id, anchor, author, color, created_at, updated_at)
      values ('an1', 'a1', '{"exact":"Alpha quote"}', 'user', 'yellow', '2026-01-01', '2026-01-02');
    insert into comments (id, annotation_id, author, content, pending, created_at)
      values ('cm1', 'an1', 'user', 'Alpha note', 0, '2026-01-02');
  `);

  expect(searchLibrary(database, 'alpha')).toHaveLength(7);

  // Update each bucket and verify old term disappears and new term matches.
  sqlite.exec(`
    update articles set ebook_metadata = '{"displayTitle":"Omega Display"}', byline = 'Carol' where id = 'a1';
    update collections set name = 'Omega Folder' where id = 'c1';
    update weread_books set title = 'Omega Book' where book_id = 'w1';
    update weread_highlights set mark_text = 'Omega mark' where bookmark_id = 'wh1';
    update weread_thoughts set content = 'Omega review' where review_id = 'wt1';
    update annotations set anchor = '{"exact":"Omega quote"}' where id = 'an1';
    update comments set content = 'Omega note' where id = 'cm1';
  `);

  expect(searchLibrary(database, 'alpha')).toEqual([]);
  expect(searchLibrary(database, 'omega')).toHaveLength(7);
  expect(searchLibrary(database, 'Carol')).toMatchObject([
    { source: 'ebook', sourceId: 'a1', title: 'Omega Display', kind: 'title' },
  ]);

  // Delete rows (including cascade from article) and verify results disappear.
  sqlite.exec(`
    delete from articles where id = 'a1';
    delete from collections where id = 'c1';
    delete from weread_highlights where bookmark_id = 'wh1';
    delete from weread_thoughts where review_id = 'wt1';
    delete from weread_books where book_id = 'w1';
  `);
  expect(searchLibrary(database, 'omega')).toEqual([]);
  sqlite.close();
});

it('falls back to direct scan for 1-2 character queries including CJK and surrogate pairs', () => {
  const { sqlite, database } = createTestDb();
  sqlite.exec(`
    insert into articles (id, url, canonical_url, title, source_type, content_hash, created_at, updated_at)
      values ('a1', 'local', 'local', 'Go 语言指南', 'web', 'h1', '2026-01-01', '2026-01-01');
    insert into annotations (id, article_id, anchor, author, color, created_at, updated_at)
      values ('an1', 'a1', '{"exact":"😀a emoji note"}', 'user', 'yellow', '2026-01-01', '2026-01-01');
  `);

  expect(searchLibrary(database, 'go')).toMatchObject([{ sourceId: 'a1', kind: 'title' }]);
  expect(searchLibrary(database, '语')).toMatchObject([{ sourceId: 'a1', kind: 'title' }]);
  expect(searchLibrary(database, '语言')).toMatchObject([{ sourceId: 'a1', kind: 'title' }]);
  expect(searchLibrary(database, '😀a')).toMatchObject([{ itemId: 'an1', kind: 'highlight' }]);
  sqlite.close();
});

it('treats FTS5 punctuation and operator tokens as literal substrings', () => {
  const { sqlite, database } = createTestDb();
  sqlite.exec(`
    insert into articles (id, url, canonical_url, title, source_type, content_hash, created_at, updated_at)
      values ('a1', 'local', 'local', 'Punctuation Test', 'web', 'h1', '2026-01-01', '2026-01-01');
    insert into annotations (id, article_id, anchor, author, color, created_at, updated_at)
      values
        ('an1', 'a1', '{"exact":"Save 100% of \\"quoted\\" text"}', 'user', 'yellow', '2026-01-01', '2026-01-01'),
        ('an2', 'a1', '{"exact":"Logic AND OR NOT * expression"}', 'user', 'yellow', '2026-01-02', '2026-01-02');
  `);

  expect(searchLibrary(database, '"quoted"')).toMatchObject([
    { itemId: 'an1', kind: 'highlight', excerpt: expect.stringContaining('"quoted"') },
  ]);
  expect(searchLibrary(database, '100%')).toMatchObject([{ itemId: 'an1', kind: 'highlight' }]);
  expect(searchLibrary(database, 'AND OR NOT *')).toMatchObject([
    { itemId: 'an2', kind: 'highlight' },
  ]);
  sqlite.close();
});

it('handles dual-bucket annotations that are both a highlight and a published distillation', () => {
  const { sqlite, database } = createTestDb();
  sqlite.exec(`
    insert into articles (id, url, canonical_url, title, source_type, content_hash, created_at, updated_at)
      values ('a1', 'local', 'local', 'Article', 'web', 'h1', '2026-01-01', '2026-01-01');
    insert into annotations (
      id, article_id, anchor, author, color, created_at, updated_at,
      distillation_status, distillation_content, distillation_published_at
    ) values (
      'dual', 'a1', '{"exact":"shared highlight phrase"}', 'user', 'yellow', '2026-01-01', '2026-01-05',
      'published', 'shared distillation phrase', '2026-01-03'
    );
  `);

  expect(searchLibrary(database, 'shared')).toMatchObject([
    { kind: 'distillation', itemId: 'dual', occurredAt: '2026-01-03' },
    { kind: 'highlight', itemId: 'dual', occurredAt: '2026-01-01' },
  ]);

  // Unpublishing the distillation keeps the highlight searchable.
  sqlite.exec(`update annotations set distillation_status = 'draft' where id = 'dual'`);
  expect(searchLibrary(database, 'shared')).toMatchObject([
    { kind: 'highlight', itemId: 'dual', occurredAt: '2026-01-01' },
  ]);
  sqlite.close();
});

it('uses quick_search_fts in the query plan for queries of three or more characters', () => {
  const { sqlite, database } = createTestDb();
  const ftsPlan = database
    .all<{ detail: string }>(sql`explain query plan ${buildSearchLibraryQuery('needle')}`)
    .map((row) => row.detail)
    .join('\n');
  expect(ftsPlan).toContain('quick_search_fts');

  const shortPlan = database
    .all<{ detail: string }>(sql`explain query plan ${buildSearchLibraryQuery('ne')}`)
    .map((row) => row.detail)
    .join('\n');
  expect(shortPlan).not.toContain('quick_search_fts');
  sqlite.close();
});
