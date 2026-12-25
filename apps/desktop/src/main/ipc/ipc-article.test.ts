import { describe, expect, it, vi } from 'vitest';
import { SourceImportError } from '../../ipc/article-import-boundary';
import { readDatabaseLifecycle, withDatabaseMaintenance } from '../store/store-db';
import { pdfSourceArrayBufferForIpc, registerArticleIpc } from './ipc-article';

const storageMocks = vi.hoisted(() => ({
  articleRecordFromUrl: vi.fn(),
  deleteEbookSourceFile: vi.fn<(articleId: string) => Promise<void>>(),
  deletePdfSourceFile: vi.fn<(articleId: string) => Promise<void>>(),
  deletePdfThumbnail: vi.fn<(articleId: string) => Promise<void>>(),
  completeArticleSourceCleanup: vi.fn<(articleId: string) => Promise<void>>(),
  ipcMainHandle: vi.fn(),
  readPdfSourceFile: vi.fn<(articleId: string) => Promise<Buffer>>(),
  taskProvider: vi.fn(),
}));

vi.mock('electron', () => ({
  ipcMain: {
    handle: storageMocks.ipcMainHandle,
  },
}));

vi.mock('../app/logger', () => ({
  logInfo: vi.fn(),
  logError: vi.fn(),
}));

vi.mock('../ebooks/ebook-storage', () => ({
  deleteEbookSourceFile: storageMocks.deleteEbookSourceFile,
}));

vi.mock('../pdf/pdf-storage', () => ({
  deletePdfSourceFile: storageMocks.deletePdfSourceFile,
  readPdfSourceFile: storageMocks.readPdfSourceFile,
}));

vi.mock('../pdf/pdf-thumbnail-storage', () => ({
  deletePdfThumbnail: storageMocks.deletePdfThumbnail,
}));

vi.mock('../articles/article-source-cleanup', () => ({
  completeArticleSourceCleanup: storageMocks.completeArticleSourceCleanup,
}));

vi.mock('../articles/article-import', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../articles/article-import')>()),
  articleRecordFromUrl: storageMocks.articleRecordFromUrl,
}));

vi.mock('../agents/agent-runtime-routing', () => ({
  taskProvider: storageMocks.taskProvider,
}));

describe('article IPC URL import', () => {
  const url = 'https://example.com/post';
  const saved = {
    id: 'legacy',
    sourceType: 'web' as const,
    url,
    canonicalUrl: url,
    title: 'Original',
    contentHtml: '<p>Original article</p>',
    contentHash: 'original',
    annotations: [],
    createdAt: '2026-06-01T00:00:00.000Z',
    updatedAt: '2026-06-01T00:00:00.000Z',
  };

  function importHandler(overrides: Partial<ArticlePersistence> = {}) {
    storageMocks.ipcMainHandle.mockClear();
    storageMocks.articleRecordFromUrl.mockReset();
    registerArticleIpc(
      articleIpcContext(
        { readImportSettings: () => ({ saveArticleImages: false }), ...overrides },
        {},
      ),
    );
    return storageMocks.ipcMainHandle.mock.calls.find(
      ([channel]) => channel === 'article:import-url',
    )?.[1];
  }

  it('uses the saved article offline only for non-interactive imports', async () => {
    const handler = importHandler({ readWebArticleByExactUrl: () => saved });
    storageMocks.articleRecordFromUrl.mockRejectedValue(
      new SourceImportError('ARTICLE_IMPORT_REQUEST_FAILED'),
    );

    await expect(handler({}, { url })).resolves.toEqual({
      ok: true,
      value: { status: 'duplicate', article: saved },
    });
    await expect(handler({}, { url, interactive: true })).resolves.toMatchObject({
      ok: false,
      error: { code: 'ARTICLE_IMPORT_REQUEST_FAILED' },
    });
  });

  it('replaces a challenge article under its stored id', async () => {
    const challenge = { ...saved, contentHtml: '<p>当前环境异常，完成验证后即可继续访问</p>' };
    const handler = importHandler({
      readWebArticleByExactUrl: () => challenge,
      findArticleByIdentity: () => challenge,
      readArticle: async () => challenge,
    });
    const next = { ...saved, id: 'web_next', createdAt: '2026-06-04T00:00:00.000Z' };
    storageMocks.articleRecordFromUrl.mockResolvedValueOnce(next);

    await expect(handler({}, { url })).resolves.toMatchObject({
      ok: true,
      value: { status: 'imported', article: saved },
    });
  });

  it('does not hold a database lease while URL import waits on network fetch', async () => {
    const handler = importHandler();
    let releaseImport!: (value: unknown) => void;
    const pendingImport = new Promise((resolve) => {
      releaseImport = resolve;
    });
    const next = { id: 'web_net', createdAt: '2026-06-04T00:00:00.000Z' };
    storageMocks.articleRecordFromUrl.mockReturnValueOnce(pendingImport);
    const invoke = handler({}, { url: 'https://example.com/slow-post' });
    await vi.waitFor(() => expect(storageMocks.articleRecordFromUrl).toHaveBeenCalledOnce());

    expect(readDatabaseLifecycle().leases).toBe(0);
    await expect(withDatabaseMaintenance(async () => 'maintenance-ok')).resolves.toBe(
      'maintenance-ok',
    );

    releaseImport(next);
    await invoke;
  });
});

