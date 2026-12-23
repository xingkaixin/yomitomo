import { HugeiconsIcon } from '@hugeicons/react';
import { Cancel01Icon, Delete02Icon, PinIcon, PinOffIcon } from '@hugeicons/core-free-icons';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { renderLocalizedCount, SlideNumber } from '@yomitomo/reader-ui/animated-number';
import { useTranslation } from 'react-i18next';
import { CollectionAddIcon, CollectionRemoveIcon } from './collection-icon';

export function LibraryBulkActionBar({
  allPageItemsSelected,
  allSelectedPinned,
  busy,
  deletableCount,
  inCollectionScope,
  selectedCount,
  onAddToCollection,
  onCancel,
  onDelete,
  onRemoveFromCollection,
  onTogglePin,
  onToggleSelectAllOnPage,
}: {
  allPageItemsSelected: boolean;
  allSelectedPinned: boolean;
  busy: boolean;
  deletableCount: number;
  inCollectionScope: boolean;
  selectedCount: number;
  onAddToCollection: () => void;
  onCancel: () => void;
  onDelete: () => void;
  onRemoveFromCollection?: () => void;
  onTogglePin: () => void;
  onToggleSelectAllOnPage: () => void;
}) {
  const { i18n, t } = useTranslation();
  const deleteDisabled = busy || deletableCount === 0;
  const deleteButton = (
    <button
      className="library-bulk-bar-button is-danger"
      type="button"
      disabled={deleteDisabled}
      onClick={onDelete}
    >
      <HugeiconsIcon icon={Delete02Icon} size={15} aria-hidden="true" />
      <span>{t('library.actions.deleteArticle')}</span>
    </button>
  );

  return (
    <div
      className="library-bulk-action-bar"
      role="toolbar"
      aria-label={t('library.bulk.toolbarLabel')}
    >
      <div className="library-bulk-bar-group">
        <span className="library-bulk-bar-count" aria-live="polite">
          {renderLocalizedCount(
            t('library.bulk.selectedCount', { count: selectedCount }),
            selectedCount,
            () => (
              <SlideNumber value={selectedCount} />
            ),
            i18n.language,
          )}
        </span>
        <button
          className="library-bulk-bar-button is-subtle"
          type="button"
          aria-pressed={allPageItemsSelected}
          disabled={busy}
          onClick={onToggleSelectAllOnPage}
        >
          {allPageItemsSelected
            ? t('library.bulk.deselectAllOnPage')
            : t('library.bulk.selectAllOnPage')}
        </button>
      </div>
      <span className="library-bulk-bar-divider" aria-hidden="true" />
      <div className="library-bulk-bar-group">
        <button
          className="library-bulk-bar-button"
          type="button"
          disabled={busy}
          onClick={onAddToCollection}
        >
          <HugeiconsIcon icon={CollectionAddIcon} size={15} aria-hidden="true" />
          <span>{t('library.collection.addToCollection')}</span>
        </button>
        <button
          className="library-bulk-bar-button"
          type="button"
          disabled={busy}
          onClick={onTogglePin}
        >
          <HugeiconsIcon
            icon={allSelectedPinned ? PinOffIcon : PinIcon}
            size={15}
            aria-hidden="true"
          />
          <span>{allSelectedPinned ? t('library.actions.unpin') : t('library.actions.pin')}</span>
        </button>
        {inCollectionScope && onRemoveFromCollection ? (
          <button
            className="library-bulk-bar-button"
            type="button"
            disabled={busy}
            onClick={onRemoveFromCollection}
          >
            <HugeiconsIcon icon={CollectionRemoveIcon} size={15} aria-hidden="true" />
            <span>{t('library.collection.removeMember')}</span>
          </button>
        ) : null}
        {deletableCount === 0 ? (
          <ReaderTooltip content={t('library.bulk.deleteLocalOnlyHint')}>
            <span className="library-bulk-bar-tooltip-wrap">{deleteButton}</span>
          </ReaderTooltip>
        ) : (
          deleteButton
        )}
      </div>
      <span className="library-bulk-bar-divider" aria-hidden="true" />
      <button
        className="library-bulk-bar-button is-cancel"
        type="button"
        disabled={busy}
        onClick={onCancel}
      >
        <HugeiconsIcon icon={Cancel01Icon} size={15} aria-hidden="true" />
        <span>{t('library.bulk.cancelSelect')}</span>
      </button>
    </div>
  );
}
