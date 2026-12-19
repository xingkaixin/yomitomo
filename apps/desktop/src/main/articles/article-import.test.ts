import type { ArticleRecord } from '@yomitomo/shared';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const dnsMocks = vi.hoisted(() => ({
  lookup: vi.fn(),
}));

const undiciMocks = vi.hoisted(() => ({
  fetch: vi.fn(),
}));

vi.mock('node:dns/promises', () => ({
  lookup: dnsMocks.lookup,
}));

vi.mock('undici', async (importOriginal) => {
  const actual = await importOriginal<typeof import('undici')>();
  return {
    ...actual,
    fetch: undiciMocks.fetch,
  };
});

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
  BrowserWindow: class MockBrowserWindow {
    readonly webContents = {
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
      on: vi.fn(),
      session: {
        clearCache: vi.fn().mockResolvedValue(undefined),
        clearStorageData: vi.fn().mockResolvedValue(undefined),
        setPermissionCheckHandler: vi.fn(),
        setPermissionRequestHandler: vi.fn(),
        webRequest: {
          onBeforeRequest: vi.fn(),
        },
      },
      setWindowOpenHandler: vi.fn(),
    };
    readonly options: {
      webPreferences?: {
        partition?: string;
        sandbox?: boolean;
      };
    };

    destroyed = false;

    constructor(options: {
      webPreferences?: {
        partition?: string;
        sandbox?: boolean;
      };
    }) {
      this.options = options;
      browserWindowMocks.instances.push(this);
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

    destroy() {
      this.destroyed = true;
    }
  },
}));

