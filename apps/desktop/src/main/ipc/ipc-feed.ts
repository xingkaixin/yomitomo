import { readFile, writeFile } from 'node:fs/promises';
import { dialog } from 'electron';
import type { FeedStateChangedEvent } from '@yomitomo/shared';
import { isSourceImportError } from '../../ipc/article-import-boundary';
import { DesktopIpcError, isDesktopIpcErrorLike } from '../../ipc-errors';
import { withDatabaseLease } from '../store/store-db';
import { handleDesktopIpc, type DesktopMainIpcContext } from './ipc';

type FeedIpcContext = Pick<
  DesktopMainIpcContext,
  'getMainWindow' | 'logError' | 'logInfo' | 'sendArticlePatched'
> & {
  getPersistenceModules: () => Promise<{
    feedRepository: typeof import('../feeds/feed-repository');
    storeArticles: Pick<
      typeof import('../store/store-articles'),
      'findArticleByIdentity' | 'readArticle' | 'readImportSettings' | 'saveArticle'
    >;
  }>;
  sendFeedStateUpdated: (event: FeedStateChangedEvent) => void;
};

export function registerFeedIpc(context: FeedIpcContext) {
  const notifyFeedState = (feedRepository: typeof import('../feeds/feed-repository')) => {
    const counts = feedRepository.getFeedSummaryCounts();
    context.sendFeedStateUpdated({ counts });
    return counts;
  };

  handleDesktopIpc('feed:list-subscriptions', async () => {
    const { feedRepository } = await context.getPersistenceModules();
    return feedRepository.listFeedSubscriptions();
  });

  handleDesktopIpc('feed:counts', async () => {
    const { feedRepository } = await context.getPersistenceModules();
    return feedRepository.getFeedSummaryCounts();
  });

  handleDesktopIpc('feed:list-entries', async (_event, query) => {
    const { feedRepository } = await context.getPersistenceModules();
    return feedRepository.listFeedEntries(query);
  });

  handleDesktopIpc('feed:discover', async (_event, input) => {
    const { discoverAndFetchFeed } = await import('../feeds/feed-fetcher');
    const discovered = await discoverAndFetchFeed(input.url);
    return {
      feedUrl: discovered.feedUrl,
      title: discovered.feed.title,
      siteUrl: discovered.feed.siteUrl,
      description: discovered.feed.description,
      format: discovered.feed.format,
    };
  });

  handleDesktopIpc('feed:subscribe', async (_event, input) => {
    const { discoverAndFetchFeed } = await import('../feeds/feed-fetcher');
    const discovered = await discoverAndFetchFeed(input.url);
    const { feedRepository } = await context.getPersistenceModules();

    return withDatabaseLease(async () => {
      const { subscription, alreadySubscribed } = feedRepository.createFeedSubscription({
        feedUrl: discovered.feedUrl,
        siteUrl: discovered.feed.siteUrl,
        title: input.title?.trim() || discovered.feed.title,
        folder: input.folder,
        description: discovered.feed.description,
        etag: discovered.etag,
        lastModified: discovered.lastModified,
        pollIntervalMinutes: input.pollIntervalMinutes,
      });

      const recorded = feedRepository.recordFeedFetchSuccess({
        subscriptionId: subscription.id,
        etag: discovered.etag,
        lastModified: discovered.lastModified,
        title: discovered.feed.title,
        siteUrl: discovered.feed.siteUrl,
        description: discovered.feed.description,
        items: discovered.feed.items,
      });

      const refreshedSub = feedRepository.getFeedSubscriptionById(subscription.id) ?? subscription;
      notifyFeedState(feedRepository);
      return {
        subscription: refreshedSub,
        newEntryCount: recorded.newEntryCount,
        alreadySubscribed,
      };
    });
  });

  handleDesktopIpc('feed:update-subscription', async (_event, input) => {
    const { feedRepository } = await context.getPersistenceModules();
    const updated = feedRepository.updateFeedSubscription(input);
    notifyFeedState(feedRepository);
    return updated;
  });

  handleDesktopIpc('feed:delete-subscription', async (_event, id) => {
    const { feedRepository } = await context.getPersistenceModules();
    feedRepository.deleteFeedSubscription(id);
    notifyFeedState(feedRepository);
    return { id };
  });

  handleDesktopIpc('feed:refresh', async (_event, input) => {
    const [{ feedRepository }, { refreshFeedSubscriptions }] = await Promise.all([
      context.getPersistenceModules(),
      import('../feeds/feed-sync'),
    ]);
    const result = await refreshFeedSubscriptions({
      persistence: feedRepository,
      subscriptionId: input?.subscriptionId,
    });
    await withDatabaseLease(async () => {
      notifyFeedState(feedRepository);
    });
    return result;
  });

  handleDesktopIpc('feed:update-entry-status', async (_event, input) => {
    const { feedRepository } = await context.getPersistenceModules();
    const result = feedRepository.updateFeedEntryStatus(input.entryId, input.status);
    context.sendFeedStateUpdated({ counts: result.counts });
    return result;
  });

  handleDesktopIpc('feed:mark-all-read', async (_event, filter) => {
    const { feedRepository } = await context.getPersistenceModules();
    const result = feedRepository.markAllFeedEntriesRead(filter);
    context.sendFeedStateUpdated({ counts: result.counts });
    return result;
  });

  handleDesktopIpc('feed:save-to-library', (event, input) =>
    withSourceImportIpcErrors(async () => {
      const { feedRepository, storeArticles } = await context.getPersistenceModules();
      const { entry, importSettings } = await withDatabaseLease(async () => ({
        entry: feedRepository.getFeedEntryById(input.entryId),
        importSettings: storeArticles.readImportSettings(),
      }));
      if (!entry) throw new Error('FEED_ENTRY_NOT_FOUND');
      if (!entry.url) throw new Error('FEED_ENTRY_URL_REQUIRED');

      const { articleRecordFromUrl, isArticleImportChallengeRecord } =
        await import('../articles/article-import');
      const { importArticleSource } = await import('../articles/article-source-import');

      const record = await articleRecordFromUrl(entry.url, {
        inlineImages: importSettings.saveArticleImages,
      });

      const importResult = await withDatabaseLease(() =>
        importArticleSource({
          record,
          repository: {
            findArticleByIdentity: storeArticles.findArticleByIdentity,
            readArticle: storeArticles.readArticle,
            saveArticle: storeArticles.saveArticle,
          },
          isDuplicate: (article) => Boolean(article && !isArticleImportChallengeRecord(article)),
          mergeExistingArticle: (next, existing) => ({
            ...next,
            id: existing.id,
            createdAt: existing.createdAt,
          }),
        }),
      );

      if (importResult.status === 'imported') {
        context.sendArticlePatched(event, importResult.patch);
      }

      const savedArticleId =
        importResult.status === 'imported' || importResult.status === 'duplicate'
          ? importResult.article.id
          : undefined;

      const updated = await withDatabaseLease(async () =>
        feedRepository.updateFeedEntryStatus(input.entryId, 'saved', savedArticleId),
      );
      context.sendFeedStateUpdated({ counts: updated.counts });

      return {
        entry: updated.entry,
        importResult,
        counts: updated.counts,
      };
    }),
  );

  handleDesktopIpc('feed:import-opml', async (_event, input) => {
    let xml = input?.xml;
    if (xml === undefined) {
      const mainWindow = context.getMainWindow();
      const dialogOptions: Electron.OpenDialogOptions = {
        properties: ['openFile'],
        filters: [
          { name: 'OPML', extensions: ['opml', 'xml'] },
          { name: 'All Files', extensions: ['*'] },
        ],
      };
      const picked = mainWindow
        ? await dialog.showOpenDialog(mainWindow, dialogOptions)
        : await dialog.showOpenDialog(dialogOptions);
      if (picked.canceled || picked.filePaths.length === 0) {
        return {
          canceled: true,
          importedCount: 0,
          skippedDuplicateCount: 0,
          invalidCount: 0,
          subscriptions: [],
        };
      }
      xml = await readFile(picked.filePaths[0], 'utf8');
    }

    const [{ parseOpml }, { feedRepository }] = await Promise.all([
      import('../feeds/feed-opml'),
      context.getPersistenceModules(),
    ]);
    const parsed = parseOpml(xml);
    const result = await withDatabaseLease(async () => {
      const imported = feedRepository.importOpmlFeedItems(parsed.items, parsed.invalidCount);
      notifyFeedState(feedRepository);
      return imported;
    });

    if (result.importedCount > 0) {
      void import('../feeds/feed-sync')
        .then(({ refreshFeedSubscriptions }) =>
          refreshFeedSubscriptions({ persistence: feedRepository }),
        )
        .then(() =>
          withDatabaseLease(async () => {
            notifyFeedState(feedRepository);
          }),
        )
        .catch((error: unknown) => {
          context.logError('feed.opml_initial_refresh_failed', error);
        });
    }

    return result;
  });

  handleDesktopIpc('feed:export-opml', async (_event, input) => {
    const [{ feedRepository }, { serializeOpml }] = await Promise.all([
      context.getPersistenceModules(),
      import('../feeds/feed-opml'),
    ]);
    const subscriptions = await withDatabaseLease(async () =>
      feedRepository.listFeedSubscriptions(),
    );
    const xml = serializeOpml(subscriptions);

    if (input?.saveToFile === false) {
      return { canceled: false, xml };
    }

    const mainWindow = context.getMainWindow();
    const dialogOptions: Electron.SaveDialogOptions = {
      defaultPath: 'yomitomo-feeds.opml',
      filters: [{ name: 'OPML', extensions: ['opml', 'xml'] }],
    };
    const picked = mainWindow
      ? await dialog.showSaveDialog(mainWindow, dialogOptions)
      : await dialog.showSaveDialog(dialogOptions);
    if (picked.canceled || !picked.filePath) {
      return { canceled: true, xml };
    }

    await writeFile(picked.filePath, xml, 'utf8');
    return {
      canceled: false,
      filePath: picked.filePath,
      xml,
    };
  });
}

async function withSourceImportIpcErrors<Result>(operation: () => Promise<Result>) {
  try {
    return await operation();
  } catch (error) {
    if (isDesktopIpcErrorLike(error)) throw error;
    if (!isSourceImportError(error)) throw error;
    throw new DesktopIpcError(error.importCode, undefined, { cause: error });
  }
}
