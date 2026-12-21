import i18next from 'i18next';
import { partialMatchKey, type QueryClient } from '@tanstack/react-query';
import { normalizeUiLanguage, type DesktopStore } from '@yomitomo/shared';
import { isAppLockSettingsLocked } from '../../../app-store';
import { changeAppI18nLanguage } from '../i18n/app-i18n';
import { writeCachedUiLanguage } from '../i18n/app-language-cache';
import { libraryPageSizePersistence } from '../reading-library/library-page-size-persistence';
import {
  libraryCatalogInput,
  libraryPageCount,
  librarySelectableTypes,
  normalizeLibraryPageSize,
  resolvedLibraryAvailableTypes,
  syncStartupLibraryPrefetchHint,
} from '../reading-library/library-query-session';
import {
  libraryCatalogQueryKey,
  observedLibraryCatalogResult,
} from '../reading-library/use-library-catalog';
import {
  applyWeReadLibraryState,
  libraryCatalogTypes,
  weReadLibraryStateQuery,
} from '../reading-library/use-weread-library-session';
import type { SettingsDraftStoreApi } from '../settings/app-settings-drafts';
import type { ReaderThemeStoreApi } from '../theme/use-reader-theme-controller';
import type { DesktopStoreApi } from './app-desktop-store';
import type { AppSessionStoreApi } from './app-session';
import { getDesktopApi, getOptionalDesktopApi } from './app-desktop-api';
import { appToast } from './app-toast';
import { appUpdateStateQuery } from './use-app-update-state';

export function bindDesktopStoreEvents(desktopStore: DesktopStoreApi) {
  const { receiveStore, receiveArticlePatch, receiveCollectionPatch, receiveLibraryPinPatch } =
    desktopStore.getState();
  const desktop = getOptionalDesktopApi();
  const unsubscribes = [
    getDesktopApi().store.onUpdated(receiveStore),
    desktop?.article?.onPatched?.(receiveArticlePatch),
    desktop?.library?.collections?.onPatched?.(receiveCollectionPatch),
    desktop?.library?.pins?.onPatched?.(receiveLibraryPinPatch),
  ];
  return () => {
    for (const unsubscribe of unsubscribes) unsubscribe?.();
  };
}

export function bindMainWindowEvents(stores: {
  desktopStore: DesktopStoreApi;
  queryClient: QueryClient;
  sessionStore: AppSessionStoreApi;
  themeStore: ReaderThemeStoreApi;
}) {
  const { desktopStore, queryClient, sessionStore, themeStore } = stores;
  const unsubscribeMenuCommands = getDesktopApi().app.onMenuCommand((command) => {
    if (isStoreLocked(desktopStore.getState().store)) return;
    sessionStore.getState().actions.runMenuCommand(command);
  });
  const unsubscribeFindRelated = getDesktopApi().annotations?.discussion?.onFindRelated?.(
    (target) => {
      if (isStoreLocked(desktopStore.getState().store)) return;
      sessionStore.getState().actions.findRelated(target);
    },
  );
  const unsubscribeRevealPassage = getDesktopApi().assistant?.onRevealPassage?.((request) => {
    if (isStoreLocked(desktopStore.getState().store)) return;
    sessionStore.getState().actions.revealPassage(request);
  });
  const unsubscribeUpdateStatus = getDesktopApi().updates.onStatus((state) =>
    queryClient.setQueryData(appUpdateStateQuery.queryKey, state),
  );
  // Keep WeRead push updates active while the library surface is unmounted (e.g. in Settings)
  // so staleTime: Infinity catalog queries invalidate before returning to the library.
  const unsubscribeWeReadState = getDesktopApi().weRead?.onStateUpdated?.((nextState) => {
    void applyWeReadLibraryState(queryClient, nextState, () =>
      isStoreLocked(desktopStore.getState().store),
    );
  });
  const unsubscribeProtocolImport = getDesktopApi().article?.onProtocolImportStatus?.((event) => {
    if (isStoreLocked(desktopStore.getState().store)) return;
    if (event.status === 'started') {
      appToast.info(i18next.t('library.import.clipper.toastImporting'), {
        description: event.url,
      });
    } else if (event.status === 'imported') {
      appToast.success(i18next.t('library.import.clipper.toastImported'), {
        description: event.articleTitle || event.url,
      });
    } else if (event.status === 'duplicate') {
      appToast.info(i18next.t('library.import.clipper.toastDuplicate'), {
        description: event.articleTitle || event.url,
      });
    } else if (event.status === 'failed') {
      appToast.error(i18next.t('library.import.clipper.toastFailed'), {
        description: event.url,
      });
    }
  });
  const unbindLibraryQueryEvents = bindLibraryQueryEvents({
    desktopStore,
    queryClient,
    sessionStore,
  });
  const unbindUpdateDialogEvents = bindUpdateDialogEvents({ queryClient, sessionStore });
  const unsubscribeStore = desktopStore.subscribe((state, previousState) => {
    const store = state.store;
    const previousStore = previousState.store;
    if (store === previousStore || !store) return;
    if (isStoreLocked(store)) {
      if (!isStoreLocked(previousStore)) {
        sessionStore.getState().actions.resetForLock();
        queryClient.clear();
      }
      return;
    }
    if (store.settings !== previousStore?.settings) {
      themeStore.getState().syncFromSettings(store.settings);
    }
    const uiLanguage = normalizeUiLanguage(store.settings.uiLanguage);
    if (
      !previousStore ||
      isStoreLocked(previousStore) ||
      uiLanguage !== normalizeUiLanguage(previousStore.settings.uiLanguage)
    ) {
      writeCachedUiLanguage(uiLanguage);
      changeAppI18nLanguage(uiLanguage);
    }
  });
  return () => {
    unsubscribeStore();
    unsubscribeMenuCommands();
    unsubscribeFindRelated?.();
    unsubscribeRevealPassage?.();
    unsubscribeUpdateStatus();
    unsubscribeWeReadState?.();
    unsubscribeProtocolImport?.();
    unbindLibraryQueryEvents();
    unbindUpdateDialogEvents();
  };
}

