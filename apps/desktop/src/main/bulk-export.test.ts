import { chmod, mkdir, readdir, readFile, rm } from 'node:fs/promises';
import { join } from 'node:path';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ArticleRecord } from '@yomitomo/shared';

const testRoot = '/tmp/yomitomo-bulk-export-test';
const appDataDir = join(testRoot, 'app-data');
const exportDir = join(testRoot, 'export-out');

const { mockOpenPath, mockShowOpenDialog } = vi.hoisted(() => ({
  mockOpenPath: vi.fn(),
  mockShowOpenDialog: vi.fn(),
}));

vi.mock('electron', () => ({
  app: {
    getPath: () => appDataDir,
  },
  dialog: {
    showOpenDialog: mockShowOpenDialog,
  },
  shell: {
    openPath: mockOpenPath,
  },
}));

vi.mock('./native/sqlite', async () => {
  const { default: SQLiteDatabase } = await import('better-sqlite3');
  return {
    loadSQLiteDatabase: () => SQLiteDatabase,
  };
});

import { desktopIpcInvokeDescriptors } from '../ipc-contract';
import { writeArticleRows } from './articles/article-row-writes';
import {
  bulkExportNotesToDirectory,
  bulkExportNotesWithDialog,
  openExportDirectory,
  resetAuthorizedExportDirectoriesForTest,
} from './bulk-export';
import {
  addCollectionMembersRows,
  createCollectionRows,
} from './collections/collection-repository';
import * as schema from './db/schema';
import { upsertSettings } from './store/settings-repository';
import { getDatabase } from './store/store-db';
import { closeDatabase } from './store/store-lifecycle';
import './store/store-snapshot';

beforeEach(async () => {
  closeDatabase();
  resetAuthorizedExportDirectoriesForTest();
  mockShowOpenDialog.mockReset();
  mockOpenPath.mockReset();
  await rm(testRoot, { recursive: true, force: true });
  await mkdir(exportDir, { recursive: true });
});

afterEach(async () => {
  closeDatabase();
  await chmod(exportDir, 0o755).catch(() => undefined);
  await rm(testRoot, { recursive: true, force: true });
});

