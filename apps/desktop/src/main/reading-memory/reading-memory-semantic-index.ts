import type {
  ReadingEvidenceProjectionStatus,
  ReadingEvidenceScope,
  ReadingMemoryEvidenceSearchResult,
  ReadingMemorySemanticStatus,
} from '@yomitomo/shared';
import { Effect, Exit, Fiber, Scope } from 'effect';
import {
  createReadingMemoryEmbeddingService,
  type ReadingMemoryEmbeddingService,
  type ReadingMemoryModelInstallation,
} from './reading-memory-embedding-service';
import {
  maximumReadingMemoryEmbeddingTextBytes,
  type ReadingMemoryEmbeddingPurpose,
} from './reading-memory-embedding-worker-protocol';
import { readReadingEvidenceProjectionStatus } from './reading-memory-evidence-search';
import { resetReadingEvidenceProjection } from './reading-memory-evidence-store';
import type { ReadingMemoryModelLifecycle } from './reading-memory-model-lifecycle';
import { readingMemoryModelVectorDimension } from './reading-memory-model-manifest';
import { searchReadingMemoryEvidence } from './reading-memory-semantic-search';
import type {
  ReadingMemoryDatabase,
  ReadingMemorySqliteExecutor,
} from './reading-memory-store-types';
import {
  activateReadingMemoryModelVersion,
  deleteReadingMemoryModelVectors,
  readActiveReadingMemoryModelVersion,
  readMissingReadingMemoryVectors,
  readReadingMemoryVectorCoverage,
  writeReadingMemoryVectors,
} from './reading-memory-vector-store';

const libraryScope: ReadingEvidenceScope = { kind: 'library' };
const backgroundBatchSize = 4;
const staleBatchDelayMs = 5_000;
const retryDelayMs = 30_000;

type EmbeddingSlot = {
  installation: ReadingMemoryModelInstallation;
  service: ReadingMemoryEmbeddingService;
};

type SemanticIndexOptions = {
  modelLifecycle: ReadingMemoryModelLifecycle;
  previousModelLifecycle?: ReadingMemoryModelLifecycle;
  withDatabase: ReadingMemoryDatabase;
  createEmbedding?: typeof createReadingMemoryEmbeddingService;
  logInfo?: (event: string, data?: Record<string, unknown>) => void;
  logError?: (event: string, error: unknown, data?: Record<string, unknown>) => void;
};

export type ReadingMemorySemanticIndex = {
  reconcile(reason?: string): Promise<void>;
  search(
    input: { query: string; scope: ReadingEvidenceScope; limit?: number },
    options?: { signal?: AbortSignal },
  ): Promise<ReadingMemoryEvidenceSearchResult>;
  getQueryModelVersion(): Promise<string | null>;
  getStatus(scope?: ReadingEvidenceScope): Promise<{
    projection: ReadingEvidenceProjectionStatus;
    semantic: ReadingMemorySemanticStatus;
  }>;
  notifyEvidenceChanged(): void;
  pauseIndexing(): Promise<void>;
  resumeIndexing(): void;
  rebuild(): Promise<void>;
  suspend(): Promise<void>;
  resume(): Promise<void>;
  dispose(): Promise<void>;
};

