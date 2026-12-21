import { createContext, useContext, type ReactNode } from 'react';
import { createStore, useStore, type StoreApi } from 'zustand';
import { useShallow } from 'zustand/react/shallow';
import type { AssistantPassageRevealRequest, ReadingStatsSnapshot } from '@yomitomo/shared';
import type { AppMenuCommand } from '../../../app-menu-types';
import type { AppUpdateState } from '../../../app-update-types';
import type { QuickSearchResult, ReadingReviewQueueItem, WeReadState } from '../../../ipc-contract';
import type { SettingsSectionKey } from '../settings/app-settings-panels';
import type { DesktopStoreApi } from './app-desktop-store';
import { getDesktopApi } from './app-desktop-api';
import { elementDialogSourceRect, type DialogSourceRect } from './app-dialog-transition';
import type { ReadingEvidenceSourceTarget } from './app-reading-types';
import { preloadEntries } from './app-secondary-module-preload';
import {
  recordStartupTiming,
  recordStatsTiming,
  rendererPerformanceElapsedMs,
} from './app-renderer-performance';
import {
  initialUpdateDialogState,
  updateDialogReducer,
  type UpdateDialogEvent,
  type UpdateDialogState,
} from './app-update-dialog-state';
import {
  createLibraryQuerySessionState,
  libraryQuerySessionReducer,
  type LibraryQuerySessionEvent,
  type LibraryQuerySessionState,
} from '../reading-library/library-query-session';
import { syncWeReadLibraryState } from '../reading-library/use-weread-library-session';

export type AppSurfaceKey = 'agents' | 'reading-memory' | 'library' | 'settings' | 'stats';

export type LibraryImportDialogKind = 'article' | 'ebook' | 'pdf' | 'text';

export type WeReadNoteTarget = { kind: 'highlight' | 'thought'; id: string };
export type LibrarySourceTarget =
  | ReadingEvidenceSourceTarget
  | { bookId: string; note?: WeReadNoteTarget };

export type LibraryView = {
  isReadingArticle: (articleId: string) => boolean;
  openSource: (target: LibrarySourceTarget) => void;
  showHome: () => void;
  receiveWeReadState: (state: WeReadState) => void;
};

type RelatedHighlight = { articleId: string; annotationId: string };

export type PendingPassageReveal = AssistantPassageRevealRequest & {
  token: number;
};

type AppNavigationState =
  | {
      importDialog: LibraryImportDialogKind | null;
      importSourceUrl?: string;
      pendingOpenSource: LibrarySourceTarget | null;
      readerOpen: boolean;
      surface: 'library';
    }
  | {
      surface: 'reading-memory';
      initialReview?: ReadingReviewQueueItem;
    }
  | {
      surface: Exclude<AppSurfaceKey, 'library' | 'reading-memory'>;
    };

type AppNavigationEvent =
  | { type: 'source-opened' }
  | { type: 'import-dialog-closed' }
  | { type: 'import-dialog-opened'; kind: LibraryImportDialogKind; sourceUrl?: string }
  | { type: 'open-source'; target: LibrarySourceTarget }
  | { type: 'open-review'; item: ReadingReviewQueueItem }
  | { type: 'open-surface'; surface: AppSurfaceKey }
  | { type: 'reset-transients' }
  | { type: 'set-reader-open'; open: boolean };

const initialNavigation: AppNavigationState = {
  importDialog: null,
  pendingOpenSource: null,
  readerOpen: false,
  surface: 'library',
};

export function appNavigationReducer(
  state: AppNavigationState,
  event: AppNavigationEvent,
): AppNavigationState {
  switch (event.type) {
    case 'open-review':
      return { surface: 'reading-memory', initialReview: event.item };
    case 'open-surface':
      if (event.surface === 'library') {
        return state.surface === 'library' ? state : initialNavigation;
      }
      return { surface: event.surface };
    case 'set-reader-open':
      if (state.surface !== 'library' || state.readerOpen === event.open) return state;
      if (event.open) {
        const { importSourceUrl: _clearedSourceUrl, ...rest } = state;
        return { ...rest, importDialog: null, readerOpen: true };
      }
      return { ...state, readerOpen: false };
    case 'import-dialog-opened': {
      if (state.surface !== 'library') return state;
      const { importSourceUrl: _clearedSourceUrl, ...rest } = state;
      return event.sourceUrl
        ? { ...rest, importDialog: event.kind, importSourceUrl: event.sourceUrl }
        : { ...rest, importDialog: event.kind };
    }
    case 'import-dialog-closed': {
      if (state.surface !== 'library' || !state.importDialog) return state;
      const { importSourceUrl: _clearedSourceUrl, ...rest } = state;
      return { ...rest, importDialog: null };
    }
    case 'open-source':
      return {
        importDialog: null,
        pendingOpenSource: event.target,
        readerOpen: false,
        surface: 'library',
      };
    case 'source-opened':
      return state.surface === 'library' ? { ...state, pendingOpenSource: null } : state;
    case 'reset-transients':
      if (state.surface === 'reading-memory') return { surface: 'reading-memory' };
      return state.surface === 'library' ? initialNavigation : state;
  }
}

