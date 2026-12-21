import { HugeiconsIcon } from '@hugeicons/react';
import { Cancel01Icon, RssConnected01Icon } from '@hugeicons/core-free-icons';
import { useReducer, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { errorMessage, type FeedDiscoveryResult } from '@yomitomo/shared';
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogOverlay,
  DialogPortal,
} from '../components/ui/dialog';
import { getDesktopApi } from '../shell/app-desktop-api';

type AddFeedDialogProps = {
  open: boolean;
  existingFolders: string[];
  onClose: () => void;
  onSubscribed: () => void;
};

type AddFeedDialogState = {
  urlInput: string;
  discovered: FeedDiscoveryResult | null;
  titleInput: string;
  folderInput: string;
  busy: 'discover' | 'subscribe' | null;
  error: string | null;
};

const INITIAL_ADD_FEED_STATE: AddFeedDialogState = {
  urlInput: '',
  discovered: null,
  titleInput: '',
  folderInput: '',
  busy: null,
  error: null,
};

function addFeedDialogReducer(
  state: AddFeedDialogState,
  action: Partial<AddFeedDialogState> | 'reset',
): AddFeedDialogState {
  if (action === 'reset') return INITIAL_ADD_FEED_STATE;
  return { ...state, ...action };
}

export function AddFeedDialog({
  open,
  existingFolders,
  onClose,
  onSubscribed,
}: AddFeedDialogProps) {
  const { t } = useTranslation();
  const [state, dispatch] = useReducer(addFeedDialogReducer, INITIAL_ADD_FEED_STATE);
  const { urlInput, discovered, titleInput, folderInput, busy, error } = state;

  const reset = () => {
    dispatch('reset');
  };

  const handleClose = () => {
    if (busy) return;
    reset();
    onClose();
  };

  const handleDiscover = async (event: FormEvent) => {
    event.preventDefault();
    const raw = urlInput.trim();
    if (!raw || busy) return;
    dispatch({ busy: 'discover', error: null });
    try {
      const result = await getDesktopApi().feed.discover({ url: raw });
      dispatch({ discovered: result, titleInput: result.title, busy: null });
    } catch (err) {
      dispatch({ error: formatFeedError(err, t), busy: null });
    }
  };

  const handleSubscribe = async (event: FormEvent) => {
    event.preventDefault();
    const targetUrl = discovered?.feedUrl || urlInput.trim();
    if (!targetUrl || busy) return;
    dispatch({ busy: 'subscribe', error: null });
    try {
      await getDesktopApi().feed.subscribe({
        url: targetUrl,
        title: titleInput.trim() || undefined,
        folder: folderInput.trim() || undefined,
      });
      reset();
      onSubscribed();
      onClose();
    } catch (err) {
      dispatch({ error: formatFeedError(err, t), busy: null });
    }
  };

  return (
    <Dialog open={open} onOpenChange={(nextOpen) => (!nextOpen ? handleClose() : undefined)}>
      <DialogPortal>
        <DialogOverlay className="feed-dialog-overlay">
          <DialogContent className="feed-dialog-content" aria-label={t('feed.addDialog.title')}>
            <header className="feed-dialog-header">
              <div className="feed-dialog-title-row">
                <HugeiconsIcon icon={RssConnected01Icon} size={18} aria-hidden="true" />
                <h2>{t('feed.addDialog.title')}</h2>
              </div>
              <DialogClose
                aria-label={t('common.cancel')}
                className="feed-icon-btn"
                disabled={Boolean(busy)}
                type="button"
                onClick={handleClose}
              >
                <HugeiconsIcon icon={Cancel01Icon} size={16} aria-hidden="true" />
              </DialogClose>
            </header>

            {!discovered ? (
              <form className="feed-dialog-form" onSubmit={(e) => void handleDiscover(e)}>
                <label className="feed-dialog-field">
                  <span>{t('feed.addDialog.urlLabel')}</span>
                  <input
                    autoFocus
                    className="feed-input"
                    placeholder={t('feed.addDialog.urlPlaceholder')}
                    type="text"
                    value={urlInput}
                    onChange={(e) => dispatch({ urlInput: e.target.value })}
                  />
                </label>
                <p className="feed-dialog-hint">{t('feed.addDialog.urlHint')}</p>
                {error ? <p className="feed-dialog-error">{error}</p> : null}
                <div className="feed-dialog-actions">
                  <button
                    className="feed-btn-secondary"
                    disabled={Boolean(busy)}
                    type="button"
                    onClick={handleClose}
                  >
                    {t('common.cancel')}
                  </button>
                  <button
                    className="feed-btn-primary"
                    disabled={!urlInput.trim() || Boolean(busy)}
                    type="submit"
                  >
                    {busy === 'discover'
                      ? t('feed.addDialog.discovering')
                      : t('feed.addDialog.findFeed')}
                  </button>
                </div>
              </form>
            ) : (
              <form className="feed-dialog-form" onSubmit={(e) => void handleSubscribe(e)}>
                <div className="feed-discovered-summary">
                  <span className="feed-discovered-badge">{discovered.format.toUpperCase()}</span>
                  <span className="feed-discovered-url">{discovered.feedUrl}</span>
                </div>
                <label className="feed-dialog-field">
                  <span>{t('feed.addDialog.titleLabel')}</span>
                  <input
                    autoFocus
                    className="feed-input"
                    type="text"
                    value={titleInput}
                    onChange={(e) => dispatch({ titleInput: e.target.value })}
                  />
                </label>
                <label className="feed-dialog-field">
                  <span>{t('feed.addDialog.folderLabel')}</span>
                  <input
                    className="feed-input"
                    list="feed-existing-folders"
                    placeholder={t('feed.addDialog.folderPlaceholder')}
                    type="text"
                    value={folderInput}
                    onChange={(e) => dispatch({ folderInput: e.target.value })}
                  />
                  <datalist id="feed-existing-folders">
                    {existingFolders.map((folder) => (
                      <option key={folder} value={folder} />
                    ))}
                  </datalist>
                </label>
                {error ? <p className="feed-dialog-error">{error}</p> : null}
                <div className="feed-dialog-actions">
                  <button
                    className="feed-btn-secondary"
                    disabled={Boolean(busy)}
                    type="button"
                    onClick={() => dispatch({ discovered: null })}
                  >
                    {t('feed.addDialog.back')}
                  </button>
                  <button className="feed-btn-primary" disabled={Boolean(busy)} type="submit">
                    {busy === 'subscribe'
                      ? t('feed.addDialog.subscribing')
                      : t('feed.addDialog.subscribe')}
                  </button>
                </div>
              </form>
            )}
          </DialogContent>
        </DialogOverlay>
      </DialogPortal>
    </Dialog>
  );
}

function formatFeedError(err: unknown, t: ReturnType<typeof useTranslation>['t']): string {
  const message = errorMessage(err);
  if (message.includes('FEED_URL_BLOCKED')) return t('feed.errors.urlBlocked');
  if (message.includes('FEED_NOT_FOUND')) return t('feed.errors.notFound');
  if (message.includes('FEED_PARSE_FAILED')) return t('feed.errors.parseFailed');
  return message || t('feed.errors.generic');
}
