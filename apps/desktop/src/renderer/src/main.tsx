import { HugeiconsIcon } from '@hugeicons/react';
import {
  Cancel01Icon,
  LockKeyIcon,
  Search01Icon,
  Settings02Icon,
} from '@hugeicons/core-free-icons';
import { lazy, Suspense } from 'react';
import { createRoot } from 'react-dom/client';
import type { AppSettingsPatch, DesktopStore } from '@yomitomo/shared';
import { useTranslation } from 'react-i18next';
import { HotkeysProvider, useHotkey } from '@tanstack/react-hotkeys';
import { useMountEffect } from '@yomitomo/reader-ui/use-mount-effect';
import { installOverlayScrollbars } from '@yomitomo/reader-ui/overlay-scrollbars';

import {
  Dialog,
  DialogPortal,
  DialogOverlay,
  DialogContent,
  DialogClose,
} from './components/ui/dialog';
import { isAppLockSettingsLocked } from '../../app-store';
import { AppLockGate } from './app-lock/app-lock-gate';
import { AvatarImage } from './shell/app-ui';
import { useAppAgentActions } from './shell/app-agent-actions';
import { useAppArticleStoreActions } from './shell/app-article-store-actions';
import { useAppCollectionStoreActions } from './shell/app-library-collection-store-actions';
import { QueryClientProvider } from '@tanstack/react-query';
import { createAppQueryClient } from './shell/app-query-client';
import {
  bindDesktopStoreEvents,
  bindMainWindowEvents,
  bindSettingsDraftEvents,
} from './shell/app-desktop-event-bindings';
import {
  createDesktopStore,
  DesktopStoreProvider,
  useDesktopStore,
  useDesktopStoreApi,
} from './shell/app-desktop-store';
import { IdleModulePreload, useSecondaryModulePreload } from './shell/app-secondary-module-preload';
import { applySavedSettings } from './settings/app-settings-application';
import { recordStartupTiming } from './shell/app-renderer-performance';
import { AppSessionStoreProvider, createAppSessionStore, useAppSession } from './shell/app-session';
import {
  activeSurfaceComponents,
  preloadReadingLibrary,
  ReadingMemory,
  OnboardingFlow,
  ReadingLibrary,
} from './shell/app-surface-modules';
import {
  AppMasthead,
  desktopPlatform,
  LibrarySkeleton,
  StartupShell,
} from './shell/app-shell-chrome';
import {
  createSettingsDraftStore,
  SettingsDraftStoreProvider,
  useSettingsDrafts,
} from './settings/app-settings-drafts';
import { SettingsNavButton } from './settings/app-settings-nav-button';
import { AppSidebarToggle, useAppSidebar } from './shell/app-sidebar';
import {
  ReaderTooltip,
  ReaderTooltipProvider,
} from '@yomitomo/reader-ui/reader-component-primitives';
import { getDesktopApi } from './shell/app-desktop-api';
import { StoreLoadErrorScreen } from './shell/app-store-load-error';
import { ThemeSelector } from './theme/app-theme-selector';
import {
  createReaderThemeStore,
  ReaderThemeStoreProvider,
  useReaderThemeController,
} from './theme/use-reader-theme-controller';
import { AppUpdateCard } from './shell/app-update-card';
import { useAppUpdateState } from './shell/use-app-update-state';
import { ensureAppI18nLanguage, initializeAppI18n } from './i18n/app-i18n';
import { readCachedUiLanguage } from './i18n/app-language-cache';
import { getShortcutModifier, resolveHotkeyPlatform } from '@yomitomo/reader-ui/reader-shortcuts';
import { Kbd } from './components/ui/kbd';
import { AppIslandHost } from './shell/app-island-host';
import {
  libraryCatalogInput,
  readStartupLibraryPrefetchPageSize,
  syncStartupLibraryPrefetchHint,
} from './reading-library/library-query-session';
import { prefetchLibraryCatalog } from './reading-library/use-library-catalog';
import { applyWeReadLibraryState } from './reading-library/use-weread-library-session';
import './styles.css';

