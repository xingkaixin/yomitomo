import { and, desc, eq, isNotNull, isNull, sql } from 'drizzle-orm';
import type { LlmProvider } from '@yomitomo/shared';
import {
  errorMessage,
  finiteNumberField,
  isChatGptOAuthProvider,
  providerPresets,
  trimmedStringField,
  uniqueTrimmedStrings,
} from '@yomitomo/shared';
import { Effect, Schema } from 'effect';
import * as schema from '../db/schema';
import { withTimeoutAbortSignalEffect } from '../effect-abort-signal';
import type { StoreDatabase, StoreExecutor } from '../store/store-db';

const MODELS_DEV_URL = 'https://models.dev/api.json';
const MODELS_DEV_TIMEOUT_MS = 15_000;
const MODEL_PRICE_REFRESH_INTERVAL_MS = 24 * 60 * 60 * 1000;
const MODEL_PRICE_STALE_MS = 24 * 60 * 60 * 1000;

const modelsDevCostSchema = Schema.Struct({
  input: Schema.optionalKey(Schema.Number),
  output: Schema.optionalKey(Schema.Number),
  cache_read: Schema.optionalKey(Schema.Number),
  cache_write: Schema.optionalKey(Schema.Number),
});

const modelsDevModelSchema = Schema.Struct({
  id: Schema.optionalKey(Schema.String),
  cost: Schema.optionalKey(modelsDevCostSchema),
});

const modelsDevProviderSchema = Schema.Struct({
  id: Schema.optionalKey(Schema.String),
  models: Schema.optionalKey(Schema.Record(Schema.String, modelsDevModelSchema)),
});

const modelsDevCatalogueSchema = Schema.Record(Schema.String, modelsDevProviderSchema);

export type NormalizedAiUsage = {
  inputTokens?: number;
  outputTokens?: number;
  reasoningTokens?: number;
  cachedInputTokens?: number;
  cacheWriteTokens?: number;
  totalTokens?: number;
};

type ModelPriceRecord = typeof schema.modelPriceRecords.$inferSelect;

export function estimateAssistantRunCostMicros(
  database: StoreExecutor,
  provider: LlmProvider,
  usage: NormalizedAiUsage | undefined,
) {
  if (!usage) return null;
  const price = findModelPrice(database, provider);
  return price ? calculateCostMicros(usage, price) : null;
}

export type ModelPricingDatabaseRunner = <T>(
  operation: (database: StoreDatabase) => T,
) => Promise<T>;

export async function refreshModelsDevPricesWithDatabase(
  withDatabase: ModelPricingDatabaseRunner,
  options?: { signal?: AbortSignal },
) {
  return Effect.runPromise(refreshModelsDevPricesEffect(withDatabase), {
    signal: options?.signal,
  });
}

function refreshModelsDevPricesEffect(withDatabase: ModelPricingDatabaseRunner) {
  return Effect.gen(function* () {
    const shouldRefresh = yield* Effect.tryPromise({
      try: () =>
        withDatabase((database) => {
          if (!shouldRefreshModelPrices(database)) {
            database.transaction((tx) => backfillAssistantExecutionRunCosts(tx));
            return false;
          }
          return true;
        }),
      catch: (error) => error,
    });
    if (!shouldRefresh) {
      return { refreshed: false, recordCount: 0, reason: 'fresh_cache' as const };
    }

    const fetchedAt = new Date().toISOString();
    const records = normalizeModelsDevPriceRecords(
      yield* fetchModelsDevCatalogueEffect(),
      fetchedAt,
    );
    yield* Effect.tryPromise({
      try: () =>
        withDatabase((database) => {
          database.transaction((tx) => {
            upsertModelPriceRecords(tx, records);
            backfillAssistantExecutionRunCosts(tx);
          });
        }),
      catch: (error) => error,
    });
    return { refreshed: true, recordCount: records.length, reason: 'updated' as const };
  });
}