const browserWindowMocks = vi.hoisted(() => ({
  instances: [] as Array<{
    destroyed: boolean;
    options: {
      webPreferences?: {
        partition?: string;
        sandbox?: boolean;
      };
    };
    webContents: {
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
}));

import { Agent } from 'undici';
import {
  articleRecordFromUrl,
  cancelArticleImport,
  MAX_ARTICLE_IMPORT_HTML_BYTES,
} from './article-import';

describe('article import', () => {
  beforeEach(() => {
    dnsMocks.lookup.mockResolvedValue([{ address: '93.184.216.34', family: 4 }]);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    dnsMocks.lookup.mockReset();
    undiciMocks.fetch.mockReset();
    workerMocks.instances.length = 0;
    browserWindowMocks.instances.length = 0;
    browserWindowMocks.loadUrlDelayMs = 0;
    browserWindowMocks.nextRenderedPage = undefined;
    workerMocks.MockWorker.nextMessage = undefined;
    workerMocks.MockWorker.nextMessages = [];
    workerMocks.MockWorker.delayMessage = false;
  });

  it('follows redirects', async () => {
    const article = articleRecord();
    workerMocks.MockWorker.nextMessage = { ok: true, article };
    const fetchMock = undiciMocks.fetch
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
      expect.objectContaining({ dispatcher: expect.any(Agent), redirect: 'manual' }),
    );
    expect(fetchMock).toHaveBeenNthCalledWith(
      2,
      'https://example.com/final',
      expect.objectContaining({ dispatcher: expect.any(Agent), redirect: 'manual' }),
    );
    expect(workerMocks.instances[0].workerData).toMatchObject({
      url: 'https://example.com/final',
    });
  });

  it('rejects non-html response content types before worker parsing', async () => {
    const article = articleRecord();
    workerMocks.MockWorker.nextMessage = { ok: true, article };
    undiciMocks.fetch.mockResolvedValue(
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
    undiciMocks.fetch.mockResolvedValue(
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
    undiciMocks.fetch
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
    undiciMocks.fetch.mockResolvedValue(new Response('<html><body>正文</body></html>'));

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
    undiciMocks.fetch.mockResolvedValue(new Response('<html>cf-browser-verification</html>'));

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
    undiciMocks.fetch.mockResolvedValue(new Response('<html>cf-browser-verification</html>'));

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

  it('gives browser fallback its own timeout budget after a slow direct response', async () => {
    vi.useFakeTimers();
    const article = articleRecord();
    workerMocks.MockWorker.nextMessage = { ok: true, article };
    browserWindowMocks.loadUrlDelayMs = 12_000;
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    undiciMocks.fetch.mockImplementation(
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
    undiciMocks.fetch.mockResolvedValue(new Response('<html><body>正文</body></html>'));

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
    undiciMocks.fetch.mockResolvedValue(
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
    undiciMocks.fetch.mockResolvedValue(new Response('<html>cf-browser-verification</html>'));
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
    undiciMocks.fetch.mockResolvedValue(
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

  it('rejects loopback, private IP, non-HTTP(S) redirect, and loopback DNS targets', async () => {
    for (const url of [
      'http://127.0.0.1:8080/internal',
      'http://localhost/admin',
      'http://[::1]/secret',
      'http://169.254.169.254/latest/meta-data/',
    ]) {
      await expect(articleRecordFromUrl(url)).rejects.toMatchObject({
        importCode: 'ARTICLE_IMPORT_BLOCKED_HOST',
      });
    }
    expect(undiciMocks.fetch).not.toHaveBeenCalled();

    undiciMocks.fetch.mockResolvedValueOnce(
      new Response('', {
        headers: { location: 'http://127.0.0.1/private' },
        status: 302,
      }),
    );
    await expect(
      articleRecordFromUrl('https://example.com/redirect-private'),
    ).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_BLOCKED_HOST',
    });
    expect(undiciMocks.fetch).toHaveBeenCalledTimes(1);

    undiciMocks.fetch.mockResolvedValueOnce(
      new Response('', {
        headers: { location: 'file:///etc/passwd' },
        status: 302,
      }),
    );
    await expect(articleRecordFromUrl('https://example.com/redirect-file')).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL',
    });
    expect(undiciMocks.fetch).toHaveBeenCalledTimes(2);

    dnsMocks.lookup.mockResolvedValueOnce([{ address: '127.0.0.1', family: 4 }]);
    await expect(articleRecordFromUrl('https://rebind.example/post')).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_BLOCKED_HOST',
    });
    expect(undiciMocks.fetch).toHaveBeenCalledTimes(2);
  });

  it('blocks private and non-HTTP(S) subrequests and navigations in the rendered import session', async () => {
    vi.useFakeTimers();
    workerMocks.MockWorker.nextMessage = { ok: true, article: articleRecord() };
    vi.spyOn(console, 'info').mockImplementation(() => undefined);
    undiciMocks.fetch.mockResolvedValue(new Response('<html>cf-browser-verification</html>'));

    const pending = articleRecordFromUrl('https://example.com/post');
    await vi.advanceTimersByTimeAsync(2_000);
    await pending;

    const { webContents } = browserWindowMocks.instances[0];
    const onBeforeRequest = webContents.session.webRequest.onBeforeRequest.mock.calls[0][0];

    const checkRequest = (url: string) =>
      new Promise<{ cancel?: boolean }>((resolve) => {
        onBeforeRequest({ resourceType: 'xhr', url }, resolve);
      });

    await expect(checkRequest('https://example.com/app.js')).resolves.toEqual({ cancel: false });
    await expect(checkRequest('http://127.0.0.1/secret')).resolves.toEqual({ cancel: true });
    await expect(checkRequest('file:///etc/passwd')).resolves.toEqual({ cancel: true });
    dnsMocks.lookup.mockResolvedValueOnce([{ address: '127.0.0.1', family: 4 }]);
    await expect(checkRequest('https://rebind.example/data')).resolves.toEqual({ cancel: true });

    const willNavigate = webContents.on.mock.calls.find((call) => call[0] === 'will-navigate')?.[1];
    const willRedirect = webContents.on.mock.calls.find((call) => call[0] === 'will-redirect')?.[1];
    expect(willNavigate).toBeTypeOf('function');
    expect(willRedirect).toBeTypeOf('function');

    const navEvent = { preventDefault: vi.fn() };
    willNavigate(navEvent, 'http://127.0.0.1/internal');
    expect(navEvent.preventDefault).toHaveBeenCalledOnce();

    const redirectEvent = { preventDefault: vi.fn() };
    willRedirect(redirectEvent, 'file:///etc/passwd');
    expect(redirectEvent.preventDefault).toHaveBeenCalledOnce();

    const publicNavEvent = { preventDefault: vi.fn() };
    willNavigate(publicNavEvent, 'https://example.com/next');
    expect(publicNavEvent.preventDefault).not.toHaveBeenCalled();

    expect(webContents.session.webRequest.onBeforeRequest).toHaveBeenLastCalledWith(null);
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