const QuickSearch = lazy(() => import('./shell/app-quick-search'));

const UpdateReleaseDialog = lazy(() =>
  import('./shell/app-update-dialog').then((module) => ({ default: module.UpdateReleaseDialog })),
);

const startupUiLanguage = readCachedUiLanguage();
initializeAppI18n(startupUiLanguage);

const rendererModuleLoadedAt = performance.now();

function App() {
  const appUpdateState = useAppUpdateState();
  useSecondaryModulePreload();
  const { refreshStore } = useDesktopStoreApi().getState();
  const loadedStore = useDesktopStore((state) => state.store);
  const loadError = useDesktopStore((state) => state.loadError);
  const storeStatus = loadError ? 'error' : loadedStore ? 'ready' : 'loading';
  const readyStore = loadError ? null : loadedStore;
  const appLockEnabled = Boolean(readyStore?.settings.appLockEnabled);
  const appLocked = Boolean(appLockEnabled && readyStore?.settings.appLockLocked);
  const session = useAppSession({
    appLocked,
    developerModeEnabled: Boolean(readyStore?.settings.developerModeEnabled),
    onboardingCompletedAt: readyStore?.settings.onboardingCompletedAt,
  });
  const theme = useReaderThemeController();

  useMountEffect(() => {
    recordStartupTiming('app.mounted');
    recordStartupTiming('window.show_requested', {
      reason: 'app.mounted',
      storeLoaded: storeStatus === 'ready',
      storeLoadError: storeStatus === 'error',
    });
    getDesktopApi().app.showMainWindow();
  });

  if (loadError) return <StoreLoadErrorView error={loadError} onRetry={refreshStore} />;
  if (!readyStore) return <StartupShell />;

  return (
    <ReadyApp appUpdateState={appUpdateState} session={session} store={readyStore} theme={theme} />
  );
}

function StoreLoadErrorView(props: Parameters<typeof StoreLoadErrorScreen>[0]) {
  useMountEffect(() => recordStoreReadyForUi(false));
  return <StoreLoadErrorScreen {...props} />;
}

function recordStoreReadyForUi(storeLoaded: boolean) {
  recordStartupTiming('store.ready_for_ui', { storeLoaded, storeLoadError: !storeLoaded });
}

