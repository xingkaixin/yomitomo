import { performance } from 'node:perf_hooks';
import type { EbookImportFileInput, PdfImportFileInput } from '../../ipc-contract';
import { isSourceImportError } from '../../ipc/article-import-boundary';
import { DesktopIpcError, isDesktopIpcErrorLike } from '../../ipc-errors';
import type { ArticleTranslationRuntimeContext } from '../articles/article-translation-runtime';
import {
  assistantArticleTexts,
  removeArticleAssistantSession,
} from '../assistant-sessions/assistant-session-lifecycle';
import { resolveArticleReplyLinks } from '../assistant-sessions/assistant-reply-links';
import type { DesktopMainIpcContext } from './ipc';
import { assertDesktopIpcChannelAllowedByAppLock, handleDesktopIpc } from './ipc';
import { sendDesktopIpcRendererEvent } from './ipc-events';
import { withDatabaseLease } from '../store/store-db';

type ArticlePersistence = Pick<
  typeof import('../store/store-articles'),
  | 'deleteArticle'
  | 'deleteArticleAnnotation'
  | 'deleteArticleComment'
  | 'deleteCurrentArticleTranslation'
  | 'ensureArticleSiteIcon'
  | 'finalizeArticleTranslation'
  | 'findArticleByIdentity'
  | 'initializeArticleTranslation'
  | 'listLibraryArticles'
  | 'readArticle'
  | 'readArticleCover'
  | 'readArticleStatsSnapshot'
  | 'readArticleStatsSummaries'
  | 'readCurrentArticleTranslation'
  | 'recoverInterruptedArticleTranslation'
  | 'readImportSettings'
  | 'readWebArticleByExactUrl'
  | 'saveArticle'
  | 'saveArticleAnnotationColor'
  | 'saveArticleAnnotation'
  | 'saveArticleAnnotationDistillation'
  | 'saveArticleComment'
  | 'saveArticleReaderChatState'
  | 'saveArticleReadingProgress'
  | 'updateArticleEbookFormat'
  | 'updateArticleMetadata'
  | 'updateArticleTranslationSegment'
>;
type ArticleTranslationPersistenceModules = Awaited<
  ReturnType<ArticleTranslationRuntimeContext['getPersistenceModules']>
>;

type ArticleIpcContext = Pick<
  DesktopMainIpcContext,
  'elapsedMs' | 'getMainWindow' | 'logError' | 'logInfo' | 'sendArticlePatched'
> &
  Pick<ArticleTranslationRuntimeContext, 'getAiModule'> & {
    getPersistenceModules: () => Promise<{
      providerRepository: ArticleTranslationPersistenceModules['providerRepository'];
      storeAgents: ArticleTranslationPersistenceModules['storeAgents'];
      storeArticles: ArticlePersistence;
    }>;
  };

let loadedArticleImportModule: typeof import('../articles/article-import') | null = null;
let articleImportModulePromise: Promise<typeof import('../articles/article-import')> | null = null;

function loadArticleImportModule() {
  articleImportModulePromise ||= import('../articles/article-import').then((module) => {
    loadedArticleImportModule = module;
    return module;
  });
  return articleImportModulePromise;
}

export function cancelActiveArticleImports() {
  if (loadedArticleImportModule) {
    loadedArticleImportModule.cancelAllArticleImports();
    return;
  }
  void articleImportModulePromise?.then((module) => module.cancelAllArticleImports());
}

