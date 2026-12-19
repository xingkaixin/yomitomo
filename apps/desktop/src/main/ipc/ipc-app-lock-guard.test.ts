import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { AppSettingsPatch, DesktopStore } from '@yomitomo/shared';
import { desktopIpcErrorCodes, type DesktopIpcInvokeEnvelope } from '../../ipc-errors';
import { resetAppLockPinAttempts } from '../app-lock/app-lock-attempt-policy';
import { registerAppLockIpc } from './ipc-app-lock';
import { registerStoreDataIpc } from './ipc-store-data';
import { configureDesktopIpcAppLockGuardContext, handleDesktopIpc } from './ipc';
import { normalizeAppSettings } from '../../settings/app-settings-normalization';

const ipcState = vi.hoisted(() => ({
  handlers: new Map<string, (...args: unknown[]) => unknown>(),
  hasAppLockPin: vi.fn(),
  saveAppLockPin: vi.fn(),
  verifyAppLockPin: vi.fn(),
}));

vi.mock('electron', () => ({
  ipcMain: {
    handle: vi.fn((channel: string, handler: (...args: unknown[]) => unknown) => {
      ipcState.handlers.set(channel, handler);
    }),
  },
}));

vi.mock('../app-lock/app-lock-secrets', () => ({
  deleteAppLockPin: vi.fn(),
  hasAppLockPin: ipcState.hasAppLockPin,
  saveAppLockPin: ipcState.saveAppLockPin,
  verifyAppLockPin: ipcState.verifyAppLockPin,
}));

vi.mock('../agents/agent-runtime-trace-log', () => ({
  clearAgentRuntimeTraces: vi.fn(),
  getAgentRuntimeTracePath: vi.fn(() => '/tmp/yomitomo-agent-trace.jsonl'),
  readAgentRuntimeTraces: vi.fn(),
}));

vi.mock('../app/logger', () => ({
  clearLogFile: vi.fn(),
  getLogPath: vi.fn(() => '/tmp/yomitomo-agent.log'),
  pruneLogFile: vi.fn(),
  readLogFile: vi.fn(() => 'log'),
}));

beforeEach(() => {
  vi.clearAllMocks();
  ipcState.handlers.clear();
  ipcState.hasAppLockPin.mockResolvedValue(true);
  ipcState.verifyAppLockPin.mockResolvedValue(false);
  resetAppLockPinAttempts();
  configureDesktopIpcAppLockGuardContext(null);
});

afterEach(() => {
  configureDesktopIpcAppLockGuardContext(null);
});