export function modelPriceRefreshIntervalMs() {
  return MODEL_PRICE_REFRESH_INTERVAL_MS;
}

function shouldRefreshModelPrices(database: StoreExecutor) {
  const latest = database
    .select({ fetchedAt: schema.modelPriceRecords.fetchedAt })
    .from(schema.modelPriceRecords)
    .orderBy(desc(schema.modelPriceRecords.fetchedAt))
    .limit(1)
    .get();
  if (!latest?.fetchedAt) return true;
  const fetchedAt = new Date(latest.fetchedAt).getTime();
  return !Number.isFinite(fetchedAt) || Date.now() - fetchedAt >= MODEL_PRICE_STALE_MS;
}

function fetchModelsDevCatalogueEffect() {
  return withTimeoutAbortSignalEffect(MODELS_DEV_TIMEOUT_MS, [], (timeoutSignal) =>
    Effect.gen(function* () {
      const response = yield* Effect.tryPromise({
        try: (effectSignal) =>
          fetch(MODELS_DEV_URL, {
            signal: AbortSignal.any([timeoutSignal, effectSignal]),
          }),
        catch: (error) => modelsDevFetchError(error),
      });
      if (!response.ok) {
        return yield* Effect.fail(new Error(`models.dev 返回 ${response.status}`));
      }
      return yield* Effect.tryPromise({
        try: () => response.json(),
        catch: (error) => error,
      }).pipe(
        Effect.flatMap(Schema.decodeUnknownEffect(modelsDevCatalogueSchema)),
        Effect.mapError(modelsDevResponseDecodeError),
      );
    }),
  );
}

function modelsDevFetchError(error: unknown) {
  if (error instanceof Error && error.name === 'AbortError') {
    return new Error('models.dev 请求超时', {
      cause: error,
    });
  }
  return new Error(`models.dev 请求失败：${errorMessage(error)}`, { cause: error });
}

function modelsDevResponseDecodeError(error: unknown) {
  return new Error(`models.dev 响应解析失败：${errorMessage(error)}`, { cause: error });
}

function normalizeModelsDevPriceRecords(
  catalogue: (typeof modelsDevCatalogueSchema)['Type'],
  fetchedAt: string,
): ModelPriceRecord[] {
  const records: ModelPriceRecord[] = [];
  for (const [providerKey, provider] of Object.entries(catalogue)) {
    const providerId = trimmedStringField(provider.id) || providerKey;
    for (const [modelKey, model] of Object.entries(provider.models || {})) {
      const cost = model.cost || {};
      const inputCostPerMillion = finiteNumberField(cost.input);
      const outputCostPerMillion = finiteNumberField(cost.output);
      const cacheReadCostPerMillion = finiteNumberField(cost.cache_read);
      const cacheWriteCostPerMillion = finiteNumberField(cost.cache_write);
      if (
        inputCostPerMillion === undefined &&
        outputCostPerMillion === undefined &&
        cacheReadCostPerMillion === undefined &&
        cacheWriteCostPerMillion === undefined
      ) {
        continue;
      }
      const modelId = trimmedStringField(model.id) || modelKey;
      records.push({
        id: modelPriceRecordId(providerId, modelId),
        providerId,
        modelId,
        inputCostPerMillion: inputCostPerMillion ?? null,
        outputCostPerMillion: outputCostPerMillion ?? null,
        cacheReadCostPerMillion: cacheReadCostPerMillion ?? null,
        cacheWriteCostPerMillion: cacheWriteCostPerMillion ?? null,
        currency: 'USD',
        source: 'models.dev',
        fetchedAt,
        updatedAt: fetchedAt,
      });
    }
  }
  return records;
}