describe('article IPC PDF source reads', () => {
  it('copies only sliced PDF source Buffer views for IPC', () => {
    const source = new Uint8Array([0, 1, 2, 3]).buffer;
    const file = Buffer.from(source, 1, 2);

    const result = pdfSourceArrayBufferForIpc(file);

    expect(result.copied).toBe(true);
    expect(result.data).not.toBe(source);
    expect(Array.from(new Uint8Array(result.data))).toEqual([1, 2]);
  });
});

describe('article IPC reader chat state', () => {
  it('broadcasts the persisted reader chat state patch to other windows', async () => {
    storageMocks.ipcMainHandle.mockClear();
    const patch = {
      type: 'article-reader-chat-state' as const,
      articleId: 'article_chat_1',
      readerChatState: {
        articleId: 'article_chat_1',
        activeSessionId: 'session_1',
        selectedAssistantId: 'agent_1',
        sessions: [
          {
            id: 'session_1',
            articleId: 'article_chat_1',
            createdAt: '2026-06-04T00:00:00.000Z',
            updatedAt: '2026-06-04T00:00:00.000Z',
            messages: [],
          },
        ],
        createdAt: '2026-06-04T00:00:00.000Z',
        updatedAt: '2026-06-04T00:00:00.000Z',
      },
      updatedAt: '2026-06-04T00:00:00.000Z',
    };
    const saveArticleReaderChatState = vi.fn().mockResolvedValueOnce(patch);
    const sendArticlePatched = vi.fn();
    registerArticleIpc(articleIpcContext({ saveArticleReaderChatState }, { sendArticlePatched }));
    const handler = storageMocks.ipcMainHandle.mock.calls.find(
      ([channel]) => channel === 'article:reader-chat-state',
    )?.[1];
    const event = { sender: { id: 1 } };

    const result = await handler(event, {
      articleId: 'article_chat_1',
      initialSessionId: 'session_1',
      selectedAssistantId: 'agent_1',
    });

    expect(result).toEqual({ ok: true, value: patch });
    expect(sendArticlePatched).toHaveBeenCalledWith(event, patch);
  });
});

type ArticleIpcContext = Parameters<typeof registerArticleIpc>[0];
type ArticlePersistence = Awaited<
  ReturnType<ArticleIpcContext['getPersistenceModules']>
>['storeArticles'];

function articleIpcContext(
  persistenceOverrides: Partial<ArticlePersistence>,
  contextOverrides: Partial<ArticleIpcContext>,
): ArticleIpcContext {
  return {
    elapsedMs: () => 1,
    getMainWindow: () => null,
    getAiModule: async () => ({
      bilingualTranslationPromptVersion: 1,
      translateBilingualArticleBlocksEffect: vi.fn(),
    }),
    getPersistenceModules: async () => ({
      storeAgents: {
        readAgentRuntimeContext: vi.fn().mockResolvedValue({ providers: [], settings: {} }),
      },
      storeArticles: {
        deleteArticle: vi.fn(),
        deleteArticleAnnotation: vi.fn(),
        deleteArticleComment: vi.fn(),
        deleteCurrentArticleTranslation: vi.fn(),
        ensureArticleSiteIcon: vi.fn(),
        finalizeArticleTranslation: vi.fn(),
        findArticleByIdentity: vi.fn(),
        initializeArticleTranslation: vi.fn(),
        listLibraryArticles: vi.fn(),
        readArticle: vi.fn(),
        readArticleCover: vi.fn(),
        readArticleStatsSnapshot: vi.fn(),
        readArticleStatsSummaries: vi.fn(),
        readCurrentArticleTranslation: vi.fn(),
        recoverInterruptedArticleTranslation: vi.fn(),
        readImportSettings: vi.fn(),
        readWebArticleByExactUrl: vi.fn(),
        saveArticle: vi.fn(),
        saveArticleAnnotationColor: vi.fn(),
        saveArticleAnnotation: vi.fn(),
        saveArticleAnnotationDistillation: vi.fn(),
        saveArticleComment: vi.fn(),
        saveArticleReaderChatState: vi.fn(),
        saveArticleReadingProgress: vi.fn(),
        updateArticleEbookFormat: vi.fn(),
        updateArticleMetadata: vi.fn(),
        updateArticleTranslationSegment: vi.fn(),
        ...persistenceOverrides,
      },
      providerRepository: { hydrateProviderApiKey: vi.fn() },
    }),
    logError: vi.fn(),
    logInfo: vi.fn(),
    sendArticlePatched: vi.fn(),
    ...contextOverrides,
  };
}