describe('app lock IPC guard', () => {
  it('rejects sensitive IPC while app lock is locked', async () => {
    const storeModule = createStoreModule(lockedStore());
    const ipcContext = context(storeModule);
    configureDesktopIpcAppLockGuardContext(ipcContext);

    registerStoreDataIpc(ipcContext);
    const protectedHandler = vi.fn();
    handleDesktopIpc('provider:read-api-key', protectedHandler);
    handleDesktopIpc('weread:read-api-key', protectedHandler);
    handleDesktopIpc('log:read', protectedHandler);
    handleDesktopIpc('data:paths', protectedHandler);
    handleDesktopIpc('article:get', protectedHandler);
    handleDesktopIpc('library-collection:create', protectedHandler);

    await expectAppLockRequired('store:get');
    await expectAppLockRequired('provider:read-api-key', 'openai');
    await expectAppLockRequired('weread:read-api-key');
    await expectAppLockRequired('log:read');
    await expectAppLockRequired('data:paths');
    await expectAppLockRequired('article:get', 'article_1');
    await expectAppLockRequired('library-collection:create', { name: '合集' });

    expect(protectedHandler).not.toHaveBeenCalled();
  });

  it('does not let setLocked unlock the app from renderer-controlled input', async () => {
    const storeModule = createStoreModule(lockedStore());
    const ipcContext = context(storeModule);
    configureDesktopIpcAppLockGuardContext(ipcContext);
    registerAppLockIpc(ipcContext);

    await expectAppLockRequired('appLock:setLocked', { locked: false });

    expect(storeModule.saveSettings).not.toHaveBeenCalled();
  });

  it('keeps the app locked when unlock receives a wrong pin', async () => {
    const storeModule = createStoreModule(lockedStore());
    const ipcContext = context(storeModule);
    configureDesktopIpcAppLockGuardContext(ipcContext);
    registerAppLockIpc(ipcContext);

    const envelope = await invokeRegisteredHandler('appLock:unlock', { pin: '0000' });

    expect(envelope).toMatchObject({
      ok: false,
      error: { code: 'APP_LOCK_PIN_INVALID' },
    });
    expect(storeModule.saveSettings).not.toHaveBeenCalled();
    expect(ipcContext.sendFullStoreUpdated).not.toHaveBeenCalled();
  });

  it('shares cooldown state across PIN verification entry points', async () => {
    const storeModule = createStoreModule(lockedStore());
    const ipcContext = context(storeModule);
    registerAppLockIpc(ipcContext);

    let lastVerification: DesktopIpcInvokeEnvelope<unknown> | undefined;
    for (let attempt = 0; attempt < 3; attempt += 1) {
      lastVerification = await invokeRegisteredHandler('appLock:verifyPin', { pin: '0000' });
    }
    const envelope = await invokeRegisteredHandler('appLock:unlock', { pin: '0000' });

    expect(ipcState.verifyAppLockPin).toHaveBeenCalledTimes(3);
    expect(lastVerification).toEqual({
      ok: true,
      value: { ok: false, retryAfterMs: 1_000, status: 'invalid' },
    });
    expect(envelope).toMatchObject({
      ok: false,
      error: {
        code: desktopIpcErrorCodes.appLockRateLimited,
        detail: { retryAfterMs: expect.any(Number) },
      },
    });
  });

  it('returns only the locked renderer store when locking from an unlocked app', async () => {
    const storeModule = createStoreModule(unlockedStoreWithArticle());
    const ipcContext = context(storeModule);
    configureDesktopIpcAppLockGuardContext(ipcContext);
    registerAppLockIpc(ipcContext);

    const envelope = await invokeRegisteredHandler('appLock:setLocked', { locked: true });

    expect(storeModule.saveSettings).toHaveBeenCalledWith({ appLockLocked: true });
    expect(ipcContext.sendFullStoreUpdated).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({
        articles: [],
        settings: expect.objectContaining({ appLockEnabled: true, appLockLocked: true }),
      }),
    );
    expect(envelope).toMatchObject({
      ok: true,
      value: {
        articles: [],
        settings: { appLockEnabled: true, appLockLocked: true },
      },
    });
  });

  it('allows first-time setPin without currentPin when no PIN is configured', async () => {
    let storedPin: string | null = null;
    ipcState.hasAppLockPin.mockImplementation(async () => storedPin !== null);
    ipcState.saveAppLockPin.mockImplementation(async (pin: string) => {
      storedPin = pin;
    });
    const storeModule = createStoreModule(unlockedStoreWithArticle());
    const ipcContext = context(storeModule);
    configureDesktopIpcAppLockGuardContext(ipcContext);
    registerAppLockIpc(ipcContext);

    const envelope = await invokeRegisteredHandler('appLock:setPin', {
      pin: '1234',
      confirmPin: '1234',
    });

    expect(envelope).toMatchObject({
      ok: true,
      value: { configured: true },
    });
    expect(storedPin).toBe('1234');
  });

  it('rejects setPin without currentPin when a PIN exists and prevents disabling app lock', async () => {
    let storedPin = '1234';
    ipcState.hasAppLockPin.mockImplementation(async () => Boolean(storedPin));
    ipcState.saveAppLockPin.mockImplementation(async (pin: string) => {
      storedPin = pin;
    });
    ipcState.verifyAppLockPin.mockImplementation(async (pin: string) => pin === storedPin);
    const storeModule = createStoreModule(unlockedStoreWithArticle());
    const ipcContext = context(storeModule);
    configureDesktopIpcAppLockGuardContext(ipcContext);
    registerAppLockIpc(ipcContext);

    const setPinResult = await invokeRegisteredHandler('appLock:setPin', {
      pin: '0000',
      confirmPin: '0000',
    });
    const disableResult = await invokeRegisteredHandler('appLock:setEnabled', {
      enabled: false,
      pin: '0000',
    });

    expect(setPinResult).toMatchObject({
      ok: false,
      error: { code: desktopIpcErrorCodes.appLockPinInvalid },
    });
    expect(disableResult).toMatchObject({
      ok: false,
      error: { code: desktopIpcErrorCodes.appLockPinInvalid },
    });
    expect(storedPin).toBe('1234');
    expect(storeModule.readAppLockSettings().appLockEnabled).toBe(true);
  });

  it('rejects setPin with wrong currentPin and preserves active cooldown', async () => {
    let storedPin = '1234';
    ipcState.hasAppLockPin.mockImplementation(async () => Boolean(storedPin));
    ipcState.saveAppLockPin.mockImplementation(async (pin: string) => {
      storedPin = pin;
    });
    ipcState.verifyAppLockPin.mockImplementation(async (pin: string) => pin === storedPin);
    const storeModule = createStoreModule(unlockedStoreWithArticle());
    const ipcContext = context(storeModule);
    configureDesktopIpcAppLockGuardContext(ipcContext);
    registerAppLockIpc(ipcContext);

    for (let attempt = 0; attempt < 3; attempt += 1) {
      const failed = await invokeRegisteredHandler('appLock:setPin', {
        currentPin: '9999',
        pin: '0000',
        confirmPin: '0000',
      });
      expect(failed).toMatchObject({
        ok: false,
        error: { code: desktopIpcErrorCodes.appLockPinInvalid },
      });
    }

    const rateLimitedSetPin = await invokeRegisteredHandler('appLock:setPin', {
      currentPin: '1234',
      pin: '0000',
      confirmPin: '0000',
    });
    const rateLimitedVerify = await invokeRegisteredHandler('appLock:verifyPin', { pin: '1234' });

    expect(rateLimitedSetPin).toMatchObject({
      ok: false,
      error: {
        code: desktopIpcErrorCodes.appLockRateLimited,
        detail: { retryAfterMs: expect.any(Number) },
      },
    });
    expect(rateLimitedVerify).toMatchObject({
      ok: true,
      value: { ok: false, status: 'blocked', retryAfterMs: expect.any(Number) },
    });
    expect(storedPin).toBe('1234');
  });

  it('rotates the stored PIN when currentPin is valid', async () => {
    let storedPin = '1234';
    ipcState.hasAppLockPin.mockImplementation(async () => Boolean(storedPin));
    ipcState.saveAppLockPin.mockImplementation(async (pin: string) => {
      storedPin = pin;
    });
    ipcState.verifyAppLockPin.mockImplementation(async (pin: string) => pin === storedPin);
    const storeModule = createStoreModule(unlockedStoreWithArticle());
    const ipcContext = context(storeModule);
    configureDesktopIpcAppLockGuardContext(ipcContext);
    registerAppLockIpc(ipcContext);

    const envelope = await invokeRegisteredHandler('appLock:setPin', {
      currentPin: '1234',
      pin: '5678',
      confirmPin: '5678',
    });

    expect(envelope).toMatchObject({
      ok: true,
      value: { configured: true },
    });
    expect(storedPin).toBe('5678');
  });
});

