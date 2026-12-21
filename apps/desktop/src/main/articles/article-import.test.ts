import type { ArticleRecord } from '@yomitomo/shared';
import { afterEach, describe, expect, it, vi } from 'vitest';

const workerMocks = vi.hoisted(() => {
  type Handler = (...args: unknown[]) => void;

  class MockWorker {
    static nextMessage: unknown;
    static nextMessages: unknown[] = [];
    static delayMessage = false;

    readonly handlers = new Map<string, Handler[]>();
    readonly url: URL;
    readonly workerData: unknown;
    terminated = false;

    constructor(url: URL, options: { workerData?: unknown }) {
      this.url = url;
      this.workerData = options.workerData;
      instances.push(this);

      const message =
        MockWorker.nextMessages.length > 0
          ? MockWorker.nextMessages.shift()
          : MockWorker.nextMessage;
      if (message !== undefined && !MockWorker.delayMessage) {
        queueMicrotask(() => this.emit('message', message));
      }
    }

    once(event: string, handler: Handler) {
      this.handlers.set(event, [...(this.handlers.get(event) || []), handler]);
      return this;
    }

    emit(event: string, ...args: unknown[]) {
      const handlers = this.handlers.get(event) || [];
      this.handlers.delete(event);
      handlers.forEach((handler) => handler(...args));
    }

    async terminate() {
      this.terminated = true;
    }
  }

  const instances: MockWorker[] = [];

  return { instances, MockWorker };
});

vi.mock('node:worker_threads', () => ({
  Worker: workerMocks.MockWorker,
}));

vi.mock('electron', () => ({
  app: {
    getLocale: () => 'zh-CN',
  },
  session: {
    fromPartition: vi.fn((partition: string) => {
      let existing = browserWindowMocks.sessions.get(partition);
      if (!existing) {
        existing = {
          clearCache: vi.fn().mockResolvedValue(undefined),
          clearStorageData: vi.fn().mockResolvedValue(undefined),
          setPermissionCheckHandler: vi.fn(),
          setPermissionRequestHandler: vi.fn(),
          webRequest: {
            onBeforeRequest: vi.fn(),
          },
        };
        browserWindowMocks.sessions.set(partition, existing);
      }
      return existing;
    }),
  },
  BrowserWindow: class MockBrowserWindow {
    readonly webContents: {
      executeJavaScript: ReturnType<typeof vi.fn>;
      executeJavaScriptInIsolatedWorld: ReturnType<typeof vi.fn>;
      isDestroyed: () => boolean;
      off: ReturnType<typeof vi.fn>;
      on: ReturnType<typeof vi.fn>;
      session: {
        clearCache: ReturnType<typeof vi.fn>;
        clearStorageData: ReturnType<typeof vi.fn>;
        setPermissionCheckHandler: ReturnType<typeof vi.fn>;
        setPermissionRequestHandler: ReturnType<typeof vi.fn>;
        webRequest: {
          onBeforeRequest: ReturnType<typeof vi.fn>;
        };
      };
      setWindowOpenHandler: ReturnType<typeof vi.fn>;
    };
    readonly options: {
      show?: boolean;
      webPreferences?: {
        contextIsolation?: boolean;
        nodeIntegration?: boolean;
        partition?: string;
        sandbox?: boolean;
      };
    };

    readonly handlers = new Map<string, Array<(...args: unknown[]) => void>>();
    destroyed = false;

    constructor(options: {
      show?: boolean;
      webPreferences?: {
        contextIsolation?: boolean;
        nodeIntegration?: boolean;
        partition?: string;
        sandbox?: boolean;
      };
    }) {
      this.options = options;
      const partition = options.webPreferences?.partition || 'default';
      let sharedSession = browserWindowMocks.sessions.get(partition);
      if (!sharedSession) {
        sharedSession = {
          clearCache: vi.fn().mockResolvedValue(undefined),
          clearStorageData: vi.fn().mockResolvedValue(undefined),
          setPermissionCheckHandler: vi.fn(),
          setPermissionRequestHandler: vi.fn(),
          webRequest: {
            onBeforeRequest: vi.fn(),
          },
        };
        browserWindowMocks.sessions.set(partition, sharedSession);
      }
      this.webContents = {
        executeJavaScript: vi.fn().mockImplementation(() =>
          Promise.resolve(
            browserWindowMocks.nextRenderedPage || {
              html: '<html><body>正文</body></html>',
              htmlByteLength: 32,
              text: '正文',
              title: 'Article',
              url: 'https://example.com/post',
            },
          ),
        ),
        executeJavaScriptInIsolatedWorld: vi.fn().mockImplementation(
          () =>
            new Promise((resolve) => {
              browserWindowMocks.captureResolvers.push(resolve);
            }),
        ),
        isDestroyed: () => this.destroyed,
        off: vi.fn(),
        on: vi.fn(),
        session: sharedSession,
        setWindowOpenHandler: vi.fn(),
      };
      browserWindowMocks.instances.push(this);
    }

    once(event: string, handler: (...args: unknown[]) => void) {
      this.handlers.set(event, [...(this.handlers.get(event) || []), handler]);
      return this;
    }

    removeListener(event: string, handler: (...args: unknown[]) => void) {
      const existing = this.handlers.get(event) || [];
      this.handlers.set(
        event,
        existing.filter((item) => item !== handler),
      );
      return this;
    }

    emit(event: string, ...args: unknown[]) {
      const handlers = this.handlers.get(event) || [];
      this.handlers.delete(event);
      handlers.forEach((handler) => handler(...args));
    }

    async loadURL() {
      if (browserWindowMocks.loadUrlDelayMs > 0) {
        await new Promise((resolve) => setTimeout(resolve, browserWindowMocks.loadUrlDelayMs));
      }
      return undefined;
    }

    isDestroyed() {
      return this.destroyed;
    }

    close() {
      this.destroyed = true;
      this.emit('closed');
    }

    destroy() {
      this.destroyed = true;
    }
  },
}));