const libraryImportMenuCommands: Partial<Record<AppMenuCommand, LibraryImportDialogKind>> = {
  'import-ebook': 'ebook',
  'import-pdf': 'pdf',
  'import-text': 'text',
  'import-web': 'article',
};

export type SettingsSectionAnchor = 'local-memory';

export type AppSessionActions = {
  changeSettingsSection: (section: SettingsSectionKey) => void;
  clearSettingsAnchor: () => void;
  closeLibraryImport: () => void;
  closeModelSettingsDialog: () => void;
  closeProfileDialog: () => void;
  closeQuickSearch: () => void;
  completeOnboarding: () => void;
  findRelated: (target: RelatedHighlight) => void;
  consumeRelatedHighlight: () => void;
  consumePendingRevealPassage: (token: number) => void;
  dispatchLibraryQuery: (event: LibraryQuerySessionEvent) => void;
  dispatchUpdateDialog: (event: UpdateDialogEvent) => void;
  openAgents: () => void;
  openEvidenceSource: (target: ReadingEvidenceSourceTarget) => void;
  openLibrary: () => void;
  openLibraryImport: (kind: LibraryImportDialogKind, options?: { sourceUrl?: string }) => void;
  openProfileDialog: (sourceElement?: Element) => void;
  openReadingMemory: () => void;
  openReadingReview: (item: ReadingReviewQueueItem) => void;
  openSearchResult: (result: QuickSearchResult) => void;
  openSettings: () => void;
  openSettingsSection: (section: SettingsSectionKey, anchor?: SettingsSectionAnchor) => void;
  openStats: () => Promise<void>;
  refreshStatsSnapshot: () => void;
  registerLibraryView: (view: LibraryView) => () => void;
  requestUpdateDialog: (updateState: AppUpdateState | null) => void;
  resetForLock: () => void;
  revealPassage: (request: AssistantPassageRevealRequest) => void;
  runMenuCommand: (command: AppMenuCommand) => void;
  setLibraryImportBusy: (busy: boolean) => void;
  setReaderOpen: (open: boolean) => void;
  startOnboarding: () => void;
  syncWeReadLibrary: () => Promise<void>;
};

export type AppSessionState = {
  libraryQuery: LibraryQuerySessionState;
  navigation: AppNavigationState;
  pendingRelatedHighlight: RelatedHighlight | null;
  pendingRevealPassage: PendingPassageReveal | null;
  requestedSettingsAnchor: SettingsSectionAnchor | null;
  requestedSettingsSection: SettingsSectionKey;
  onboardingForced: boolean;
  onboardingFlowKey: number;
  statsSnapshot: ReadingStatsSnapshot | null;
  statsNavigationStartedAt: number | undefined;
  modelSettingsDialogOpen: boolean;
  quickSearchOpen: boolean;
  profileDialogOpen: boolean;
  profileDialogSourceRect: DialogSourceRect | undefined;
  updateDialog: UpdateDialogState;
  weReadLibrarySyncing: boolean;
  actions: AppSessionActions;
};

export type AppSessionStoreApi = StoreApi<AppSessionState>;

/**
 * Owns the desktop session: which surface is showing, how navigation and menu commands
 * route into it, and what a lock resets. The root view only picks a surface and renders.
 */