function context(storeModule: ReturnType<typeof createStoreModule>) {
  return {
    startupStoreInitialization: { ok: true as const },
    elapsedMs: () => 1,
    getAppUpdaterModule: async () => ({
      checkForAppUpdates: vi.fn(),
      downloadAppUpdate: vi.fn(),
      getAppUpdateState: vi.fn(),
      installAppUpdate: vi.fn(),
      simulateUpdateAvailable: vi.fn(),
    }),
    getMainWindow: () => null,
    getPersistenceModules: async () => ({
      storeAssistantExecutions: {
        queryAssistantExecutionRunDetail: vi.fn(),
        queryAssistantExecutionRuns: vi.fn(),
        queryAssistantExecutionSummary: vi.fn(),
      },
      storeSettings: {
        readAppLockSettings: storeModule.readAppLockSettings,
        saveSettings: storeModule.saveSettings,
      },
      storeSnapshot: {
        readStore: storeModule.readStore,
        readShellStore: storeModule.readStore,
        readShellStoreWithProfile: storeModule.readShellStoreWithProfile,
      },
    }),
    logError: vi.fn(),
    configureWeReadAutoSync: vi.fn(),
    onDatabaseRestored: vi.fn(),
    sendFullStoreUpdated: vi.fn(),
    storeLoadErrorInfo: vi.fn(),
  };
}

