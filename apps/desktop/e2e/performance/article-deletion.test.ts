import { constants } from 'node:fs';
import { copyFile, mkdir, rename, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import SQLiteDatabase from 'better-sqlite3';
import { expect, it, vi } from 'vitest';
import { backfillStoredArticleAnnotationMemoryEntries } from '../../src/main/articles/article-annotation-memory';
import { runReadingMemoryEvidenceProjectionBatch } from '../../src/main/reading-memory/reading-memory-evidence-projection-batch';
import { deleteArticle } from '../../src/main/store/store-articles';
import {
  closeDatabase,
  getDatabase,
  getDatabasePath,
  getSqliteExecutor,
} from '../../src/main/store/store-db';
import { cleanupE2eData, createE2eRunData } from '../helpers/e2e-data';

let userDataDir = '';
vi.mock('electron', () => ({ app: { getPath: () => userDataDir } }));
vi.mock('../../src/main/native/sqlite', () => ({ loadSQLiteDatabase: () => SQLiteDatabase }));

const fixtures = [
  { other: 1_000, target: 100, evidence: false },
  { other: 10_000, target: 100, evidence: false },
  { other: 20_000, target: 100, evidence: false },
  { other: 10_000, target: 500, evidence: false },
  { other: 10_000, target: 500, evidence: true },
];

it('records article deletion with and without reading evidence in a WAL database', async () => {
  const results = [];
  for (const fixture of fixtures) {
    const { other, target, evidence } = fixture;
    const data = await createE2eRunData('article-deletion');
    userDataDir = data.userDataDir;
    try {
      const db = seedArticles(other, target);
      const tables = ['annotations', 'reading_memory_entries', 'reading_memory_entry_fts'];
      if (evidence) {
        const batch = runReadingMemoryEvidenceProjectionBatch(db, {
          backfillLimit: other + target,
          jobLimit: other + target,
        });
        expect(batch.failures).toEqual([]);
        expect(batch.completedJobCount).toBe(other + target);
        tables.push(
          'reading_memory_evidence_receipts',
          'reading_memory_evidence_entries',
          'reading_memory_evidence_fts',
        );
      }
      const snapshot = join(data.fixtureDir, 'library.sqlite');
      const path = getDatabasePath();
      closeDatabase();
      await rename(path, snapshot);

      const samples = [];
      for (let i = 0; i <= 5; i++) {
        await copyFile(snapshot, path, constants.COPYFILE_FICLONE);
        const sql = getSqliteExecutor();
        expect(sql.pragma('foreign_keys', { simple: true })).toBe(1);
        expect(
          sql
            .prepare("SELECT count(*) FROM reading_memory_entries WHERE article_id = 'target'")
            .pluck()
            .get(),
        ).toBe(target);
        const cpu = process.cpuUsage();
        const start = performance.now();
        const result = await deleteArticle('target');
        const wallMs = performance.now() - start;
        const { user, system } = process.cpuUsage(cpu);
        if (i > 0) samples.push({ wallMs, cpuMs: (user + system) / 1000 });

        expect(result.articleId).toBe('target');
        expect(sql.prepare("SELECT 1 FROM articles WHERE id = 'target'").get()).toBeUndefined();
        for (const table of tables) {
          const counts = sql
            .prepare(
              `SELECT count(*) AS total, count(*) FILTER (WHERE article_id = 'target') AS target FROM ${table}`,
            )
            .get();
          expect(counts, table).toEqual({ total: other, target: 0 });
        }
        expect(sql.pragma('foreign_key_check')).toEqual([]);
        closeDatabase();
      }
      results.push({ ...fixture, samples });
    } finally {
      closeDatabase();
      await cleanupE2eData(data);
    }
  }

  const dir =
    process.env.YOMITOMO_E2E_ARTIFACTS_DIR || join(import.meta.dirname, '../ui/artifacts');
  await mkdir(dir, { recursive: true });
  const report = join(dir, 'article-deletion-performance.json');
  await writeFile(report, JSON.stringify({ node: process.version, results }, null, 2) + '\n');
  console.info(`Article deletion measurements: ${report}`);
});

function seedArticles(other: number, target: number) {
  const sql = getSqliteExecutor();
  const highlightsPerArticle = 20;
  const date = '2026-10-12T13:14:15.000Z';
  const article = sql.prepare(`
    INSERT INTO articles (id, url, canonical_url, source_type, title, content_hash, created_at, updated_at)
    VALUES (?, ?, ?, 'web', ?, ?, ?, ?)
  `);
  const body = sql.prepare('INSERT INTO article_bodies (article_id, content_html) VALUES (?, ?)');
  const note = sql.prepare(`
    INSERT INTO annotations (id, article_id, anchor, author, color, user_username, created_at, updated_at)
    VALUES (?, ?, ?, 'user', '#facc15', 'benchmark', ?, ?)
  `);
  sql.transaction(() => {
    for (let i = 0; i <= other / highlightsPerArticle; i++) {
      const id = i ? `ref_${i}` : 'target';
      const url = `https://example.invalid/${id}`;
      article.run(id, url, url, `Reading ${id}`, id, date, date);
      let text = '';
      for (let j = 0; j < (i ? highlightsPerArticle : target); j++) {
        const exact = `Unique excerpt ${id} ${j} discussing the main argument.`;
        const anchor = {
          start: text.length,
          end: text.length + exact.length,
          prefix: '',
          suffix: '',
          exact,
        };
        text += exact;
        note.run(`note_${id}_${j}`, id, JSON.stringify(anchor), date, date);
      }
      body.run(id, `<p>${text}</p>`);
    }
  })();
  const result = backfillStoredArticleAnnotationMemoryEntries(getDatabase(), sql);
  expect(result.entryCount).toBe(other + target);
  return sql;
}