describe('bulk notes export', () => {
  it('exports annotated articles and WeRead books to Markdown with YAML frontmatter and disambiguates duplicate titles', async () => {
    const database = getDatabase();

    writeArticleRows(
      database,
      createAnnotatedArticle({
        id: 'art_first_1111',
        title: 'Shared Title',
        byline: 'Alice',
        url: 'https://example.com/first',
        quote: 'First article quote',
        comment: 'First article note',
      }),
    );
    writeArticleRows(
      database,
      createAnnotatedArticle({
        id: 'art_second_2222',
        title: 'Shared Title',
        byline: 'Bob',
        url: 'https://example.com/second',
        quote: 'Second article quote',
        comment: 'Second article note',
      }),
    );
    writeArticleRows(
      database,
      createAnnotatedArticle({
        id: 'art_unannotated',
        title: 'No Highlights',
        byline: 'Charlie',
        url: 'https://example.com/empty',
        quote: '',
        comment: '',
      }),
    );

    seedWeReadBook(database, {
      bookId: 'wr_book_1',
      title: 'WeRead Classic',
      author: 'Author W',
      highlightText: 'WeRead highlight text',
      thoughtText: 'WeRead reflection',
    });

    const { collection } = createCollectionRows(database, { name: 'PKM Favorites' });
    addCollectionMembersRows(database, {
      collectionId: collection.id,
      members: [
        { kind: 'article', id: 'art_first_1111' },
        { kind: 'weread', id: 'wr_book_1' },
      ],
    });

    const articleCountBefore = database.select().from(schema.articles).all().length;
    const annotationCountBefore = database.select().from(schema.annotations).all().length;
    const progressEvents: Array<{ current: number; total: number; title: string }> = [];

    const result = await bulkExportNotesToDirectory(
      {
        targetDir: exportDir,
        format: 'markdown',
        scope: { kind: 'all' },
        exportedAt: '2026-06-01T12:00:00.000Z',
      },
      (progress) => progressEvents.push(progress),
    );

    expect(result).toEqual({
      canceled: false,
      targetDir: exportDir,
      format: 'markdown',
      exportedCount: 3,
      skippedCount: 0,
      fileCount: 3,
      exportedAt: '2026-06-01T12:00:00.000Z',
    });
    expect(progressEvents).toHaveLength(3);

    const files = (await readdir(exportDir)).toSorted();
    expect(files).toEqual(['Shared Title-art_seco.md', 'Shared Title.md', 'WeRead Classic.md']);

    const firstMarkdown = await readFile(join(exportDir, 'Shared Title.md'), 'utf8');
    expect(firstMarkdown).toContain('---\ntitle: "Shared Title"');
    expect(firstMarkdown).toContain('author: "Alice"');
    expect(firstMarkdown).toContain('source_type: "web"');
    expect(firstMarkdown).toContain('collections:\n  - "PKM Favorites"');
    expect(firstMarkdown).toContain('exported_at: "2026-06-01T12:00:00.000Z"');
    expect(firstMarkdown).toContain('> First article quote');

    const secondMarkdown = await readFile(join(exportDir, 'Shared Title-art_seco.md'), 'utf8');
    expect(secondMarkdown).toContain('author: "Bob"');
    expect(secondMarkdown).toContain('> Second article quote');

    const wereadMarkdown = await readFile(join(exportDir, 'WeRead Classic.md'), 'utf8');
    expect(wereadMarkdown).toContain('source_type: "weread"');
    expect(wereadMarkdown).toContain('> WeRead highlight text');
    expect(wereadMarkdown).toContain('- WeRead reflection');

    // Verify database was never modified or deleted.
    expect(database.select().from(schema.articles).all()).toHaveLength(articleCountBefore);
    expect(database.select().from(schema.annotations).all()).toHaveLength(annotationCountBefore);
  });

  it('filters by collection scope, honors custom template settings, and reports skipped unannotated items', async () => {
    const database = getDatabase();

    writeArticleRows(
      database,
      createAnnotatedArticle({
        id: 'art_in_col',
        title: 'In Collection',
        byline: 'Dana',
        url: 'https://example.com/in-col',
        quote: 'Scoped quote',
        comment: 'Scoped note',
      }),
    );
    writeArticleRows(
      database,
      createAnnotatedArticle({
        id: 'art_empty_in_col',
        title: 'Empty In Collection',
        byline: 'Eve',
        url: 'https://example.com/empty-in-col',
        quote: '',
        comment: '',
      }),
    );
    writeArticleRows(
      database,
      createAnnotatedArticle({
        id: 'art_outside',
        title: 'Outside Collection',
        byline: 'Frank',
        url: 'https://example.com/outside',
        quote: 'Outside quote',
        comment: '',
      }),
    );

    const { collection } = createCollectionRows(database, { name: 'Focused Reading' });
    addCollectionMembersRows(database, {
      collectionId: collection.id,
      members: [
        { kind: 'article', id: 'art_in_col' },
        { kind: 'article', id: 'art_empty_in_col' },
      ],
    });

    upsertSettings(database, {
      markdownExportFrontmatter: false,
      markdownExportTemplate:
        '# Custom: {{title}}\n\n{{#annotations}}QUOTE: {{quote_text}}{{/annotations}}',
    });

    const result = await bulkExportNotesToDirectory({
      targetDir: exportDir,
      format: 'markdown',
      scope: { kind: 'collection', collectionId: collection.id },
    });

    expect(result.exportedCount).toBe(1);
    expect(result.skippedCount).toBe(1);
    expect(result.fileCount).toBe(1);

    const files = await readdir(exportDir);
    expect(files).toEqual(['In Collection.md']);
    const content = await readFile(join(exportDir, 'In Collection.md'), 'utf8');
    expect(content).not.toContain('---');
    expect(content).toContain('# Custom: In Collection');
    expect(content).toContain('QUOTE: Scoped quote');
  });

  it('exports full library highlights to UTF-8 RFC 4180 CSV', async () => {
    const database = getDatabase();

    writeArticleRows(
      database,
      createAnnotatedArticle({
        id: 'art_csv_1',
        title: 'CSV, "Article"',
        byline: 'Author A',
        url: 'https://example.com/csv-1',
        quote: 'Highlight, with "quotes"',
        comment: 'Thought line 1',
      }),
    );

    const result = await bulkExportNotesToDirectory({
      targetDir: exportDir,
      format: 'csv',
      scope: { kind: 'all' },
    });

    expect(result.exportedCount).toBe(1);
    expect(result.fileCount).toBe(1);

    const files = await readdir(exportDir);
    expect(files).toEqual(['yomitomo-notes-library.csv']);
    const csv = await readFile(join(exportDir, 'yomitomo-notes-library.csv'), 'utf8');
    expect(csv.startsWith('\uFEFF')).toBe(true);
    expect(csv).toContain('article_title,author,source_url,quote,distillation,note\r\n');
    expect(csv).toContain(
      '"CSV, ""Article""",Author A,https://example.com/csv-1,"Highlight, with ""quotes""",,',
    );
  });

  it('rejects non-writable directories with DATA_MANAGEMENT_EXPORT_DIR_NOT_WRITABLE', async () => {
    const missingDir = join(testRoot, 'does-not-exist');
    await expect(
      bulkExportNotesToDirectory({
        targetDir: missingDir,
        format: 'markdown',
        scope: { kind: 'all' },
      }),
    ).rejects.toThrow('DATA_MANAGEMENT_EXPORT_DIR_NOT_WRITABLE');
  });

  it('rejects arbitrary paths in openExportDirectory and only allows dialog-selected export folders', async () => {
    await expect(openExportDirectory(exportDir)).rejects.toThrow(
      'DATA_MANAGEMENT_EXPORT_DIR_NOT_AUTHORIZED',
    );
    expect(mockOpenPath).not.toHaveBeenCalled();

    mockShowOpenDialog.mockResolvedValue({
      canceled: false,
      filePaths: [exportDir],
    });
    mockOpenPath.mockResolvedValue('');

    const result = await bulkExportNotesWithDialog(null, {
      format: 'markdown',
      scope: { kind: 'all' },
    });
    expect(result.canceled).toBe(false);

    await openExportDirectory(exportDir);
    expect(mockOpenPath).toHaveBeenCalledWith(exportDir);

    await expect(openExportDirectory('/tmp')).rejects.toThrow(
      'DATA_MANAGEMENT_EXPORT_DIR_NOT_AUTHORIZED',
    );
  });

  it('marks data:bulk-export databaseIndependent so DB lease is not held across the folder picker', async () => {
    expect(desktopIpcInvokeDescriptors['data:bulk-export']).toMatchObject({
      databaseIndependent: true,
    });

    mockShowOpenDialog.mockResolvedValue({
      canceled: true,
      filePaths: [],
    });

    const result = await bulkExportNotesWithDialog(null, {
      format: 'markdown',
      scope: { kind: 'all' },
    });
    expect(result).toEqual({ canceled: true });
  });
});