async function expectAppLockRequired(channel: string, ...args: unknown[]) {
  const envelope = await invokeRegisteredHandler(channel, ...args);
  expect(envelope).toMatchObject({
    ok: false,
    error: { code: desktopIpcErrorCodes.appLockRequired },
  });
}

async function invokeRegisteredHandler(channel: string, ...args: unknown[]) {
  const handler = ipcState.handlers.get(channel);
  if (!handler) throw new Error(`${channel} handler was not registered`);
  return (await handler({}, ...args)) as DesktopIpcInvokeEnvelope<unknown>;
}

function createStoreModule(initialStore: DesktopStore) {
  let store = initialStore;
  return {
    readArticle: vi.fn(async () => ({ id: 'article_1' })),
    readAppLockSettings: vi.fn(() => ({
      appLockEnabled: store.settings.appLockEnabled,
      appLockLocked: store.settings.appLockEnabled && store.settings.appLockLocked,
      appLockShortcut: store.settings.appLockShortcut,
    })),
    readStore: vi.fn(async () => store),
    readShellStoreWithProfile: vi.fn(async () => ({ store, profile: [] })),
    readStoredProviderApiKey: vi.fn(async () => 'provider-secret'),
    readStoredWeReadApiKey: vi.fn(async () => 'weread-secret'),
    saveSettings: vi.fn(async (settings: AppSettingsPatch) => {
      store = { ...store, settings: normalizeAppSettings({ ...store.settings, ...settings }) };
      return store;
    }),
  };
}

function lockedStore(): DesktopStore {
  return {
    agents: [],
    articles: [],
    providers: [],
    settings: {
      appLockEnabled: true,
      appLockLocked: true,
      appLockShortcut: 'CommandOrControl+L',
    },
    user: {},
  } as unknown as DesktopStore;
}

function unlockedStoreWithArticle(): DesktopStore {
  return {
    ...lockedStore(),
    articles: [
      {
        id: 'article_secret',
        title: '敏感文章',
        url: '',
        canonicalUrl: '',
        excerpt: '敏感摘要',
        byline: '',
        siteName: '',
        contentHash: 'hash',
        sourceType: 'web',
        annotations: [],
        counts: {
          annotationCount: 0,
          thoughtCount: 0,
          discussionCommentCount: 0,
          aiCommentCount: 0,
          distillationCount: 0,
        },
        createdAt: '2026-06-27T00:00:00.000Z',
        updatedAt: '2026-06-27T00:00:00.000Z',
      },
    ],
    settings: {
      appLockEnabled: true,
      appLockLocked: false,
      appLockShortcut: 'CommandOrControl+L',
      onboardingCompletedAt: '2026-06-27T00:00:00.000Z',
    },
  } as unknown as DesktopStore;
}
