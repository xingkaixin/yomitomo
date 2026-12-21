import { HugeiconsIcon } from '@hugeicons/react';
import {
  Layers02Icon,
  MoreHorizontalIcon,
  PencilEdit01Icon,
  PinIcon,
  PinOffIcon,
  Tick01Icon,
} from '@hugeicons/core-free-icons';
import { useReducer, useRef, type CSSProperties, type ReactNode, type Ref } from 'react';
import i18next from 'i18next';
import { useTranslation } from 'react-i18next';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { readingProgressRatio } from '@yomitomo/core';
import type { ArticleSummaryRecord } from '@yomitomo/shared';
import { urlHost } from '../shell/app-article-presentation';
import { ArticleBook, formatPdfAuthors } from '../shell/app-article-book';
import { ArticleDeleteMenuItem, useArticleDeleteConfirm } from './app-reading-library-delete';
import { CollectionAddIcon, CollectionRemoveIcon } from './collection-icon';
import { libraryMenuReducer } from './library-menu-state';
import { removeShelfItem } from './library-shelf-removal';
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '../components/ui/dropdown-menu';
import {
  articleAnnotationCount,
  articleDistillationCount,
  articleDisplayTitle,
  formatLibraryShortDate,
} from './app-reading-library-utils';

export function ArticleLibraryCard({
  article,
  onDelete,
  onEditMetadata,
  onManageCollections,
  onOpen,
  onRemoveFromCollection,
  onSetPinned,
  onToggleSelect,
  pinned = false,
  selectMode = false,
  selected = false,
}: {
  article: ArticleSummaryRecord;
  onDelete: () => Promise<boolean>;
  onEditMetadata?: () => void;
  onManageCollections?: () => void;
  onOpen: () => void;
  onRemoveFromCollection?: () => Promise<void> | void;
  onSetPinned?: (pinned: boolean) => Promise<void> | void;
  onToggleSelect?: () => void;
  pinned?: boolean;
  selectMode?: boolean;
  selected?: boolean;
}) {
  const { t } = useTranslation();
  const annotations = articleAnnotationCount(article);
  const distillations = articleDistillationCount(article);
  const isEbook = article.sourceType === 'ebook';
  const isPdf = article.sourceType === 'pdf';
  const progress = article.readingProgress;
  const initialPdfPage =
    isPdf &&
    progress?.kind === 'page' &&
    progress.pageIndex === 0 &&
    progress.updatedAt === article.createdAt;
  const isText = article.sourceType === 'text';
  const authorLabel = libraryArticleAuthorLabel(article);
  const title = articleDisplayTitle(article);
  const itemRef = useRef<HTMLElement>(null);
  const { dialog: deleteDialog, requestDelete } = useArticleDeleteConfirm(title, () => {
    void removeShelfItem(itemRef.current, onDelete);
  });
  const sourceLabel = isEbook
    ? t('library.sources.ebookShort')
    : isPdf
      ? t('library.sources.pdfShort')
      : isText
        ? t('library.sources.textShort')
        : t('library.sources.webShort');
  const openLabel =
    isEbook || isPdf
      ? t('library.actions.openDocument', {
          title,
          type: isPdf ? 'PDF' : t('library.fallback.ebook'),
        })
      : t('library.actions.openArticle', { title });

  return (
    <LibraryShelfItem
      actions={
        <>
          <LibraryCardActionMenu title={title}>
            {(closeMenu) => (
              <>
                {onSetPinned ? (
                  <LibraryPinMenuItem
                    pinned={pinned}
                    onSelect={() => {
                      closeMenu();
                      void onSetPinned(!pinned);
                    }}
                  />
                ) : null}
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
                {onEditMetadata ? (
                  <DropdownMenuItem asChild>
                    <button
                      type="button"
                      onClick={() => {
                        closeMenu();
                        onEditMetadata();
                      }}
                    >
                      <HugeiconsIcon icon={PencilEdit01Icon} size={14} />
                      <span>{t('library.editMetadata.menuAction')}</span>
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
                <ArticleDeleteMenuItem
                  title={title}
                  onSelect={() => {
                    closeMenu();
                    requestDelete();
                  }}
                />
              </>
            )}
          </LibraryCardActionMenu>
          {deleteDialog}
        </>
      }
      cover={<ArticleBook article={article} />}
      itemRef={itemRef}
      openLabel={openLabel}
      pin={pinned ? <LibraryPinnedIndicator /> : undefined}
      progress={
        <LibraryCoverProgress progress={initialPdfPage ? 0 : readingProgressRatio(progress)} />
      }
      selectLabel={t(selected ? 'library.bulk.deselectItem' : 'library.bulk.selectItem', { title })}
      selectMode={selectMode}
      selected={selected}
      onOpen={onOpen}
      onToggleSelect={onToggleSelect}
    >
      <p className="library-card-author" aria-hidden={authorLabel ? undefined : true}>
        {authorLabel ? (
          <ReaderTooltip align="start" content={authorLabel} onlyWhenTruncated>
            <span>{authorLabel}</span>
          </ReaderTooltip>
        ) : (
          <span> </span>
        )}
      </p>
      <ReaderTooltip align="start" content={title} onlyWhenTruncated>
        <h3>{title}</h3>
      </ReaderTooltip>
      <div className="library-shelf-item-meta">
        <span className="library-item-date-source">
          <time dateTime={article.createdAt}>{formatLibraryShortDate(article.createdAt)}</time>
          <span className="library-source-badge">{sourceLabel}</span>
        </span>
        <LibraryCounts annotations={annotations} distillations={distillations} />
      </div>
    </LibraryShelfItem>
  );
}

export function LibraryCardActionMenu({
  children,
  title,
}: {
  children: (closeMenu: () => void) => ReactNode;
  title: string;
}) {
  const { t } = useTranslation();
  const [menuOpen, dispatchMenu] = useReducer(libraryMenuReducer, false);
  const closeMenu = () => dispatchMenu({ type: 'itemChosen' });

  return (
    <div className={menuOpen ? 'library-item-actions is-active' : 'library-item-actions'}>
      <DropdownMenu
        open={menuOpen}
        onOpenChange={(open) => dispatchMenu({ type: 'openChanged', open })}
      >
        <div className="library-card-menu">
          <DropdownMenuTrigger asChild>
            <button
              className={menuOpen ? 'library-card-more is-active' : 'library-card-more'}
              type="button"
              aria-label={t('library.actions.more', { title })}
              onClick={(event) => event.stopPropagation()}
            >
              <HugeiconsIcon icon={MoreHorizontalIcon} size={17} />
            </button>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            className="library-card-menu-popover"
            onClick={(event) => event.stopPropagation()}
          >
            {children(closeMenu)}
          </DropdownMenuContent>
        </div>
      </DropdownMenu>
    </div>
  );
}

export function LibraryPinMenuItem({
  pinned,
  onSelect,
}: {
  pinned: boolean;
  onSelect: () => void;
}) {
  const { t } = useTranslation();
  return (
    <DropdownMenuItem asChild>
      <button type="button" onClick={onSelect}>
        {pinned ? (
          <HugeiconsIcon icon={PinOffIcon} size={14} />
        ) : (
          <HugeiconsIcon icon={PinIcon} size={14} />
        )}
        <span>{pinned ? t('library.actions.unpin') : t('library.actions.pin')}</span>
      </button>
    </DropdownMenuItem>
  );
}

export function LibraryPinnedIndicator() {
  const { t } = useTranslation();
  return (
    <ReaderTooltip content={t('library.actions.pinned')}>
      <span className="library-card-pin-indicator" aria-label={t('library.actions.pinned')}>
        <HugeiconsIcon icon={PinIcon} size={13} />
      </span>
    </ReaderTooltip>
  );
}

export function LibraryCounts({
  annotations,
  distillations = 0,
}: {
  annotations: number;
  distillations?: number;
}) {
  const { t } = useTranslation();
  if (!annotations && !distillations) return null;
  const label = [
    annotations && t('library.group.count.annotations', { count: annotations }),
    distillations && t('library.group.count.distillations', { count: distillations }),
  ]
    .filter(Boolean)
    .join(' · ');
  return (
    <ReaderTooltip content={label}>
      <div className="library-count-stats" aria-label={label}>
        {annotations > 0 ? (
          <span className="library-count-stat">
            <HugeiconsIcon icon={PencilEdit01Icon} size={13} />
            <span className="library-count-value">{annotations}</span>
          </span>
        ) : null}
        {distillations > 0 ? (
          <span className="library-count-stat">
            <HugeiconsIcon icon={Layers02Icon} size={13} />
            <span className="library-count-value">{distillations}</span>
          </span>
        ) : null}
      </div>
    </ReaderTooltip>
  );
}

export function LibraryShelfItem({
  actions,
  children,
  cover,
  itemRef,
  label,
  onOpen,
  onToggleSelect,
  openLabel,
  pin,
  progress,
  selectLabel,
  selectMode = false,
  selected = false,
}: {
  actions: ReactNode;
  children: ReactNode;
  cover: ReactNode;
  itemRef?: Ref<HTMLElement>;
  label?: string;
  onOpen: () => void;
  onToggleSelect?: () => void;
  openLabel: string;
  pin?: ReactNode;
  progress?: ReactNode;
  selectLabel?: string;
  selectMode?: boolean;
  selected?: boolean;
}) {
  const selectable = Boolean(onToggleSelect);
  const disabledInSelectMode = selectMode && !selectable;
  const handleCardActivate = disabledInSelectMode
    ? undefined
    : selectMode && onToggleSelect
      ? onToggleSelect
      : onOpen;
  const className = [
    'library-shelf-item',
    selectable ? 'is-selectable' : '',
    selectMode ? 'is-select-mode' : '',
    selected ? 'is-selected' : '',
    disabledInSelectMode ? 'is-unselectable' : '',
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <article className={className} aria-label={label} ref={itemRef}>
      <button
        className="library-shelf-item-open"
        type="button"
        disabled={disabledInSelectMode}
        tabIndex={selectMode && selectable ? -1 : undefined}
        aria-label={selectMode && selectable && selectLabel ? selectLabel : openLabel}
        aria-pressed={selectMode && selectable ? selected : undefined}
        onClick={handleCardActivate}
      />
      {onToggleSelect ? (
        <div className={selected ? 'library-item-select is-selected' : 'library-item-select'}>
          <button
            className={
              selected ? 'library-card-select-checkbox is-checked' : 'library-card-select-checkbox'
            }
            type="button"
            role="checkbox"
            aria-checked={selected}
            aria-label={selectLabel || openLabel}
            onClick={(event) => {
              event.stopPropagation();
              onToggleSelect();
            }}
          >
            {selected ? <HugeiconsIcon icon={Tick01Icon} size={13} /> : null}
          </button>
        </div>
      ) : null}
      {pin ? <div className="library-item-pin">{pin}</div> : null}
      {selectMode ? null : actions}
      <div className="library-shelf-item-cover" aria-hidden="true">
        {cover}
      </div>
      {progress}
      <div className="library-shelf-item-copy" onClick={handleCardActivate}>
        {children}
      </div>
    </article>
  );
}

function libraryArticleAuthorLabel(article: ArticleSummaryRecord) {
  if (article.sourceType === 'pdf')
    return formatPdfAuthors(article.byline || article.pdf?.metadata.author || '', {
      maxAuthors: 3,
      maxLength: 42,
    });
  if (article.sourceType === 'ebook')
    return article.byline || article.ebook?.metadata.fileName || '';
  if (article.sourceType === 'text') return article.byline || '';
  return (
    article.byline ||
    urlHost(article.canonicalUrl || article.url) ||
    article.siteName ||
    i18next.t('library.meta.unknownAuthor')
  );
}

export function LibraryCoverProgress({ progress }: { progress: number }) {
  const { t } = useTranslation();
  return (
    <span
      className="library-cover-progress"
      style={coverProgressStyle(progress)}
      aria-label={t('library.actions.progress')}
    />
  );
}

function coverProgressStyle(value: number) {
  const progress = Math.min(1, Math.max(0, value));
  return { '--ebook-progress': `${Math.round(progress * 100)}%` } as CSSProperties;
}