export function createReadingMemorySemanticIndex(
  options: SemanticIndexOptions,
): ReadingMemorySemanticIndex {
  const createEmbedding = options.createEmbedding ?? createReadingMemoryEmbeddingService;
  const embeddingServices = new Map<string, EmbeddingSlot>();
  const queries = new Set<AbortController>();
  const fiberScope = Scope.makeUnsafe();
  let mode: 'running' | 'suspended' | 'disposed' = 'running';
  let indexingPaused = false;
  let indexingFailed = false;
  let scheduled: Fiber.Fiber<void> | null = null;
  let background: Fiber.Fiber<void> | null = null;
  let queryTail = Promise.resolve();
  let maintenance: Promise<void> | null = null;
  let disposePromise: Promise<void> | null = null;
  // Keyset cursor over evidence ids, so each batch does not rescan already indexed rows.
  let indexCursor = { generation: -1, afterId: '' };
  let evidenceRevision = 0;

  const selectModel = (executor: ReadingMemorySqliteExecutor) => {
    const target = installedModel(options.modelLifecycle);
    const previous = installedModel(options.previousModelLifecycle);
    const activeVersion = readActiveReadingMemoryModelVersion(executor);
    return [target, previous].find((model) => model?.internalId === activeVersion) ?? target;
  };

  const readSemanticStatus = (
    executor: ReadingMemorySqliteExecutor,
    scope: ReadingEvidenceScope,
    projection: ReadingEvidenceProjectionStatus,
  ): ReadingMemorySemanticStatus => {
    const model = options.modelLifecycle.getState();
    const queryModel = selectModel(executor);
    const coverage = readReadingMemoryVectorCoverage(executor, {
      modelVersion: model.internalId,
      dimension:
        model.status === 'available'
          ? model.manifest.vector.dimension
          : readingMemoryModelVectorDimension,
      scope,
    });
    const state = semanticState({
      modelStatus: model.status,
      rebuilding: Boolean(queryModel && queryModel.internalId !== model.internalId),
      complete:
        coverage.indexedEntryCount === coverage.eligibleEntryCount &&
        projection.state === 'available',
      failed: indexingFailed,
    });
    return {
      state,
      modelVersion: model.internalId,
      queryModelVersion: queryModel?.internalId ?? null,
      coverage,
      indexingPaused,
    };
  };

  const interruptBackground = () => {
    if (scheduled) Effect.runFork(Fiber.interrupt(scheduled));
    scheduled = null;
    return background ? Effect.runPromise(Fiber.interrupt(background)) : Promise.resolve();
  };

  const embed = async (
    purpose: ReadingMemoryEmbeddingPurpose,
    installation: ReadingMemoryModelInstallation,
    texts: readonly string[],
    signal: AbortSignal,
  ) => {
    signal.throwIfAborted();
    const key = embeddingSlotKey(installation);
    const activeKeys = new Set<string>([key]);
    const target = installedModel(options.modelLifecycle);
    const previous = installedModel(options.previousModelLifecycle);
    if (target) activeKeys.add(embeddingSlotKey(target));
    if (previous) activeKeys.add(embeddingSlotKey(previous));
    const stale: EmbeddingSlot[] = [];
    for (const [slotKey, slot] of embeddingServices) {
      if (!activeKeys.has(slotKey)) {
        embeddingServices.delete(slotKey);
        stale.push(slot);
      }
    }
    if (stale.length > 0) {
      await Promise.all(stale.map((slot) => slot.service.dispose()));
    }
    signal.throwIfAborted();
    let slot = embeddingServices.get(key);
    if (!slot) {
      slot = { installation, service: createEmbedding(installation) };
      embeddingServices.set(key, slot);
    }
    return slot.service.embed({ purpose, texts: texts.map(embeddingText) }, { signal });
  };

  const retirePreviousModel = async (generation: number, signal: AbortSignal) => {
    const target = installedModel(options.modelLifecycle);
    const previous = installedModel(options.previousModelLifecycle);
    if (!target || !previous || target.internalId === previous.internalId) return;
    const retired: EmbeddingSlot[] = [];
    for (const [slotKey, slot] of embeddingServices) {
      if (slot.installation.internalId === previous.internalId) {
        embeddingServices.delete(slotKey);
        retired.push(slot);
      }
    }
    if (retired.length > 0) {
      await Promise.all(retired.map((slot) => slot.service.dispose()));
    }
    signal.throwIfAborted();
    const deleted = await options.withDatabase((executor, currentGeneration) => {
      signal.throwIfAborted();
      if (
        currentGeneration !== generation ||
        readActiveReadingMemoryModelVersion(executor) !== target.internalId
      )
        return false;
      deleteReadingMemoryModelVectors(executor, previous.internalId);
      return true;
    });
    signal.throwIfAborted();
    if (deleted) await options.previousModelLifecycle?.remove();
  };

  const buildNextBatch = async (signal: AbortSignal): Promise<number | null> => {
    const installation = installedModel(options.modelLifecycle);
    if (!installation) return null;
    const revision = evidenceRevision;
    const model = {
      modelVersion: installation.internalId,
      dimension: installation.manifest.vector.dimension,
    };
    const snapshot = await options.withDatabase((executor, generation) => {
      signal.throwIfAborted();
      const afterId = indexCursor.generation === generation ? indexCursor.afterId : '';
      return {
        afterId,
        generation,
        entries: readMissingReadingMemoryVectors(executor, {
          ...model,
          afterId,
          limit: backgroundBatchSize,
        }),
      };
    });
    signal.throwIfAborted();
    if (snapshot.entries.length === 0 && snapshot.afterId) {
      // Entries projected behind the cursor are only found by a pass from the start.
      indexCursor = { generation: snapshot.generation, afterId: '' };
      return 0;
    }
    if (snapshot.entries.length > 0) {
      const result = await embed(
        'document',
        installation,
        snapshot.entries.map((entry) => entry.searchText),
        signal,
      );
      signal.throwIfAborted();
      if (result.modelVersion !== model.modelVersion || result.dimension !== model.dimension) {
        throw new Error('Reading memory embedding model changed during indexing');
      }
      const written = await options.withDatabase((executor, generation) => {
        signal.throwIfAborted();
        if (generation !== snapshot.generation) return 0;
        return writeReadingMemoryVectors(executor, {
          ...model,
          entries: snapshot.entries,
          vectors: result.vectors,
        });
      });
      options.logInfo?.('reading_memory.semantic_batch_indexed', {
        modelVersion: model.modelVersion,
        requestedCount: snapshot.entries.length,
        writtenCount: written,
      });
      indexingFailed = false;
      if (written === 0) return staleBatchDelayMs;
      indexCursor = {
        generation: snapshot.generation,
        afterId: snapshot.entries[snapshot.entries.length - 1].id,
      };
      return 0;
    }
    const activated = await options.withDatabase((executor, generation) => {
      signal.throwIfAborted();
      return (
        generation === snapshot.generation && activateReadingMemoryModelVersion(executor, model)
      );
    });
    if (activated) await retirePreviousModel(snapshot.generation, signal);
    indexingFailed = false;
    // schedule() ignores notifications while this pass runs, so evidence added after the empty read needs another pass.
    return evidenceRevision === revision ? null : 0;
  };

  const schedule = (delayMs = 0) => {
    if (
      mode !== 'running' ||
      maintenance ||
      indexingPaused ||
      queries.size > 0 ||
      background ||
      scheduled
    ) {
      return;
    }
    let fiber: Fiber.Fiber<void>;
    let nextDelay: number | null = null;
    const pass = Effect.gen(function* () {
      scheduled = null;
      background = fiber;
      nextDelay = yield* Effect.callback<number | null, unknown>((resume, signal) => {
        const settled = buildNextBatch(signal).then(
          (delay) => resume(Effect.succeed(delay)),
          (error: unknown) => resume(Effect.fail(error)),
        );
        // Native exit and database leases must settle before a query or maintenance can proceed.
        return Effect.promise(() => settled);
      }).pipe(
        Effect.catch((error) => {
          indexingFailed = true;
          options.logError?.('reading_memory.semantic_index_failed', error);
          return Effect.succeed(retryDelayMs);
        }),
      );
    }).pipe(
      Effect.ensuring(
        Effect.sync(() => {
          background = null;
          if (nextDelay !== null) schedule(nextDelay);
        }),
      ),
    );
    // A positive delay keeps continuation on the timer turn, matching Node's setTimeout(0).
    fiber = Effect.runSync(
      Effect.forkIn(
        Effect.sleep(Math.max(1, delayMs)).pipe(Effect.flatMap(() => pass)),
        fiberScope,
        {
          startImmediately: true,
        },
      ),
    );
    scheduled = fiber;
  };

  const releaseInference = async () => {
    const services = [...embeddingServices.values()];
    embeddingServices.clear();
    await Promise.all(services.map((slot) => slot.service.dispose()));
  };

  const maintain = (operation: () => Promise<void>): Promise<void> => {
    const waitingForBackground = interruptBackground();
    for (const controller of queries) controller.abort();
    const pending = (maintenance ?? Promise.resolve())
      .catch(() => undefined)
      .then(async () => {
        await Promise.all([releaseInference(), waitingForBackground]);
        await operation();
      })
      .finally(() => {
        if (maintenance !== pending) return;
        maintenance = null;
        schedule();
      });
    maintenance = pending;
    return pending;
  };

  const reconcileModels = async (reason: string) => {
    if (mode === 'disposed') return;
    await Promise.all([
      options.modelLifecycle.reconcile(reason),
      options.previousModelLifecycle?.reconcile(reason),
    ]);
    indexingFailed = false;
    schedule();
  };

  return {
    reconcile: async (reason = 'manual') => {
      await maintain(async () => {});
      await reconcileModels(reason);
    },
    notifyEvidenceChanged: () => {
      evidenceRevision += 1;
      indexCursor = { generation: -1, afterId: '' };
      schedule();
    },
    getQueryModelVersion: () =>
      options.withDatabase((executor) => selectModel(executor)?.internalId ?? null),
    getStatus: (scope = libraryScope) =>
      options.withDatabase((executor) => {
        const projection = readReadingEvidenceProjectionStatus({ executor, scope });
        return { projection, semantic: readSemanticStatus(executor, scope, projection) };
      }),
    search: (input, callOptions = {}) => {
      const controller = new AbortController();
      const signal = callOptions.signal
        ? AbortSignal.any([controller.signal, callOptions.signal])
        : controller.signal;
      queries.add(controller);
      const waitingForBackground = interruptBackground();
      const waitingForMaintenance = maintenance;
      const result = queryTail
        .then(async () => {
          await waitingForMaintenance;
          signal.throwIfAborted();
          if (mode !== 'running') throw new DOMException('Semantic index is stopped', 'AbortError');
          await waitingForBackground;
          signal.throwIfAborted();
          return searchReadingMemoryEvidence({
            ...input,
            withDatabase: options.withDatabase,
            selectModel,
            embedQuery: (installation, text, requestSignal) =>
              embed('query', installation, [text], requestSignal),
            readSemanticStatus,
            logError: options.logError,
            signal,
          });
        })
        .finally(() => {
          queries.delete(controller);
          schedule();
        });
      queryTail = result.then(
        () => undefined,
        () => undefined,
      );
      return result;
    },
    pauseIndexing: async () => {
      indexingPaused = true;
      await interruptBackground();
    },
    resumeIndexing: () => {
      indexingPaused = false;
      schedule();
    },
    rebuild: () =>
      maintain(async () => {
        if (mode === 'disposed') return;
        await options.withDatabase(resetReadingEvidenceProjection);
        indexingFailed = false;
      }),
    suspend: () =>
      maintain(async () => {
        if (mode !== 'disposed') mode = 'suspended';
      }),
    resume: async () => {
      await maintain(async () => {
        if (mode !== 'disposed') mode = 'running';
      });
      await reconcileModels('resume');
    },
    dispose: () => {
      if (disposePromise) return disposePromise;
      mode = 'disposed';
      options.modelLifecycle.dispose();
      options.previousModelLifecycle?.dispose();
      disposePromise = maintain(async () => {
        await Effect.runPromise(Scope.close(fiberScope, Exit.void));
      });
      return disposePromise;
    },
  };
}

function embeddingSlotKey(installation: ReadingMemoryModelInstallation) {
  return `${installation.internalId}\0${installation.directory}`;
}

function installedModel(
  lifecycle?: ReadingMemoryModelLifecycle,
): ReadingMemoryModelInstallation | null {
  const state = lifecycle?.getState();
  return state?.status === 'available' ? state : null;
}

function semanticState(input: {
  modelStatus: ReturnType<ReadingMemoryModelLifecycle['getState']>['status'];
  rebuilding: boolean;
  complete: boolean;
  failed: boolean;
}): ReadingMemorySemanticStatus['state'] {
  if (input.modelStatus === 'not-installed') return 'not_installed';
  if (input.modelStatus !== 'available') return input.modelStatus;
  if (input.failed) return 'failed';
  if (input.rebuilding) return 'rebuilding';
  return input.complete ? 'available' : 'building';
}

function embeddingText(text: string): string {
  let length = 0;
  let byteLength = 0;
  for (const character of text) {
    byteLength += Buffer.byteLength(character, 'utf8');
    if (byteLength > maximumReadingMemoryEmbeddingTextBytes) break;
    length += character.length;
  }
  return text.slice(0, length);
}
