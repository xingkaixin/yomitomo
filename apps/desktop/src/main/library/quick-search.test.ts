import SQLiteDatabase from 'better-sqlite3';
import { drizzle } from 'drizzle-orm/better-sqlite3';
import { expect, it } from 'vitest';
import { migrations } from '../db/migrations';
import * as schema from '../db/schema';
import { searchLibrary } from './quick-search';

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

it('fills only the remaining slots with notes, even when they are newer than every title', () => {
  const sqlite = new SQLiteDatabase(':memory:');
  for (const migration of migrations) sqlite.exec(migration.sql);
  const database = drizzle(sqlite, { schema });
  const addCollection = sqlite.prepare(`
    insert into collections (id, name, created_at, updated_at)
    values (?, 'Leaf', '2026-01-01', '2026-01-01')
  `);
  const ids = Array.from({ length: 49 }, (_, i) => `collection-${String(i).padStart(2, '0')}`);
  for (const id of ids.toReversed()) addCollection.run(id);
  sqlite.exec(`
    insert into weread_books (book_id, title, updated_at)
      values ('book', 'Forest', '2026-01-01');
    insert into weread_highlights (bookmark_id, book_id, chapter_uid, mark_text, create_time)
      values ('second', 'book', 1, 'Leaf', 1767312000), ('first', 'book', 2, 'Leaf', 1767312000);
  `);
  const matches = () => searchLibrary(database, 'leaf').map((row) => row.itemId);
  expect(matches()).toEqual([...ids, 'first']);

  sqlite.exec("update weread_books set author = 'Leaf'");
  expect(matches()).toEqual([...ids, 'book']);

  addCollection.run('collection-49');
  expect(matches()).toEqual([...ids, 'collection-49']);
  sqlite.close();
});