function ReadyApp({
  appUpdateState,
  session,
  store,
  theme,
}: {
  appUpdateState: ReturnType<typeof useAppUpdateState>;
  session: ReturnType<typeof useAppSession>;
  store: DesktopStore;
  theme: ReturnType<typeof useReaderThemeController>;
}) {
  const { t } = useTranslation();
  const { getStore, applyStore, applySettingsPatch, articleStore } =
    useDesktopStoreApi().getState();
  const libraryCatalogRevision = useDesktopStore((state) => state.libraryCatalogRevision);
  const appLockEnabled = store.settings.appLockEnabled;
  const appLocked = appLockEnabled && store.settings.appLockLocked;
  const sidebar = useAppSidebar();

  useMountEffect(() => {
    recordStoreReadyForUi(true);
    if (!window.location.search) return;
    const params = new URLSearchParams(window.location.search);
    const articleId = params.get('native-article');
    const bookId = params.get('native-book');
    if (appLocked || !(articleId || bookId || params.has('native-settings'))) return;
    window.history.replaceState(null, '', window.location.pathname);
    if (articleId)
      session.actions.openEvidenceSource({
        articleId,
        annotationId: params.get('native-annotation') ?? undefined,
      });
    else if (bookId) session.actions.openEvidenceSource({ bookId });
    else if (params.get('native-settings') === 'dataSources')
      session.actions.openSettingsSection('dataSources');
    else session.actions.openSettings();
  });
  useHotkey(
    'Mod+K',
    () => {
      session.actions.runMenuCommand('quick-search');
    },
    {
      enabled: !appLocked && !session.showOnboarding,
      ignoreDefaultPrevented: true,
    },
  );

  const articleActions = useAppArticleStoreActions({ articleStore });
  const {
    addCollectionMembers,
    createCollection,
    deleteCollection,
    removeCollectionMember,
    renameCollection,
    setLibraryPin,
  } = useAppCollectionStoreActions({ getStore, applyStore });
  const settingsDrafts = useSettingsDrafts();
  const { agentSaveError, agentSaveState, toggleAgent } = useAppAgentActions({
    applySettingsPatch,
  });

  async function saveSettings(settings: AppSettingsPatch) {
    const nextStore = await getDesktopApi().store.saveSettings(settings);
    applySavedSettings(nextStore, applyStore);
    return nextStore;
  }

  if (session.showOnboarding) {
    return (
      <Suspense fallback={null}>
        <OnboardingFlow
          key={session.onboardingFlowKey}
          settings={store.settings}
          onSaveSettings={saveSettings}
          onStartReading={(command) => {
            session.actions.completeOnboarding();
            if (command) session.actions.runMenuCommand(command);
            else session.actions.openLibrary();
          }}
        />
      </Suspense>
    );
  }

  const appShellClassName = [
    'app-shell',
    `is-${desktopPlatform()}`,
    session.readerOpen ? 'is-reader-open' : '',
    ...sidebar.className,
  ]
    .filter(Boolean)
    .join(' ');
  const surfaces = activeSurfaceComponents();

  return (
    <AppLockGate enabled={appLockEnabled} locked={appLocked} onStoreUpdated={applyStore}>
      {({ enabled: lockEnabled, locked: lockOverlayVisible, lockApp, shortcutLabel }) => (
        <main className={appShellClassName}>
          <IdleModulePreload />
          <AppMasthead settings={store.settings}>
            <nav className="app-section-nav" aria-label={t('nav.main')}>
              <button
                className="settings-nav-item quick-search-trigger"
                type="button"
                aria-haspopup="dialog"
                onClick={() => session.actions.runMenuCommand('quick-search')}
              >
                <HugeiconsIcon icon={Search01Icon} aria-hidden="true" size={16} />
                {t('quickSearch.title')}
                <Kbd className="ml-auto">{getShortcutModifier()}+K</Kbd>
              </button>
              <div className="app-section-links">
                <SettingsNavButton
                  active={session.surface === 'library'}
                  label={t('nav.library')}
                  onClick={session.actions.openLibrary}
                />
                <SettingsNavButton
                  active={session.surface === 'reading-memory'}
                  label={t('nav.readingMemory')}
                  onClick={session.actions.openReadingMemory}
                />
                <SettingsNavButton
                  active={session.surface === 'agents'}
                  label={t('nav.agents')}
                  onClick={session.actions.openAgents}
                />
                <SettingsNavButton
                  active={session.surface === 'stats'}
                  label={t('nav.stats')}
                  onClick={session.actions.openStats}
                />
              </div>
              <AppUpdateCard
                state={appUpdateState}
                onClick={() => session.actions.requestUpdateDialog(appUpdateState)}
              />
              <div className="app-section-actions">
                <ReaderTooltip align="start" content={t('nav.profile')} side="top">
                  <button
                    aria-label={t('nav.profile')}
                    className="app-nav-profile-button"
                    type="button"
                    onClick={(event) => session.actions.openProfileDialog(event.currentTarget)}
                  >
                    <AvatarImage
                      value={store.user.avatar || ''}
                      className="app-nav-profile-avatar"
                      fallback={store.user.nickname?.slice(0, 1) || t('common.me')}
                    />
                  </button>
                </ReaderTooltip>
                <ThemeSelector
                  themePreference={theme.themePreference}
                  onSelectThemePreference={(preference) =>
                    void theme.selectThemePreference(preference)
                  }
                />
                {lockEnabled ? (
                  <ReaderTooltip
                    align="end"
                    content={t('appLock.lockNow', { shortcut: shortcutLabel })}
                    side="top"
                  >
                    <button
                      aria-label={t('appLock.lockNow', { shortcut: shortcutLabel })}
                      className="app-nav-lock-button"
                      type="button"
                      onClick={() => void lockApp()}
                    >
                      <HugeiconsIcon icon={LockKeyIcon} aria-hidden="true" size={18} />
                    </button>
                  </ReaderTooltip>
                ) : null}
                <ReaderTooltip align="end" content={t('nav.settings')} side="top">
                  <button
                    aria-current={session.surface === 'settings' ? 'page' : undefined}
                    aria-label={t('nav.settings')}
                    className="app-nav-settings-button"
                    type="button"
                    onClick={session.actions.openSettings}
                  >
                    <HugeiconsIcon icon={Settings02Icon} aria-hidden="true" size={18} />
                  </button>
                </ReaderTooltip>
              </div>
            </nav>
          </AppMasthead>

          <section className="settings-content" onTransitionEnd={sidebar.onContentTransitionEnd}>
            <Suspense fallback={<LibrarySkeleton />}>
              {session.surface === 'library' ? (
                <ReadingLibrary
                  agents={store.agents}
                  articleActions={articleActions}
                  articleStore={articleStore}
                  catalogRevision={libraryCatalogRevision}
                  collectionMembers={store.collectionMembers}
                  collections={store.collections}
                  messageSendShortcut={store.settings.messageSendShortcut}
                  readerTheme={theme.readerTheme}
                  settings={store.settings}
                  selectionActionShortcuts={store.settings.selectionActionShortcuts}
                  userProfile={store.user}
                  weReadObscured={session.topLevelModalOpen || lockOverlayVisible}
                  onAddCollectionMembers={addCollectionMembers}
                  onCreateCollection={createCollection}
                  onDeleteCollection={deleteCollection}
                  onReadingModeChange={session.actions.setReaderOpen}
                  onRemoveCollectionMember={removeCollectionMember}
                  onRenameCollection={renameCollection}
                  onSaveSettings={async (settings) => {
                    await saveSettings(settings);
                  }}
                  onSetLibraryPin={setLibraryPin}
                  onOpenDataSources={() => session.actions.openSettingsSection('dataSources')}
                />
              ) : null}
              {session.surface === 'reading-memory' ? (
                <ReadingMemory
                  initialReview={session.initialReview}
                  collections={store.collections}
                  catalogRevision={libraryCatalogRevision}
                  onOpenEvidenceSource={session.actions.openEvidenceSource}
                />
              ) : null}
              {session.surface === 'stats' ? (
                <surfaces.ReadingStatsPanel
                  agents={store.agents}
                  articles={store.articles}
                  navigationStartedAt={session.statsNavigationStartedAt}
                  onRefresh={session.actions.refreshStatsSnapshot}
                  snapshot={session.statsSnapshot}
                />
              ) : null}
              {session.surface === 'settings' ? (
                <surfaces.SettingsSectionShell
                  activeSection={session.settingsSection}
                  developerModeEnabled={store.settings.developerModeEnabled}
                  onSectionChange={session.actions.changeSettingsSection}
                >
                  {session.settingsSection === 'collection' ? (
                    <surfaces.GeneralSettings draft={settingsDrafts.general} />
                  ) : null}
                  {session.settingsSection === 'models' ? (
                    <surfaces.ProviderSettings
                      providerDraft={settingsDrafts.provider}
                      routesDraft={settingsDrafts.routes}
                      providers={store.providers}
                    />
                  ) : null}
                  {session.settingsSection === 'dataSources' ? <surfaces.DataSourcesPanel /> : null}
                  {session.settingsSection === 'shortcuts' ? (
                    <surfaces.ShortcutSettings draft={settingsDrafts.shortcuts} />
                  ) : null}
                  {session.settingsSection === 'data' ? (
                    <surfaces.DataManagementSettings
                      settings={store.settings}
                      onStoreUpdated={applyStore}
                    />
                  ) : null}
                  {session.settingsSection === 'aiTrace' && store.settings.developerModeEnabled ? (
                    <surfaces.AiTraceSettingsPanel
                      agents={store.agents}
                      providers={store.providers}
                    />
                  ) : null}
                  {session.settingsSection === 'about' ? (
                    <surfaces.AboutSettings
                      settings={store.settings}
                      onStartOnboarding={session.actions.startOnboarding}
                      onStoreUpdated={applyStore}
                    />
                  ) : null}
                </surfaces.SettingsSectionShell>
              ) : null}
              {session.surface === 'agents' ? (
                <surfaces.AgentSettings
                  agents={store.agents}
                  error={agentSaveError}
                  providers={store.providers}
                  settings={store.settings}
                  saveState={agentSaveState}
                  onConfigureRoutes={() => session.actions.openSettingsSection('models')}
                  onToggle={toggleAgent}
                />
              ) : null}
            </Suspense>
          </section>
          {/* Stays after the masthead: a later drag region overrides an earlier no-drag one. */}
          <AppSidebarToggle collapsed={sidebar.collapsed} onToggle={sidebar.toggle} />
          {session.quickSearchOpen ? (
            <Suspense fallback={null}>
              <QuickSearch
                onClose={session.actions.closeQuickSearch}
                onSelect={session.actions.openSearchResult}
              />
            </Suspense>
          ) : null}
          {session.modelSettingsDialogOpen ? (
            <Dialog
              open
              onOpenChange={(open) => {
                if (!open) session.actions.closeModelSettingsDialog();
              }}
            >
              <DialogPortal>
                <DialogOverlay className="provider-editor-dialog-overlay">
                  <DialogContent
                    aria-label={t('settings.sections.models')}
                    className="provider-editor-dialog"
                  >
                    <DialogClose
                      className="provider-editor-close"
                      aria-label={t('discussion.close')}
                    >
                      <HugeiconsIcon icon={Cancel01Icon} size={16} />
                    </DialogClose>
                    <Suspense fallback={null}>
                      <surfaces.ProviderSettings
                        providerDraft={settingsDrafts.provider}
                        routesDraft={settingsDrafts.routes}
                        providers={store.providers}
                      />
                    </Suspense>
                  </DialogContent>
                </DialogOverlay>
              </DialogPortal>
            </Dialog>
          ) : null}
          {session.profileDialogOpen ? (
            <Suspense fallback={null}>
              <surfaces.UserProfileSettingsDialog
                profileDraft={settingsDrafts.profile}
                onClose={session.actions.closeProfileDialog}
                onSaved={() => window.setTimeout(session.actions.closeProfileDialog, 700)}
                sourceRect={session.profileDialogSourceRect}
              />
            </Suspense>
          ) : null}
          {!lockOverlayVisible ? (
            <Suspense fallback={null}>
              <UpdateReleaseDialog
                store={store}
                updateState={appUpdateState}
                onSaveSettings={saveSettings}
              />
            </Suspense>
          ) : null}
          <AppIslandHost />
        </main>
      )}
    </AppLockGate>
  );
}

