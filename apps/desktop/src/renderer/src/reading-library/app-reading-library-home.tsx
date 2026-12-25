import { HugeiconsIcon } from '@hugeicons/react';
import {
  ArrowDown01Icon,
  ArrowLeft01Icon,
  ArrowRight01Icon,
  Book02Icon,
  Cancel01Icon,
  CheckListIcon,
  FileUploadIcon,
  FilterIcon,
  Globe02Icon,
  LibraryIcon,
  Pdf01Icon,
  Search01Icon,
  SmartPhone01Icon,
  TextIcon,
  Tick01Icon,
} from '@hugeicons/core-free-icons';
import { useQueryClient } from '@tanstack/react-query';
import React, { Suspense, lazy, useMemo, useReducer, useRef } from 'react';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { useEventListener } from '@yomitomo/reader-ui/use-event-listener';
import { useStableCallback } from '@yomitomo/reader-ui/use-stable-callback';
import {
  type ResolvedAppSettings,
  type ArticleRecord,
  type ArticleSummaryRecord,
  type Collection,
  type CollectionMember,
  type ContentRef,
  type WeReadBook,
  type WeReadSettings,
} from '@yomitomo/shared';
import { useTranslation } from 'react-i18next';
import { Input } from '../components/ui/input';
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '../components/ui/select';
import { Popover, PopoverContent, PopoverTrigger } from '../components/ui/popover';
import { Button } from '../components/ui/button';
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogTitle,
} from '../components/ui/dialog';
import type {
  EbookImportProgressCallback,
  PdfImportProgressCallback,
} from '../shell/app-reading-types';
import {
  libraryCatalogItemRef,
  type LibraryCatalogItem,
  type LibraryCatalogSort,
  type LibraryCatalogStatusFilter,
  type SetLibraryPinInput,
  type TextImportCommitInput,
} from '../../../ipc-contract';
import { libraryContentSourceBaseOptions } from './app-library-content-sources';
import { LibraryHomeActions, removeDeletedHomeArticle } from './library-home-actions';
import { LibraryBulkActionBar } from './app-reading-library-bulk-bar';
import { LibraryEntityGrid } from './app-reading-library-entity-grid';
import { CollectionIcon } from './collection-icon';
import { SettingsConfirmDialog } from '../settings/app-settings-confirm-dialog';
import { appToast } from '../shell/app-toast';
import { playAppSoundEffect } from '../sound/app-sound-effects';
import {
  closeCollectionWithTransition,
  openCollectionWithTransition,
} from './collection-list-transition';
import {
  LibraryImportControls,
  useLibraryImportDialogs,
  type ArticleImportResult,
} from './app-reading-library-imports';
import {
  contentRefKey,
  libraryEntityPinTarget,
  libraryItemTitle,
} from './app-reading-library-entities';
import { useLibrarySearchClearDissolve } from './app-reading-library-search-clear-dissolve';

const BulkAddToCollectionsDialog = lazy(() =>
  import('./app-reading-library-item-dialogs').then((module) => ({
    default: module.BulkAddToCollectionsDialog,
  })),
);

const LibraryCollectionEmpty = lazy(() =>
  import('./app-reading-library-collection-empty').then((module) => ({
    default: module.LibraryCollectionEmpty,
  })),
);
const CollectionPickerDialog = lazy(() =>
  import('./app-reading-library-collection-picker').then((module) => ({
    default: module.CollectionPickerDialog,
  })),
);
const EditArticleMetadataDialog = lazy(() =>
  import('./app-reading-library-item-dialogs').then((module) => ({
    default: module.EditArticleMetadataDialog,
  })),
);
const ItemCollectionsDialog = lazy(() =>
  import('./app-reading-library-item-dialogs').then((module) => ({
    default: module.ItemCollectionsDialog,
  })),
);
import { useLibraryFileDrop } from './use-library-file-drop';
import type { LibraryTypeFilter } from './library-filter-types';
import {
  LibraryImportEntryGrid,
  type LibraryImportEntryHandlers,
} from './app-reading-library-import-entries';
import { libraryEmptyReason, type LibraryEmptyMessageKey } from './library-empty-reason';
import {
  LIBRARY_PAGE_SIZE_OPTIONS,
  LIBRARY_SORT_OPTIONS,
  LIBRARY_STATUS_FILTER_OPTIONS,
} from './library-query-session';
import type { LibraryQuerySession } from './use-library-query-session';

const TYPE_FILTER_ICONS: Record<LibraryTypeFilter, React.ReactNode> = {
  collection: <HugeiconsIcon icon={CollectionIcon} size={15} />,
  web: <HugeiconsIcon icon={Globe02Icon} size={15} />,
  ebook: <HugeiconsIcon icon={Book02Icon} size={15} />,
  pdf: <HugeiconsIcon icon={Pdf01Icon} size={15} />,
  text: <HugeiconsIcon icon={TextIcon} size={15} />,
  weread: <HugeiconsIcon icon={SmartPhone01Icon} size={15} />,
};

type LibraryHomeContent = {
  collectionMembers: CollectionMember[];
  collections: Collection[];
};

type LibraryHomeImports = {
  onImportEbookFile: (
    file: File,
    onProgress?: EbookImportProgressCallback,
  ) => Promise<ArticleImportResult>;
  onImportPdfFile: (
    file: File,
    onProgress?: PdfImportProgressCallback,
  ) => Promise<ArticleImportResult>;
  onImportArticleUrl: (
    url: string,
    requestId?: string,
    options?: { interactive?: boolean },
  ) => Promise<ArticleImportResult>;
  onCancelArticleImport?: (requestId: string) => Promise<boolean> | boolean;
  onCommitTextImport: (input: TextImportCommitInput) => Promise<unknown>;
};

type LibraryHomeItemActions = {
  onDeleteArticle: (articleId: string, options?: { silent?: boolean }) => Promise<boolean>;
  onOpenArticle: (article: ArticleRecord | ArticleSummaryRecord) => void;
  onOpenWeReadBook: (book: WeReadBook) => void;
  onOpenWeReadExternal: (book: WeReadBook) => void;
  onSetLibraryPin: (
    input: SetLibraryPinInput,
    options?: { silent?: boolean },
  ) => Promise<boolean | void> | void;
  onUpdateArticleMetadata: (input: {
    articleId: string;
    title: string;
    byline?: string;
  }) => Promise<void>;
};

type LibraryHomeCollectionActions = {
  onCreateCollection: (name: string) => Promise<Collection>;
  onRenameCollection: (collectionId: string, name: string) => Promise<void> | void;
  onDeleteCollection: (collectionId: string) => Promise<void> | void;
  onAddCollectionMembers: (collectionId: string, members: ContentRef[]) => Promise<void> | void;
  onRemoveCollectionMember: (
    collectionId: string,
    member: ContentRef,
    options?: { silent?: boolean },
  ) => Promise<void> | void;
};

type LibraryHomeSettingsControl = {
  settings: ResolvedAppSettings;
};

type LibraryHomeWeReadControl = {
  openMessage: string;
  settings: WeReadSettings;
  syncing: boolean;
  onOpenDataSources?: () => void;
  onSync: () => void;
};