function createAnnotatedArticle(input: {
  id: string;
  title: string;
  byline: string;
  url: string;
  quote: string;
  comment: string;
}): ArticleRecord {
  const now = '2026-06-01T00:00:00.000Z';
  return {
    id: input.id,
    sourceType: 'web',
    url: input.url,
    canonicalUrl: input.url,
    title: input.title,
    byline: input.byline,
    contentHtml: '<p>Body</p>',
    contentHash: `hash_${input.id}`,
    createdAt: now,
    updatedAt: now,
    annotations: input.quote
      ? [
          {
            id: `anno_${input.id}`,
            anchor: {
              exact: input.quote,
              prefix: '',
              suffix: '',
              start: 0,
              end: input.quote.length,
            },
            author: { kind: 'user', userId: 'user_me', username: 'me', nickname: 'Me' },
            color: '#f4c95d',
            comments: input.comment
              ? [
                  {
                    id: `comment_${input.id}`,
                    author: { kind: 'user', userId: 'user_me', username: 'me', nickname: 'Me' },
                    content: input.comment,
                    createdAt: now,
                  },
                ]
              : [],
            createdAt: now,
            updatedAt: now,
          },
        ]
      : [],
  };
}

function seedWeReadBook(
  database: ReturnType<typeof getDatabase>,
  input: {
    bookId: string;
    title: string;
    author: string;
    highlightText: string;
    thoughtText: string;
  },
) {
  const now = '2026-06-01T00:00:00.000Z';
  database
    .insert(schema.wereadBooks)
    .values({
      bookId: input.bookId,
      title: input.title,
      author: input.author,
      reviewCount: 1,
      noteCount: 1,
      bookmarkCount: 1,
      readingProgress: 0.5,
      updatedAt: now,
    })
    .run();
  database
    .insert(schema.wereadChapters)
    .values({
      bookId: input.bookId,
      chapterUid: 1,
      chapterIdx: 1,
      title: 'Chapter 1',
      level: 1,
    })
    .run();
  database
    .insert(schema.wereadHighlights)
    .values({
      bookmarkId: `hl_${input.bookId}`,
      bookId: input.bookId,
      chapterUid: 1,
      range: '0-10',
      markText: input.highlightText,
      createTime: 1000,
    })
    .run();
  database
    .insert(schema.wereadThoughts)
    .values({
      reviewId: `th_${input.bookId}`,
      bookId: input.bookId,
      chapterUid: 1,
      range: '0-10',
      abstract: input.highlightText,
      content: input.thoughtText,
      createTime: 1005,
    })
    .run();
}
