// @vitest-environment jsdom

import { beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import type { DesktopStore, ReadingStatsSnapshot, ResolvedAppSettings } from '@yomitomo/shared';
import type { AppMenuCommand } from '../../../app-menu-types';
import { emptyStore } from '../settings/app-settings';
import { createReaderThemeStore } from '../theme/use-reader-theme-controller';
import { bindMainWindowEvents } from './app-desktop-event-bindings';
import { createDesktopStore } from './app-desktop-store';
import { createAppQueryClient } from './app-query-client';
import { createAppSessionStore, hasTopLevelModalOpen } from './app-session';

const emptyStatsSnapshot: ReadingStatsSnapshot = {
  stats: {
    today: {
      articles: 0,
      annotations: 0,
      thoughts: 0,
      comments: 0,
      aiComments: 0,
      distillations: 0,
    },
    week: {
      articles: 0,
      annotations: 0,
      thoughts: 0,
      comments: 0,
      aiComments: 0,
      distillations: 0,
    },
    total: {
      articles: 0,
      annotations: 0,
      thoughts: 0,
      comments: 0,
      aiComments: 0,
      distillations: 0,
    },
  },
  activityDays: [],
  activityStartDate: '2026-06-06',
};

const desktopApi = vi.hoisted(() => ({
  backupDatabase: vi.fn(async () => undefined),
  checkUpdates: vi.fn(async () => undefined),
  menuCommandListeners: new Set<(command: AppMenuCommand) => void>(),
  readStatsSnapshot: vi.fn(async (): Promise<ReadingStatsSnapshot> => emptyStatsSnapshot),
  restoreDatabase: vi.fn(async () => ({ canceled: true })),
  saveSettings: vi.fn(),
}));

vi.mock('./app-desktop-api', () => ({
  getDesktopApi: () => ({
    app: {
      onMenuCommand: (callback: (command: AppMenuCommand) => void) => {
        desktopApi.menuCommandListeners.add(callback);
        return () => desktopApi.menuCommandListeners.delete(callback);
      },
    },
    article: { readStatsSnapshot: desktopApi.readStatsSnapshot },
    data: {
      backupDatabase: desktopApi.backupDatabase,
      restoreDatabase: desktopApi.restoreDatabase,
    },
    store: { saveSettings: desktopApi.saveSettings },
    updates: { check: desktopApi.checkUpdates, onStatus: () => () => undefined },
  }),
}));

vi.mock('./app-secondary-module-preload', () => ({
  preloadEntries: {
    agents: { status: 'not-started' },
    profileDialog: { status: 'not-started' },
    settingsAbout: { status: 'not-started' },
    settingsPanels: { status: 'not-started' },
    settingsProvider: { status: 'not-started' },
    stats: { status: 'not-started' },
  },
}));

vi.mock('./app-renderer-performance', () => ({
  rendererPerformanceElapsedMs: () => 0,
  recordStartupTiming: vi.fn(),
  recordStatsTiming: vi.fn(),
}));

vi.mock('../i18n/app-i18n', () => ({ changeAppI18nLanguage: vi.fn() }));

beforeEach(() => {
  vi.clearAllMocks();
  desktopApi.menuCommandListeners.clear();
});

describe('app session store', () => {
  it('closes transient surfaces and drops cached reads when the app locks', async () => {
    const { desktopStore, queryClient, sessionStore } = startMainWindow();
    queryClient.setQueryData(['weread', 'settings'], { configured: true });
    const { actions } = sessionStore.getState();
    await actions.openStats();
    actions.openProfileDialog();
    actions.openEvidenceSource({ articleId: 'article_1' });
    actions.setReaderOpen(true);

    desktopStore.getState().applyStore(makeStore({ appLockEnabled: true, appLockLocked: true }));

    expect(sessionStore.getState()).toMatchObject({
      navigation: { pendingOpenSource: null, readerOpen: false, surface: 'library' },
      pendingRevealPassage: null,
      profileDialogOpen: false,
      statsSnapshot: null,
      statsNavigationStartedAt: undefined,
    });
    expect(queryClient.getQueryCache().getAll()).toHaveLength(0);
  });

  it('opens the target article when revealing a passage from another view or article', () => {
    const { sessionStore } = startMainWindow();
    const { actions } = sessionStore.getState();

    actions.openSettings();
    actions.revealPassage({ articleId: 'article_2', start: 10, end: 40 });
    expect(sessionStore.getState().navigation).toEqual({
      importDialog: null,
      pendingOpenSource: { articleId: 'article_2', view: 'source' },
      readerOpen: false,
      surface: 'library',
    });
    const firstToken = sessionStore.getState().pendingRevealPassage?.token;
    expect(firstToken).toBeTypeOf('number');

    const openSource = vi.fn();
    let currentArticleId: string | null = 'article_1';
    const unregister = actions.registerLibraryView({
      isReadingArticle: (articleId) => currentArticleId === articleId,
      openSource,
      receiveWeReadState: vi.fn(),
      showHome: vi.fn(),
    });

    openSource.mockClear();
    actions.revealPassage({ articleId: 'article_2', start: 20, end: 50 });
    expect(openSource).toHaveBeenCalledWith({ articleId: 'article_2', view: 'source' });

    openSource.mockClear();
    currentArticleId = 'article_2';
    actions.revealPassage({ articleId: 'article_2', start: 30, end: 60 });
    expect(openSource).not.toHaveBeenCalled();

    const latestToken = sessionStore.getState().pendingRevealPassage?.token ?? 0;
    actions.consumePendingRevealPassage(latestToken);
    expect(sessionStore.getState().pendingRevealPassage).toBeNull();
    unregister();
  });

  it('tracks top-level modal visibility for profile and update dialogs', () => {
    const { sessionStore } = startMainWindow();
    const { actions } = sessionStore.getState();

    expect(hasTopLevelModalOpen(sessionStore.getState())).toBe(false);

    actions.openProfileDialog();
    expect(hasTopLevelModalOpen(sessionStore.getState())).toBe(true);

    actions.closeProfileDialog();
    expect(hasTopLevelModalOpen(sessionStore.getState())).toBe(false);

    actions.dispatchUpdateDialog({ type: 'afterUpdateOpened', version: '1.2.0', highlights: [] });
    expect(hasTopLevelModalOpen(sessionStore.getState())).toBe(true);

    actions.dispatchUpdateDialog({ type: 'closed' });
    expect(hasTopLevelModalOpen(sessionStore.getState())).toBe(false);
    expect(hasTopLevelModalOpen(sessionStore.getState(), true)).toBe(true);
  });

  it('stores text import sourceUrl in navigation state and clears it on close or lock', () => {
    const { desktopStore, sessionStore } = startMainWindow();
    const { actions } = sessionStore.getState();

    actions.openLibraryImport('text', { sourceUrl: 'https://example.com/member-post' });
    expect(sessionStore.getState().navigation).toMatchObject({
      surface: 'library',
      importDialog: 'text',
      importSourceUrl: 'https://example.com/member-post',
    });

    actions.closeLibraryImport();
    expect(sessionStore.getState().navigation).toEqual({
      importDialog: null,
      pendingOpenSource: null,
      readerOpen: false,
      surface: 'library',
    });

    actions.openLibraryImport('text', { sourceUrl: 'https://example.com/member-post' });
    desktopStore.getState().applyStore(makeStore({ appLockEnabled: true, appLockLocked: true }));
    expect(sessionStore.getState().navigation).toEqual({
      importDialog: null,
      pendingOpenSource: null,
      readerOpen: false,
      surface: 'library',
    });
  });
});

function startMainWindow(store: DesktopStore = emptyStore) {
  const desktopStore = createDesktopStore();
  desktopStore.getState().applyStore(store);
  const sessionStore = createAppSessionStore(desktopStore);
  const themeStore = createReaderThemeStore({ applyStore: desktopStore.getState().applyStore });
  const queryClient = createAppQueryClient();
  onTestFinished(bindMainWindowEvents({ desktopStore, queryClient, sessionStore, themeStore }));
  return { desktopStore, queryClient, sessionStore };
}

function makeStore(settings: Partial<ResolvedAppSettings>): DesktopStore {
  return { ...emptyStore, settings: { ...emptyStore.settings, ...settings } };
}