type LibraryHomeProps = {
  catalogRevision: unknown;
  collectionActions: LibraryHomeCollectionActions;
  content: LibraryHomeContent;
  imports: LibraryHomeImports;
  itemActions: LibraryHomeItemActions;
  querySession: LibraryQuerySession;
  settingsControl: LibraryHomeSettingsControl;
  weRead: LibraryHomeWeReadControl;
};

export function LibraryHome({
  catalogRevision,
  collectionActions,
  content,
  imports,
  itemActions,
  querySession,
  settingsControl,
  weRead,
}: LibraryHomeProps) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const { collectionMembers, collections } = content;
  const {
    onAddCollectionMembers,
    onCreateCollection,
    onDeleteCollection,
    onRemoveCollectionMember,
    onRenameCollection,
  } = collectionActions;
  const {
    onCancelArticleImport,
    onCommitTextImport,
    onImportArticleUrl,
    onImportEbookFile,
    onImportPdfFile,
  } = imports;
  const {
    onDeleteArticle,
    onOpenArticle,
    onOpenWeReadBook,
    onOpenWeReadExternal,
    onSetLibraryPin,
    onUpdateArticleMetadata,
  } = itemActions;
  const { settings } = settingsControl;
  const {
    onOpenDataSources,
    onSync: onSyncWeRead,
    openMessage: wereadOpenMessage,
    settings: wereadSettings,
    syncing: wereadSyncing,
  } = weRead;
  const [
    {
      collectionNameDialog,
      editingArticle,
      managingCollectionsItem,
      pickerCollectionId,
      typeMenuOpen,
    },
    dispatchOverlay,
  ] = useReducer(libraryHomeOverlayReducer, initialLibraryHomeOverlays);
  const [selectionState, dispatchSelection] = useReducer(
    libraryBulkSelectionReducer,
    initialLibraryBulkSelection,
  );
  const searchInputRef = useRef<HTMLInputElement | null>(null);
  const leavingPagePanel = useRef<PagePanelSnapshot | null>(null);
  const {
    actions: libraryQueryActions,
    availableTypes,
    catalog: catalogState,
    pageCount,
    state: libraryQuery,
  } = querySession;
  const { page, pageSize, searchQuery, selectedTypes, sort, statusFilter } = libraryQuery;
  const activeCollectionId =
    libraryQuery.scope.kind === 'collection' ? libraryQuery.scope.collectionId : null;
  const activeCollection = activeCollectionId
    ? collections.find((collection) => collection.id === activeCollectionId) || null
    : null;
  const pickerCollection = pickerCollectionId
    ? collections.find((collection) => collection.id === pickerCollectionId) || null
    : null;
  const remoteCatalog = catalogState.result;
  const catalogPending = catalogState.status === 'loading' && !remoteCatalog;
  const selectedTypesKey = useMemo(() => [...selectedTypes].toSorted().join(','), [selectedTypes]);
  const wereadAvailable = availableTypes.includes('weread');
  const activeCollectionMemberCount = activeCollection
    ? collectionMembers.filter((member) => member.collectionId === activeCollection.id).length
    : 0;
  const itemTypeOptions = useMemo(
    () =>
      libraryContentSourceBaseOptions()
        .filter((option) => availableTypes.includes(option.value))
        .map((option) => ({ value: option.value as LibraryTypeFilter, label: option.label })),
    [availableTypes],
  );
  const typeOptions = useMemo<{ value: LibraryTypeFilter; label: string }[]>(() => {
    if (activeCollection) return itemTypeOptions;
    return [
      { value: 'collection' as const, label: t('library.sources.collection') },
      ...itemTypeOptions,
    ];
  }, [activeCollection, itemTypeOptions, t]);
  const pickerTypeOptions = useMemo(
    () => [{ value: 'all' as const, label: t('library.typeFilter.all') }, ...itemTypeOptions],
    [itemTypeOptions, t],
  );
  const selectedTypeChips = useMemo(
    () => typeOptions.filter((option) => selectedTypes.has(option.value)),
    [typeOptions, selectedTypes],
  );
  const singleSelectedType = selectedTypes.size === 1 ? [...selectedTypes][0] : null;
  const catalog = remoteCatalog || {
    entities: [],
    itemCounts: { web: 0, ebook: 0, pdf: 0, text: 0, weread: 0 },
    page,
    pageSize,
    query: searchQuery,
    totalCount: 0,
    unfilteredCount: 0,
  };
  const defaultHome =
    libraryQuery.scope.kind === 'library' &&
    catalog.page === 1 &&
    !searchQuery &&
    selectedTypes.size === 0 &&
    sort === 'recent' &&
    statusFilter === 'all';
  const activeItemsLength = catalog.totalCount;
  const pageEntities = catalog.entities;
  const selectablePageItems = useMemo(
    () => pageEntities.filter((entity): entity is LibraryCatalogItem => entity.kind === 'item'),
    [pageEntities],
  );
  const selectionScopeKey = `${activeCollectionId ?? 'library'}|${searchQuery}|${selectedTypesKey}|${sort}|${statusFilter}|${page}|${pageSize}`;
  const isCurrentSelectionScope = selectionState.scopeKey === selectionScopeKey;
  const selectMode = isCurrentSelectionScope && selectionState.active;
  const bulkBusy = isCurrentSelectionScope && selectionState.busy;
  const bulkDialog = isCurrentSelectionScope ? selectionState.dialog : null;
  const bulkCollectionsOpen = bulkDialog === 'collections';
  const bulkDeleteConfirmOpen = bulkDialog === 'delete';
  const selectedKeys = isCurrentSelectionScope ? selectionState.selectedKeys : EMPTY_SELECTED_KEYS;
  const selectedItems = useMemo(
    () =>
      selectablePageItems.filter((item) =>
        selectedKeys.has(contentRefKey(libraryCatalogItemRef(item))),
      ),
    [selectablePageItems, selectedKeys],
  );
  const bulkBarVisible = selectMode && selectedItems.length > 0;
  const selectedMemberRefs = useMemo(
    () => selectedItems.map(libraryCatalogItemRef),
    [selectedItems],
  );
  const selectedArticles = useMemo(
    () =>
      selectedItems.filter(
        (item): item is Extract<LibraryCatalogItem, { source: 'article' }> =>
          item.source === 'article',
      ),
    [selectedItems],
  );
  const allPageItemsSelected =
    selectablePageItems.length > 0 &&
    selectablePageItems.every((item) =>
      selectedKeys.has(contentRefKey(libraryCatalogItemRef(item))),
    );
  const allSelectedPinned = selectedItems.length > 0 && selectedItems.every((item) => item.pinned);
  const pageNumbers = useMemo(() => {
    const visibleCount = Math.min(5, pageCount);
    const start = Math.min(
      Math.max(1, page - Math.floor(visibleCount / 2)),
      pageCount - visibleCount + 1,
    );
    return Array.from({ length: visibleCount }, (_, index) => start + index);
  }, [page, pageCount]);
  const footerCountLabel = activeCollection
    ? t('library.collection.total', { count: activeItemsLength })
    : singleSelectedType
      ? t(`library.total.${singleSelectedType}`, { count: activeItemsLength })
      : t('library.total.all', { count: activeItemsLength });
  const libraryHasItems = Object.values(catalog.itemCounts).some((count) => count > 0);
  // The direction lives on the mounted panel, not the parent, so the old page does not restart
  // its entrance while the next page loads. The old page is gone once React swaps the keyed
  // panel, so its exit slides a detached copy.
  const pagePanelRef = useStableCallback((node: HTMLDivElement) => {
    const direction = libraryQuery.pageTransition;
    const leaving = leavingPagePanel.current;
    leavingPagePanel.current = null;
    if (direction !== 'none') {
      node.dataset.pageEnter = direction;
      if (leaving && leaving.source !== node) showLeavingPagePanel(node, leaving, direction);
    }
    return () => {
      leavingPagePanel.current = snapshotPagePanel(node);
    };
  });
  const emptyReason = libraryEmptyReason(
    activeCollection
      ? {
          scope: 'collection',
          filteredCount: activeItemsLength,
          hasFilter: statusFilter !== 'all' || selectedTypes.size > 0,
          libraryHasItems,
          searchQuery,
        }
      : {
          scope: 'library',
          unfilteredCount: catalog.unfilteredCount,
          selectedType: singleSelectedType,
          wereadConfigured: wereadSettings.configured,
        },
  );
  const importArticleUrl = async (
    url: string,
    requestId?: string,
    options?: { interactive?: boolean },
  ) => onImportArticleUrl(url, requestId, options);
  const importEbookFile = async (file: File, onProgress?: EbookImportProgressCallback) =>
    onImportEbookFile(file, onProgress);
  const importPdfFile = async (file: File, onProgress?: PdfImportProgressCallback) =>
    onImportPdfFile(file, onProgress);
  const importDialogs = useLibraryImportDialogs({
    settings,
    onImportArticleUrl: importArticleUrl,
    onImportEbookFile: importEbookFile,
    onImportPdfFile: importPdfFile,
    onCancelArticleImport,
    onCommitTextImport,
    onOpenArticle,
  });
  const fileDrop = useLibraryFileDrop({
    disabled: Boolean(
      importDialogs.active ||
      bulkCollectionsOpen ||
      bulkDeleteConfirmOpen ||
      collectionNameDialog ||
      pickerCollection ||
      editingArticle ||
      managingCollectionsItem,
    ),
    settings,
    onImportEbookFile: importEbookFile,
    onImportPdfFile: importPdfFile,
    onCommitTextImport,
  });

  const hasBlockingOverlay = Boolean(
    typeMenuOpen ||
    bulkCollectionsOpen ||
    bulkDeleteConfirmOpen ||
    collectionNameDialog ||
    pickerCollection ||
    editingArticle ||
    managingCollectionsItem ||
    importDialogs.active,
  );

  const exitSelectMode = useStableCallback(() => {
    dispatchSelection({ type: 'exited', scopeKey: selectionScopeKey });
  });

  useEventListener(
    typeof window !== 'undefined' ? window : null,
    'keydown',
    (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || event.defaultPrevented) return;
      if (!selectMode || hasBlockingOverlay || bulkBusy) return;
      exitSelectMode();
    },
  );

  const handleBulkTogglePin = async () => {
    if (selectedItems.length === 0 || bulkBusy) return;
    const runScopeKey = selectionScopeKey;
    const nextPinned = !allSelectedPinned;
    const targets = selectedItems.filter((item) => item.pinned !== nextPinned);
    const itemsToUpdate = targets.length > 0 ? targets : selectedItems;
    dispatchSelection({ type: 'busyChanged', scopeKey: runScopeKey, busy: true });
    let succeeded = 0;
    let failed = 0;
    for (const item of itemsToUpdate) {
      try {
        const result = await onSetLibraryPin(
          {
            target: libraryEntityPinTarget(item),
            pinned: nextPinned,
          },
          { silent: true },
        );
        if (result === false) failed += 1;
        else succeeded += 1;
      } catch {
        failed += 1;
      }
    }
    dispatchSelection({ type: 'busyChanged', scopeKey: runScopeKey, busy: false });
    if (succeeded > 0 && failed === 0) {
      appToast.success(
        t(nextPinned ? 'library.bulk.pinnedToast' : 'library.bulk.unpinnedToast', {
          count: succeeded,
        }),
      );
      exitSelectMode();
    } else if (succeeded > 0 && failed > 0) {
      appToast.warning(
        t(nextPinned ? 'library.bulk.pinPartialToast' : 'library.bulk.unpinPartialToast', {
          succeeded,
          failed,
        }),
      );
      exitSelectMode();
    } else if (failed > 0) {
      appToast.error(t('library.collection.pinSaveFailed'));
    }
  };

  const handleBulkRemoveFromCollection = async () => {
    if (!activeCollection || selectedItems.length === 0 || bulkBusy) return;
    const runScopeKey = selectionScopeKey;
    dispatchSelection({ type: 'busyChanged', scopeKey: runScopeKey, busy: true });
    let succeeded = 0;
    let failed = 0;
    for (const item of selectedItems) {
      try {
        await removeCollectionMember(activeCollection.id, libraryCatalogItemRef(item), {
          silent: true,
        });
        succeeded += 1;
      } catch {
        failed += 1;
      }
    }
    dispatchSelection({ type: 'busyChanged', scopeKey: runScopeKey, busy: false });
    if (succeeded > 0 && failed === 0) {
      appToast.success(t('library.bulk.removedFromCollectionToast', { count: succeeded }));
      exitSelectMode();
    } else if (succeeded > 0 && failed > 0) {
      appToast.warning(t('library.bulk.removeFromCollectionPartialToast', { succeeded, failed }));
      exitSelectMode();
    } else if (failed > 0) {
      appToast.error(t('library.bulk.removeFromCollectionFailedToast', { count: failed }));
    }
  };

  const handleBulkDeleteConfirm = async () => {
    dispatchSelection({ type: 'dialogChanged', scopeKey: selectionScopeKey, dialog: null });
    if (selectedArticles.length === 0 || bulkBusy) return;
    const runScopeKey = selectionScopeKey;
    // Each delete updates the shelf, but the home previews only need the final revision.
    dispatchSelection({
      type: 'busyChanged',
      scopeKey: runScopeKey,
      busy: true,
      previewRevision: catalogRevision,
    });
    let succeeded = 0;
    for (const item of selectedArticles) {
      try {
        const deleted = await onDeleteArticle(item.article.id, { silent: true });
        if (!deleted) continue;
      } catch {
        continue;
      }
      succeeded += 1;
      removeDeletedHomeArticle(queryClient, catalogRevision, item.article.id);
    }
    const failed = selectedArticles.length - succeeded;
    dispatchSelection({ type: 'busyChanged', scopeKey: runScopeKey, busy: false });
    if (succeeded > 0) {
      playAppSoundEffect('library.delete_item', settings);
    }
    if (succeeded > 0 && failed === 0) {
      appToast.success(t('library.bulk.deletedToast', { count: succeeded }));
      exitSelectMode();
    } else if (succeeded > 0 && failed > 0) {
      appToast.warning(t('library.bulk.deletePartialToast', { succeeded, failed }));
      exitSelectMode();
    } else if (failed > 0) {
      appToast.error(t('library.bulk.deleteFailedToast', { count: failed }));
    }
  };

  const createCollection = async (name: string) => {
    const collection = await onCreateCollection(name);
    libraryQueryActions.openCollection(collection.id);
  };
  const renameCollection = async (collectionId: string, name: string) => {
    await onRenameCollection(collectionId, name);
  };
  const deleteCollection = async (collectionId: string) => {
    await onDeleteCollection(collectionId);
    if (activeCollectionId === collectionId) libraryQueryActions.closeCollection();
  };
  const addCollectionMembers = async (collectionId: string, members: ContentRef[]) => {
    if (members.length === 0) return;
    await onAddCollectionMembers(collectionId, members);
  };
  const removeCollectionMember = async (
    collectionId: string,
    member: ContentRef,
    options?: { silent?: boolean },
  ) => {
    await onRemoveCollectionMember(collectionId, member, options);
  };
  const searchClear = useLibrarySearchClearDissolve({
    inputRef: searchInputRef,
    onQueryChange: libraryQueryActions.updateSearchQuery,
    query: searchQuery,
  });
  const searchPlaceholder = activeCollection
    ? t('library.collection.searchPlaceholder')
    : t('library.searchPlaceholder');

  return (
    <section
      className={[
        'library-home is-mixed',
        fileDrop.dragging ? 'is-file-dragging' : '',
        bulkBarVisible ? 'is-bulk-bar-open' : '',
      ]
        .filter(Boolean)
        .join(' ')}
      aria-label={t('library.title')}
      {...fileDrop.handlers}
    >
      <header className="library-home-header" ref={measureLibraryHeader}>
        <div className="library-home-header-main">
          {activeCollection ? (
            <ReaderTooltip
              content={t('library.collection.back')}
              onlyWhenTruncated
              side="bottom"
              truncateSelector="span"
            >
              <button
                className="library-collection-inline-back"
                type="button"
                aria-label={t('library.collection.back')}
                onClick={() =>
                  closeCollectionWithTransition(
                    activeCollection.id,
                    libraryQueryActions.closeCollection,
                  )
                }
              >
                <HugeiconsIcon icon={ArrowLeft01Icon} size={16} />
                <span>{t('library.title')}</span>
              </button>
            </ReaderTooltip>
          ) : null}
          <div className="library-search-typed">
            <Popover
              open={typeMenuOpen}
              onOpenChange={(open) => dispatchOverlay({ type: 'typeMenuOpenChanged', open })}
            >
              <PopoverTrigger asChild>
                <button
                  className="library-type-filter-button"
                  type="button"
                  aria-label={t('library.typeFilter.label')}
                >
                  {selectedTypes.size === 0 ? (
                    <span>{t('library.typeFilter.allShort')}</span>
                  ) : (
                    <HugeiconsIcon icon={FilterIcon} size={15} aria-hidden="true" />
                  )}
                  <HugeiconsIcon icon={ArrowDown01Icon} size={14} aria-hidden="true" />
                </button>
              </PopoverTrigger>
              <PopoverContent align="start" className="library-type-filter-menu" sideOffset={10}>
                <div className="library-type-filter-menu-head">
                  <span>{t('library.typeFilter.menuTitle')}</span>
                  {selectedTypes.size > 0 ? (
                    <button type="button" onClick={libraryQueryActions.resetTypes}>
                      {t('library.typeFilter.reset')}
                    </button>
                  ) : null}
                </div>
                {typeOptions.map((option) => {
                  const checked = selectedTypes.has(option.value);
                  return (
                    <button
                      className={
                        checked ? 'library-type-filter-option is-on' : 'library-type-filter-option'
                      }
                      type="button"
                      role="menuitemcheckbox"
                      aria-checked={checked}
                      key={option.value}
                      onClick={() => libraryQueryActions.toggleType(option.value)}
                    >
                      <span className="library-type-filter-check">
                        {checked ? <HugeiconsIcon icon={Tick01Icon} size={13} /> : null}
                      </span>
                      <span className="library-type-filter-option-icon" aria-hidden="true">
                        {TYPE_FILTER_ICONS[option.value]}
                      </span>
                      <span className="library-type-filter-option-label">{option.label}</span>
                    </button>
                  );
                })}
              </PopoverContent>
            </Popover>
            <div className="library-search-field">
              {selectedTypeChips.length > 0 ? (
                <span className="library-type-filter-chips">
                  {selectedTypeChips.slice(0, 2).map((chip) => (
                    <span className="library-type-filter-chip" key={chip.value}>
                      {chip.label}
                      <button
                        className="library-type-filter-chip-remove"
                        type="button"
                        aria-label={t('library.typeFilter.remove', { type: chip.label })}
                        onClick={() => libraryQueryActions.toggleType(chip.value)}
                      >
                        <HugeiconsIcon icon={Cancel01Icon} size={9} strokeWidth={2.6} />
                      </button>
                    </span>
                  ))}
                  {selectedTypeChips.length > 2 ? (
                    <ReaderTooltip
                      content={selectedTypeChips
                        .slice(2)
                        .map((chip) => chip.label)
                        .join('、')}
                      side="bottom"
                    >
                      <button
                        className="library-type-filter-chip"
                        type="button"
                        onClick={() => dispatchOverlay({ type: 'typeMenuOpenChanged', open: true })}
                      >
                        +{selectedTypeChips.length - 2}
                      </button>
                    </ReaderTooltip>
                  ) : null}
                </span>
              ) : null}
              <div
                ref={searchClear.wrapRef}
                className={[
                  'library-search-input-clear t-clear',
                  searchQuery ? 'has-value' : '',
                  searchClear.clearing ? 'is-clearing' : '',
                ]
                  .filter(Boolean)
                  .join(' ')}
              >
                <Input
                  ref={searchInputRef}
                  type="search"
                  value={searchQuery}
                  placeholder={searchPlaceholder}
                  aria-label={t('library.searchLabel')}
                  onChange={(event) =>
                    libraryQueryActions.updateSearchQuery(event.currentTarget.value)
                  }
                />
                <HugeiconsIcon
                  className="library-search-icon"
                  icon={Search01Icon}
                  size={15}
                  aria-hidden="true"
                />
                <div ref={searchClear.mirrorRef} className="t-clear-mirror" aria-hidden="true">
                  {searchClear.mirrorText}
                </div>
                <div
                  ref={searchClear.placeholderRef}
                  className="t-clear-placeholder"
                  aria-hidden="true"
                >
                  {searchPlaceholder}
                </div>
                <div ref={searchClear.glowRef} className="t-clear-glow" aria-hidden="true" />
                {searchQuery ? (
                  <button
                    className="library-search-clear-button t-clear-btn"
                    type="button"
                    aria-label={t('library.clearSearch')}
                    onClick={searchClear.clearWithDissolve}
                    onMouseDown={searchClear.preserveFocus}
                    onPointerDown={searchClear.preserveFocus}
                  >
                    <HugeiconsIcon icon={Cancel01Icon} size={15} />
                  </button>
                ) : null}
              </div>
            </div>
          </div>
          <div className="library-home-actions">
            <Select
              value={statusFilter}
              onValueChange={(value) =>
                libraryQueryActions.changeStatusFilter(value as LibraryCatalogStatusFilter)
              }
            >
              <SelectTrigger
                className={
                  statusFilter !== 'all'
                    ? 'library-query-select-trigger is-active'
                    : 'library-query-select-trigger'
                }
                aria-label={t('library.statusFilter.label')}
              >
                <SelectValue>{t(`library.statusFilter.${statusFilter}`)}</SelectValue>
              </SelectTrigger>
              <SelectContent className="theme-select-content">
                <SelectGroup>
                  {LIBRARY_STATUS_FILTER_OPTIONS.map((option) => (
                    <SelectItem value={option} key={option}>
                      {t(`library.statusFilter.${option}`)}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
            <Select
              value={sort}
              onValueChange={(value) => libraryQueryActions.changeSort(value as LibraryCatalogSort)}
            >
              <SelectTrigger
                className="library-query-select-trigger"
                aria-label={t('library.sort.label')}
              >
                <SelectValue>{t(`library.sort.${sort}`)}</SelectValue>
              </SelectTrigger>
              <SelectContent className="theme-select-content">
                <SelectGroup>
                  {LIBRARY_SORT_OPTIONS.map((option) => (
                    <SelectItem value={option} key={option}>
                      {t(`library.sort.${option}`)}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
            {activeItemsLength > 0 ? (
              <button
                className={
                  selectMode ? 'library-select-mode-toggle is-active' : 'library-select-mode-toggle'
                }
                type="button"
                aria-pressed={selectMode}
                disabled={selectablePageItems.length === 0 && !selectMode}
                onClick={() =>
                  dispatchSelection({ type: 'modeToggled', scopeKey: selectionScopeKey })
                }
              >
                <HugeiconsIcon icon={CheckListIcon} size={15} aria-hidden="true" />
                <span>
                  {selectMode ? t('library.bulk.cancelSelect') : t('library.bulk.select')}
                </span>
              </button>
            ) : null}
            <LibraryImportControls
              weReadSyncDisabled={!wereadSettings.configured || wereadSyncing}
              weReadSyncVisible={wereadAvailable}
              weReadSyncing={wereadSyncing}
              onAddWebArticle={importDialogs.openArticleImport}
              onAddEbook={importDialogs.openEbookImport}
              onAddPdf={importDialogs.openPdfImport}
              onAddText={importDialogs.openTextImport}
              onCreateCollection={
                activeCollection
                  ? undefined
                  : () => dispatchOverlay({ type: 'collectionCreateRequested' })
              }
              onOpenCollectionPicker={
                activeCollection
                  ? () =>
                      dispatchOverlay({
                        type: 'collectionPickerOpened',
                        collectionId: activeCollection.id,
                      })
                  : undefined
              }
              onSyncWeRead={onSyncWeRead}
            />
            {wereadOpenMessage ? <p className="library-inline-error">{wereadOpenMessage}</p> : null}
          </div>
        </div>
      </header>
      <div className="library-home-body">
        <div
          className="library-source-panel"
          id="library-source-panel-all"
          role="tabpanel"
          aria-label={t('library.groups.all')}
          aria-busy={catalogPending || undefined}
          data-list-scope={activeCollectionId ?? 'library'}
        >
          <div
            className="library-page-panel"
            key={`${selectedTypesKey}-${sort}-${statusFilter}-${catalog.page}`}
            ref={pagePanelRef}
          >
            {catalogPending ? (
              <div
                className="library-skeleton-grid"
                role="status"
                aria-label={t('library.catalog.loading')}
              >
                <span className="sr-only">{t('library.catalog.loading')}</span>
                {[0, 1, 2, 3, 4, 5, 6, 7].map((index) => (
                  <div className="library-skeleton-card" key={index} aria-hidden="true">
                    <b />
                    <i />
                    <em />
                  </div>
                ))}
              </div>
            ) : catalogState.status === 'error' && !remoteCatalog ? (
              <LibraryEmptyState
                icon={<HugeiconsIcon icon={LibraryIcon} size={30} />}
                title={t('library.catalog.loadFailed')}
              >
                {t('library.catalog.loadFailedDescription')}
              </LibraryEmptyState>
            ) : activeItemsLength > 0 ? (
              <LibraryEntityGrid
                header={
                  defaultHome && libraryHasItems ? (
                    <LibraryHomeActions
                      catalogRevision={selectionState.previewRevision ?? catalogRevision}
                      onOpenArticle={onOpenArticle}
                    />
                  ) : null
                }
                activeCollectionId={activeCollection?.id || null}
                actions={{
                  deleteArticle: (article) => onDeleteArticle(article.id),
                  deleteCollection: (collection) => void deleteCollection(collection.id),
                  editArticleMetadata: (article) =>
                    dispatchOverlay({ type: 'articleMetadataEditRequested', article }),
                  manageItemCollections: (entity) =>
                    dispatchOverlay({ type: 'itemCollectionsOpened', item: entity }),
                  openArticle: onOpenArticle,
                  openCollection: (collection) =>
                    openCollectionWithTransition(collection.id, () =>
                      libraryQueryActions.openCollection(collection.id),
                    ),
                  openCollectionPicker: (collection) =>
                    dispatchOverlay({
                      type: 'collectionPickerOpened',
                      collectionId: collection.id,
                    }),
                  openWeReadBook: onOpenWeReadBook,
                  openWeReadExternal: onOpenWeReadExternal,
                  removeCollectionMember: activeCollection
                    ? (entity) =>
                        void removeCollectionMember(
                          activeCollection.id,
                          libraryCatalogItemRef(entity),
                        )
                    : undefined,
                  renameCollection: (collection) =>
                    dispatchOverlay({ type: 'collectionRenameRequested', collection }),
                  setPinned: (entity, pinned) =>
                    void onSetLibraryPin({ target: libraryEntityPinTarget(entity), pinned }),
                }}
                entities={pageEntities}
                selection={{
                  active: selectMode,
                  selectedKeys,
                  onToggleItem: (item) =>
                    dispatchSelection({
                      type: 'itemToggled',
                      scopeKey: selectionScopeKey,
                      item,
                    }),
                }}
              />
            ) : emptyReason.variant === 'first-use' ? (
              <LibraryFirstUseEmpty
                weReadConfigured={wereadSettings.configured}
                weReadSyncing={wereadSyncing}
                onAddWebArticle={importDialogs.openArticleImport}
                onAddEbook={importDialogs.openEbookImport}
                onAddPdf={importDialogs.openPdfImport}
                onSyncWeRead={onSyncWeRead}
                onConnectWeRead={onOpenDataSources}
              />
            ) : emptyReason.variant === 'collection' && activeCollection ? (
              <Suspense fallback={null}>
                <LibraryCollectionEmpty
                  catalogRevision={catalogRevision}
                  collection={activeCollection}
                  libraryHasItems={emptyReason.libraryHasItems}
                  weReadConfigured={wereadSettings.configured}
                  weReadSyncing={wereadSyncing}
                  onAddExisting={() =>
                    dispatchOverlay({
                      type: 'collectionPickerOpened',
                      collectionId: activeCollection.id,
                    })
                  }
                  onAddMember={(member) => addCollectionMembers(activeCollection.id, [member])}
                  onAddWebArticle={importDialogs.openArticleImport}
                  onAddEbook={importDialogs.openEbookImport}
                  onAddPdf={importDialogs.openPdfImport}
                  onSyncWeRead={onSyncWeRead}
                  onConnectWeRead={onOpenDataSources}
                />
              </Suspense>
            ) : emptyReason.variant === 'message' ? (
              <LibraryMessageEmpty messageKey={emptyReason.messageKey} t={t} />
            ) : null}
          </div>
        </div>
      </div>
      {bulkBarVisible ? (
        <LibraryBulkActionBar
          allPageItemsSelected={allPageItemsSelected}
          allSelectedPinned={allSelectedPinned}
          busy={bulkBusy}
          deletableCount={selectedArticles.length}
          inCollectionScope={Boolean(activeCollection)}
          selectedCount={selectedItems.length}
          onAddToCollection={() =>
            dispatchSelection({
              type: 'dialogChanged',
              scopeKey: selectionScopeKey,
              dialog: 'collections',
            })
          }
          onCancel={exitSelectMode}
          onDelete={() =>
            dispatchSelection({
              type: 'dialogChanged',
              scopeKey: selectionScopeKey,
              dialog: 'delete',
            })
          }
          onRemoveFromCollection={
            activeCollection ? () => void handleBulkRemoveFromCollection() : undefined
          }
          onTogglePin={() => void handleBulkTogglePin()}
          onToggleSelectAllOnPage={() =>
            dispatchSelection({
              type: 'pageSelectionToggled',
              scopeKey: selectionScopeKey,
              items: selectablePageItems,
              selectAll: !allPageItemsSelected,
            })
          }
        />
      ) : null}
      <div className="library-home-bottom" ref={measureLibraryBottom}>
        {catalogState.status === 'error' && remoteCatalog ? (
          <p className="library-inline-error" role="status">
            {t('library.catalog.loadFailedStale')}
          </p>
        ) : null}
        {activeItemsLength > 0 ? (
          <footer
            className={pageCount > 1 ? 'library-home-footer' : 'library-home-footer is-compact'}
          >
            {activeCollection ? (
              <span className="library-collection-footer-label">
                <strong>{activeCollection.name}</strong>
                <span className="library-count-stat">
                  <HugeiconsIcon icon={CollectionIcon} size={13} />
                  <span className="library-count-value">{activeCollectionMemberCount}</span>
                </span>
              </span>
            ) : (
              <span>{footerCountLabel}</span>
            )}
            {pageCount > 1 ? (
              <div className="library-pagination" aria-label={t('library.pagination.label')}>
                <button
                  type="button"
                  aria-label={t('library.pagination.previous')}
                  disabled={page === 1}
                  onClick={() => libraryQueryActions.changePage(Math.max(1, page - 1))}
                >
                  <HugeiconsIcon icon={ArrowLeft01Icon} size={16} />
                </button>
                {pageNumbers.map((pageNumber) => (
                  <button
                    className={pageNumber === page ? 'is-active' : undefined}
                    type="button"
                    aria-current={pageNumber === page ? 'page' : undefined}
                    key={pageNumber}
                    onClick={() => libraryQueryActions.changePage(pageNumber)}
                  >
                    {pageNumber}
                  </button>
                ))}
                <button
                  type="button"
                  aria-label={t('library.pagination.next')}
                  disabled={page === pageCount}
                  onClick={() => libraryQueryActions.changePage(Math.min(pageCount, page + 1))}
                >
                  <HugeiconsIcon icon={ArrowRight01Icon} size={16} />
                </button>
              </div>
            ) : null}
            <Select
              value={String(pageSize)}
              onValueChange={(value) => libraryQueryActions.changePageSize(Number(value))}
            >
              <SelectTrigger
                className="library-page-size-trigger"
                aria-label={t('library.pagination.pageSize')}
              >
                <SelectValue>
                  {t('library.pagination.pageSizeOption', { count: pageSize })}
                </SelectValue>
              </SelectTrigger>
              <SelectContent className="theme-select-content">
                <SelectGroup>
                  {LIBRARY_PAGE_SIZE_OPTIONS.map((option) => (
                    <SelectItem value={String(option)} key={option}>
                      {t('library.pagination.pageSizeOption', { count: option })}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
          </footer>
        ) : null}
      </div>
      {collectionNameDialog ? (
        <CollectionNameDialog
          dialog={collectionNameDialog}
          onClose={() => dispatchOverlay({ type: 'collectionNameDialogClosed' })}
          onCreate={createCollection}
          onRename={renameCollection}
        />
      ) : null}
      {pickerCollection ? (
        <Suspense fallback={null}>
          <CollectionPickerDialog
            catalogRevision={catalogRevision}
            collection={pickerCollection}
            typeOptions={pickerTypeOptions}
            onAddMembers={(members) => addCollectionMembers(pickerCollection.id, members)}
            onClose={() => dispatchOverlay({ type: 'collectionPickerClosed' })}
          />
        </Suspense>
      ) : null}
      {editingArticle ? (
        <Suspense fallback={null}>
          <EditArticleMetadataDialog
            article={editingArticle}
            onClose={() => dispatchOverlay({ type: 'articleMetadataEditClosed' })}
            onSave={onUpdateArticleMetadata}
          />
        </Suspense>
      ) : null}
      {managingCollectionsItem ? (
        <Suspense fallback={null}>
          <ItemCollectionsDialog
            collections={collections}
            collectionMembers={collectionMembers}
            itemTitle={libraryItemTitle(managingCollectionsItem)}
            memberRef={libraryCatalogItemRef(managingCollectionsItem)}
            onAddMember={(collectionId, member) => addCollectionMembers(collectionId, [member])}
            onClose={() => dispatchOverlay({ type: 'itemCollectionsClosed' })}
            onCreateCollection={onCreateCollection}
            onRemoveMember={removeCollectionMember}
          />
        </Suspense>
      ) : null}
      {bulkCollectionsOpen && selectedMemberRefs.length > 0 ? (
        <Suspense fallback={null}>
          <BulkAddToCollectionsDialog
            collections={collections}
            collectionMembers={collectionMembers}
            memberRefs={selectedMemberRefs}
            onAddMembers={async (collectionId, members) => {
              await addCollectionMembers(collectionId, members);
              exitSelectMode();
            }}
            onClose={() =>
              dispatchSelection({
                type: 'dialogChanged',
                scopeKey: selectionScopeKey,
                dialog: null,
              })
            }
            onCreateCollection={onCreateCollection}
          />
        </Suspense>
      ) : null}
      <SettingsConfirmDialog
        cancelLabel={t('settings.confirm.cancel')}
        confirmLabel={t('library.bulk.deleteConfirmAction', { count: selectedArticles.length })}
        description={
          selectedItems.length > selectedArticles.length
            ? t('library.bulk.deleteConfirmDescriptionWithSkipped', {
                count: selectedArticles.length,
                skipped: selectedItems.length - selectedArticles.length,
              })
            : t('library.bulk.deleteConfirmDescription', { count: selectedArticles.length })
        }
        open={bulkDeleteConfirmOpen && selectedArticles.length > 0}
        title={t('library.bulk.deleteConfirmTitle', { count: selectedArticles.length })}
        onCancel={() =>
          dispatchSelection({ type: 'dialogChanged', scopeKey: selectionScopeKey, dialog: null })
        }
        onConfirm={() => void handleBulkDeleteConfirm()}
      />
      {importDialogs.dialogs}
      {fileDrop.dragging ? (
        <div className="library-file-drop-overlay" aria-live="polite">
          <div className="library-file-drop-card">
            <span className="library-file-drop-icon" aria-hidden="true">
              <HugeiconsIcon icon={FileUploadIcon} size={28} />
            </span>
            <strong>{t('library.import.dropOverlayTitle')}</strong>
            <span>{t('library.import.dropOverlayFormats')}</span>
          </div>
        </div>
      ) : null}
    </section>
  );
}

// The shelf scrolls under the frosted header and bottom bar, so it needs their heights as insets.
function measureLibraryInset(property: string) {
  return (element: HTMLElement | null) => {
    const host = element?.parentElement;
    if (!element || !host) return;
    const observer = new ResizeObserver(() =>
      host.style.setProperty(property, `${element.offsetHeight}px`),
    );
    observer.observe(element);
    return () => {
      observer.disconnect();
      host.style.removeProperty(property);
    };
  };
}

const measureLibraryHeader = measureLibraryInset('--library-header-height');
const measureLibraryBottom = measureLibraryInset('--library-bottom-height');

type CollectionNameDialogState = { type: 'create' } | { type: 'rename'; collection: Collection };

type LibraryHomeOverlays = {
  collectionNameDialog: CollectionNameDialogState | null;
  editingArticle: ArticleSummaryRecord | null;
  managingCollectionsItem: LibraryCatalogItem | null;
  pickerCollectionId: string | null;
  typeMenuOpen: boolean;
};

type LibraryHomeOverlayEvent =
  | { type: 'typeMenuOpenChanged'; open: boolean }
  | { type: 'collectionCreateRequested' }
  | { type: 'collectionRenameRequested'; collection: Collection }
  | { type: 'collectionNameDialogClosed' }
  | { type: 'collectionPickerOpened'; collectionId: string }
  | { type: 'collectionPickerClosed' }
  | { type: 'articleMetadataEditRequested'; article: ArticleSummaryRecord }
  | { type: 'articleMetadataEditClosed' }
  | { type: 'itemCollectionsOpened'; item: LibraryCatalogItem }
  | { type: 'itemCollectionsClosed' };

const initialLibraryHomeOverlays: LibraryHomeOverlays = {
  collectionNameDialog: null,
  editingArticle: null,
  managingCollectionsItem: null,
  pickerCollectionId: null,
  typeMenuOpen: false,
};

function libraryHomeOverlayReducer(
  overlays: LibraryHomeOverlays,
  event: LibraryHomeOverlayEvent,
): LibraryHomeOverlays {
  switch (event.type) {
    case 'typeMenuOpenChanged':
      return { ...overlays, typeMenuOpen: event.open };
    case 'collectionCreateRequested':
      return { ...overlays, collectionNameDialog: { type: 'create' } };
    case 'collectionRenameRequested':
      return {
        ...overlays,
        collectionNameDialog: { type: 'rename', collection: event.collection },
      };
    case 'collectionNameDialogClosed':
      return { ...overlays, collectionNameDialog: null };
    case 'collectionPickerOpened':
      return { ...overlays, pickerCollectionId: event.collectionId };
    case 'collectionPickerClosed':
      return { ...overlays, pickerCollectionId: null };
    case 'articleMetadataEditRequested':
      return { ...overlays, editingArticle: event.article };
    case 'articleMetadataEditClosed':
      return { ...overlays, editingArticle: null };
    case 'itemCollectionsOpened':
      return { ...overlays, managingCollectionsItem: event.item };
    case 'itemCollectionsClosed':
      return { ...overlays, managingCollectionsItem: null };
  }
}

const EMPTY_SELECTED_KEYS: ReadonlySet<string> = new Set();

type LibraryBulkDialog = 'collections' | 'delete' | null;

type LibraryBulkSelectionState = {
  active: boolean;
  busy: boolean;
  dialog: LibraryBulkDialog;
  previewRevision?: unknown;
  scopeKey: string;
  selectedKeys: Set<string>;
};

type LibraryBulkSelectionEvent =
  | { type: 'modeToggled'; scopeKey: string }
  | { type: 'itemToggled'; scopeKey: string; item: LibraryCatalogItem }
  | {
      type: 'pageSelectionToggled';
      scopeKey: string;
      items: LibraryCatalogItem[];
      selectAll: boolean;
    }
  | { type: 'dialogChanged'; scopeKey: string; dialog: LibraryBulkDialog }
  | { type: 'busyChanged'; scopeKey: string; busy: boolean; previewRevision?: unknown }
  | { type: 'exited'; scopeKey: string };

const initialLibraryBulkSelection: LibraryBulkSelectionState = {
  active: false,
  busy: false,
  dialog: null,
  scopeKey: '',
  selectedKeys: new Set(),
};

function libraryBulkSelectionReducer(
  state: LibraryBulkSelectionState,
  event: LibraryBulkSelectionEvent,
): LibraryBulkSelectionState {
  if (event.type === 'busyChanged' && state.scopeKey !== event.scopeKey) {
    return state;
  }
  const base: LibraryBulkSelectionState =
    state.scopeKey === event.scopeKey
      ? state
      : {
          active: false,
          busy: false,
          dialog: null,
          scopeKey: event.scopeKey,
          selectedKeys: new Set(),
        };
  switch (event.type) {
    case 'modeToggled':
      if (base.active) {
        return {
          active: false,
          busy: false,
          dialog: null,
          scopeKey: event.scopeKey,
          selectedKeys: new Set(),
        };
      }
      return { ...base, active: true };
    case 'itemToggled': {
      const key = contentRefKey(libraryCatalogItemRef(event.item));
      const nextSelected = new Set(base.selectedKeys);
      if (nextSelected.has(key)) nextSelected.delete(key);
      else nextSelected.add(key);
      return {
        ...base,
        active: nextSelected.size > 0,
        dialog: nextSelected.size > 0 ? base.dialog : null,
        selectedKeys: nextSelected,
      };
    }
    case 'pageSelectionToggled': {
      const nextSelected = new Set(base.selectedKeys);
      for (const item of event.items) {
        const key = contentRefKey(libraryCatalogItemRef(item));
        if (event.selectAll) nextSelected.add(key);
        else nextSelected.delete(key);
      }
      return {
        ...base,
        active: nextSelected.size > 0,
        dialog: nextSelected.size > 0 ? base.dialog : null,
        selectedKeys: nextSelected,
      };
    }
    case 'dialogChanged':
      return { ...base, dialog: event.dialog };
    case 'busyChanged':
      return { ...base, busy: event.busy, previewRevision: event.previewRevision };
    case 'exited':
      return {
        active: false,
        busy: false,
        dialog: null,
        scopeKey: event.scopeKey,
        selectedKeys: new Set(),
      };
  }
}

type CollectionNameForm = { name: string; error: string; submitting: boolean };

type CollectionNameFormEvent =
  | { type: 'nameEdited'; name: string }
  | { type: 'nameMissing'; message: string }
  | { type: 'submitStarted' }
  | { type: 'submitFailed'; message: string }
  | { type: 'submitSucceeded' };

function collectionNameFormReducer(
  form: CollectionNameForm,
  event: CollectionNameFormEvent,
): CollectionNameForm {
  switch (event.type) {
    case 'nameEdited':
      return { ...form, name: event.name };
    case 'nameMissing':
      return { ...form, error: event.message };
    case 'submitStarted':
      return { ...form, error: '', submitting: true };
    case 'submitFailed':
      return { ...form, error: event.message, submitting: false };
    case 'submitSucceeded':
      return { ...form, submitting: false };
  }
}

function CollectionNameDialog({
  dialog,
  onClose,
  onCreate,
  onRename,
}: {
  dialog: CollectionNameDialogState;
  onClose: () => void;
  onCreate: (name: string) => Promise<void>;
  onRename: (collectionId: string, name: string) => Promise<void>;
}) {
  const { t } = useTranslation();
  const [{ name, error, submitting }, dispatch] = useReducer(collectionNameFormReducer, {
    name: dialog.type === 'rename' ? dialog.collection.name : '',
    error: '',
    submitting: false,
  });
  const isRename = dialog.type === 'rename';

  async function submit(event: React.SubmitEvent<HTMLFormElement>) {
    event.preventDefault();
    const nextName = name.trim();
    if (!nextName) {
      dispatch({ type: 'nameMissing', message: t('library.collection.nameRequired') });
      return;
    }
    dispatch({ type: 'submitStarted' });
    try {
      if (isRename) await onRename(dialog.collection.id, nextName);
      else await onCreate(nextName);
      onClose();
      dispatch({ type: 'submitSucceeded' });
    } catch (cause) {
      dispatch({
        type: 'submitFailed',
        message: cause instanceof Error ? cause.message : t('library.collection.saveFailed'),
      });
    }
  }

  if (typeof document === 'undefined') return null;

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogPortal>
        <DialogOverlay className="library-collection-dialog-overlay">
          <DialogContent className="library-collection-dialog">
            <form onSubmit={submit}>
              <header>
                <DialogTitle>
                  {isRename ? t('library.collection.renameTitle') : t('library.collection.create')}
                </DialogTitle>
                <DialogDescription>
                  {isRename
                    ? t('library.collection.renameDescription')
                    : t('library.collection.createDescription')}
                </DialogDescription>
              </header>
              <label className="library-collection-name-field">
                <span>{t('library.collection.nameLabel')}</span>
                <Input
                  autoFocus
                  value={name}
                  placeholder={t('library.collection.namePlaceholder')}
                  onChange={(event) => dispatch({ type: 'nameEdited', name: event.target.value })}
                />
              </label>
              <p
                className="library-collection-dialog-error ui-field-feedback"
                role={error ? 'alert' : undefined}
                aria-live="polite"
              >
                {error || '\u00A0'}
              </p>
              <footer>
                <Button type="button" variant="secondary" onClick={onClose}>
                  {t('common.cancel')}
                </Button>
                <Button type="submit" disabled={submitting}>
                  {isRename ? t('library.collection.saveName') : t('library.collection.create')}
                </Button>
              </footer>
            </form>
          </DialogContent>
        </DialogOverlay>
      </DialogPortal>
    </Dialog>
  );
}

function LibraryEmptyState({
  children,
  icon,
  title,
}: {
  children: React.ReactNode;
  icon: React.ReactNode;
  title: string;
}) {
  return (
    <section className="library-empty">
      {icon}
      <h3>{title}</h3>
      <div className="library-empty-copy">{children}</div>
    </section>
  );
}

function LibraryMessageEmpty({
  messageKey,
  t,
}: {
  messageKey: LibraryEmptyMessageKey;
  t: ReturnType<typeof useTranslation>['t'];
}) {
  const message = libraryEmptyMessage(messageKey, t);
  return (
    <LibraryEmptyState icon={message.icon} title={message.title}>
      {message.description}
    </LibraryEmptyState>
  );
}

function LibraryFirstUseEmpty(handlers: LibraryImportEntryHandlers) {
  const { t } = useTranslation();
  return (
    <section className="library-empty is-first-use">
      <div className="library-empty-marks" aria-hidden="true">
        {[-6, 3, -3, 6].map((angle, index) => (
          <i key={index} style={{ transform: `rotate(${angle}deg)` }} />
        ))}
      </div>
      <h3>{t('library.empty.libraryTitle')}</h3>
      <p>{t('library.empty.libraryDescription')}</p>
      <LibraryImportEntryGrid {...handlers} />
    </section>
  );
}

function libraryEmptyMessage(
  messageKey: LibraryEmptyMessageKey,
  t: ReturnType<typeof useTranslation>['t'],
) {
  if (messageKey === 'wereadSetup') {
    return {
      description: t('library.weReadSetupDescription'),
      icon: <HugeiconsIcon icon={SmartPhone01Icon} size={32} />,
      title: t('library.weReadSetupTitle'),
    };
  }
  return {
    description: t('library.empty.noMatchDescription'),
    icon: <HugeiconsIcon icon={Search01Icon} size={32} />,
    title: t('library.empty.noMatchTitle'),
  };
}

type PagePanelSnapshot = { source: HTMLElement; copy: HTMLElement; scrollTop: number };

function snapshotPagePanel(node: HTMLElement): PagePanelSnapshot {
  return {
    source: node,
    copy: node.cloneNode(true) as HTMLElement,
    scrollTop: node.querySelector('.library-entity-scroll')?.scrollTop ?? 0,
  };
}

function showLeavingPagePanel(
  node: HTMLElement,
  { copy, scrollTop }: PagePanelSnapshot,
  direction: 'backward' | 'forward',
) {
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  delete copy.dataset.pageEnter;
  copy.dataset.pageLeave = direction;
  copy.setAttribute('aria-hidden', 'true');
  copy.inert = true;
  node.before(copy);
  const scroll = copy.querySelector('.library-entity-scroll');
  if (scroll) scroll.scrollTop = scrollTop;
  copy.addEventListener('animationend', () => copy.remove(), { once: true });
  copy.addEventListener('animationcancel', () => copy.remove(), { once: true });
}
