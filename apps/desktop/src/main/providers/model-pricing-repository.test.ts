import SQLiteDatabase from 'better-sqlite3';
import { drizzle } from 'drizzle-orm/better-sqlite3';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { migrations } from '../db/migrations';
import * as schema from '../db/schema';
import { refreshModelsDevPricesWithDatabase } from './model-pricing-repository';
import type { StoreDatabase } from '../store/store-db';

const provider = {
  id: 'provider_1',
  name: 'OpenAI',
  type: 'openai-chat',
  presetId: 'openai',
  baseUrl: 'https://api.openai.com/v1',
  apiKey: '',
  modelName: 'gpt-5-mini',
  modelInputMode: 'list',
  createdAt: '2026-06-02T00:00:00.000Z',
  updatedAt: '2026-06-02T00:00:00.000Z',
};

const run = {
  id: 'run_1',
  createdAt: provider.createdAt,
  agentId: 'agent_1',
  taskType: 'annotation',
  requestedMode: 'fast_response',
  effectiveMode: 'fast_response',
  providerId: provider.id,
  providerName: provider.name,
  modelName: provider.modelName,
  status: 'completed',
  inputTokens: 1_000,
  outputTokens: 500,
};

describe('model pricing repository', () => {
  let sqlite: SQLiteDatabase.Database;
  let database: StoreDatabase;

  beforeEach(() => {
    sqlite = new SQLiteDatabase(':memory:');
    for (const migration of migrations) sqlite.exec(migration.sql);
    database = drizzle(sqlite, { schema });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    sqlite.close();
  });

  function refresh(catalogue: unknown) {
    vi.stubGlobal('fetch', async () => Response.json(catalogue));
    return refreshModelsDevPricesWithDatabase(async (operation) => operation(database));
  }

  it('refreshes stale prices and fills only missing costs at the matching model rate', async () => {
    database.insert(schema.providers).values(provider).run();
    database
      .insert(schema.modelPriceRecords)
      .values({
        id: 'openai:gpt-5-mini',
        providerId: 'openai',
        modelId: 'gpt-5-mini',
        inputCostPerMillion: 10,
        cacheReadCostPerMillion: 3,
        source: 'models.dev',
        updatedAt: provider.updatedAt,
      })
      .run();
    database
      .insert(schema.assistantExecutionRuns)
      .values([
        { ...run, cachedInputTokens: 500 },
        { ...run, id: 'run_2', modelName: 'other' },
        { ...run, id: 'run_3', estimatedCostMicros: 123, currency: 'USD' },
      ])
      .run();

    const result = await refresh({
      openai: {
        models: {
          'gpt-5-mini': { cost: { input: 2, output: 8 } },
          other: { cost: { output: 3 } },
        },
      },
    });

    expect(result).toEqual({ refreshed: true, recordCount: 2, reason: 'updated' });
    expect(
      database.select().from(schema.modelPriceRecords).orderBy(schema.modelPriceRecords.id).all(),
    ).toMatchObject([
      {
        id: 'openai:gpt-5-mini',
        providerId: 'openai',
        modelId: 'gpt-5-mini',
        inputCostPerMillion: 2,
        outputCostPerMillion: 8,
        cacheReadCostPerMillion: null,
      },
      { id: 'openai:other', inputCostPerMillion: null, outputCostPerMillion: 3 },
    ]);
    expect(
      database
        .select()
        .from(schema.assistantExecutionRuns)
        .orderBy(schema.assistantExecutionRuns.id)
        .all(),
    ).toMatchObject([
      { id: 'run_1', estimatedCostMicros: 6_000, currency: 'USD' },
      { id: 'run_2', estimatedCostMicros: 1_500, currency: 'USD' },
      { id: 'run_3', estimatedCostMicros: 123, currency: 'USD' },
    ]);
  });

  it('resolves Vercel AI Gateway prices from base URL when presetId is absent', async () => {
    const modelName = 'anthropic/claude-sonnet-5.5';
    database
      .insert(schema.providers)
      .values({
        ...provider,
        name: 'Gateway',
        presetId: null,
        baseUrl: 'https://ai-gateway.vercel.sh/v1',
        modelName,
      })
      .run();
    database
      .insert(schema.assistantExecutionRuns)
      .values({
        ...run,
        providerName: 'Gateway',
        modelName,
      })
      .run();

    await refresh({ vercel: { models: { [modelName]: { cost: { input: 3, output: 15 } } } } });

    expect(database.select().from(schema.assistantExecutionRuns).get()).toMatchObject({
      estimatedCostMicros: 10_500,
      currency: 'USD',
    });
  });

  it('skips API cost estimation for ChatGPT subscription OAuth providers', async () => {
    database
      .insert(schema.providers)
      .values({ ...provider, presetId: 'chatgpt' })
      .run();
    database
      .insert(schema.assistantExecutionRuns)
      .values({ ...run, providerName: 'ChatGPT' })
      .run();

    await refresh({ openai: { models: { 'gpt-5-mini': { cost: { input: 2, output: 8 } } } } });

    expect(
      database.select().from(schema.assistantExecutionRuns).get()?.estimatedCostMicros,
    ).toBeNull();
  });

  it('rejects non-numeric models.dev costs without writing prices', async () => {
    await expect(
      refresh({ openai: { models: { model: { cost: { input: '2' } } } } }),
    ).rejects.toThrow('models.dev 响应解析失败');
    expect(database.select().from(schema.modelPriceRecords).all()).toEqual([]);
    expect(database.select().from(schema.assistantExecutionRuns).all()).toEqual([]);
  });
});