function upsertModelPriceRecords(database: StoreExecutor, records: ModelPriceRecord[]) {
  if (records.length === 0) return;
  const value = (field: keyof ModelPriceRecord) => sql.placeholder(field).getSQL();
  const upsert = database
    .insert(schema.modelPriceRecords)
    .values({
      id: value('id'),
      providerId: value('providerId'),
      modelId: value('modelId'),
      inputCostPerMillion: value('inputCostPerMillion'),
      outputCostPerMillion: value('outputCostPerMillion'),
      cacheReadCostPerMillion: value('cacheReadCostPerMillion'),
      cacheWriteCostPerMillion: value('cacheWriteCostPerMillion'),
      currency: value('currency'),
      source: value('source'),
      fetchedAt: value('fetchedAt'),
      updatedAt: value('updatedAt'),
    })
    .onConflictDoUpdate({
      target: schema.modelPriceRecords.id,
      set: {
        inputCostPerMillion: sql`excluded.input_cost_per_million`,
        outputCostPerMillion: sql`excluded.output_cost_per_million`,
        cacheReadCostPerMillion: sql`excluded.cache_read_cost_per_million`,
        cacheWriteCostPerMillion: sql`excluded.cache_write_cost_per_million`,
        currency: sql`excluded.currency`,
        source: sql`excluded.source`,
        fetchedAt: sql`excluded.fetched_at`,
        updatedAt: sql`excluded.updated_at`,
      },
    })
    .prepare();
  for (const record of records) upsert.run(record);
}

function backfillAssistantExecutionRunCosts(database: StoreExecutor) {
  const runs = database
    .select({
      id: schema.assistantExecutionRuns.id,
      providerId: schema.assistantExecutionRuns.providerId,
      providerName: schema.assistantExecutionRuns.providerName,
      modelName: schema.assistantExecutionRuns.modelName,
      inputTokens: schema.assistantExecutionRuns.inputTokens,
      outputTokens: schema.assistantExecutionRuns.outputTokens,
      cachedInputTokens: schema.assistantExecutionRuns.cachedInputTokens,
      cacheWriteTokens: schema.assistantExecutionRuns.cacheWriteTokens,
    })
    .from(schema.assistantExecutionRuns)
    .where(
      and(
        isNull(schema.assistantExecutionRuns.estimatedCostMicros),
        isNotNull(schema.assistantExecutionRuns.inputTokens),
        isNotNull(schema.assistantExecutionRuns.outputTokens),
      ),
    )
    .all();
  if (runs.length === 0) return;

  const providersById = new Map(
    database
      .select()
      .from(schema.providers)
      .all()
      .map((provider) => [provider.id, provider]),
  );
  const pricesByIdentity = new Map(
    database
      .select()
      .from(schema.modelPriceRecords)
      .all()
      .map((price) => [modelPriceIdentity(price.providerId, price.modelId), price]),
  );
  const updateCost = database
    .update(schema.assistantExecutionRuns)
    .set({
      estimatedCostMicros: sql.placeholder('costMicros').getSQL(),
      currency: sql.placeholder('currency').getSQL(),
    })
    .where(eq(schema.assistantExecutionRuns.id, sql.placeholder('id')))
    .prepare();
  for (const run of runs) {
    const provider = providersById.get(run.providerId);
    const price = findModelPriceInIndex(pricesByIdentity, {
      id: run.providerId,
      name: run.providerName,
      type: (provider?.type || 'openai-chat') as LlmProvider['type'],
      presetId: provider?.presetId as LlmProvider['presetId'],
      baseUrl: provider?.baseUrl || '',
      apiKey: '',
      modelName: run.modelName,
      createdAt: '',
      updatedAt: '',
    });
    if (!price) continue;
    const costMicros = calculateCostMicros(
      {
        inputTokens: run.inputTokens ?? undefined,
        outputTokens: run.outputTokens ?? undefined,
        cachedInputTokens: run.cachedInputTokens ?? undefined,
        cacheWriteTokens: run.cacheWriteTokens ?? undefined,
      },
      price,
    );
    updateCost.run({ id: run.id, costMicros, currency: price.currency });
  }
}

