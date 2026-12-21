import { HugeiconsIcon } from '@hugeicons/react';
import {
  Add01Icon,
  ArrowDown01Icon,
  ArrowRight01Icon,
  BookmarkAdd01Icon,
  Cancel01Icon,
  Delete02Icon,
  GlobalRefreshIcon,
  LinkSquare01Icon,
  RssConnected01Icon,
  Search01Icon,
} from '@hugeicons/core-free-icons';
import { useQueryClient } from '@tanstack/react-query';
import { useMemo, useReducer, type MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import {
  errorMessage,
  relativeTimeParts,
  type FeedEntry,
  type FeedEntryStatus,
  type FeedSubscription,
} from '@yomitomo/shared';
import { getDesktopApi } from '../shell/app-desktop-api';
import { useDesktopStoreApi } from '../shell/app-desktop-store';
import { AddFeedDialog } from './app-feed-add-dialog';
import { sanitizeFeedPreviewHtml } from './feed-html-sanitize';
import { invalidateFeedQueries, useFeedEntries, useFeedSubscriptions } from './use-feed-queries';

type FeedSurfaceProps = {
  onOpenLibraryArticle: (articleId: string) => void;
};

type RailFilter =
  | { kind: 'smart'; status: FeedEntryStatus }
  | { kind: 'subscription'; subscriptionId: string }
  | { kind: 'folder'; folder: string };

type FeedSurfaceState = {
  filter: RailFilter;
  search: string;
  selectedEntryId: string | null;
  collapsedFolders: Record<string, boolean>;
  addDialogOpen: boolean;
  refreshing: boolean;
  savingEntryId: string | null;
  statusNotice: string | null;
};

const INITIAL_FEED_SURFACE_STATE: FeedSurfaceState = {
  filter: { kind: 'smart', status: 'unread' },
  search: '',
  selectedEntryId: null,
  collapsedFolders: {},
  addDialogOpen: false,
  refreshing: false,
  savingEntryId: null,
  statusNotice: null,
};

type FeedSurfaceAction = Partial<FeedSurfaceState> | { type: 'toggle-folder'; folder: string };

function feedSurfaceReducer(state: FeedSurfaceState, action: FeedSurfaceAction): FeedSurfaceState {
  if ('type' in action && action.type === 'toggle-folder') {
    return {
      ...state,
      collapsedFolders: {
        ...state.collapsedFolders,
        [action.folder]: !state.collapsedFolders[action.folder],
      },
    };
  }
  return { ...state, ...action };
}

export function FeedSurface({ onOpenLibraryArticle }: FeedSurfaceProps) {
  const { t, i18n } = useTranslation();
  const queryClient = useQueryClient();
  const desktopStoreApi = useDesktopStoreApi();

  const [state, dispatch] = useReducer(feedSurfaceReducer, INITIAL_FEED_SURFACE_STATE);
  const {
    filter,
    search,
    selectedEntryId,
    collapsedFolders,
    addDialogOpen,
    refreshing,
    savingEntryId,
    statusNotice,
  } = state;

  const setFilter = (next: RailFilter) => dispatch({ filter: next });
  const setSearch = (next: string) => dispatch({ search: next });
  const setSelectedEntryId = (next: string | null) => dispatch({ selectedEntryId: next });
  const setAddDialogOpen = (next: boolean) => dispatch({ addDialogOpen: next });
  const setRefreshing = (next: boolean) => dispatch({ refreshing: next });
  const setSavingEntryId = (next: string | null) => dispatch({ savingEntryId: next });
  const setStatusNotice = (next: string | null) => dispatch({ statusNotice: next });

  const subscriptionsQuery = useFeedSubscriptions();
  const subscriptions = subscriptionsQuery.data ?? [];

  const activeStatus: FeedEntryStatus = filter.kind === 'smart' ? filter.status : 'unread';
  const entryQueryInput = useMemo(
    () => ({
      status: activeStatus,
      subscriptionId: filter.kind === 'subscription' ? filter.subscriptionId : undefined,
      folder: filter.kind === 'folder' ? filter.folder : undefined,
      search: search.trim() || undefined,
      limit: 200,
    }),
    [activeStatus, filter, search],
  );

  const entriesQuery = useFeedEntries(entryQueryInput);
  const entries = entriesQuery.data?.entries ?? [];
  const counts = entriesQuery.data?.counts ?? { unread: 0, saved: 0, dismissed: 0 };

  const selectedEntry: FeedEntry | null = useMemo(() => {
    if (entries.length === 0) return null;
    if (selectedEntryId) {
      const found = entries.find((entry) => entry.id === selectedEntryId);
      if (found) return found;
    }
    return entries[0];
  }, [entries, selectedEntryId]);

  const { folderGroups, ungroupedSubscriptions, existingFolders } = useMemo(() => {
    const map = new Map<string, FeedSubscription[]>();
    const ungrouped: FeedSubscription[] = [];
    for (const sub of subscriptions) {
      const folder = sub.folder?.trim();
      if (folder) {
        const list = map.get(folder) ?? [];
        list.push(sub);
        map.set(folder, list);
      } else {
        ungrouped.push(sub);
      }
    }
    const folders = Array.from(map.keys()).toSorted((a, b) => a.localeCompare(b));
    return {
      folderGroups: folders.map((folder) => ({
        folder,
        subscriptions: map.get(folder) ?? [],
      })),
      ungroupedSubscriptions: ungrouped,
      existingFolders: folders,
    };
  }, [subscriptions]);

  const sanitizedPreviewHtml = useMemo(() => {
    if (!selectedEntry) return '';
    const rawHtml =
      selectedEntry.contentHtml ||
      (selectedEntry.summary ? `<p>${escapeHtml(selectedEntry.summary)}</p>` : '');
    return sanitizeFeedPreviewHtml(rawHtml, selectedEntry.url);
  }, [selectedEntry]);

  const handleRefresh = async () => {
    if (refreshing) return;
    setRefreshing(true);
    setStatusNotice(null);
    try {
      const result = await getDesktopApi().feed.refresh(
        filter.kind === 'subscription' ? { subscriptionId: filter.subscriptionId } : undefined,
      );
      invalidateFeedQueries(queryClient);
      if (result.errors.length > 0) {
        setStatusNotice(
          t('feed.notices.refreshWithErrors', {
            count: result.newEntryCount,
            errors: result.errors.length,
          }),
        );
      } else if (result.newEntryCount > 0) {
        setStatusNotice(t('feed.notices.refreshedNew', { count: result.newEntryCount }));
      }
    } catch (err) {
      setStatusNotice(errorMessage(err) || t('feed.errors.generic'));
    } finally {
      setRefreshing(false);
    }
  };

  const handleImportOpml = async () => {
    setStatusNotice(null);
    try {
      const result = await getDesktopApi().feed.importOpml();
      if (result.canceled) return;
      invalidateFeedQueries(queryClient);
      setStatusNotice(
        t('feed.notices.opmlImported', {
          imported: result.importedCount,
          skipped: result.skippedDuplicateCount,
        }),
      );
    } catch (err) {
      setStatusNotice(errorMessage(err) || t('feed.errors.opmlImportFailed'));
    }
  };

  const handleExportOpml = async () => {
    setStatusNotice(null);
    try {
      const result = await getDesktopApi().feed.exportOpml({ saveToFile: true });
      if (!result.canceled) {
        setStatusNotice(t('feed.notices.opmlExported'));
      }
    } catch (err) {
      setStatusNotice(errorMessage(err) || t('feed.errors.opmlExportFailed'));
    }
  };

  const handleDismissOrRestore = async (entry: FeedEntry) => {
    const nextStatus: FeedEntryStatus = entry.status === 'dismissed' ? 'unread' : 'dismissed';
    const currentIndex = entries.findIndex((item) => item.id === entry.id);
    const nextEntry = entries[currentIndex + 1] ?? entries[currentIndex - 1] ?? null;

    try {
      await getDesktopApi().feed.updateEntryStatus({ entryId: entry.id, status: nextStatus });
      if (nextEntry) setSelectedEntryId(nextEntry.id);
      invalidateFeedQueries(queryClient);
    } catch (err) {
      setStatusNotice(errorMessage(err) || t('feed.errors.generic'));
    }
  };

  const handleMarkAllRead = async () => {
    try {
      await getDesktopApi().feed.markAllRead(
        filter.kind === 'subscription'
          ? { subscriptionId: filter.subscriptionId }
          : filter.kind === 'folder'
            ? { folder: filter.folder }
            : undefined,
      );
      setSelectedEntryId(null);
      invalidateFeedQueries(queryClient);
    } catch (err) {
      setStatusNotice(errorMessage(err) || t('feed.errors.generic'));
    }
  };

  const handleSaveToLibrary = async (entry: FeedEntry) => {
    if (savingEntryId) return;
    if (entry.savedArticleId) {
      onOpenLibraryArticle(entry.savedArticleId);
      return;
    }
    setSavingEntryId(entry.id);
    setStatusNotice(null);
    try {
      const result = await desktopStoreApi.getState().articleStore.runMutation({
        invoke: () => getDesktopApi().feed.saveToLibrary({ entryId: entry.id }),
        reconcile: (saved) => ({
          patches: saved.importResult.status === 'imported' ? [saved.importResult.patch] : [],
        }),
      });
      invalidateFeedQueries(queryClient);
      if (result.entry.savedArticleId) {
        setStatusNotice(t('feed.notices.savedToLibrary'));
      }
    } catch (err) {
      setStatusNotice(errorMessage(err) || t('feed.errors.saveToLibraryFailed'));
    } finally {
      setSavingEntryId(null);
    }
  };

  const handleDeleteSubscription = async (sub: FeedSubscription) => {
    try {
      await getDesktopApi().feed.deleteSubscription(sub.id);
      if (filter.kind === 'subscription' && filter.subscriptionId === sub.id) {
        setFilter({ kind: 'smart', status: 'unread' });
      }
      invalidateFeedQueries(queryClient);
    } catch (err) {
      setStatusNotice(errorMessage(err) || t('feed.errors.generic'));
    }
  };

  const handlePreviewClick = (event: MouseEvent<HTMLDivElement>) => {
    const target = event.target as HTMLElement | null;
    const anchor = target?.closest('a[href]');
    if (!anchor) return;
    const href = anchor.getAttribute('href');
    if (!href) return;
    event.preventDefault();
    void getDesktopApi().app.openUrl(href);
  };

  const streamLabel = useMemo(() => {
    if (filter.kind === 'subscription') {
      const sub = subscriptions.find((item) => item.id === filter.subscriptionId);
      return sub?.title ?? t('feed.smart.unread');
    }
    if (filter.kind === 'folder') return filter.folder;
    if (filter.status === 'saved') return t('feed.smart.saved');
    if (filter.status === 'dismissed') return t('feed.smart.dismissed');
    return t('feed.smart.unread');
  }, [filter, subscriptions, t]);

  return (
    <div className="feed-surface">
      {/* Column 1: Narrow Subscription Filter Rail */}
      <aside className="feed-rail" aria-label={t('feed.railAria')}>
        <div className="feed-rail-scroll">
          <header className="feed-rail-header">
            <h1 className="feed-rail-title">{t('nav.feed')}</h1>
            <div className="feed-rail-header-actions">
              <button
                aria-label={t('feed.actions.refresh')}
                className={refreshing ? 'feed-icon-btn is-spinning' : 'feed-icon-btn'}
                disabled={refreshing}
                title={t('feed.actions.refresh')}
                type="button"
                onClick={() => void handleRefresh()}
              >
                <HugeiconsIcon icon={GlobalRefreshIcon} size={16} aria-hidden="true" />
              </button>
              <button
                className="feed-rail-add-btn"
                type="button"
                onClick={() => setAddDialogOpen(true)}
              >
                <HugeiconsIcon icon={Add01Icon} size={14} aria-hidden="true" />
                <span>{t('feed.actions.addFeed')}</span>
              </button>
            </div>
          </header>

          <div className="feed-smart-views">
            <button
              className={
                filter.kind === 'smart' && filter.status === 'unread'
                  ? 'feed-rail-item is-active'
                  : 'feed-rail-item'
              }
              type="button"
              onClick={() => setFilter({ kind: 'smart', status: 'unread' })}
            >
              <span>{t('feed.smart.unread')}</span>
              {counts.unread > 0 ? <span className="feed-rail-count">{counts.unread}</span> : null}
            </button>
            <button
              className={
                filter.kind === 'smart' && filter.status === 'saved'
                  ? 'feed-rail-item is-active'
                  : 'feed-rail-item'
              }
              type="button"
              onClick={() => setFilter({ kind: 'smart', status: 'saved' })}
            >
              <span>{t('feed.smart.saved')}</span>
              {counts.saved > 0 ? <span className="feed-rail-count">{counts.saved}</span> : null}
            </button>
            <button
              className={
                filter.kind === 'smart' && filter.status === 'dismissed'
                  ? 'feed-rail-item is-active'
                  : 'feed-rail-item'
              }
              type="button"
              onClick={() => setFilter({ kind: 'smart', status: 'dismissed' })}
            >
              <span>{t('feed.smart.dismissed')}</span>
            </button>
          </div>

          <div className="feed-folder-list">
            {folderGroups.map(({ folder, subscriptions: folderSubs }) => {
              const collapsed = collapsedFolders[folder] ?? false;
              return (
                <div key={folder} className="feed-folder-group">
                  <div className="feed-folder-header">
                    <button
                      aria-expanded={!collapsed}
                      className="feed-folder-toggle"
                      type="button"
                      onClick={() => dispatch({ type: 'toggle-folder', folder })}
                    >
                      <HugeiconsIcon
                        icon={collapsed ? ArrowRight01Icon : ArrowDown01Icon}
                        size={13}
                        aria-hidden="true"
                      />
                    </button>
                    <button
                      className={
                        filter.kind === 'folder' && filter.folder === folder
                          ? 'feed-folder-label is-active'
                          : 'feed-folder-label'
                      }
                      type="button"
                      onClick={() => setFilter({ kind: 'folder', folder })}
                    >
                      {folder}
                    </button>
                  </div>
                  {!collapsed ? (
                    <div className="feed-folder-items">
                      {folderSubs.map((sub) => (
                        <FeedSubscriptionRow
                          key={sub.id}
                          active={
                            filter.kind === 'subscription' && filter.subscriptionId === sub.id
                          }
                          subscription={sub}
                          onDelete={() => void handleDeleteSubscription(sub)}
                          onSelect={() =>
                            setFilter({ kind: 'subscription', subscriptionId: sub.id })
                          }
                        />
                      ))}
                    </div>
                  ) : null}
                </div>
              );
            })}

            {ungroupedSubscriptions.length > 0 ? (
              <div className="feed-folder-group">
                {folderGroups.length > 0 ? (
                  <div className="feed-folder-header">
                    <span className="feed-folder-label">{t('feed.ungroupedFolder')}</span>
                  </div>
                ) : null}
                <div className="feed-folder-items">
                  {ungroupedSubscriptions.map((sub) => (
                    <FeedSubscriptionRow
                      key={sub.id}
                      active={filter.kind === 'subscription' && filter.subscriptionId === sub.id}
                      subscription={sub}
                      onDelete={() => void handleDeleteSubscription(sub)}
                      onSelect={() => setFilter({ kind: 'subscription', subscriptionId: sub.id })}
                    />
                  ))}
                </div>
              </div>
            ) : null}
          </div>
        </div>

        <footer className="feed-rail-footer">
          <button
            className="feed-rail-footer-btn"
            type="button"
            onClick={() => void handleImportOpml()}
          >
            {t('feed.actions.importOpml')}
          </button>
          {subscriptions.length > 0 ? (
            <button
              className="feed-rail-footer-btn"
              type="button"
              onClick={() => void handleExportOpml()}
            >
              {t('feed.actions.exportOpml')}
            </button>
          ) : null}
        </footer>
      </aside>

      {/* Column 2: Middle Triage Stream */}
      <section className="feed-stream" aria-label={t('feed.streamAria')}>
        <div className="feed-stream-header">
          <div className="feed-search-box">
            <HugeiconsIcon
              icon={Search01Icon}
              size={15}
              className="feed-search-icon"
              aria-hidden="true"
            />
            <input
              aria-label={t('feed.searchPlaceholder')}
              className="feed-search-input"
              placeholder={t('feed.searchPlaceholder')}
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </div>
          <div className="feed-stream-meta">
            <span>
              {streamLabel} · {t('feed.itemCount', { count: entries.length })}
            </span>
            {activeStatus === 'unread' && entries.length > 0 ? (
              <button
                className="feed-text-action"
                type="button"
                onClick={() => void handleMarkAllRead()}
              >
                {t('feed.actions.markAllRead')}
              </button>
            ) : null}
          </div>
          {statusNotice ? (
            <div className="feed-status-notice" role="status">
              {statusNotice}
            </div>
          ) : null}
        </div>

        <div className="feed-stream-list">
          {subscriptions.length === 0 ? (
            <div className="feed-empty-state">
              <HugeiconsIcon icon={RssConnected01Icon} size={28} aria-hidden="true" />
              <h2>{t('feed.empty.noSubscriptionsTitle')}</h2>
              <p>{t('feed.empty.noSubscriptionsDescription')}</p>
              <div className="feed-empty-actions">
                <button
                  className="feed-btn-primary"
                  type="button"
                  onClick={() => setAddDialogOpen(true)}
                >
                  {t('feed.actions.addFeed')}
                </button>
                <button
                  className="feed-btn-secondary"
                  type="button"
                  onClick={() => void handleImportOpml()}
                >
                  {t('feed.actions.importOpml')}
                </button>
              </div>
            </div>
          ) : entries.length === 0 ? (
            <div className="feed-empty-state">
              <h2>{t('feed.empty.noItemsTitle')}</h2>
              <p>{t('feed.empty.noItemsDescription')}</p>
            </div>
          ) : (
            entries.map((entry) => {
              const isSelected = selectedEntry?.id === entry.id;
              return (
                <article
                  key={entry.id}
                  className={isSelected ? 'feed-entry-card is-selected' : 'feed-entry-card'}
                  tabIndex={0}
                  onClick={() => setSelectedEntryId(entry.id)}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      setSelectedEntryId(entry.id);
                    }
                  }}
                >
                  <div className="feed-entry-card-meta">
                    <div className="feed-entry-source">
                      {entry.status === 'unread' ? (
                        <span className="feed-unread-dot" aria-hidden="true" />
                      ) : null}
                      <span className="feed-entry-source-name">{entry.subscriptionTitle}</span>
                    </div>
                    <span className="feed-entry-time">
                      {formatEntryRelativeTime(entry.publishedAt || entry.createdAt, i18n.language)}
                    </span>
                  </div>
                  <h2 className="feed-entry-headline">{entry.title}</h2>
                  {entry.summary ? <p className="feed-entry-excerpt">{entry.summary}</p> : null}
                </article>
              );
            })
          )}
        </div>
      </section>

      {/* Column 3: Right Reading Preview Pane */}
      <section className="feed-preview" aria-label={t('feed.previewAria')}>
        {selectedEntry ? (
          <>
            <header className="feed-preview-toolbar">
              <div className="feed-preview-primary-actions">
                <button
                  className="feed-btn-primary"
                  disabled={
                    savingEntryId === selectedEntry.id ||
                    (!selectedEntry.url && !selectedEntry.savedArticleId)
                  }
                  type="button"
                  onClick={() => void handleSaveToLibrary(selectedEntry)}
                >
                  <HugeiconsIcon icon={BookmarkAdd01Icon} size={16} aria-hidden="true" />
                  <span>
                    {savingEntryId === selectedEntry.id
                      ? t('feed.actions.savingToLibrary')
                      : selectedEntry.savedArticleId
                        ? t('feed.actions.openInLibrary')
                        : t('feed.actions.saveToLibrary')}
                  </span>
                </button>
                <button
                  className="feed-btn-secondary"
                  type="button"
                  onClick={() => void handleDismissOrRestore(selectedEntry)}
                >
                  <HugeiconsIcon icon={Cancel01Icon} size={15} aria-hidden="true" />
                  <span>
                    {selectedEntry.status === 'dismissed'
                      ? t('feed.actions.restore')
                      : t('feed.actions.dismiss')}
                  </span>
                </button>
              </div>
              {selectedEntry.url ? (
                <button
                  className="feed-external-link-btn"
                  type="button"
                  onClick={() => {
                    if (selectedEntry.url) void getDesktopApi().app.openUrl(selectedEntry.url);
                  }}
                >
                  <span>{t('common.openOriginalLink')}</span>
                  <HugeiconsIcon icon={LinkSquare01Icon} size={14} aria-hidden="true" />
                </button>
              ) : null}
            </header>

            <div className="feed-preview-canvas">
              <article className="feed-preview-article">
                <header className="feed-preview-article-header">
                  <h1>{selectedEntry.title}</h1>
                  <div className="feed-preview-byline">
                    {selectedEntry.author ? (
                      <>
                        <span>{t('feed.byAuthor', { author: selectedEntry.author })}</span>
                        <span className="feed-preview-dot" aria-hidden="true">
                          ·
                        </span>
                      </>
                    ) : null}
                    <span>{selectedEntry.subscriptionTitle}</span>
                    <span className="feed-preview-dot" aria-hidden="true">
                      ·
                    </span>
                    <span>
                      {formatEntryRelativeTime(
                        selectedEntry.publishedAt || selectedEntry.createdAt,
                        i18n.language,
                      )}
                    </span>
                  </div>
                </header>
                <div
                  className="feed-preview-body"
                  dangerouslySetInnerHTML={{ __html: sanitizedPreviewHtml }}
                  onClick={handlePreviewClick}
                />
              </article>
            </div>
          </>
        ) : (
          <div className="feed-preview-empty">
            <p>{t('feed.empty.selectItem')}</p>
          </div>
        )}
      </section>

      <AddFeedDialog
        existingFolders={existingFolders}
        open={addDialogOpen}
        onClose={() => setAddDialogOpen(false)}
        onSubscribed={() => {
          invalidateFeedQueries(queryClient);
        }}
      />
    </div>
  );
}

