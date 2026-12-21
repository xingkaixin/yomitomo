import { HugeiconsIcon } from '@hugeicons/react';
import { Delete02Icon, PencilEdit01Icon, SmartPhone01Icon } from '@hugeicons/core-free-icons';
import React, { useReducer } from 'react';
import type { ArticleSummaryRecord, Collection, WeReadBook } from '@yomitomo/shared';
import {
  libraryCatalogItemRef,
  type LibraryCatalogCollection,
  type LibraryCatalogEntity,
  type LibraryCatalogItem,
} from '../../../ipc-contract';
import { useTranslation } from 'react-i18next';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { SettingsConfirmDialog } from '../settings/app-settings-confirm-dialog';
import { ArticleBook } from '../shell/app-article-book';
import { DropdownMenuItem } from '../components/ui/dropdown-menu';
import {
  ArticleLibraryCard,
  LibraryCardActionMenu,
  LibraryCounts,
  LibraryCoverProgress,
  LibraryPinMenuItem,
  LibraryPinnedIndicator,
  LibraryShelfItem,
} from './app-reading-library-card';
import { WeReadCover } from './app-reading-library-covers';
import { CollectionAddIcon, CollectionIcon, CollectionRemoveIcon } from './collection-icon';
import { contentRefKey } from './app-reading-library-entities';
import { formatLibraryShortDate, weReadBookLibraryDate } from './app-reading-library-utils';
export type LibraryEntitySelection = {
  active: boolean;
  selectedKeys: ReadonlySet<string>;
  onToggleItem: (item: LibraryCatalogItem) => void;
};

export function LibraryEntityGrid({
  activeCollectionId,
  actions,
  entities,
  header,
  selection,
}: {
  header?: React.ReactNode;
  activeCollectionId: string | null;
  actions: LibraryEntityActions;
  entities: LibraryCatalogEntity[];
  selection?: LibraryEntitySelection;
}) {
  return (
    <div className="library-entity-scroll">
      {header}
      <div className="library-shelf-grid">
        {entities.map((entity) => {
          const key = libraryEntityKey(entity);
          return (
            <div className="library-shelf-slot" data-library-item={key} key={key}>
              <LibraryEntityCard
                activeCollectionId={activeCollectionId}
                actions={actions}
                entity={entity}
                selection={selection}
              />
            </div>
          );
        })}
      </div>
    </div>
  );
}

type LibraryEntityActions = {
  deleteArticle: (article: ArticleSummaryRecord) => Promise<boolean>;
  deleteCollection: (collection: Collection) => void;
  editArticleMetadata: (article: ArticleSummaryRecord) => void;
  manageItemCollections: (entity: LibraryCatalogItem) => void;
  openArticle: (article: ArticleSummaryRecord) => void;
  openCollection: (collection: Collection) => void;
  openCollectionPicker: (collection: Collection) => void;
  openWeReadBook: (book: WeReadBook) => void;
  openWeReadExternal: (book: WeReadBook) => void;
  removeCollectionMember?: (entity: LibraryCatalogItem) => void;
  renameCollection: (collection: Collection) => void;
  setPinned: (entity: LibraryCatalogEntity, pinned: boolean) => void;
};

function LibraryEntityCard({
  activeCollectionId,
  actions,
  entity,
  selection,
}: {
  activeCollectionId: string | null;
  actions: LibraryEntityActions;
  entity: LibraryCatalogEntity;
  selection?: LibraryEntitySelection;
}) {
  const selectMode = Boolean(selection?.active);

  if (entity.kind === 'col') {
    return (
      <LibraryCollectionCard
        entity={entity}
        pinned={entity.pinned}
        selectMode={selectMode}
        onDelete={() => actions.deleteCollection(entity.collection)}
        onOpen={() => actions.openCollection(entity.collection)}
        onOpenPicker={() => actions.openCollectionPicker(entity.collection)}
        onRename={() => actions.renameCollection(entity.collection)}
        onSetPinned={(pinned) => actions.setPinned(entity, pinned)}
      />
    );
  }

  const itemKey = contentRefKey(libraryCatalogItemRef(entity));
  const selected = Boolean(selection?.selectedKeys.has(itemKey));
  const onToggleSelect = selection ? () => selection.onToggleItem(entity) : undefined;

  if (entity.source === 'article') {
    const article = entity.article;
    return (
      <ArticleLibraryCard
        article={article}
        onDelete={() => actions.deleteArticle(article)}
        onEditMetadata={() => actions.editArticleMetadata(article)}
        onManageCollections={() => actions.manageItemCollections(entity)}
        onOpen={() => actions.openArticle(article)}
        onRemoveFromCollection={
          activeCollectionId ? () => actions.removeCollectionMember?.(entity) : undefined
        }
        onSetPinned={(pinned) => actions.setPinned(entity, pinned)}
        onToggleSelect={onToggleSelect}
        pinned={entity.pinned}
        selectMode={selectMode}
        selected={selected}
      />
    );
  }

  const book = entity.weread;
  return (
    <WeReadLibraryCard
      book={book}
      pinned={entity.pinned}
      selectMode={selectMode}
      selected={selected}
      onManageCollections={() => actions.manageItemCollections(entity)}
      onOpen={() => actions.openWeReadBook(book)}
      onOpenExternal={() => actions.openWeReadExternal(book)}
      onRemoveFromCollection={
        activeCollectionId ? () => actions.removeCollectionMember?.(entity) : undefined
      }
      onSetPinned={(pinned) => actions.setPinned(entity, pinned)}
      onToggleSelect={onToggleSelect}
    />
  );
}