function findModelPrice(database: StoreExecutor, provider: LlmProvider) {
  const providerIds = providerPriceAliases(provider);
  const modelIds = modelPriceAliases(provider.modelName);
  for (const providerId of providerIds) {
    for (const modelId of modelIds) {
      const record = database
        .select()
        .from(schema.modelPriceRecords)
        .where(
          and(
            eq(schema.modelPriceRecords.providerId, providerId),
            eq(schema.modelPriceRecords.modelId, modelId),
          ),
        )
        .limit(1)
        .get();
      if (record) return record;
    }
  }
  return null;
}

function findModelPriceInIndex(
  pricesByIdentity: Map<string, ModelPriceRecord>,
  provider: LlmProvider,
) {
  const providerIds = providerPriceAliases(provider);
  const modelIds = modelPriceAliases(provider.modelName);
  for (const providerId of providerIds) {
    for (const modelId of modelIds) {
      const record = pricesByIdentity.get(modelPriceIdentity(providerId, modelId));
      if (record) return record;
    }
  }
  return null;
}

function calculateCostMicros(
  usage: NormalizedAiUsage,
  price: Pick<
    ModelPriceRecord,
    | 'inputCostPerMillion'
    | 'outputCostPerMillion'
    | 'cacheReadCostPerMillion'
    | 'cacheWriteCostPerMillion'
  >,
) {
  const inputTokens = usage.inputTokens || 0;
  const cachedInputTokens = Math.min(usage.cachedInputTokens || 0, inputTokens);
  const cacheWriteTokens = usage.cacheWriteTokens || 0;
  const billableInputTokens = Math.max(0, inputTokens - cachedInputTokens);
  const outputTokens = usage.outputTokens || 0;
  const input = billableInputTokens * (price.inputCostPerMillion || 0);
  const cacheRead =
    cachedInputTokens * (price.cacheReadCostPerMillion ?? price.inputCostPerMillion ?? 0);
  const cacheWrite =
    cacheWriteTokens * (price.cacheWriteCostPerMillion ?? price.inputCostPerMillion ?? 0);
  const output = outputTokens * (price.outputCostPerMillion || 0);
  return Math.round(input + cacheRead + cacheWrite + output);
}

function providerPriceAliases(provider: LlmProvider) {
  if (isChatGptOAuthProvider(provider)) return [];
  return uniqueTrimmedStrings([
    providerIdFromBaseUrl(provider.baseUrl),
    providerPresets.find((preset) => preset.id === provider.presetId)?.modelsDevId,
    provider.name.toLowerCase().replace(/\s+/g, '-'),
  ]);
}

function providerIdFromBaseUrl(baseUrl: string) {
  let host = '';
  try {
    host = new URL(baseUrl).host.toLowerCase();
  } catch {
    return '';
  }
  if (host === 'token-plan-cn.xiaomimimo.com') return 'xiaomi-token-plan-cn';
  if (host === 'token-plan-ams.xiaomimimo.com') return 'xiaomi-token-plan-ams';
  if (host === 'token-plan-sgp.xiaomimimo.com') return 'xiaomi-token-plan-sgp';
  if (host === 'api.xiaomimimo.com') return 'xiaomi';
  if (host === 'api.openai.com') return 'openai';
  if (host === 'api.anthropic.com') return 'anthropic';
  if (host === 'generativelanguage.googleapis.com') return 'google';
  if (host === 'api.deepseek.com') return 'deepseek';
  if (host === 'ai-gateway.vercel.sh') return 'vercel';
  return host.replace(/^api\./, '').split('.')[0] || '';
}

function modelPriceAliases(modelName: string) {
  return uniqueTrimmedStrings([modelName, `xiaomi/${modelName}`]);
}

function modelPriceRecordId(providerId: string, modelId: string) {
  return `${providerId}:${modelId}`;
}

function modelPriceIdentity(providerId: string, modelId: string) {
  return `${providerId}\u0000${modelId}`;
}