const browserWindowMocks = vi.hoisted(() => ({
  captureResolvers: [] as Array<(value: unknown) => void>,
  instances: [] as Array<{
    close: () => void;
    destroyed: boolean;
    options: {
      show?: boolean;
      webPreferences?: {
        contextIsolation?: boolean;
        nodeIntegration?: boolean;
        partition?: string;
        sandbox?: boolean;
      };
    };
    webContents: {
      executeJavaScript: ReturnType<typeof vi.fn>;
      executeJavaScriptInIsolatedWorld: ReturnType<typeof vi.fn>;
      isDestroyed: () => boolean;
      off: ReturnType<typeof vi.fn>;
      on: ReturnType<typeof vi.fn>;
      session: {
        clearCache: ReturnType<typeof vi.fn>;
        clearStorageData: ReturnType<typeof vi.fn>;
        setPermissionCheckHandler: ReturnType<typeof vi.fn>;
        setPermissionRequestHandler: ReturnType<typeof vi.fn>;
        webRequest: {
          onBeforeRequest: ReturnType<typeof vi.fn>;
        };
      };
      setWindowOpenHandler: ReturnType<typeof vi.fn>;
    };
  }>,
  loadUrlDelayMs: 0,
  nextRenderedPage: undefined as
    | {
        html: string;
        htmlByteLength?: number;
        text: string;
        title: string;
        url: string;
      }
    | undefined,
  sessions: new Map<
    string,
    {
      clearCache: ReturnType<typeof vi.fn>;
      clearStorageData: ReturnType<typeof vi.fn>;
      setPermissionCheckHandler: ReturnType<typeof vi.fn>;
      setPermissionRequestHandler: ReturnType<typeof vi.fn>;
      webRequest: {
        onBeforeRequest: ReturnType<typeof vi.fn>;
      };
    }
  >(),
}));

import {
  articleRecordFromUrl,
  cancelAllArticleImports,
  cancelArticleImport,
  clearArticleImportBrowserSession,
  MAX_ARTICLE_IMPORT_HTML_BYTES,
} from './article-import';