function WeReadLibraryCard({
  book,
  onManageCollections,
  onOpen,
  onOpenExternal,
  onRemoveFromCollection,
  onSetPinned,
  onToggleSelect,
  pinned,
  selectMode = false,
  selected = false,
}: {
  book: WeReadBook;
  onManageCollections?: () => void;
  onOpen: () => void;
  onOpenExternal: () => void;
  onRemoveFromCollection?: () => Promise<void> | void;
  onSetPinned: (pinned: boolean) => void;
  onToggleSelect?: () => void;
  pinned: boolean;
  selectMode?: boolean;
  selected?: boolean;
}) {
  const { t } = useTranslation();
  const libraryDate = weReadBookLibraryDate(book);

  return (
    <LibraryShelfItem
      actions={
        <LibraryCardActionMenu title={book.title}>
          {(closeMenu) => (
            <>
              <LibraryPinMenuItem
                pinned={pinned}
                onSelect={() => {
                  closeMenu();
                  onSetPinned(!pinned);
                }}
              />
              <DropdownMenuItem asChild>
                <button
                  type="button"
                  onClick={() => {
                    closeMenu();
                    onOpenExternal();
                  }}
                >
                  <HugeiconsIcon icon={SmartPhone01Icon} size={14} />
                  <span>{t('library.actions.openWeReadExternal')}</span>
                </button>
              </DropdownMenuItem>
              {onManageCollections ? (
                <DropdownMenuItem asChild>
                  <button
                    type="button"
                    onClick={() => {
                      closeMenu();
                      onManageCollections();
                    }}
                  >
                    <HugeiconsIcon icon={CollectionAddIcon} size={14} />
                    <span>{t('library.collection.addToCollection')}</span>
                  </button>
                </DropdownMenuItem>
              ) : null}
              {onRemoveFromCollection ? (
                <DropdownMenuItem asChild>
                  <button
                    type="button"
                    onClick={() => {
                      closeMenu();
                      void onRemoveFromCollection();
                    }}
                  >
                    <HugeiconsIcon icon={CollectionRemoveIcon} size={14} />
                    <span>{t('library.collection.removeMember')}</span>
                  </button>
                </DropdownMenuItem>
              ) : null}
            </>
          )}
        </LibraryCardActionMenu>
      }
      cover={<WeReadCover book={book} />}
      openLabel={t('library.actions.openWeRead', { title: book.title })}
      pin={pinned ? <LibraryPinnedIndicator /> : undefined}
      progress={<LibraryCoverProgress progress={book.readingProgress / 100} />}
      selectLabel={t(selected ? 'library.bulk.deselectItem' : 'library.bulk.selectItem', {
        title: book.title,
      })}
      selectMode={selectMode}
      selected={selected}
      onOpen={onOpen}
      onToggleSelect={onToggleSelect}
    >
      <p className="library-card-author">
        <ReaderTooltip
          align="start"
          content={book.author || t('library.fallback.weread')}
          onlyWhenTruncated
        >
          <span>{book.author || t('library.fallback.weread')}</span>
        </ReaderTooltip>
      </p>
      <ReaderTooltip align="start" content={book.title} onlyWhenTruncated>
        <h3>{book.title}</h3>
      </ReaderTooltip>
      <div className="library-shelf-item-meta">
        <span className="library-item-date-source">
          <time dateTime={libraryDate}>{formatLibraryShortDate(libraryDate)}</time>
          <span className="library-source-badge">{t('library.sources.wereadShort')}</span>
        </span>
        <LibraryCounts annotations={book.noteCount} />
      </div>
    </LibraryShelfItem>
  );
}