/**
 * Opens the update dialog from update status changes, whether main pushed them, the initial read
 * returned them, or the About page wrote a manual check result.
 */
export function bindUpdateDialogEvents(stores: {
  queryClient: QueryClient;
  sessionStore: AppSessionStoreApi;
}) {
  const { queryClient, sessionStore } = stores;
  return queryClient.getQueryCache().subscribe((event) => {
    if (event.type !== 'updated' || event.action.type !== 'success') return;
    if (!partialMatchKey(event.query.queryKey, appUpdateStateQuery.queryKey)) return;
    sessionStore.getState().actions.dispatchUpdateDialog({
      type: 'updateStateChanged',
      updateState: queryClient.getQueryData(appUpdateStateQuery.queryKey) ?? null,
    });
  });
}

export function bindLibraryQueryEvents(stores: {
  desktopStore: DesktopStoreApi;
  queryClient: QueryClient;
  sessionStore: AppSessionStoreApi;
}) {
  const { desktopStore, queryClient, sessionStore } = stores;
  const { dispatchLibraryQuery } = sessionStore.getState().actions;
  const unsubscribeQueries = queryClient.getQueryCache().subscribe((event) => {
    if (event.type !== 'updated' || event.action.type !== 'success') return;
    const { queryKey } = event.query;
    if (
      !partialMatchKey(queryKey, libraryCatalogQueryKey) &&
      !partialMatchKey(queryKey, weReadLibraryStateQuery.queryKey)
    ) {
      return;
    }
    const state = sessionStore.getState().libraryQuery;
    const catalog = observedLibraryCatalogResult(queryClient, libraryCatalogInput(state));
    if (!catalog) return;
    const availableTypes = libraryCatalogTypes(
      queryClient.getQueryData(weReadLibraryStateQuery.queryKey),
    );
    if (availableTypes) {
      dispatchLibraryQuery({
        type: 'types-pruned',
        available: librarySelectableTypes(
          state.scope,
          resolvedLibraryAvailableTypes(availableTypes, catalog.itemCounts.weread),
        ),
      });
    }
    dispatchLibraryQuery({
      type: 'page-clamped',
      pageCount: libraryPageCount(catalog.totalCount, state.pageSize),
    });
  });
  const unsubscribeStore = desktopStore.subscribe(({ store }, { store: previousStore }) => {
    if (!store || store === previousStore) return;
    if (
      !previousStore ||
      previousStore.settings.onboardingCompletedAt !== store.settings.onboardingCompletedAt ||
      previousStore.settings.appLockEnabled !== store.settings.appLockEnabled ||
      previousStore.settings.appLockLocked !== store.settings.appLockLocked ||
      previousStore.settings.appLockLockOnStartup !== store.settings.appLockLockOnStartup ||
      previousStore.settings.libraryPageSize !== store.settings.libraryPageSize
    ) {
      syncStartupLibraryPrefetchHint(store.settings);
    }
    if (isStoreLocked(store)) return;
    if (store.collections !== previousStore?.collections) {
      dispatchLibraryQuery({
        type: 'collection-removed',
        existingIds: new Set(store.collections.map((collection) => collection.id)),
      });
    }
    const pageSize = normalizeLibraryPageSize(store.settings.libraryPageSize);
    if (
      previousStore &&
      pageSize === normalizeLibraryPageSize(previousStore.settings.libraryPageSize)
    ) {
      return;
    }
    libraryPageSizePersistence.observeConfirmed(pageSize);
    // An external value arriving during a save waits; a failed save rolls back to it.
    if (libraryPageSizePersistence.hasPendingSave()) return;
    if (pageSize === sessionStore.getState().libraryQuery.pageSize) return;
    dispatchLibraryQuery({ type: 'page-size-changed', pageSize });
  });
  return () => {
    unsubscribeQueries();
    unsubscribeStore();
  };
}

export function bindSettingsDraftEvents(
  desktopStore: DesktopStoreApi,
  draftStore: SettingsDraftStoreApi,
) {
  return desktopStore.subscribe((state, previousState) => {
    const { resetFromSnapshot, syncProviders } = draftStore.getState().actions;
    if (
      state.settingsSyncSnapshot &&
      state.settingsSyncSnapshot !== previousState.settingsSyncSnapshot
    ) {
      resetFromSnapshot(state.settingsSyncSnapshot);
    }
    const providers = state.store?.providers ?? [];
    const previousProviders = previousState.store?.providers ?? [];
    if (providers !== previousProviders) syncProviders(providers, previousProviders);
  });
}

function isStoreLocked(store: DesktopStore | null | undefined) {
  return Boolean(store && isAppLockSettingsLocked(store.settings));
}
