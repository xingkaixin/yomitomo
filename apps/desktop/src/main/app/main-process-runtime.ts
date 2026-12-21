import { performance } from 'node:perf_hooks';
import { Effect, Exit, Fiber, Scope } from 'effect';
import { recurringTaskEffect } from './recurring-task';
import type { FeedStateChangedEvent, ReadingMemoryUsageKey } from '@yomitomo/shared';
import { isAppLockSettingsLocked } from '../../app-store';
import type { WeReadState } from '../../ipc-contract';
import { readingMemoryEnabled } from '../../reading-memory-release';
import { modelPriceRefreshIntervalMs } from '../providers/model-pricing-repository';
import {
  createDesktopTelemetryControllerForEnvironment,
  type DesktopTelemetryController,
} from '../telemetry/desktop-telemetry';
import { syncWeReadLibrary } from '../weread/weread-sync';
import { withDatabaseLease } from '../store/store-db';
import {
  startReadingMemoryEvidenceProjectionWorker,
  type ReadingMemoryEvidenceProjectionWorker,
} from '../reading-memory/reading-memory-evidence-projection-worker';
import type { ReadingMemoryControls } from '../reading-memory/reading-memory-controls';

const DEFAULT_APP_UPDATE_CHECK_INTERVAL_MS = 24 * 60 * 60 * 1000;

const defaultTiming = {
  modelPriceStartupDelayMs: 5_000,
  modelPriceIntervalMs: modelPriceRefreshIntervalMs(),
  appUpdateStartupDelayMs: 8_000,
  appUpdateIntervalMs: appUpdateCheckIntervalMs(),
  weReadStartupDelayMs: 5_000,
  weReadIntervalMs: 30 * 60 * 1000,
  feedPollStartupDelayMs: 12_000,
  feedPollIntervalMs: 5 * 60 * 1000,
};

type MainProcessRuntimeTiming = typeof defaultTiming;

type RuntimePersistenceModules = {
  feedRepository?: Pick<
    typeof import('../feeds/feed-repository'),
    | 'getFeedSummaryCounts'
    | 'listFeedSubscriptionsForRefresh'
    | 'recordFeedFetchError'
    | 'recordFeedFetchNotModified'
    | 'recordFeedFetchSuccess'
  >;
  storeModelPricing: Pick<typeof import('../store/store-model-pricing'), 'refreshModelPrices'>;
  storeSettings?: Pick<typeof import('../store/store-settings'), 'readAppLockSettings'>;
  weReadRepository: Pick<
    typeof import('../weread/weread-repository'),
    | 'readStoredWeReadApiKey'
    | 'readWeReadApiKeyRef'
    | 'readWeReadSettings'
    | 'saveWeReadLibrarySnapshot'
  >;
};

type MainProcessRuntimeDependencies = {
  getPersistenceModules: () => Promise<RuntimePersistenceModules>;
  getAppUpdaterModule: () => Promise<Pick<typeof import('./app-updater'), 'checkForAppUpdates'>>;
  getAppVersion: () => string;
  isAppLocked?: () => boolean;
  sendFeedStateUpdated?: (event: FeedStateChangedEvent) => void;
  sendWeReadStateUpdated: (state: WeReadState) => void;
  elapsedMs: (startedAt: number) => number;
  logInfo: (event: string, data?: Record<string, unknown>) => void;
  logError: (event: string, error: unknown, data?: Record<string, unknown>) => void;
  timing?: Partial<MainProcessRuntimeTiming>;
  createTelemetryController?: typeof createDesktopTelemetryControllerForEnvironment;
  syncWeRead?: typeof syncWeReadLibrary;
  startEvidenceProjectionWorker?: typeof startReadingMemoryEvidenceProjectionWorker;
  readingMemoryControls: Pick<
    ReadingMemoryControls,
    | 'reconcile'
    | 'notifyEvidenceChanged'
    | 'suspendForAppUpdate'
    | 'resumeAfterAppUpdateFailure'
    | 'dispose'
  >;
};