function FeedSubscriptionRow({
  active,
  subscription,
  onSelect,
  onDelete,
}: {
  active: boolean;
  subscription: FeedSubscription;
  onSelect: () => void;
  onDelete: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className={active ? 'feed-sub-row is-active' : 'feed-sub-row'}>
      <button
        className="feed-sub-select"
        title={
          subscription.lastError
            ? `${subscription.title} — ${subscription.lastError}`
            : subscription.title
        }
        type="button"
        onClick={onSelect}
      >
        <span className="feed-sub-name">{subscription.title}</span>
        {subscription.lastError ? (
          <span className="feed-sub-error-dot" aria-label={subscription.lastError} />
        ) : null}
        {subscription.unreadCount > 0 ? (
          <span className="feed-rail-count">{subscription.unreadCount}</span>
        ) : null}
      </button>
      <button
        aria-label={t('feed.actions.unsubscribe', { title: subscription.title })}
        className="feed-sub-delete"
        title={t('feed.actions.unsubscribe', { title: subscription.title })}
        type="button"
        onClick={(event) => {
          event.stopPropagation();
          onDelete();
        }}
      >
        <HugeiconsIcon icon={Delete02Icon} size={13} aria-hidden="true" />
      </button>
    </div>
  );
}

function formatEntryRelativeTime(isoDate: string | undefined, locale: string): string {
  if (!isoDate) return '';
  const parts = relativeTimeParts(isoDate);
  if (!parts) return '';
  try {
    const formatter = new Intl.RelativeTimeFormat(locale, { numeric: 'auto', style: 'short' });
    return formatter.format(-parts.count, parts.unit);
  } catch {
    return isoDate.slice(0, 10);
  }
}

function escapeHtml(value: string): string {
  return value.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}