recordStartupTiming('renderer.module_loaded', {
  preloadLoadedAt: getDesktopApi().startupTiming.preloadLoadedAt,
  rendererModuleLoadedAt,
});

// Annotation windows share this entry; the main window should not parse their apps.
const AnnotationDiscussionWindowApp = lazy(() =>
  import('./annotation-discussion/app-annotation-discussion-window').then((module) => ({
    default: module.createAnnotationDiscussionWindow(),
  })),
);
const AnnotationSedimentationWindowApp = lazy(() =>
  import('./annotation-discussion/app-annotation-sedimentation-window').then((module) => ({
    default: module.createAnnotationSedimentationWindow(),
  })),
);

function createMainWindow() {
  const desktopStore = createDesktopStore();
  const queryClient = createAppQueryClient();
  const startupPrefetchPageSize = readStartupLibraryPrefetchPageSize();
  const sessionStore = createAppSessionStore(desktopStore, {
    initialPageSize: startupPrefetchPageSize ?? undefined,
    onWeReadStateSynced: (state) => {
      void applyWeReadLibraryState(queryClient, state, () => {
        const current = desktopStore.getState().store;
        return Boolean(current && isAppLockSettingsLocked(current.settings));
      });
    },
  });
  const themeStore = createReaderThemeStore({ applyStore: desktopStore.getState().applyStore });
  const settingsDraftStore = createSettingsDraftStore(desktopStore);
  const unbindDesktopStoreEvents = bindDesktopStoreEvents(desktopStore);
  const unbindMainWindowEvents = bindMainWindowEvents({
    desktopStore,
    queryClient,
    sessionStore,
    themeStore,
  });
  const unbindSettingsDraftEvents = bindSettingsDraftEvents(desktopStore, settingsDraftStore);
  void preloadReadingLibrary();
  let lastPrefetchedKey: string | null = null;
  const triggerCatalogPrefetch = () => {
    if (!getDesktopApi().library?.catalog?.list) return;
    const queryState = sessionStore.getState().libraryQuery;
    const storeState = desktopStore.getState();
    // Initial applyStore() advances revision from 0 to 1; pre-align so ReadingLibrary hits cache.
    const targetRevision = storeState.store
      ? storeState.libraryCatalogRevision
      : storeState.libraryCatalogRevision + 1;
    const key = `${queryState.pageSize}:${targetRevision}`;
    if (lastPrefetchedKey === key) return;
    lastPrefetchedKey = key;
    void prefetchLibraryCatalog(queryClient, libraryCatalogInput(queryState), targetRevision);
  };
  if (startupPrefetchPageSize !== null) triggerCatalogPrefetch();
  void desktopStore
    .getState()
    .refreshStore()
    .then((loadedStore) => {
      syncStartupLibraryPrefetchHint(loadedStore?.settings ?? null);
      if (
        !loadedStore ||
        !loadedStore.settings.onboardingCompletedAt ||
        (loadedStore.settings.appLockEnabled && loadedStore.settings.appLockLocked)
      ) {
        return;
      }
      triggerCatalogPrefetch();
    });
  import.meta.hot?.dispose(() => {
    unbindSettingsDraftEvents();
    unbindMainWindowEvents();
    unbindDesktopStoreEvents();
  });
  const hotkeyPlatform = resolveHotkeyPlatform(desktopPlatform());
  return (
    <HotkeysProvider defaultOptions={{ platform: hotkeyPlatform }}>
      <QueryClientProvider client={queryClient}>
        <DesktopStoreProvider store={desktopStore}>
          <AppSessionStoreProvider store={sessionStore}>
            <ReaderThemeStoreProvider store={themeStore}>
              <SettingsDraftStoreProvider store={settingsDraftStore}>
                <ReaderTooltipProvider>
                  <App />
                </ReaderTooltipProvider>
              </SettingsDraftStoreProvider>
            </ReaderThemeStoreProvider>
          </AppSessionStoreProvider>
        </DesktopStoreProvider>
      </QueryClientProvider>
    </HotkeysProvider>
  );
}

function mountRoot() {
  const overlayScrollbars = installOverlayScrollbars();
  import.meta.hot?.dispose(() => {
    overlayScrollbars.dispose();
  });
  const rendererWindowKind = new URLSearchParams(window.location.search).get('window');
  const rootApp =
    rendererWindowKind === 'annotation-discussion' ? (
      <AnnotationDiscussionWindowApp />
    ) : rendererWindowKind === 'annotation-sedimentation' ? (
      <AnnotationSedimentationWindowApp />
    ) : (
      createMainWindow()
    );

  createRoot(document.getElementById('root')!).render(
    <Suspense fallback={null}>{rootApp}</Suspense>,
  );
  recordStartupTiming('react.render_scheduled');
}

if (startupUiLanguage === 'zh-CN') {
  mountRoot();
} else {
  void ensureAppI18nLanguage(startupUiLanguage).finally(mountRoot);
}