export type MainProcessRuntime = {
  configureWeReadAutoSync: (reason: string) => void;
  onDatabaseRestored: () => void;
  checkTelemetryFocus: () => void;
  checkTelemetrySettings: () => void;
  recordReadingMemoryUsage: (key: ReadingMemoryUsageKey) => void;
  requestReadingMemoryProjectionRebuild: () => void;
  suspendForAppUpdate: () => Promise<void>;
  resumeAfterAppUpdateFailure: () => Promise<void>;
  dispose: () => Promise<void>;
};

export function startMainProcessRuntime(
  dependencies: MainProcessRuntimeDependencies,
): MainProcessRuntime {
  const timing = { ...defaultTiming, ...dependencies.timing };
  const scope = Scope.makeUnsafe('parallel');
  const createTelemetryController =
    dependencies.createTelemetryController ?? createDesktopTelemetryControllerForEnvironment;
  const syncWeRead = dependencies.syncWeRead ?? syncWeReadLibrary;
  const evidenceProjectionWorker: ReadingMemoryEvidenceProjectionWorker | null =
    readingMemoryEnabled
      ? (dependencies.startEvidenceProjectionWorker ?? startReadingMemoryEvidenceProjectionWorker)({
          onEvidenceChanged: () => dependencies.readingMemoryControls.notifyEvidenceChanged(),
        })
      : null;
  let disposePromise: Promise<void> | null = null;
  let weReadConfigurationToken = 0;
  let weReadFiber: Fiber.Fiber<void> | null = null;
  let telemetryController: DesktopTelemetryController | null = createTelemetryController({
    getAppVersion: dependencies.getAppVersion,
    logInfo: dependencies.logInfo,
    logError: dependencies.logError,
  });

  const refreshModelPrices = (reason: string, signal: AbortSignal) => {
    if (disposePromise || signal.aborted) return;
    const startedAt = performance.now();
    return dependencies
      .getPersistenceModules()
      .then((modules) => modules.storeModelPricing.refreshModelPrices({ signal }))
      .then((result) => {
        if (disposePromise || signal.aborted) return;
        dependencies.logInfo('model_pricing.refresh', {
          reason,
          refreshed: result.refreshed,
          recordCount: result.recordCount,
          resultReason: result.reason,
          durationMs: dependencies.elapsedMs(startedAt),
        });
      })
      .catch((error) => {
        if (!disposePromise && !signal.aborted)
          dependencies.logError('model_pricing.refresh_failed', error, { reason });
      });
  };

  const checkForAppUpdates = (reason: string, signal: AbortSignal) => {
    if (disposePromise || signal.aborted) return;
    return dependencies
      .getAppUpdaterModule()
      .then((module) => module.checkForAppUpdates('auto'))
      .then((state) => {
        if (!disposePromise && !signal.aborted)
          dependencies.logInfo('updater.auto_check', { reason, status: state.status });
      })
      .catch((error) => {
        if (!disposePromise && !signal.aborted)
          dependencies.logError('updater.auto_check_failed', error, { reason });
      });
  };

  const stopWeReadSchedule = () => {
    if (weReadFiber) Effect.runFork(Fiber.interrupt(weReadFiber));
    weReadFiber = null;
  };

  const runWeReadAutoSync = async (reason: string, signal: AbortSignal) => {
    if (disposePromise || signal.aborted) return;
    const startedAt = performance.now();
    try {
      const modules = await dependencies.getPersistenceModules();
      const settings = await withDatabaseLease(() => modules.weReadRepository.readWeReadSettings());
      if (disposePromise || signal.aborted) return;
      if (!settings.configured || settings.syncMode !== 'auto') {
        dependencies.logInfo('weread.auto_sync.skipped', {
          reason,
          configured: settings.configured,
          syncMode: settings.syncMode ?? 'manual',
          skippedReason: 'disabled',
        });
        return;
      }

      // A run from a replaced schedule may still be in flight; the sync queue runs this one
      // after it, so a changed key is synced now instead of at the next interval.
      const result = await syncWeRead({
        persistence: modules.weReadRepository,
        reason: `auto:${reason}`,
        signal,
        logInfo: dependencies.logInfo,
        logError: dependencies.logError,
        elapsedMs: dependencies.elapsedMs,
      });
      if (disposePromise || signal.aborted || !result) return;
      dependencies.sendWeReadStateUpdated(result);
      dependencies.logInfo('weread.auto_sync.complete', {
        reason,
        bookCount: result.books.length,
        durationMs: dependencies.elapsedMs(startedAt),
      });
    } catch (error) {
      if (!disposePromise && !signal.aborted) {
        dependencies.logError('weread.auto_sync.failed', error, {
          reason,
          durationMs: dependencies.elapsedMs(startedAt),
        });
      }
    }
  };

  const configureWeReadAutoSync = (reason: string) => {
    if (disposePromise) return;
    const token = ++weReadConfigurationToken;
    stopWeReadSchedule();
    void withDatabaseLease(async () => {
      const modules = await dependencies.getPersistenceModules();
      return modules.weReadRepository.readWeReadSettings();
    })
      .then((settings) => {
        if (disposePromise || token !== weReadConfigurationToken) return;
        if (!settings.configured || settings.syncMode !== 'auto') {
          dependencies.logInfo('weread.auto_sync.disabled', {
            reason,
            configured: settings.configured,
            syncMode: settings.syncMode ?? 'manual',
          });
          return;
        }

        weReadFiber = scheduleRecurringTask(scope, {
          startupDelayMs: timing.weReadStartupDelayMs,
          intervalMs: timing.weReadIntervalMs,
          run: runWeReadAutoSync,
        });
        dependencies.logInfo('weread.auto_sync.scheduled', {
          reason,
          startupDelayMs: timing.weReadStartupDelayMs,
          intervalMs: timing.weReadIntervalMs,
        });
      })
      .catch((error) => {
        if (!disposePromise)
          dependencies.logError('weread.auto_sync.configure_failed', error, { reason });
      });
  };

  const reconcileReadingMemorySemanticIndex = (reason: string) => {
    if (disposePromise || !readingMemoryEnabled) return;
    void dependencies.readingMemoryControls.reconcile(reason).catch((error) => {
      if (!disposePromise) {
        dependencies.logError('reading_memory.semantic_reconcile_request_failed', error, {
          reason,
        });
      }
    });
  };

  const pollDueFeeds = async (reason: string, signal: AbortSignal) => {
    if (disposePromise || signal.aborted || dependencies.isAppLocked?.()) return;
    try {
      const modules = await dependencies.getPersistenceModules();
      if (
        !modules.feedRepository ||
        disposePromise ||
        signal.aborted ||
        dependencies.isAppLocked?.()
      ) {
        return;
      }
      const { locked, hasSubscriptions } = await withDatabaseLease(async () => {
        const appLockLocked = modules.storeSettings
          ? isAppLockSettingsLocked(modules.storeSettings.readAppLockSettings())
          : false;
        if (appLockLocked) return { locked: true, hasSubscriptions: false };
        const subscriptions = modules.feedRepository!.listFeedSubscriptionsForRefresh();
        return { locked: false, hasSubscriptions: subscriptions.length > 0 };
      });
      if (locked || !hasSubscriptions || disposePromise || signal.aborted) return;

      const { refreshFeedSubscriptions } = await import('../feeds/feed-sync');
      if (disposePromise || signal.aborted || dependencies.isAppLocked?.()) return;
      const result = await refreshFeedSubscriptions({
        persistence: modules.feedRepository,
        onlyDue: true,
        signal,
      });
      if (disposePromise || signal.aborted) return;
      if (result.newEntryCount > 0 || result.refreshedCount > 0) {
        const counts = await withDatabaseLease(async () =>
          modules.feedRepository!.getFeedSummaryCounts(),
        );
        dependencies.sendFeedStateUpdated?.({ counts });
        dependencies.logInfo('feed.background_poll', {
          reason,
          refreshedCount: result.refreshedCount,
          newEntryCount: result.newEntryCount,
          skippedCount: result.skippedCount,
          errorCount: result.errors.length,
        });
      }
    } catch (error) {
      if (!disposePromise && !signal.aborted) {
        dependencies.logError('feed.background_poll_failed', error, { reason });
      }
    }
  };

  scheduleRecurringTask(scope, {
    startupDelayMs: timing.modelPriceStartupDelayMs,
    intervalMs: timing.modelPriceIntervalMs,
    run: refreshModelPrices,
  });
  scheduleRecurringTask(scope, {
    startupDelayMs: timing.appUpdateStartupDelayMs,
    intervalMs: timing.appUpdateIntervalMs,
    run: checkForAppUpdates,
  });
  scheduleRecurringTask(scope, {
    startupDelayMs: timing.feedPollStartupDelayMs,
    intervalMs: timing.feedPollIntervalMs,
    run: pollDueFeeds,
  });
  reconcileReadingMemorySemanticIndex('startup');
  configureWeReadAutoSync('startup');

  return {
    configureWeReadAutoSync,
    onDatabaseRestored: () => {
      if (disposePromise) return;
      telemetryController?.check('manual');
      configureWeReadAutoSync('database-restored');
      evidenceProjectionWorker?.requestRun('database_restored');
      reconcileReadingMemorySemanticIndex('database-restored');
    },
    checkTelemetryFocus: () => {
      if (!disposePromise) telemetryController?.check('focus');
    },
    checkTelemetrySettings: () => {
      if (!disposePromise) telemetryController?.check('manual');
    },
    recordReadingMemoryUsage: (key) => {
      if (!disposePromise && readingMemoryEnabled)
        telemetryController?.recordReadingMemoryUsage(key);
    },
    requestReadingMemoryProjectionRebuild: () => {
      if (!disposePromise) evidenceProjectionWorker?.requestRun('manual');
    },
    suspendForAppUpdate: () => {
      if (disposePromise) return disposePromise;
      return dependencies.readingMemoryControls.suspendForAppUpdate();
    },
    resumeAfterAppUpdateFailure: () => {
      if (disposePromise) return disposePromise;
      return dependencies.readingMemoryControls.resumeAfterAppUpdateFailure();
    },
    dispose: () => {
      if (disposePromise) return disposePromise;
      disposePromise = Promise.all([
        Effect.runPromise(Scope.close(scope, Exit.void)),
        dependencies.readingMemoryControls.dispose(),
        evidenceProjectionWorker?.dispose(),
      ]).then(() => undefined);
      weReadConfigurationToken += 1;
      weReadFiber = null;
      telemetryController?.dispose();
      telemetryController = null;
      return disposePromise;
    },
  };
}

function scheduleRecurringTask(
  scope: Scope.Scope,
  input: {
    startupDelayMs: number;
    intervalMs: number;
    run: (reason: 'startup' | 'interval', signal: AbortSignal) => void | Promise<void>;
  },
) {
  return Effect.runSync(
    Effect.forkIn(
      recurringTaskEffect({
        ...input,
        // Network-bound tasks take short database leases internally, so shutdown can interrupt them.
        run: (reason) =>
          Effect.tryPromise({
            try: (signal) => Promise.resolve(input.run(reason, signal)),
            catch: () => undefined,
          }).pipe(Effect.ignore),
      }),
      scope,
      { startImmediately: true },
    ),
  );
}

function appUpdateCheckIntervalMs() {
  const raw = Number(process.env.YOMITOMO_UPDATE_CHECK_MS);
  return Number.isFinite(raw) && raw > 0 ? raw : DEFAULT_APP_UPDATE_CHECK_INTERVAL_MS;
}