export function createAppSessionStore(
  desktopStore: DesktopStoreApi,
  options: {
    initialPageSize?: number;
    onWeReadStateSynced?: (state: WeReadState) => void;
  } = {},
): AppSessionStoreApi {
  return createStore<AppSessionState>()((set, get) => {
    let libraryImportBusy = false;
    let libraryView: LibraryView | null = null;
    let nextRevealPassageToken = 0;
    const navigate = (event: AppNavigationEvent) =>
      set((state) => ({ navigation: appNavigationReducer(state.navigation, event) }));
    const dispatchUpdateDialog = (event: UpdateDialogEvent) =>
      set((state) => {
        const updateDialog = updateDialogReducer(state.updateDialog, event);
        return updateDialog === state.updateDialog ? state : { updateDialog };
      });
    const storeArticles = () => desktopStore.getState().store?.articles ?? [];
    const developerModeEnabled = () =>
      Boolean(desktopStore.getState().store?.settings.developerModeEnabled);

    async function refreshStatsSnapshot() {
      try {
        set({ statsSnapshot: await getDesktopApi().article.readStatsSnapshot() });
      } catch {
        set({ statsSnapshot: null });
      }
    }

    function ensureReaderOpen(articleId: string) {
      if (get().navigation.surface !== 'library' || !libraryView?.isReadingArticle(articleId)) {
        openSource({ articleId, view: 'source' });
      }
    }

    function openSettings() {
      recordStartupTiming('secondary_modules.navigation', {
        key: 'settings',
        settingsPanelsStatus: preloadEntries.settingsPanels.status,
        settingsProviderStatus: preloadEntries.settingsProvider.status,
        settingsAboutStatus: preloadEntries.settingsAbout.status,
      });
      navigate({ type: 'open-surface', surface: 'settings' });
    }

    function changeSettingsSection(section: SettingsSectionKey) {
      if (!developerModeEnabled() && section === 'aiTrace') {
        set({ requestedSettingsAnchor: null, requestedSettingsSection: 'about' });
        return;
      }
      recordStartupTiming('secondary_modules.settings_section_change', {
        section,
        settingsPanelsStatus: preloadEntries.settingsPanels.status,
        settingsProviderStatus: preloadEntries.settingsProvider.status,
        settingsAboutStatus: preloadEntries.settingsAbout.status,
      });
      set({ requestedSettingsAnchor: null, requestedSettingsSection: section });
    }

    function openSettingsSection(section: SettingsSectionKey, anchor?: SettingsSectionAnchor) {
      openSettings();
      changeSettingsSection(section);
      if (anchor) set({ requestedSettingsAnchor: anchor });
    }

    async function openStats() {
      set({ statsNavigationStartedAt: performance.now() });
      recordStatsTiming('navigation_click', {
        articleCount: get().statsSnapshot?.stats.total.articles ?? storeArticles().length,
        rendererElapsedMs: rendererPerformanceElapsedMs(0),
        preloadStatus: preloadEntries.stats.status,
      });
      navigate({ type: 'open-surface', surface: 'stats' });
      await refreshStatsSnapshot();
    }

    function openLibraryImport(
      kind: LibraryImportDialogKind,
      importOptions?: { sourceUrl?: string },
    ) {
      if (libraryImportBusy) return;
      navigate({ type: 'import-dialog-opened', kind, sourceUrl: importOptions?.sourceUrl });
    }

    async function syncWeReadLibrary() {
      if (get().weReadLibrarySyncing) return;
      set({ weReadLibrarySyncing: true });
      const state = await syncWeReadLibraryState();
      set({ weReadLibrarySyncing: false });
      if (state) {
        if (options.onWeReadStateSynced) options.onWeReadStateSynced(state);
        else libraryView?.receiveWeReadState(state);
      }
    }

    function openSource(target: LibrarySourceTarget) {
      if (get().navigation.surface === 'library' && libraryView) {
        libraryView.openSource(target);
      } else {
        navigate({ type: 'open-source', target });
      }
    }

    function openSearchResult(result: QuickSearchResult) {
      set({ quickSearchOpen: false });
      if (result.source === 'collection') {
        libraryView?.showHome();
        set(({ libraryQuery }) => ({
          navigation: initialNavigation,
          libraryQuery: createLibraryQuerySessionState({
            ...libraryQuery,
            activeCollectionId: result.sourceId,
            searchQuery: '',
            selectedTypes: new Set(),
            statusFilter: 'all',
            page: 1,
          }),
        }));
      } else if (result.source === 'weread') {
        const { kind, itemId, sourceId } = result;
        openSource({
          bookId: sourceId,
          note: kind === 'highlight' || kind === 'thought' ? { kind, id: itemId } : undefined,
        });
      } else {
        openSource({ articleId: result.sourceId, annotationId: result.annotationId ?? undefined });
      }
    }

    function runMenuCommand(command: AppMenuCommand) {
      if (command === 'quick-search') {
        const state = get();
        if (
          hasTopLevelModalOpen(state) ||
          state.onboardingForced ||
          !desktopStore.getState().store?.settings.onboardingCompletedAt ||
          (state.navigation.surface === 'library' && state.navigation.importDialog)
        ) {
          return;
        }
        return set({ quickSearchOpen: true });
      }
      if (command === 'open-settings') return openSettings();
      if (command === 'open-model-settings') return set({ modelSettingsDialogOpen: true });
      if (command === 'open-about') return openSettingsSection('about');
      if (command === 'backup-database') {
        void getDesktopApi()
          .data.backupDatabase()
          .catch(() => undefined);
        return;
      }
      if (command === 'restore-database') {
        void getDesktopApi()
          .data.restoreDatabase()
          .then((result) => {
            if (!result.canceled) desktopStore.getState().applyStore(result.store);
          })
          .catch(() => undefined);
        return;
      }
      if (command === 'check-updates') {
        void getDesktopApi()
          .updates.check()
          .catch(() => undefined);
        return;
      }
      const importKind = libraryImportMenuCommands[command];
      if (importKind) {
        navigate({ type: 'open-surface', surface: 'library' });
        libraryView?.showHome();
        openLibraryImport(importKind);
        return;
      }
      if (command === 'sync-weread') {
        navigate({ type: 'open-surface', surface: 'library' });
        void syncWeReadLibrary();
      }
    }

    return {
      libraryQuery: createLibraryQuerySessionState({
        activeCollectionId: null,
        pageSize: options.initialPageSize ?? 12,
        searchQuery: '',
        selectedTypes: new Set(),
      }),
      navigation: initialNavigation,
      pendingRelatedHighlight: null,
      pendingRevealPassage: null,
      requestedSettingsAnchor: null,
      requestedSettingsSection: 'collection',
      onboardingForced: false,
      onboardingFlowKey: 0,
      statsSnapshot: null,
      statsNavigationStartedAt: undefined,
      modelSettingsDialogOpen: false,
      quickSearchOpen: false,
      profileDialogOpen: false,
      profileDialogSourceRect: undefined,
      updateDialog: initialUpdateDialogState,
      weReadLibrarySyncing: false,
      actions: {
        changeSettingsSection,
        clearSettingsAnchor: () => set({ requestedSettingsAnchor: null }),
        closeLibraryImport: () => {
          if (!libraryImportBusy) navigate({ type: 'import-dialog-closed' });
        },
        closeModelSettingsDialog: () => set({ modelSettingsDialogOpen: false }),
        closeProfileDialog: () => set({ profileDialogOpen: false }),
        closeQuickSearch: () => set({ quickSearchOpen: false }),
        completeOnboarding: () => set({ onboardingForced: false }),
        findRelated: (target) => {
          set({ pendingRelatedHighlight: target });
          ensureReaderOpen(target.articleId);
        },
        consumeRelatedHighlight: () => set({ pendingRelatedHighlight: null }),
        consumePendingRevealPassage: (token) =>
          set((state) =>
            state.pendingRevealPassage?.token === token ? { pendingRevealPassage: null } : state,
          ),
        dispatchLibraryQuery: (event) =>
          set((state) => {
            const libraryQuery = libraryQuerySessionReducer(state.libraryQuery, event);
            return libraryQuery === state.libraryQuery ? state : { libraryQuery };
          }),
        dispatchUpdateDialog,
        openAgents: () => {
          recordStartupTiming('secondary_modules.navigation', {
            key: 'agents',
            status: preloadEntries.agents.status,
          });
          navigate({ type: 'open-surface', surface: 'agents' });
        },
        openEvidenceSource: openSource,
        openLibrary: () => navigate({ type: 'open-surface', surface: 'library' }),
        openLibraryImport,
        openProfileDialog: (sourceElement) => {
          recordStartupTiming('secondary_modules.navigation', {
            key: 'profile-dialog',
            status: preloadEntries.profileDialog.status,
          });
          set({
            profileDialogOpen: true,
            profileDialogSourceRect: sourceElement
              ? elementDialogSourceRect(sourceElement)
              : undefined,
          });
        },
        openReadingMemory: () => navigate({ type: 'open-surface', surface: 'reading-memory' }),
        openReadingReview: (item) => navigate({ type: 'open-review', item }),
        openSearchResult,
        openSettings,
        openSettingsSection,
        openStats,
        refreshStatsSnapshot: () => void refreshStatsSnapshot(),
        registerLibraryView: (view) => {
          libraryView = view;
          const { navigation } = get();
          if (navigation.surface === 'library' && navigation.pendingOpenSource) {
            navigate({ type: 'source-opened' });
            view.openSource(navigation.pendingOpenSource);
          }
          return () => {
            if (libraryView === view) libraryView = null;
          };
        },
        requestUpdateDialog: (updateState) => {
          openSettingsSection('about');
          dispatchUpdateDialog({ type: 'requested', updateState });
        },
        resetForLock: () => {
          navigate({ type: 'reset-transients' });
          set({
            pendingRelatedHighlight: null,
            pendingRevealPassage: null,
            modelSettingsDialogOpen: false,
            quickSearchOpen: false,
            profileDialogOpen: false,
            profileDialogSourceRect: undefined,
            statsSnapshot: null,
            statsNavigationStartedAt: undefined,
          });
          dispatchUpdateDialog({ type: 'closed' });
        },
        revealPassage: (request) => {
          nextRevealPassageToken += 1;
          set({ pendingRevealPassage: { ...request, token: nextRevealPassageToken } });
          ensureReaderOpen(request.articleId);
        },
        runMenuCommand,
        setLibraryImportBusy: (busy) => {
          libraryImportBusy = busy;
        },
        setReaderOpen: (open) => navigate({ type: 'set-reader-open', open }),
        startOnboarding: () =>
          set((state) => ({
            onboardingForced: true,
            onboardingFlowKey: state.onboardingFlowKey + 1,
          })),
        syncWeReadLibrary,
      },
    };
  });
}

