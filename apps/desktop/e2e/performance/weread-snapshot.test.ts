import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import type { WeReadBookDetail } from '@yomitomo/shared';
import SQLiteDatabase from 'better-sqlite3';
import { expect, it, vi } from 'vitest';
import { closeDatabase, getSqliteExecutor } from '../../src/main/store/store-db';
import {
  readWeReadBookDetail,
  saveWeReadLibrarySnapshot,
} from '../../src/main/weread/weread-repository';

let userData: string;
vi.mock('electron', () => ({ app: { getPath: () => userData } }));
vi.mock('../../src/main/native/sqlite', () => ({ loadSQLiteDatabase: () => SQLiteDatabase }));
vi.mock('../../src/main/providers/provider-secrets', () => ({
  readWeReadApiKey: async () => 'fixture',
}));

const timestamp = '2026-01-02T03:04:05.000Z';

it('measures repeated WeRead snapshot saves as the article catalog grows', async () => {
  userData = await mkdtemp(join(tmpdir(), 'yomitomo-weread-perf-'));
  try {
    const sqlite = getSqliteExecutor();
    sqlite
      .prepare(`
      INSERT INTO weread_accounts (id, api_key_ref, skill_version, updated_at)
      VALUES ('default', 'fixture', '0', ?)
    `)
      .run(timestamp);
    const insert = sqlite.prepare(`
      INSERT INTO articles (id, url, canonical_url, source_type, title, content_hash, created_at, updated_at)
      VALUES (?, ?, ?, 'web', ?, ?, ?, ?)
    `);
    const results = [];
    let inserted = 0;
    for (const articles of [0, 5_000, 20_000]) {
      sqlite.transaction(() => {
        for (; inserted < articles; inserted++) {
          const url = `https://example.invalid/${inserted}`;
          insert.run(
            `article_${inserted}`,
            url,
            url,
            `文库 Archive ${inserted}`,
            `hash${inserted}`,
            timestamp,
            timestamp,
          );
        }
      })();
      const samplesMs = [];
      for (let version = 0; version <= 5; version++) {
        const details = Array.from({ length: 200 }, (_, i) => detail(i, version));
        const input = {
          details,
          authoritativeBookIds: details.map(({ book }) => book.bookId),
          apiKeyRef: 'fixture',
        };
        const start = performance.now();
        const saved = await saveWeReadLibrarySnapshot(input);
        const elapsed = performance.now() - start;
        if (version > 0) samplesMs.push(elapsed);
        expect(saved.books).toHaveLength(details.length);
        expect(readWeReadBookDetail(details[0].book.bookId)).toEqual(details[0]);
      }
      const sorted = samplesMs.toSorted((a, b) => a - b);
      results.push({ articles, medianMs: sorted[Math.floor(sorted.length / 2)], samplesMs });
    }
    const directory = new URL('../ui/artifacts/', import.meta.url);
    await mkdir(directory, { recursive: true });
    await writeFile(
      new URL('weread-snapshot-performance.json', directory),
      JSON.stringify(results, null, 2),
    );
    console.table(results);
  } finally {
    closeDatabase();
    await rm(userData, { recursive: true, force: true });
  }
});

function detail(index: number, version: number): WeReadBookDetail {
  const bookId = `book_${index}`;
  return {
    book: {
      bookId,
      title: `微信读书 第${index}本 Notebook fixture`,
      author: '合成作者',
      intro: '历史与地理。文字阅读笔记样例。',
      reviewCount: 1,
      noteCount: 4,
      bookmarkCount: 4,
      readingProgress: version,
      updatedAt: timestamp,
      syncedAt: timestamp,
    },
    chapters: Array.from({ length: 12 }, (_, i) => ({
      bookId,
      chapterUid: i + 1,
      chapterIdx: i,
      title: `第${i + 1}章 新的故事`,
      level: 1,
    })),
    highlights: Array.from({ length: 4 }, (_, i) => ({
      bookId,
      chapterUid: i + 1,
      chapterIdx: i,
      bookmarkId: `mark_${index}_${i}`,
      range: '1-5',
      markText: `摘录片段 ${index} ${i} ${version}`,
      createTime: version,
    })),
    thoughts: [
      {
        bookId,
        reviewId: `review_${index}`,
        chapterUid: 1,
        chapterIdx: 0,
        range: '1-5',
        content: `想法 ${index} ${version}`,
        createTime: version,
      },
    ],
  };
}