function LibraryCollectionCard({
  entity,
  onDelete,
  onOpen,
  onOpenPicker,
  onRename,
  onSetPinned,
  pinned,
  selectMode = false,
}: {
  entity: LibraryCatalogCollection;
  onDelete: () => void;
  onOpen: () => void;
  onOpenPicker: () => void;
  onRename: () => void;
  onSetPinned: (pinned: boolean) => void;
  pinned: boolean;
  selectMode?: boolean;
}) {
  const { t } = useTranslation();
  const [deleteConfirmOpen, dispatchDeleteConfirm] = useReducer(deleteConfirmReducer, false);
  const title = entity.collection.name;
  const memberCount = entity.memberCount;
  const statsLabel = t('library.collection.memberCount', { count: memberCount });
  const previewMembers = entity.coverMembers.slice(0, 3);
  return (
    <LibraryShelfItem
      actions={
        <>
          <LibraryCardActionMenu title={title}>
            {(closeMenu) => (
              <>
                <LibraryPinMenuItem
                  pinned={pinned}
                  onSelect={() => {
                    closeMenu();
                    onSetPinned(!pinned);
                  }}
                />
                <DropdownMenuItem asChild>
                  <button
                    type="button"
                    onClick={() => {
                      closeMenu();
                      onRename();
                    }}
                  >
                    <HugeiconsIcon icon={PencilEdit01Icon} size={14} />
                    <span>{t('library.collection.rename')}</span>
                  </button>
                </DropdownMenuItem>
                <DropdownMenuItem asChild>
                  <button
                    type="button"
                    onClick={() => {
                      closeMenu();
                      onOpenPicker();
                    }}
                  >
                    <HugeiconsIcon icon={CollectionAddIcon} size={14} />
                    <span>{t('library.collection.addMembers')}</span>
                  </button>
                </DropdownMenuItem>
                <DropdownMenuItem asChild>
                  <button
                    className="library-item-delete"
                    type="button"
                    onClick={() => {
                      closeMenu();
                      dispatchDeleteConfirm({ type: 'deleteRequested' });
                    }}
                  >
                    <HugeiconsIcon icon={Delete02Icon} size={14} />
                    <span>{t('library.collection.delete')}</span>
                  </button>
                </DropdownMenuItem>
              </>
            )}
          </LibraryCardActionMenu>
          <SettingsConfirmDialog
            cancelLabel={t('settings.confirm.cancel')}
            confirmLabel={t('library.collection.deleteConfirm')}
            description={t('library.collection.deleteConfirmDescription')}
            open={deleteConfirmOpen}
            title={t('library.collection.deleteConfirmTitle', { name: title })}
            onCancel={() => dispatchDeleteConfirm({ type: 'deleteDismissed' })}
            onConfirm={() => {
              dispatchDeleteConfirm({ type: 'deleteDismissed' });
              onDelete();
            }}
          />
        </>
      }
      cover={
        <div
          className="library-collection-crate"
          style={{ '--crate-count': previewMembers.length } as React.CSSProperties}
        >
          <span className="library-collection-crate-back" />
          {previewMembers.map((item, index) => (
            <div
              className="library-collection-crate-member"
              key={contentRefKey(libraryCatalogItemRef(item))}
              style={{ '--crate-index': index } as React.CSSProperties}
            >
              {item.source === 'article' ? <ArticleBook article={item.article} /> : null}
              {item.source === 'weread' ? <WeReadCover book={item.weread} variant="cover" /> : null}
            </div>
          ))}
          {previewMembers.length === 0
            ? [0, 1, 2].map((index) => (
                <span
                  className="library-collection-crate-ghost"
                  key={index}
                  style={{ '--crate-index': index } as React.CSSProperties}
                />
              ))
            : null}
          <span className="library-collection-crate-front" />
        </div>
      }
      label={title}
      openLabel={t('library.collection.open', { name: title })}
      pin={pinned ? <LibraryPinnedIndicator /> : undefined}
      selectMode={selectMode}
      onOpen={onOpen}
    >
      <p className="library-shelf-item-kicker">{t('library.collection.coverKicker')}</p>
      <ReaderTooltip align="start" content={title} onlyWhenTruncated>
        <h3>{title}</h3>
      </ReaderTooltip>
      <div className="library-shelf-item-meta">
        <span className="library-item-date-source">
          <span className="library-count-stat" aria-label={statsLabel}>
            <HugeiconsIcon icon={CollectionIcon} size={13} />
            <span className="library-count-value">{memberCount}</span>
          </span>
        </span>
      </div>
    </LibraryShelfItem>
  );
}

type DeleteConfirmEvent = { type: 'deleteRequested' } | { type: 'deleteDismissed' };

function deleteConfirmReducer(_open: boolean, event: DeleteConfirmEvent) {
  return event.type === 'deleteRequested';
}

function libraryEntityKey(entity: LibraryCatalogEntity) {
  if (entity.kind === 'col') return `collection:${entity.collection.id}`;
  return contentRefKey(libraryCatalogItemRef(entity));
}
