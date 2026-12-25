import { mkdir, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import SQLiteDatabase from 'better-sqlite3';
import { drizzle } from 'drizzle-orm/better-sqlite3';
import { expect, it, vi } from 'vitest';
import { migrations } from '../../src/main/db/migrations';
import * as schema from '../../src/main/db/schema';
import { refreshModelsDevPricesWithDatabase } from '../../src/main/providers/model-pricing-repository';

it('measures refreshing 2,500 model prices with and without pending run costs', async () => {
  const sqlite = new SQLiteDatabase(':memory:');
  try {
    for (const migration of migrations) sqlite.exec(migration.sql);
    const database = drizzle(sqlite, { schema });
    const models = Object.fromEntries(
      Array.from({ length: 2_500 }, (_, i) => [
        `model-${i}`,
        { cost: { input: 2, output: 4, cache_read: 1, cache_write: 1 } },
      ]),
    );
    const catalogue = JSON.stringify({ example: { models } });
    vi.stubGlobal('fetch', async () => new Response(catalogue));

    const prices = sqlite.prepare('SELECT count(fetched_at) AS n FROM model_price_records');
    const pricedRuns = sqlite.prepare(
      'SELECT count(*) AS n FROM assistant_execution_runs WHERE estimated_cost_micros = 240',
    );
    sqlite.exec(`
      INSERT INTO providers (id, name, type, base_url, api_key, model_name, created_at, updated_at)
      VALUES ('p', 'Example', 'openai-chat', 'https://example.invalid', '', 'model-0', '2026-01-01', '2026-01-01')
    `);
    const insert = sqlite.prepare(`
      INSERT INTO assistant_execution_runs
        (id, created_at, agent_id, task_type, requested_mode, effective_mode, provider_id,
         provider_name, model_name, status, input_tokens, output_tokens)
      VALUES (?, '2026-01-01', 'a', 'annotation', 'fast_response', 'fast_response', 'p',
              'Example', 'model-0', 'success', 100, 10)
    `);
    const results = [];
    for (const pending of [0, 1_000]) {
      for (let i = 0; i < pending; i++) insert.run(`run-${i}`);

      const samples = [];
      for (let i = -1; i < 5; i++) {
        sqlite.exec(`
          UPDATE model_price_records SET fetched_at = NULL;
          UPDATE assistant_execution_runs SET estimated_cost_micros = NULL, currency = NULL;
        `);
        const start = performance.now();
        await refreshModelsDevPricesWithDatabase(async (run) => run(database));
        if (i >= 0) samples.push(performance.now() - start);
        expect(prices.get()).toEqual({ n: 2_500 });
        expect(pricedRuns.get()).toEqual({ n: pending });
      }
      const [minMs, , medianMs, , maxMs] = samples.toSorted((a, b) => a - b);
      results.push({ pending, minMs, medianMs, maxMs, samplesMs: samples });
    }
    const dir = join(import.meta.dirname, '../ui/artifacts');
    await mkdir(dir, { recursive: true });
    await writeFile(
      join(dir, 'model-pricing-performance.json'),
      `${JSON.stringify(results, null, 2)}\n`,
    );
    console.table(results);
  } finally {
    vi.unstubAllGlobals();
    sqlite.close();
  }
});