describe('article import', () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    workerMocks.instances.length = 0;
    browserWindowMocks.captureResolvers.length = 0;
    browserWindowMocks.instances.length = 0;
    browserWindowMocks.sessions.clear();
    browserWindowMocks.loadUrlDelayMs = 0;
    browserWindowMocks.nextRenderedPage = undefined;
    workerMocks.MockWorker.nextMessage = undefined;
    workerMocks.MockWorker.nextMessages = [];
    workerMocks.MockWorker.delayMessage = false;
  });

  it('follows redirects', async () => {
    const article = articleRecord();
    workerMocks.MockWorker.nextMessage = { ok: true, article };
    const fetchMock = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(
        new Response('', {
          headers: { location: '/final' },
          status: 302,
        }),
      )
      .mockResolvedValueOnce(new Response('<html><body>正文</body></html>'));

    await expect(articleRecordFromUrl('https://example.com/post')).resolves.toEqual(article);

    expect(fetchMock).toHaveBeenNthCalledWith(
      1,
      'https://example.com/post',
      expect.objectContaining({ redirect: 'manual' }),
    );
    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      'https://example.com/final',
      expect.objectContaining({ redirect: 'manual' }),
    );
    expect(workerMocks.instances[0].workerData).toMatchObject({
      url: 'https://example.com/final',
    });
  });

  it('rejects non-html response content types before worker parsing', async () => {
    const article = articleRecord();
    workerMocks.MockWorker.nextMessage = { ok: true, article };
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response('%PDF-1.7 binary', {
        headers: { 'content-type': 'application/pdf' },
      }),
    );

    await expect(articleRecordFromUrl('https://example.com/file.pdf')).rejects.toThrow(
      'ARTICLE_IMPORT_UNSUPPORTED_CONTENT_TYPE',
    );

    expect(workerMocks.instances).toHaveLength(0);
  });

  it('cancels streaming response reads when the body exceeds the import limit', async () => {
    const cancel = vi.fn();
    const stream = new ReadableStream<Uint8Array>({
      pull(controller) {
        controller.enqueue(new Uint8Array(MAX_ARTICLE_IMPORT_HTML_BYTES + 1));
      },
      cancel,
    });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(stream, {
        headers: { 'content-type': 'text/html' },
      }),
    );

    await expect(articleRecordFromUrl('https://example.com/stream')).rejects.toThrow(
      'ARTICLE_IMPORT_RESPONSE_TOO_LARGE',
    );

    expect(cancel).toHaveBeenCalled();
    expect(workerMocks.instances).toHaveLength(0);
  });

  it('allows missing or inaccurate content types when the limited body is html', async () => {
    const article = articleRecord();
    workerMocks.MockWorker.nextMessage = { ok: true, article };
    vi.spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(new Response('<html><body>正文</body></html>'))
      .mockResolvedValueOnce(
        new Response('<!doctype html><html><body>正文</body></html>', {
          headers: { 'content-type': 'text/plain' },
        }),
      );

    await expect(articleRecordFromUrl('https://example.com/missing-type')).resolves.toEqual(
      article,
    );
    await expect(articleRecordFromUrl('https://example.com/plain-type')).resolves.toEqual(article);

    expect(workerMocks.instances).toHaveLength(2);
  });

  it('cancels an active worker import and cleans up the task', async () => {
    workerMocks.MockWorker.delayMessage = true;
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response('<html><body>正文</body></html>'));

    const pending = articleRecordFromUrl('https://example.com/post', {
      requestId: 'import-cancel',
    });
    await vi.waitFor(() => expect(workerMocks.instances).toHaveLength(1));

    expect(cancelArticleImport('import-cancel')).toBe(true);
    await expect(pending).rejects.toThrow('ARTICLE_IMPORT_CANCELED');
    expect(workerMocks.instances[0].terminated).toBe(true);
    expect(cancelArticleImport('import-cancel')).toBe(false);
  });

  it('loads challenge pages in an isolated temporary browser session', async () => {
    const article = articleRecord();
    workerMocks.MockWorker.nextMessage = { ok: true, article };
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response('<html>cf-browser-verification</html>'),
    );

    await expect(articleRecordFromUrl('https://example.com/post')).resolves.toEqual(article);

    expect(browserWindowMocks.instances).toHaveLength(1);
    const browserWindow = browserWindowMocks.instances[0];
    const partition = browserWindow.options.webPreferences?.partition;
    expect(partition).toMatch(/^yomitomo-import-/);
    expect(partition?.startsWith('persist:')).toBe(false);
    expect(browserWindow.options.webPreferences?.sandbox).toBe(true);
    expect(browserWindow.destroyed).toBe(true);
    expect(browserWindow.webContents.session.clearStorageData).toHaveBeenCalledOnce();
    expect(browserWindow.webContents.session.clearCache).toHaveBeenCalledOnce();
    expect(console.info).toHaveBeenCalledWith(
      '[article-import] rendered import session',
      expect.objectContaining({
        host: 'example.com',
        persistent: false,
      }),
    );
  });

  it('denies page permissions and new windows in the rendered import window', async () => {
    workerMocks.MockWorker.nextMessage = { ok: true, article: articleRecord() };
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response('<html>cf-browser-verification</html>'),
    );

    await articleRecordFromUrl('https://example.com/post');

    const { webContents } = browserWindowMocks.instances[0];
    const requestPermission = webContents.session.setPermissionRequestHandler.mock.calls[0][0];
    const callback = vi.fn();
    requestPermission(webContents, 'notifications', callback, {});
    expect(callback).toHaveBeenCalledWith(false);
    const checkPermission = webContents.session.setPermissionCheckHandler.mock.calls[0][0];
    expect(checkPermission(webContents, 'geolocation', 'https://example.com', {})).toBe(false);
    const openWindow = webContents.setWindowOpenHandler.mock.calls[0][0];
    expect(openWindow({ url: 'https://example.com/popup' })).toEqual({ action: 'deny' });
  });

  it('blocks non-http(s) and loopback/private/link-local navigations, redirects, and requests', async () => {
    workerMocks.MockWorker.nextMessage = { ok: true, article: articleRecord() };
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response('<html>cf-browser-verification</html>'),
    );

    await articleRecordFromUrl('https://example.com/post');

    const { webContents } = browserWindowMocks.instances[0];
    const willNavigate = webContents.on.mock.calls.find(
      ([event]) => event === 'will-navigate',
    )?.[1];
    const willRedirect = webContents.on.mock.calls.find(
      ([event]) => event === 'will-redirect',
    )?.[1];
    const onBeforeRequest = webContents.session.webRequest.onBeforeRequest.mock.calls[0]?.[0];

    expect(willNavigate).toBeTypeOf('function');
    expect(willRedirect).toBeTypeOf('function');
    expect(onBeforeRequest).toBeTypeOf('function');

    const blockedUrls = [
      'file:///etc/passwd',
      'javascript:alert(1)',
      'data:text/html,<h1>hi</h1>',
      'ftp://example.com/file',
      'yomitomo://open',
      'http://127.0.0.1:8080/secret',
      'http://[::1]:8080/secret',
      'http://[::ffff:127.0.0.1]/secret',
      'http://localhost:3000/admin',
      'http://sub.localhost/admin',
      'http://localhost./admin',
      'http://169.254.169.254/latest/meta-data/',
      'http://0.0.0.0/',
      'http://[::]/',
      'http://[fc00::1]/',
      'http://[fe80::1]/',
      'http://10.0.0.1/internal',
      'http://172.16.0.1/internal',
      'http://192.168.1.1/internal',
      'http://2130706433/secret',
      'http://0x7f000001/secret',
    ];

    for (const targetUrl of blockedUrls) {
      const navEvent = { preventDefault: vi.fn(), url: targetUrl };
      willNavigate(navEvent, targetUrl);
      expect(navEvent.preventDefault, `will-navigate should block ${targetUrl}`).toHaveBeenCalled();

      const redirectEvent = { preventDefault: vi.fn(), url: targetUrl };
      willRedirect(redirectEvent, targetUrl);
      expect(
        redirectEvent.preventDefault,
        `will-redirect should block ${targetUrl}`,
      ).toHaveBeenCalled();

      const decision = await new Promise<{ cancel?: boolean }>((resolve) =>
        onBeforeRequest({ url: targetUrl }, resolve),
      );
      expect(decision, `onBeforeRequest should cancel ${targetUrl}`).toEqual({ cancel: true });
    }

    const allowedUrls = [
      'https://example.com/next',
      'https://cdn.example.net/script.js',
      'http://93.184.216.34/public',
    ];

    for (const targetUrl of allowedUrls) {
      const navEvent = { preventDefault: vi.fn(), url: targetUrl };
      willNavigate(navEvent, targetUrl);
      expect(
        navEvent.preventDefault,
        `will-navigate should allow ${targetUrl}`,
      ).not.toHaveBeenCalled();

      const redirectEvent = { preventDefault: vi.fn(), url: targetUrl };
      willRedirect(redirectEvent, targetUrl);
      expect(
        redirectEvent.preventDefault,
        `will-redirect should allow ${targetUrl}`,
      ).not.toHaveBeenCalled();

      const decision = await new Promise<{ cancel?: boolean }>((resolve) =>
        onBeforeRequest({ url: targetUrl }, resolve),
      );
      expect(decision, `onBeforeRequest should allow ${targetUrl}`).toEqual({ cancel: false });
    }

    const blankDecision = await new Promise<{ cancel?: boolean }>((resolve) =>
      onBeforeRequest({ url: 'about:blank' }, resolve),
    );
    expect(blankDecision).toEqual({ cancel: false });

    const dataImageDecision = await new Promise<{ cancel?: boolean }>((resolve) =>
      onBeforeRequest({ resourceType: 'image', url: 'data:image/png;base64,AA==' }, resolve),
    );
    expect(dataImageDecision).toEqual({ cancel: false });

    const dataFrameDecision = await new Promise<{ cancel?: boolean }>((resolve) =>
      onBeforeRequest({ resourceType: 'mainFrame', url: 'data:text/html,<h1>hi</h1>' }, resolve),
    );
    expect(dataFrameDecision).toEqual({ cancel: true });

    expect(webContents.session.webRequest.onBeforeRequest).toHaveBeenLastCalledWith(null);
  });

  it('rejects rendered import before opening a window when initial target is loopback or private', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response('', { status: 403 }));

    await expect(articleRecordFromUrl('http://127.0.0.1:8080/private')).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_REQUEST_FAILED',
    });
    expect(browserWindowMocks.instances).toHaveLength(0);
    expect(workerMocks.instances).toHaveLength(0);
  });

  it('rejects rendered import when the final rendered page URL is a disallowed target', async () => {
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response('<html>cf-browser-verification</html>'),
    );
    browserWindowMocks.nextRenderedPage = {
      html: '<html><body>INTERNAL_SECRET</body></html>',
      htmlByteLength: 41,
      text: 'INTERNAL_SECRET',
      title: 'Internal',
      url: 'http://127.0.0.1:9000/secret',
    };

    await expect(articleRecordFromUrl('https://example.com/post')).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_REQUEST_FAILED',
    });
    expect(workerMocks.instances).toHaveLength(0);
  });

  it('gives browser fallback its own timeout budget after a slow direct response', async () => {
    vi.useFakeTimers();
    const article = articleRecord();
    workerMocks.MockWorker.nextMessage = { ok: true, article };
    browserWindowMocks.loadUrlDelayMs = 12_000;
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    vi.spyOn(globalThis, 'fetch').mockImplementation(
      (_input, init) =>
        new Promise<Response>((resolve, reject) => {
          const timer = setTimeout(
            () => resolve(new Response('<html>cf-browser-verification</html>')),
            10_000,
          );
          init?.signal?.addEventListener(
            'abort',
            () => {
              clearTimeout(timer);
              reject(Object.assign(new Error('Aborted'), { name: 'AbortError' }));
            },
            { once: true },
          );
        }),
    );

    const pending = articleRecordFromUrl('https://example.com/slow-challenge');
    await vi.advanceTimersByTimeAsync(10_000);
    await vi.advanceTimersByTimeAsync(14_000);

    await expect(pending).resolves.toEqual(article);
    expect(browserWindowMocks.instances).toHaveLength(1);
  });

  it('terminates a stalled extraction worker after the worker timeout', async () => {
    vi.useFakeTimers();
    workerMocks.MockWorker.delayMessage = true;
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(new Response('<html><body>正文</body></html>'));

    const pending = articleRecordFromUrl('https://example.com/stalled-worker');
    const assertion = expect(pending).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_TIMEOUT',
    });
    await vi.advanceTimersByTimeAsync(60_000);

    await assertion;
    expect(workerMocks.instances).toHaveLength(1);
    expect(workerMocks.instances[0].terminated).toBe(true);
  });

  it('falls back once to rendered import for 200 OK empty SPA shells', async () => {
    vi.useFakeTimers();
    const emptyShellArticle = { ...articleRecord(), contentHtml: '' };
    const renderedArticle = {
      ...articleRecord(),
      contentHtml: '<article><p>Rendered SPA article content.</p></article>',
    };
    workerMocks.MockWorker.nextMessages = [
      { ok: true, article: emptyShellArticle },
      { ok: true, article: renderedArticle },
    ];
    browserWindowMocks.nextRenderedPage = {
      html: '<html><body><div id="root"></div><script src="/app.js"></script><article><p>Rendered SPA article content.</p></article></body></html>',
      htmlByteLength: 106,
      text: 'Rendered SPA article content.',
      title: 'SPA Article',
      url: 'https://example.com/spa',
    };
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        '<!doctype html><html><body><div id="root"></div><script type="module" src="/assets/app.js"></script></body></html>',
        { headers: { 'content-type': 'text/html' } },
      ),
    );

    const pending = articleRecordFromUrl('https://example.com/spa');
    await vi.advanceTimersByTimeAsync(20_000);
    await expect(pending).resolves.toEqual(renderedArticle);
    expect(browserWindowMocks.instances).toHaveLength(1);
    expect(workerMocks.instances).toHaveLength(2);
  });

  it('rejects a rendered article containing only empty markup', async () => {
    vi.useFakeTimers();
    workerMocks.MockWorker.nextMessage = {
      ok: true,
      article: { ...articleRecord(), contentHtml: '<article></article>' },
    };
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response('<html>cf-browser-verification</html>'),
    );
    const assertion = expect(
      articleRecordFromUrl('https://example.com/empty'),
    ).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_RENDER_EMPTY',
    });
    await vi.advanceTimersByTimeAsync(2_000);
    await assertion;
  });

  it('does not trigger rendered fallback for short static articles without a SPA shell', async () => {
    const shortArticle = { ...articleRecord(), contentHtml: '<p>简短静态文章。</p>' };
    workerMocks.MockWorker.nextMessage = { ok: true, article: shortArticle };
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        '<html><body><p>简短静态文章。</p><script src="/analytics.js"></script></body></html>',
        {
          headers: { 'content-type': 'text/html' },
        },
      ),
    );

    await expect(articleRecordFromUrl('https://example.com/short')).resolves.toEqual(shortArticle);
    expect(browserWindowMocks.instances).toHaveLength(0);
    expect(workerMocks.instances).toHaveLength(1);
  });

  it('waits for explicit user capture in a visible persistent browser window and skips storage cleanup', async () => {
    vi.useFakeTimers();
    const article = articleRecord();
    workerMocks.MockWorker.nextMessage = { ok: true, article };
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    const fetchSpy = vi.spyOn(globalThis, 'fetch');

    const pending = articleRecordFromUrl('https://example.com/paywalled', {
      interactive: true,
    });
    await vi.waitFor(() => expect(browserWindowMocks.captureResolvers).toHaveLength(1));

    await vi.advanceTimersByTimeAsync(5_000);
    expect(workerMocks.instances).toHaveLength(0);
    expect(browserWindowMocks.instances[0].destroyed).toBe(false);

    browserWindowMocks.captureResolvers[0]({
      action: 'capture',
      html: '<html><body>Member article content</body></html>',
      htmlByteLength: 48,
      text: 'Member article content',
      title: 'Article',
      url: 'https://example.com/paywalled',
    });

    await expect(pending).resolves.toEqual(article);
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(browserWindowMocks.instances).toHaveLength(1);
    const browserWindow = browserWindowMocks.instances[0];
    expect(browserWindow.options.show).toBe(true);
    expect(browserWindow.options.webPreferences).toEqual({
      contextIsolation: true,
      nodeIntegration: false,
      partition: 'persist:yomitomo-article-import',
      sandbox: true,
    });
    expect(browserWindow.webContents.session.setPermissionRequestHandler).toHaveBeenCalledOnce();
    expect(browserWindow.webContents.session.setPermissionCheckHandler).toHaveBeenCalledOnce();
    expect(browserWindow.webContents.setWindowOpenHandler).toHaveBeenCalledOnce();
    expect(browserWindow.webContents.session.clearStorageData).not.toHaveBeenCalled();
    expect(browserWindow.webContents.session.clearCache).not.toHaveBeenCalled();
    expect(browserWindow.destroyed).toBe(true);
    expect(console.info).toHaveBeenCalledWith(
      '[article-import] rendered import session',
      expect.objectContaining({
        host: 'example.com',
        persistent: true,
      }),
    );
  });

  it('rejects interactive capture if user triggers capture while still on a WeChat verification page', async () => {
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    const pending = articleRecordFromUrl('https://mp.weixin.qq.com/s/test', {
      interactive: true,
    });
    await vi.waitFor(() => expect(browserWindowMocks.captureResolvers).toHaveLength(1));

    browserWindowMocks.captureResolvers[0]({
      action: 'capture',
      html: '<html><body><div id="js_verify">当前环境异常，完成验证后即可继续访问</div></body></html>',
      htmlByteLength: 88,
      text: '当前环境异常，完成验证后即可继续访问',
      title: '验证',
      url: 'https://mp.weixin.qq.com/s/test',
    });

    await expect(pending).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_CHALLENGE_BLOCKED',
    });
    expect(workerMocks.instances).toHaveLength(0);
  });

  it('treats closing the interactive capture window before capture as canceled', async () => {
    vi.useFakeTimers();
    vi.spyOn(console, 'info').mockImplementation(() => undefined);

    const pending = articleRecordFromUrl('https://example.com/challenge', {
      interactive: true,
    });
    const assertion = expect(pending).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_CANCELED',
    });

    await vi.waitFor(() => expect(browserWindowMocks.captureResolvers).toHaveLength(1));
    await vi.advanceTimersByTimeAsync(1_600);
    browserWindowMocks.instances[0].close();

    await assertion;
    expect(
      browserWindowMocks.instances[0].webContents.session.clearStorageData,
    ).not.toHaveBeenCalled();
    expect(browserWindowMocks.instances[0].webContents.session.clearCache).not.toHaveBeenCalled();
    expect(workerMocks.instances).toHaveLength(0);
  });

  it('cancels active interactive imports on cancelAllArticleImports and clears persistent session on request', async () => {
    vi.spyOn(console, 'info').mockImplementation(() => undefined);

    const pending = articleRecordFromUrl('https://example.com/member', {
      interactive: true,
    });
    const assertion = expect(pending).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_CANCELED',
    });
    await vi.waitFor(() => expect(browserWindowMocks.captureResolvers).toHaveLength(1));

    cancelAllArticleImports();

    await assertion;
    expect(browserWindowMocks.instances[0].destroyed).toBe(true);

    await clearArticleImportBrowserSession();
    const persistentSession = browserWindowMocks.sessions.get('persist:yomitomo-article-import');
    expect(persistentSession?.clearStorageData).toHaveBeenCalledOnce();
    expect(persistentSession?.clearCache).toHaveBeenCalledOnce();
  });

  it('keeps onBeforeRequest guard installed on the persistent session while another interactive capture is open', async () => {
    vi.spyOn(console, 'info').mockImplementation(() => undefined);

    const first = articleRecordFromUrl('https://example.com/first', {
      interactive: true,
      requestId: 'interactive-1',
    });
    const second = articleRecordFromUrl('https://example.com/second', {
      interactive: true,
      requestId: 'interactive-2',
    });
    const firstAssertion = expect(first).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_CANCELED',
    });
    const secondAssertion = expect(second).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_CANCELED',
    });
    await vi.waitFor(() => expect(browserWindowMocks.captureResolvers).toHaveLength(2));

    const persistentSession = browserWindowMocks.sessions.get('persist:yomitomo-article-import')!;
    browserWindowMocks.instances[0].close();
    await firstAssertion;
    expect(persistentSession.webRequest.onBeforeRequest).not.toHaveBeenLastCalledWith(null);

    browserWindowMocks.instances[1].close();
    await secondAssertion;
    expect(persistentSession.webRequest.onBeforeRequest).toHaveBeenLastCalledWith(null);
  });
});

function articleRecord(): ArticleRecord {
  return {
    id: 'article-1',
    url: 'https://example.com/post',
    canonicalUrl: 'https://example.com/post',
    sourceType: 'web',
    title: 'Article',
    contentHtml: '<p>正文</p>',
    contentHash: 'hash-1',
    annotations: [],
    createdAt: '2026-06-02T00:00:00.000Z',
    updatedAt: '2026-06-02T00:00:00.000Z',
  };
}