const AppSessionStoreContext = createContext<AppSessionStoreApi | null>(null);

export function AppSessionStoreProvider({
  store,
  children,
}: {
  store: AppSessionStoreApi;
  children: ReactNode;
}) {
  return <AppSessionStoreContext value={store}>{children}</AppSessionStoreContext>;
}

export function useAppSessionStoreApi() {
  const store = useContext(AppSessionStoreContext);
  if (!store) throw new Error('AppSessionStoreProvider is missing');
  return store;
}

export function useOptionalAppSessionStoreApi() {
  return useContext(AppSessionStoreContext);
}

export function hasTopLevelModalOpen(
  state: Pick<
    AppSessionState,
    'quickSearchOpen' | 'modelSettingsDialogOpen' | 'profileDialogOpen' | 'updateDialog'
  >,
  lockOverlayVisible = false,
) {
  return (
    lockOverlayVisible ||
    state.quickSearchOpen ||
    state.modelSettingsDialogOpen ||
    state.profileDialogOpen ||
    state.updateDialog.dialog !== null
  );
}

export function useAppSession(input: {
  appLocked: boolean;
  developerModeEnabled: boolean;
  onboardingCompletedAt?: string;
}) {
  const sessionStore = useAppSessionStoreApi();
  const state = useStore(
    sessionStore,
    useShallow(
      ({
        actions: _actions,
        libraryQuery: _libraryQuery,
        updateDialog,
        ...sessionState
      }: AppSessionState) => ({
        ...sessionState,
        topLevelModalOpen: hasTopLevelModalOpen({ ...sessionState, updateDialog }),
      }),
    ),
  );
  const { navigation } = state;

  return {
    onboardingFlowKey: state.onboardingFlowKey,
    initialReview: navigation.surface === 'reading-memory' ? navigation.initialReview : undefined,
    quickSearchOpen: state.quickSearchOpen,
    modelSettingsDialogOpen: state.modelSettingsDialogOpen,
    profileDialogOpen: state.profileDialogOpen,
    profileDialogSourceRect: state.profileDialogSourceRect,
    readerOpen: navigation.surface === 'library' && navigation.readerOpen,
    settingsSection: visibleSettingsSection(
      state.requestedSettingsSection,
      input.developerModeEnabled,
    ),
    showOnboarding: !input.appLocked && (state.onboardingForced || !input.onboardingCompletedAt),
    statsSnapshot: state.statsSnapshot,
    statsNavigationStartedAt: state.statsNavigationStartedAt,
    surface: navigation.surface,
    topLevelModalOpen: input.appLocked || state.topLevelModalOpen,
    actions: sessionStore.getState().actions,
  };
}

export function useLibrarySession() {
  const sessionStore = useAppSessionStoreApi();
  const state = useStore(
    sessionStore,
    useShallow(({ navigation, weReadLibrarySyncing }: AppSessionState) => ({
      importDialog: navigation.surface === 'library' ? navigation.importDialog : null,
      importSourceUrl: navigation.surface === 'library' ? navigation.importSourceUrl : undefined,
      weReadSyncing: weReadLibrarySyncing,
    })),
  );
  return { ...state, actions: sessionStore.getState().actions };
}

function visibleSettingsSection(section: SettingsSectionKey, developerModeEnabled: boolean) {
  return !developerModeEnabled && section === 'aiTrace' ? 'about' : section;
}