export function registerArticleIpc(context: ArticleIpcContext) {
  let translationRuntimePromise: Promise<
    ReturnType<
      typeof import('../articles/article-translation-runtime').createArticleTranslationRuntime
    >
  > | null = null;
  const getTranslationRuntime = () => {
    translationRuntimePromise ||= import('../articles/article-translation-runtime').then(
      ({ createArticleTranslationRuntime }) => createArticleTranslationRuntime(context),
    );
    return translationRuntimePromise;
  };
  handleDesktopIpc('article:get', async (_event, id) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    const article = await articlePersistence.readArticle(id);
    if (
      !article ||
      !article.annotations.some((annotation) =>
        annotation.comments.some((comment) => comment.author.kind === 'agent'),
      )
    )
      return article;
    const snapshot = await assistantArticleTexts.load(id).catch(() => undefined);
    return snapshot ? resolveArticleReplyLinks(article, snapshot) : article;
  });
  handleDesktopIpc('article:get-cover', async (_event, id) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    return articlePersistence.readArticleCover(id);
  });
  handleDesktopIpc('article:get-site-icon', async (_event, id) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    return articlePersistence.ensureArticleSiteIcon(id);
  });
  handleDesktopIpc('article:list-library', async (_event, input) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    return articlePersistence.listLibraryArticles(input);
  });
  handleDesktopIpc('article:stats-summaries', async () => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    return articlePersistence.readArticleStatsSummaries();
  });
  handleDesktopIpc('article:stats-snapshot', async () => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    return articlePersistence.readArticleStatsSnapshot();
  });
  handleDesktopIpc('article-translation:get-current', async (_event, input) => {
    const translationRuntime = await getTranslationRuntime();
    return translationRuntime.readCurrent(input);
  });
  handleDesktopIpc('article-translation:translate', async (_event, input) => {
    const translationRuntime = await getTranslationRuntime();
    return translationRuntime.translate(input, (update) => {
      sendDesktopIpcRendererEvent(_event.sender, 'article-translation:updated', update);
    });
  });
  handleDesktopIpc('article-translation:delete-current', async (_event, input) => {
    const translationRuntime = await getTranslationRuntime();
    return translationRuntime.deleteCurrent(input);
  });
  handleDesktopIpc('article:save-annotation', async (event, input) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    const patch = await articlePersistence.saveArticleAnnotation(input);
    if (patch) context.sendArticlePatched(event, patch);
    return patch;
  });
  handleDesktopIpc('article:save-annotation-color', async (event, input) => {
    const { storeArticles } = await context.getPersistenceModules();
    const patch = await storeArticles.saveArticleAnnotationColor(input);
    if (patch) context.sendArticlePatched(event, patch);
    return patch;
  });
  handleDesktopIpc('article:save-annotation-distillation', async (event, input) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    context.logInfo('annotation.distillation_write_requested', {
      annotationId: input.annotationId,
      articleId: input.articleId,
      expectedUpdatedAt: input.expectedDistillationUpdatedAt,
      updatedAt: input.updatedAt,
    });
    const patch = await articlePersistence.saveArticleAnnotationDistillation(input);
    if (patch) context.sendArticlePatched(event, patch);
    return patch;
  });
  handleDesktopIpc('article:save-comment', async (event, input) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    const patch = await articlePersistence.saveArticleComment(input);
    if (patch) context.sendArticlePatched(event, patch);
    return patch;
  });
  handleDesktopIpc('article:delete-annotation', async (event, input) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    const patch = await articlePersistence.deleteArticleAnnotation(input);
    if (patch) context.sendArticlePatched(event, patch);
    return patch;
  });
  handleDesktopIpc('article:delete-comment', async (event, input) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    const patch = await articlePersistence.deleteArticleComment(input);
    if (patch) context.sendArticlePatched(event, patch);
    return patch;
  });
  handleDesktopIpc('article:reading-progress', async (event, input) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    const patch = await articlePersistence.saveArticleReadingProgress(
      input.articleId,
      input.progress,
    );
    context.sendArticlePatched(event, { type: 'article-reading-progress', ...patch });
    return patch;
  });
  handleDesktopIpc('article:reader-chat-state', async (event, input) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    const patch = await articlePersistence.saveArticleReaderChatState(input);
    context.sendArticlePatched(event, patch);
    return patch;
  });
  handleDesktopIpc('article:update-metadata', async (event, input) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    const patch = await articlePersistence.updateArticleMetadata(input);
    if (patch) context.sendArticlePatched(event, patch);
    return patch;
  });
  handleDesktopIpc('article:relink-source-file', (event, articleId) =>
    withSourceImportIpcErrors(async () => {
      const { storeArticles: articlePersistence } = await context.getPersistenceModules();
      const article = await articlePersistence.readArticle(articleId);
      if (!article) throw new Error('ARTICLE_NOT_FOUND');
      const { relinkArticleSourceWithDialog } = await import('../articles/article-source-relink');
      const result = await relinkArticleSourceWithDialog({
        article,
        mainWindow: context.getMainWindow(),
        updateEbookFormat: (id, format) => articlePersistence.updateArticleEbookFormat(id, format),
      });
      if (!result.canceled && result.patch) {
        context.sendArticlePatched(event, result.patch);
      }
      return result;
    }),
  );
  handleDesktopIpc('article:import-url', (event, input) =>
    withSourceImportIpcErrors(async () => {
      const { storeArticles: articlePersistence } = await context.getPersistenceModules();
      const { canceledArticleSourceImport, importArticleSource } =
        await import('../articles/article-source-import');
      const {
        articleRecordFromUrl,
        cancelArticleImport,
        canReuseWebArticleImport,
        isArticleImportCanceledError,
        isArticleImportChallengeRecord,
      } = await loadArticleImportModule();
      const prepared = await withDatabaseLease(async () => {
        const article =
          input.interactive || /[?#]/.test(input.url)
            ? null
            : articlePersistence.readWebArticleByExactUrl(input.url);
        if (!article || !canReuseWebArticleImport(article)) {
          return articlePersistence.readImportSettings();
        }
        await assertDesktopIpcChannelAllowedByAppLock('article:import-url');
        // A local hit skips fetch registration, which normally cancels a previous use of this ID.
        if (input.requestId) cancelArticleImport(input.requestId);
        return { status: 'duplicate' as const, article };
      });
      if ('status' in prepared) return prepared;
      const record = await canceledArticleSourceImport(
        articleRecordFromUrl(input.url, {
          inlineImages: prepared.saveArticleImages,
          interactive: input.interactive,
          requestId: input.requestId,
        }),
        isArticleImportCanceledError,
      );
      if (!record) return { status: 'canceled' };

      const result = await withDatabaseLease(async () => {
        await assertDesktopIpcChannelAllowedByAppLock('article:import-url');
        return importArticleSource({
          record,
          repository: articleImportRepository(articlePersistence),
          isDuplicate: (article) => Boolean(article && !isArticleImportChallengeRecord(article)),
          mergeExistingArticle: (next, existing) => ({
            ...next,
            id: existing.id,
            createdAt: existing.createdAt,
          }),
        });
      });
      if (result.status === 'imported') context.sendArticlePatched(event, result.patch);
      return result;
    }),
  );
  handleDesktopIpc('article:import-url-cancel', async (_event, requestId) => {
    const { cancelArticleImport } = await loadArticleImportModule();
    return cancelArticleImport(requestId);
  });
  handleDesktopIpc('article:clear-import-browser-session', async () => {
    const { clearArticleImportBrowserSession } = await loadArticleImportModule();
    await clearArticleImportBrowserSession();
  });
  handleDesktopIpc('ebook:import-file', (event, input: EbookImportFileInput) =>
    withSourceImportIpcErrors(async () => {
      const { storeArticles: articlePersistence } = await context.getPersistenceModules();
      const { importArticleSource } = await import('../articles/article-source-import');
      const { importEbookInWorker } = await import('../ebooks/ebook-import-service');
      const { resolveEbookImportRecord } = await import('../ebooks/ebook-source-identity');
      const { stageEbookSourceFile } = await import('../ebooks/ebook-storage');
      const imported = await importEbookInWorker(input, {
        performanceLogger: context.logInfo,
      });
      const result = await withDatabaseLease(async () => {
        const repository = articleImportRepository(articlePersistence);
        const record = await resolveEbookImportRecord(imported, repository);
        return importArticleSource({
          record,
          repository,
          stageSourceAssets: (articleId) =>
            stageEbookSourceFile(articleId, input.data, record.ebook?.metadata.format),
          logError: context.logError,
        });
      });
      if (result.status === 'imported') context.sendArticlePatched(event, result.patch);
      return result;
    }),
  );
  handleDesktopIpc('ebook:read-file', async (_event, articleId) => {
    const { readEbookSourceFile } = await import('../ebooks/ebook-storage');
    const file = await readEbookSourceFile(articleId);
    return pdfSourceArrayBufferForIpc(file).data;
  });
  handleDesktopIpc('pdf:import-file', (event, input: PdfImportFileInput) =>
    withSourceImportIpcErrors(async () => {
      const { storeArticles: articlePersistence } = await context.getPersistenceModules();
      const { importArticleSource } = await import('../articles/article-source-import');
      const { articleRecordFromPdfFile } = await import('../pdf/pdf-import');
      const { stagePdfSourceAssets } = await import('../pdf/pdf-source-assets');
      const { article: record, thumbnail } = await articleRecordFromPdfFile(input);
      const result = await withDatabaseLease(() =>
        importArticleSource({
          record,
          repository: articleImportRepository(articlePersistence),
          stageSourceAssets: (articleId) => stagePdfSourceAssets(articleId, input.data, thumbnail),
          logError: context.logError,
        }),
      );
      if (result.status === 'imported') context.sendArticlePatched(event, result.patch);
      return result;
    }),
  );
  handleDesktopIpc('text:import-prepare', async (_event, input) => {
    const { prepareTextSourceItems } = await import('../articles/text-source-import');
    return prepareTextSourceItems(input);
  });
  handleDesktopIpc('text:import-commit', async (event, input) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    const { commitTextSources } = await import('../articles/text-source-import');
    const result = await commitTextSources(input, articleImportRepository(articlePersistence));
    for (const patch of result.patches) context.sendArticlePatched(event, patch);
    return result;
  });
  handleDesktopIpc('pdf:get-thumbnail', async (_event, articleId) => {
    const { readPdfThumbnailDataUrl, savePdfThumbnail } =
      await import('../pdf/pdf-thumbnail-storage');
    const cached = await readPdfThumbnailDataUrl(articleId);
    if (cached) return cached;

    // 存量 PDF 首次可见时懒生成：从源文件渲染一次并缓存，之后永久命中。
    const { readPdfSourceFile } = await import('../pdf/pdf-storage');
    const { renderPdfThumbnailFromBuffer } = await import('../pdf/pdf-import');
    const file = await readPdfSourceFile(articleId).catch(() => null);
    if (!file) return '';
    const data = file.buffer.slice(file.byteOffset, file.byteOffset + file.byteLength);
    const thumbnail = await renderPdfThumbnailFromBuffer(data);
    if (!thumbnail) return '';
    await savePdfThumbnail(articleId, thumbnail);
    return `data:image/jpeg;base64,${thumbnail.toString('base64')}`;
  });
  handleDesktopIpc('pdf:read-file', async (_event, articleId) => {
    const startedAt = performance.now();
    const { readPdfSourceFile } = await import('../pdf/pdf-storage');
    const file = await readPdfSourceFile(articleId);
    const readDurationMs = context.elapsedMs(startedAt);
    const ipcBufferStartedAt = performance.now();
    const { copied, data } = pdfSourceArrayBufferForIpc(file);
    context.logInfo('performance.pdf.file_read_main', {
      articleId,
      byteLength: file.byteLength,
      ipcBufferCopied: copied,
      ipcBufferDurationMs: copied ? context.elapsedMs(ipcBufferStartedAt) : 0,
      ipcByteLength: data.byteLength,
      readByteLength: file.byteLength,
      readDurationMs,
      durationMs: context.elapsedMs(startedAt),
    });
    return data;
  });
  handleDesktopIpc('article:delete', async (event, id) => {
    const { storeArticles: articlePersistence } = await context.getPersistenceModules();
    const patch = await articlePersistence.deleteArticle(id);
    context.sendArticlePatched(event, { type: 'article-delete', ...patch });
    const { completeArticleSourceCleanup } = await import('../articles/article-source-cleanup');
    void completeArticleSourceCleanup(id);
    void removeArticleAssistantSession(id).catch((error: unknown) =>
      context.logError('assistant_session.delete_failed', error, { articleId: id }),
    );
    return patch;
  });
}

export function pdfSourceArrayBufferForIpc(file: Buffer) {
  const sourceBuffer = file.buffer as ArrayBuffer;
  const usesWholeSourceBuffer =
    file.byteOffset === 0 && file.byteLength === sourceBuffer.byteLength;
  if (usesWholeSourceBuffer) return { copied: false, data: sourceBuffer };
  return {
    copied: true,
    data: sourceBuffer.slice(file.byteOffset, file.byteOffset + file.byteLength),
  };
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

function articleImportRepository(articlePersistence: ArticlePersistence) {
  return {
    findArticleByIdentity: articlePersistence.findArticleByIdentity,
    readArticle: articlePersistence.readArticle,
    saveArticle: articlePersistence.saveArticle,
  };
}
