import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import SQLiteDatabase from 'better-sqlite3';
import { drizzle } from 'drizzle-orm/better-sqlite3';
import { expect, it } from 'vitest';
import { ensureAdditiveSchemaColumns, migrations } from '../../src/main/db/migrations';
import * as schema from '../../src/main/db/schema';
import { searchLibrary } from '../../src/main/library/quick-search';

it('measures quick search for frequent titles, highlights, a rare thought and a miss', () => {
  const dir = mkdtempSync(join(tmpdir(), 'yomitomo-quick-search-'));
  const sqlite = new SQLiteDatabase(join(dir, 'yomitomo.sqlite'));
  try {
    sqlite.exec(`
      pragma journal_mode = WAL;
      pragma synchronous = NORMAL;
      pragma busy_timeout = 5000;
      pragma foreign_keys = ON;
      pragma temp_store = MEMORY;
      pragma cache_size = -16384;
    `);
    for (const migration of migrations) {
      sqlite.exec(migration.sql);
      migration.apply?.(sqlite);
    }
    ensureAdditiveSchemaColumns(sqlite);
    const database = drizzle(sqlite, { schema });
    const results = [];
    let previous = 0;
    for (const articles of [100, 1_000, 10_000]) {
      seed(sqlite, previous, articles);
      previous = articles;
      const queries = {
        literature: Array.from({ length: 50 }, (_, i) => `article-${articles - 1 - i}`),
        archive: Array.from(
          { length: Math.min(50, articles / 100) },
          (_, i) => `article-${articles - 1 - i * 100}`,
        ),
        旁注: Array.from({ length: 50 }, (_, i) => `highlight-${articles * 10 - 1 - i}`),
        analyzer: ['thought-8'],
        missing: [],
      };
      const samples = Object.entries(queries).map(([term, ids]) => ({
        term,
        ids,
        ms: [] as number[],
      }));
      for (let round = -1; round < 5; round++) {
        for (const { term, ids, ms } of samples) {
          const start = performance.now();
          const rows = searchLibrary(database, term);
          const duration = performance.now() - start;
          expect(rows.map((row) => row.itemId)).toEqual(ids);
          expect(rows.every((row) => row.excerpt.toLowerCase().includes(term))).toBe(true);
          if (round >= 0) ms.push(duration);
        }
      }
      for (const { term, ms } of samples) {
        const sorted = ms.toSorted((a, b) => a - b).map((value) => Number(value.toFixed(3)));
        results.push({
          articles,
          term,
          medianMs: sorted[2],
          minMs: sorted[0],
          maxMs: sorted[4],
          samplesMs: ms,
        });
      }
    }
    const artifacts =
      process.env.YOMITOMO_E2E_ARTIFACTS_DIR ?? join(import.meta.dirname, '../ui/artifacts');
    mkdirSync(artifacts, { recursive: true });
    const path = join(artifacts, 'quick-search-performance.json');
    writeFileSync(
      path,
      JSON.stringify({ node: process.version, warmups: 1, results }, null, 2) + '\n',
    );
    console.table(results);
  } finally {
    sqlite.close();
    rmSync(dir, { recursive: true, force: true });
  }
});

function seed(sqlite: SQLiteDatabase.Database, from: number, to: number) {
  const article = sqlite.prepare(`
    insert into articles (id, url, canonical_url, title, source_type, byline, content_hash, created_at, updated_at)
    values (?, ?, ?, ?, 'web', ?, ?, ?, ?)
  `);
  const highlight = sqlite.prepare(`
    insert into annotations (id, article_id, anchor, author, color, created_at, updated_at)
    values (?, ?, ?, 'user', 'red', ?, ?)
  `);
  const thought = sqlite.prepare(`
    insert into comments (id, annotation_id, author, content, created_at) values (?, ?, ?, ?, ?)
  `);
  const text =
    '人们习惯于根据一件事情的结果来判断它当时是否值得做，但实际决策面对的是不确定的世界。When comparing evidence, inspect sources, dates, and contradictory findings.';
  const timestamp = (i: number) => new Date(Date.UTC(2025, 0, 1, 0, i)).toISOString();
  sqlite.transaction(() => {
    for (let i = from; i < to; i++) {
      const id = `article-${i}`;
      const url = `https://example.invalid/${i}`;
      const title = `Literature book ${i}${i % 100 === 99 ? ' Archive' : ''}`;
      article.run(id, url, url, title, `Author ${i}`, id, timestamp(i), timestamp(i));
      for (let j = 0; j < 10; j++) {
        const k = i * 10 + j;
        const note = `highlight-${k}`;
        const exact = `${text} 旁注 ${k}`;
        const anchor = {
          start: k,
          end: k + exact.length,
          exact,
          prefix: text.slice(-38),
          suffix: text.slice(0, 38),
        };
        highlight.run(note, id, JSON.stringify(anchor), timestamp(k), timestamp(k));
        if (k % 4 === 0) {
          const content = `${text.slice(0, 45)}${k === 8 ? ' Analyzer' : ''} 我的想法 ${k}`;
          thought.run(`thought-${k}`, note, 'user', content, timestamp(k));
          if (k % 20 === 0) thought.run(`ai-${k}`, note, 'ai', 'missing', timestamp(k));
        }
      }
    }
  })();
}
