import { basename, dirname } from 'node:path';
import { randomUUID } from 'node:crypto';
import { fileURLToPath } from 'node:url';
import { Worker } from 'node:worker_threads';
import {
  app,
  BrowserWindow,
  session,
  type BrowserWindowConstructorOptions,
  type Session,
  type WebContents,
} from 'electron';
import type { ArticleRecord } from '@yomitomo/shared';
import { isRecord, recordField, stringField } from '@yomitomo/shared';
import { Effect } from 'effect';
import {
  isSourceImportError,
  isSourceImportErrorCode,
  SourceImportError,
  type SourceImportErrorCode,
} from '../../ipc/article-import-boundary';
import {
  isArticleImportRedirectStatus,
  readArticleImportResponseBytes,
} from './article-import-response';
import {
  isAllowedRenderedImportSubresourceUrl,
  isAllowedRenderedImportUrl,
} from './article-import-url-guard';
import { withTimeoutAbortSignalEffect } from '../effect-abort-signal';

const IMPORT_TIMEOUT_MS = 15_000;
export const MAX_ARTICLE_IMPORT_HTML_BYTES = 5_000_000;
const RENDERED_IMPORT_TIMEOUT_MS = 20_000;
const INTERACTIVE_IMPORT_TIMEOUT_MS = 120_000;
const RENDERED_IMPORT_SETTLE_MS = 1_500;
// 不能以 yomitomo-import 开头：缓存清理会删除那个前缀下的临时 partition。
const PERSISTENT_ARTICLE_IMPORT_PARTITION = 'persist:yomitomo-article-import';
// 抓取工具条跑在独立的 isolated world 里，目标网页脚本无法访问其回调或触发伪造抓取。
const INTERACTIVE_CAPTURE_WORLD_ID = 1038;
const INTERACTIVE_CAPTURE_BAR_ID = 'yomitomo-import-capture-bar';
const WORKER_IMPORT_TIMEOUT_MS = 60_000;
const SPA_FALLBACK_MAX_TEXT_CHARS = 120;
const MAX_ARTICLE_IMPORT_REDIRECTS = 5;
const WECHAT_MOBILE_USER_AGENT =
  'Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1 MicroMessenger/8.0.49';
const ARTICLE_IMPORT_CANCELED_CODE = 'ARTICLE_IMPORT_CANCELED';
const EMPTY_SPA_MOUNT_PATTERN =
  /<(div|main|section|span)\b[^>]*\bid\s*=\s*(?:"(?:root|app|__next|__nuxt|react-root|app-root)"|'(?:root|app|__next|__nuxt|react-root|app-root)')[^>]*>\s*(?:(?:<!--[\s\S]*?-->|<noscript\b[^>]*>[\s\S]*?<\/noscript>)\s*)*<\/\1>/i;

type ArticleImportOptions = {
  inlineImages?: boolean;
  interactive?: boolean;
  requestId?: string;
};

type ArticleHtml = {
  html: string;
  rendered: boolean;
  url: string;
};

type DirectArticleFetchResult =
  | { kind: 'html'; html: string; url: string }
  | { kind: 'render'; url: string; userAgent?: string };

type ArticleFetchResponse = {
  response: Response;
  url: string;
};

type ArticleImportTask = {
  controller: AbortController;
};

type ArticleImportWorkerMessage =
  | { ok: true; article: ArticleRecord }
  | { ok: false; error?: { code?: string } };

type RenderedPage = {
  html?: unknown;
  htmlByteLength?: unknown;
  text?: unknown;
  title?: unknown;
  url?: unknown;
};

const activeArticleImportControllers = new Set<AbortController>();
const articleImportTasks = new Map<string, ArticleImportTask>();
let activePersistentImportCount = 0;

export async function articleRecordFromUrl(
  input: string,
  options: ArticleImportOptions = {},
): Promise<ArticleRecord> {
  return Effect.runPromise(articleRecordFromUrlEffect(input, options));
}

function articleRecordFromUrlEffect(input: string, options: ArticleImportOptions) {
  const controller = new AbortController();
  registerArticleImportTask(options.requestId, controller);

  return Effect.gen(function* () {
    const url = yield* Effect.try({
      try: () => normalizeImportUrl(input),
      catch: (error) => error,
    });
    yield* throwIfArticleImportCanceledEffect(controller.signal);
    const page = options.interactive
      ? yield* loadRenderedArticleHtmlEffect(url, importUserAgent(url), controller.signal, true)
      : yield* fetchArticleHtmlEffect(url, controller.signal);
    yield* throwIfArticleImportCanceledEffect(controller.signal);
    let extracted = yield* extractArticleRecordInWorkerEffect({
      html: page.html,
      inlineImages: options.inlineImages === true,
      signal: controller.signal,
      url: page.url,
      userAgent: importUserAgent(page.url),
    });
    if (!page.rendered && shouldFallbackToRenderedImport(page.html, extracted)) {
      yield* throwIfArticleImportCanceledEffect(controller.signal);
      const renderedPage = yield* loadRenderedArticleHtmlEffect(
        page.url,
        importUserAgent(page.url),
        controller.signal,
      );
      yield* throwIfArticleImportCanceledEffect(controller.signal);
      extracted = yield* extractArticleRecordInWorkerEffect({
        html: renderedPage.html,
        inlineImages: options.inlineImages === true,
        signal: controller.signal,
        url: renderedPage.url,
        userAgent: importUserAgent(renderedPage.url),
      });
    } else if (!page.rendered) {
      return extracted;
    }
    if (!hasArticleImportContent(extracted.contentHtml)) {
      return yield* Effect.fail(new SourceImportError('ARTICLE_IMPORT_RENDER_EMPTY'));
    }
    return extracted;
  }).pipe(
    Effect.ensuring(Effect.sync(() => unregisterArticleImportTask(options.requestId, controller))),
  );
}

export function cancelArticleImport(requestId: string) {
  const task = articleImportTasks.get(requestId);
  if (!task) return false;
  activeArticleImportControllers.delete(task.controller);
  articleImportTasks.delete(requestId);
  task.controller.abort();
  return true;
}

export function cancelAllArticleImports() {
  const controllers = Array.from(activeArticleImportControllers);
  activeArticleImportControllers.clear();
  articleImportTasks.clear();
  for (const controller of controllers) {
    controller.abort();
  }
}

export async function clearArticleImportBrowserSession() {
  cancelAllArticleImports();
  const importSession = session.fromPartition(PERSISTENT_ARTICLE_IMPORT_PARTITION);
  await Promise.all([importSession.clearStorageData(), importSession.clearCache()]);
}

export function isArticleImportCanceledError(error: unknown) {
  return isSourceImportError(error) && error.importCode === ARTICLE_IMPORT_CANCELED_CODE;
}

export function isArticleImportChallengeRecord(article: ArticleRecord) {
  return (
    article.annotations.length === 0 &&
    isChallengeHtml(`${article.title}\n${article.contentHtml || ''}`)
  );
}

export function canReuseWebArticleImport(article: ArticleRecord) {
  const { title, contentHash, contentHtml } = article;
  if (!title.trim() || !contentHash.trim() || !hasArticleImportContent(contentHtml)) return false;
  const content = `${title}\n${contentHtml}`;
  return !isChallengePage({ title, html: content, text: content });
}

function normalizeImportUrl(input: string) {
  const raw = input.trim();
  const candidate = /^[a-z][a-z0-9+.-]*:/i.test(raw) ? raw : `https://${raw}`;
  let url: URL;
  try {
    url = new URL(candidate);
  } catch {
    throw new SourceImportError('ARTICLE_IMPORT_INVALID_URL');
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') {
    throw new SourceImportError('ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL');
  }
  return url.href;
}

function fetchArticleHtmlEffect(url: string, signal: AbortSignal) {
  return Effect.gen(function* () {
    const direct = yield* fetchDirectArticleHtmlEffect(url, signal);
    if (direct.kind === 'render') {
      return yield* loadRenderedArticleHtmlEffect(direct.url, direct.userAgent, signal);
    }
    return { html: direct.html, rendered: false, url: direct.url };
  });
}

function fetchDirectArticleHtmlEffect(
  url: string,
  signal: AbortSignal,
): Effect.Effect<DirectArticleFetchResult, unknown> {
  return withTimeoutSignalEffect(IMPORT_TIMEOUT_MS, signal, (fetchSignal) =>
    Effect.gen(function* () {
      const page = yield* Effect.tryPromise({
        try: (effectSignal) =>
          fetchArticleResponse(url, AbortSignal.any([fetchSignal, effectSignal])),
        catch: (error) => articleFetchError(error, signal),
      });
      const response = page.response;
      const userAgent = importUserAgent(page.url);

      if (!response.ok) {
        yield* Effect.promise(() => cancelResponseBody(response));
        if (shouldLoadWithBrowser(response)) {
          return { kind: 'render' as const, url: page.url, userAgent };
        }
        return yield* Effect.fail(new SourceImportError('ARTICLE_IMPORT_REQUEST_FAILED'));
      }

      const html = yield* Effect.tryPromise({
        try: async (effectSignal) => {
          try {
            return await readArticleImportResponseHtml(
              response,
              AbortSignal.any([fetchSignal, effectSignal]),
            );
          } catch (error) {
            await cancelResponseBody(response);
            throw error;
          }
        },
        catch: (error) => articleFetchError(error, signal),
      });
      if (isChallengeHtml(html)) {
        return { kind: 'render' as const, url: page.url, userAgent };
      }
      return { kind: 'html' as const, html, url: page.url };
    }),
  );
}

async function fetchArticleResponse(
  initialUrl: string,
  signal: AbortSignal,
): Promise<ArticleFetchResponse> {
  let url = initialUrl;

  for (let redirectCount = 0; redirectCount <= MAX_ARTICLE_IMPORT_REDIRECTS; redirectCount += 1) {
    const response = await fetch(url, {
      headers: importHeaders(importUserAgent(url)),
      redirect: 'manual',
      signal,
    });

    if (!isArticleImportRedirect(response)) return { response, url };
    if (redirectCount === MAX_ARTICLE_IMPORT_REDIRECTS) {
      throw new SourceImportError('ARTICLE_IMPORT_REQUEST_FAILED');
    }

    const location = response.headers.get('location');
    if (!location) throw new SourceImportError('ARTICLE_IMPORT_REQUEST_FAILED');
    await response.body?.cancel().catch(() => undefined);
    try {
      url = new URL(location, url).href;
    } catch {
      throw new SourceImportError('ARTICLE_IMPORT_REQUEST_FAILED');
    }
  }

  throw new SourceImportError('ARTICLE_IMPORT_REQUEST_FAILED');
}

function isArticleImportRedirect(response: Response) {
  return isArticleImportRedirectStatus(response.status);
}

function articleFetchError(error: unknown, signal: AbortSignal) {
  if (error instanceof Error && error.name === 'AbortError') {
    return new SourceImportError(
      signal.aborted ? ARTICLE_IMPORT_CANCELED_CODE : 'ARTICLE_IMPORT_TIMEOUT',
      { cause: error },
    );
  }
  return error;
}

function importHeaders(userAgent: string | undefined): HeadersInit {
  return {
    accept: 'text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8',
    'accept-language': 'zh-CN,zh;q=0.9,en;q=0.8',
    ...(userAgent ? { 'user-agent': userAgent } : {}),
  };
}

function importUserAgent(url: string) {
  try {
    return new URL(url).hostname === 'mp.weixin.qq.com' ? WECHAT_MOBILE_USER_AGENT : undefined;
  } catch {
    return undefined;
  }
}

function shouldLoadWithBrowser(response: Response) {
  const status = response.status;
  return (
    (status >= 400 && status < 500 && status !== 400 && status !== 404) ||
    response.headers.get('cf-mitigated') === 'challenge'
  );
}

async function cancelResponseBody(response: Response) {
  if (!response.body || response.bodyUsed) return;
  await response.body.cancel().catch(() => undefined);
}

function loadRenderedArticleHtmlEffect(
  url: string,
  userAgent: string | undefined,
  signal: AbortSignal,
  interactive = false,
) {
  return Effect.tryPromise({
    try: (effectSignal) =>
      loadRenderedArticleHtml(url, userAgent, AbortSignal.any([signal, effectSignal]), interactive),
    catch: (error) => error,
  });
}

async function loadRenderedArticleHtml(
  url: string,
  userAgent: string | undefined,
  signal: AbortSignal,
  interactive = false,
): Promise<ArticleHtml> {
  throwIfArticleImportCanceled(signal);
  if (!isAllowedRenderedImportUrl(url)) {
    throw new SourceImportError('ARTICLE_IMPORT_REQUEST_FAILED');
  }

  const importId = createArticleImportId();
  const webPreferences = createArticleImportWebPreferences(importId, interactive);
  const browserWindow = new BrowserWindow({
    show: interactive,
    width: 1280,
    height: 900,
    webPreferences,
  });
  const importSession = browserWindow.webContents.session;
  if (interactive) activePersistentImportCount += 1;
  denyArticleImportPageCapabilities(browserWindow.webContents);
  logArticleImportSession(url, importId, webPreferences.partition);

  const timeoutMs = interactive ? INTERACTIVE_IMPORT_TIMEOUT_MS : RENDERED_IMPORT_TIMEOUT_MS;
  const deadline = Date.now() + timeoutMs;
  const timeoutController = new AbortController();
  const closeController = new AbortController();
  let closingInternally = false;
  let closedByUser = false;
  const handleClosed = () => {
    if (closingInternally) return;
    closedByUser = true;
    closeController.abort();
  };
  browserWindow.once?.('closed', handleClosed);

  const renderSignal = AbortSignal.any([signal, timeoutController.signal, closeController.signal]);
  const timeout = setTimeout(() => {
    timeoutController.abort();
    closingInternally = true;
    if (!browserWindow.isDestroyed()) browserWindow.destroy();
  }, timeoutMs);
  const abort = () => {
    closingInternally = true;
    if (!browserWindow.isDestroyed()) browserWindow.destroy();
  };
  signal.addEventListener('abort', abort, { once: true });

  try {
    throwIfArticleImportCanceled(signal);
    await browserWindow.loadURL(url, userAgent ? { userAgent } : undefined);
    const page = interactive
      ? await waitForInteractiveCapture(browserWindow.webContents, renderSignal)
      : await waitForRenderedPage(browserWindow.webContents, deadline, renderSignal);
    throwIfArticleImportCanceled(signal);
    if (closedByUser) throw new SourceImportError(ARTICLE_IMPORT_CANCELED_CODE);
    const finalUrl = typeof page.url === 'string' && page.url ? page.url : url;
    if (!isAllowedRenderedImportUrl(finalUrl)) {
      throw new SourceImportError('ARTICLE_IMPORT_REQUEST_FAILED');
    }
    if (isChallengePage(page)) {
      throw new SourceImportError('ARTICLE_IMPORT_CHALLENGE_BLOCKED');
    }
    if (typeof page.html !== 'string' || !page.html.trim()) {
      throw new SourceImportError('ARTICLE_IMPORT_RENDER_EMPTY');
    }
    assertArticleImportHtmlByteLimit(page.html);
    return {
      html: page.html,
      rendered: true,
      url: finalUrl,
    };
  } catch (error) {
    if (signal.aborted || closedByUser) {
      throw new SourceImportError(ARTICLE_IMPORT_CANCELED_CODE, { cause: error });
    }
    if (timeoutController.signal.aborted) {
      if (isSourceImportError(error) && error.importCode !== ARTICLE_IMPORT_CANCELED_CODE) {
        throw error;
      }
      throw new SourceImportError('ARTICLE_IMPORT_TIMEOUT', { cause: error });
    }
    if (isBlockedNavigationError(error)) {
      throw new SourceImportError('ARTICLE_IMPORT_REQUEST_FAILED', { cause: error });
    }
    throw error;
  } finally {
    signal.removeEventListener('abort', abort);
    clearTimeout(timeout);
    closingInternally = true;
    if (!browserWindow.isDestroyed()) {
      browserWindow.removeListener?.('closed', handleClosed);
    }
    if (interactive) {
      activePersistentImportCount = Math.max(0, activePersistentImportCount - 1);
    }
    if (!interactive || activePersistentImportCount === 0) {
      importSession.webRequest.onBeforeRequest(null);
    }
    if (!browserWindow.isDestroyed()) browserWindow.destroy();
    if (!interactive) {
      await clearArticleImportSession(importSession, importId);
    }
  }
}

function createArticleImportId() {
  return randomUUID();
}

function createArticleImportWebPreferences(
  importId: string,
  interactive = false,
): NonNullable<BrowserWindowConstructorOptions['webPreferences']> {
  return {
    contextIsolation: true,
    nodeIntegration: false,
    partition: interactive ? PERSISTENT_ARTICLE_IMPORT_PARTITION : `yomitomo-import-${importId}`,
    sandbox: true,
  };
}

function denyArticleImportPageCapabilities(webContents: WebContents) {
  webContents.session.setPermissionRequestHandler((_webContents, _permission, callback) =>
    callback(false),
  );
  webContents.session.setPermissionCheckHandler(() => false);
  webContents.setWindowOpenHandler(() => ({ action: 'deny' }));
  webContents.on('will-navigate', (event, url) => {
    if (isAllowedRenderedImportUrl(url || event.url)) return;
    event.preventDefault();
  });
  webContents.on('will-redirect', (event, url) => {
    if (isAllowedRenderedImportUrl(url || event.url)) return;
    event.preventDefault();
  });
  webContents.session.webRequest.onBeforeRequest((details, callback) => {
    callback({
      cancel: !isAllowedRenderedImportSubresourceUrl(details.url, details.resourceType),
    });
  });
}

function isBlockedNavigationError(error: unknown) {
  return (
    error instanceof Error &&
    'code' in error &&
    (error.code === 'ERR_BLOCKED_BY_CLIENT' || error.code === 'ERR_ABORTED')
  );
}

async function clearArticleImportSession(importSession: Session, importId: string) {
  const results = await Promise.allSettled([
    importSession.clearStorageData(),
    importSession.clearCache(),
  ]);
  for (const result of results) {
    if (result.status === 'fulfilled') continue;
    console.warn('[article-import] failed to clear temporary session', {
      error: result.reason,
      importId,
    });
  }
}

function logArticleImportSession(url: string, importId: string, partition: string | undefined) {
  console.info('[article-import] rendered import session', {
    host: importUrlHost(url),
    importId,
    persistent: partition?.startsWith('persist:') === true,
  });
}

function importUrlHost(url: string) {
  try {
    return new URL(url).hostname;
  } catch {
    return '';
  }
}

async function waitForInteractiveCapture(
  webContents: WebContents,
  signal: AbortSignal,
): Promise<RenderedPage> {
  throwIfArticleImportCanceled(signal);
  const script = interactiveCaptureBarScript(interactiveCaptureLabels());

  return new Promise<RenderedPage>((resolve, reject) => {
    let settled = false;

    const cleanup = () => {
      signal.removeEventListener('abort', onAbort);
      webContents.off?.('dom-ready', mountCaptureBar);
      webContents.off?.('did-finish-load', mountCaptureBar);
      webContents.off?.('did-navigate-in-page', mountCaptureBar);
    };

    const settle = (fn: () => void) => {
      if (settled) return;
      settled = true;
      cleanup();
      fn();
    };

    const onAbort = () => {
      settle(() => reject(new SourceImportError(ARTICLE_IMPORT_CANCELED_CODE)));
    };

    const mountCaptureBar = () => {
      if (settled || webContents.isDestroyed?.()) return;
      void webContents
        .executeJavaScriptInIsolatedWorld(INTERACTIVE_CAPTURE_WORLD_ID, [{ code: script }])
        .then((result) => {
          if (settled || !isRecord(result)) return;
          if (result.action === 'cancel') {
            settle(() => reject(new SourceImportError(ARTICLE_IMPORT_CANCELED_CODE)));
            return;
          }
          if (result.action === 'capture') {
            const page = renderedPageValue(result);
            if (renderedPageTooLarge(page)) {
              settle(() => reject(new SourceImportError('ARTICLE_IMPORT_RESPONSE_TOO_LARGE')));
              return;
            }
            settle(() => resolve(page));
          }
        })
        .catch(() => undefined);
    };

    signal.addEventListener('abort', onAbort, { once: true });
    webContents.on('dom-ready', mountCaptureBar);
    webContents.on('did-finish-load', mountCaptureBar);
    webContents.on('did-navigate-in-page', mountCaptureBar);
    mountCaptureBar();
  });
}

function interactiveCaptureLabels() {
  const locale = app?.getLocale?.().toLowerCase() ?? 'en';
  if (locale.startsWith('zh')) {
    return {
      barLabel: 'Yomitomo 网页抓取操作栏',
      capture: '导入当前页',
      cancel: '取消',
    };
  }
  if (locale.startsWith('ja')) {
    return {
      barLabel: 'Yomitomo ページ取り込みバー',
      capture: 'このページを取り込む',
      cancel: 'キャンセル',
    };
  }
  return {
    barLabel: 'Yomitomo page capture bar',
    capture: 'Import this page',
    cancel: 'Cancel',
  };
}

function interactiveCaptureBarScript(labels: {
  barLabel: string;
  capture: string;
  cancel: string;
}) {
  return `(() => {
  if (!document.documentElement) return null;
  const id = ${JSON.stringify(INTERACTIVE_CAPTURE_BAR_ID)};
  if (document.getElementById(id)) {
    globalThis.__yomitomoCaptureUpdateHost?.();
    return null;
  }
  const labels = ${JSON.stringify(labels)};
  const host = document.createElement('div');
  host.id = id;
  const root = host.attachShadow({ mode: 'closed' });
  const style = document.createElement('style');
  style.textContent = ${JSON.stringify(INTERACTIVE_CAPTURE_BAR_CSS)};
  const bar = document.createElement('div');
  bar.className = 'bar';
  bar.setAttribute('role', 'region');
  bar.setAttribute('aria-label', labels.barLabel);
  const originEl = document.createElement('span');
  originEl.className = 'origin';
  const updateHost = () => {
    originEl.textContent = location.host || location.href;
    originEl.title = location.href;
  };
  updateHost();
  globalThis.__yomitomoCaptureUpdateHost = updateHost;
  const captureBtn = document.createElement('button');
  captureBtn.type = 'button';
  captureBtn.className = 'primary';
  captureBtn.textContent = labels.capture;
  const cancelBtn = document.createElement('button');
  cancelBtn.type = 'button';
  cancelBtn.className = 'secondary';
  cancelBtn.textContent = labels.cancel;
  bar.append(originEl, captureBtn, cancelBtn);
  root.append(style, bar);
  document.documentElement.append(host);
  return new Promise((resolve) => {
    captureBtn.addEventListener('click', () => {
      captureBtn.disabled = true;
      cancelBtn.disabled = true;
      host.remove();
      const html = document.documentElement.outerHTML;
      const htmlByteLength = new Blob([html]).size;
      resolve({
        action: 'capture',
        html: htmlByteLength <= ${MAX_ARTICLE_IMPORT_HTML_BYTES} ? html : '',
        htmlByteLength,
        text: document.body?.innerText || '',
        title: document.title || '',
        url: location.href,
      });
    }, { once: true });
    cancelBtn.addEventListener('click', () => {
      captureBtn.disabled = true;
      cancelBtn.disabled = true;
      host.remove();
      resolve({ action: 'cancel' });
    }, { once: true });
  });
})()`;
}

// 浮层画在第三方页面里，读不到应用主题变量；颜色对齐 Yomitomo 亮暗中性色板。
const INTERACTIVE_CAPTURE_BAR_CSS = `
:host { all: initial; }
.bar {
  position: fixed; top: 14px; left: 50%; z-index: 2147483647; transform: translateX(-50%);
  display: flex; align-items: center; gap: 8px; max-width: min(560px, calc(100vw - 32px));
  box-sizing: border-box; padding: 6px 6px 6px 14px;
  border: 1px solid rgba(28, 26, 23, 0.14); border-radius: 9999px;
  background: linear-gradient(180deg, #ffffff, #fbfaf7); color: #1c1a17;
  box-shadow: inset 0 1px 0 #ffffff, 0 2px 6px rgba(28, 26, 23, 0.08), 0 12px 28px -8px rgba(28, 26, 23, 0.22);
  font: 13px/20px 'PingFang SC', 'Microsoft YaHei UI', 'Noto Sans SC', system-ui, sans-serif;
}
.origin {
  min-width: 0; max-width: 240px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
  color: #68635b; font-size: 12px;
}
button {
  flex-shrink: 0; height: 28px; padding: 0 12px; border: 0; border-radius: 9999px;
  font-family: inherit; font-size: 12px; line-height: 16px; font-weight: 500; cursor: pointer;
}
button:disabled { opacity: 0.6; cursor: default; }
button:focus-visible { outline: 2px solid #b23223; outline-offset: 2px; }
.primary { background: #1c1a17; color: #fbfaf7; }
.primary:hover:not(:disabled) { background: #34302b; }
.secondary { background: transparent; color: #68635b; padding: 0 10px; }
.secondary:hover:not(:disabled) { background: #efede8; color: #1c1a17; }
@media (prefers-color-scheme: dark) {
  .bar {
    border-color: rgba(0, 0, 0, 0.55); background: linear-gradient(180deg, #272522, #211f1c); color: #ece8e1;
    box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.08), 0 2px 6px rgba(0, 0, 0, 0.4), 0 14px 32px -8px rgba(0, 0, 0, 0.65);
  }
  .origin { color: #a29c92; }
  button:focus-visible { outline-color: #e8735f; }
  .primary { background: #ece8e1; color: #1c1a17; }
  .primary:hover:not(:disabled) { background: #ffffff; }
  .secondary { color: #a29c92; }
  .secondary:hover:not(:disabled) { background: #2a2825; color: #ece8e1; }
}
`;

async function waitForRenderedPage(
  webContents: WebContents,
  deadline: number,
  signal: AbortSignal,
) {
  let lastPage: RenderedPage = {};

  try {
    while (Date.now() < deadline) {
      await wait(RENDERED_IMPORT_SETTLE_MS, signal);
      throwIfArticleImportCanceled(signal);
      lastPage = renderedPageValue(
        await webContents.executeJavaScript(
          `(() => {
        const html = document.documentElement.outerHTML;
        const htmlByteLength = new Blob([html]).size;
        return {
        html: htmlByteLength <= ${MAX_ARTICLE_IMPORT_HTML_BYTES} ? html : "",
        htmlByteLength,
        text: document.body?.innerText || "",
        title: document.title || "",
        url: location.href
      };
      })()`,
          true,
        ),
      );
      throwIfArticleImportCanceled(signal);
      if (renderedPageTooLarge(lastPage)) {
        throw new SourceImportError('ARTICLE_IMPORT_RESPONSE_TOO_LARGE');
      }
      if (!isChallengePage(lastPage) && !isSpaShellHtml(stringField(lastPage.html)))
        return lastPage;
    }
  } catch (error) {
    if (!signal.aborted || !lastPage.html) throw error;
  }

  if (isChallengePage(lastPage)) {
    throw new SourceImportError('ARTICLE_IMPORT_CHALLENGE_BLOCKED');
  }
  return lastPage;
}

function isChallengePage(page: { html?: unknown; text?: unknown; title?: unknown }) {
  const text = typeof page.text === 'string' ? page.text : '';
  const title = typeof page.title === 'string' ? page.title : '';
  const html = stringField(recordField(page, 'html'));
  return (
    title.includes('Just a moment') ||
    title.includes('Protected By') ||
    text.includes('Enable JavaScript and cookies') ||
    text.includes('cf-browser-verification') ||
    text.includes('Checking your browser') ||
    text.includes('网页被保护') ||
    text.includes('安全检测能力由') ||
    text.includes('访问已被拦截') ||
    text.includes('雷池') ||
    text.includes('当前环境异常，完成验证后即可继续访问') ||
    isChallengeHtml(html)
  );
}

function renderedPageValue(value: unknown) {
  return isRecord(value)
    ? {
        html: value.html,
        htmlByteLength: value.htmlByteLength,
        text: value.text,
        title: value.title,
        url: value.url,
      }
    : {};
}

async function readArticleImportResponseHtml(response: Response, signal: AbortSignal) {
  const buffer = await readArticleImportResponseBytes(
    response,
    MAX_ARTICLE_IMPORT_HTML_BYTES,
    signal,
  );
  const html = new TextDecoder().decode(buffer);
  if (isArticleImportHtmlResponse(response.headers, html)) return html;
  throw new SourceImportError('ARTICLE_IMPORT_UNSUPPORTED_CONTENT_TYPE');
}

function isArticleImportHtmlResponse(headers: Headers, html: string) {
  const contentType = responseContentType(headers);
  if (isHtmlContentType(contentType)) return true;
  return (!contentType || isHtmlLikeText(html)) && !isLikelyBinaryText(html);
}

function responseContentType(headers: Headers) {
  return headers.get('content-type')?.split(';')[0]?.trim().toLowerCase() || '';
}

function isHtmlContentType(contentType: string) {
  return (
    contentType === 'text/html' ||
    contentType === 'application/xhtml+xml' ||
    contentType === 'application/xml' ||
    contentType === 'text/xml'
  );
}

function isHtmlLikeText(value: string) {
  const sample = value.trimStart().slice(0, 512).toLowerCase();
  return (
    sample.startsWith('<!doctype html') ||
    sample.startsWith('<html') ||
    sample.includes('<head') ||
    sample.includes('<body') ||
    sample.includes('<article')
  );
}

function isLikelyBinaryText(value: string) {
  return value.includes('\u0000') || value.trimStart().startsWith('%PDF-');
}

function assertArticleImportHtmlByteLimit(html: string) {
  if (new TextEncoder().encode(html).byteLength > MAX_ARTICLE_IMPORT_HTML_BYTES) {
    throw new SourceImportError('ARTICLE_IMPORT_RESPONSE_TOO_LARGE');
  }
}

function renderedPageTooLarge(page: { htmlByteLength?: unknown }) {
  return (
    typeof page.htmlByteLength === 'number' && page.htmlByteLength > MAX_ARTICLE_IMPORT_HTML_BYTES
  );
}

function extractArticleRecordInWorkerEffect({
  html,
  inlineImages,
  signal,
  url,
  userAgent,
}: {
  html: string;
  inlineImages: boolean;
  signal: AbortSignal;
  url: string;
  userAgent?: string;
}) {
  return Effect.callback<ArticleRecord, Error>((resume, effectSignal) => {
    if (signal.aborted) {
      resume(Effect.fail(new SourceImportError(ARTICLE_IMPORT_CANCELED_CODE)));
      return;
    }

    let worker: Worker;
    try {
      worker = new Worker(articleImportWorkerUrl(), {
        workerData: {
          html,
          inlineImages,
          url,
          userAgent,
        },
      });
    } catch (error) {
      resume(Effect.fail(errorFromUnknown(error, 'ARTICLE_IMPORT_PARSE_FAILED')));
      return;
    }

    let settled = false;

    const cleanup = () => {
      signal.removeEventListener('abort', abort);
      effectSignal.removeEventListener('abort', interrupt);
    };
    const settle = (effect: Effect.Effect<ArticleRecord, Error>) => {
      if (settled) return;
      settled = true;
      cleanup();
      resume(effect);
    };
    const abort = () => {
      void worker.terminate();
      settle(Effect.fail(new SourceImportError(ARTICLE_IMPORT_CANCELED_CODE)));
    };
    const interrupt = () => {
      if (settled) return;
      settled = true;
      cleanup();
      void worker.terminate();
    };

    signal.addEventListener('abort', abort, { once: true });
    effectSignal.addEventListener('abort', interrupt, { once: true });
    worker.once('message', (message: ArticleImportWorkerMessage) => {
      void worker.terminate();
      settle(
        message.ok
          ? Effect.succeed(message.article)
          : Effect.fail(
              new SourceImportError(
                isSourceImportErrorCode(message.error?.code)
                  ? message.error.code
                  : 'ARTICLE_IMPORT_PARSE_FAILED',
              ),
            ),
      );
    });
    worker.once('error', (error) => {
      void worker.terminate();
      settle(Effect.fail(errorFromUnknown(error, 'ARTICLE_IMPORT_PARSE_FAILED')));
    });
    worker.once('exit', (code) => {
      if (code === 0 || settled) return;
      settle(Effect.fail(new SourceImportError('ARTICLE_IMPORT_WORKER_EXITED')));
    });

    return Effect.sync(() => {
      if (settled) return;
      settled = true;
      cleanup();
      void worker.terminate();
    });
  }).pipe(
    Effect.timeoutOrElse({
      duration: WORKER_IMPORT_TIMEOUT_MS,
      orElse: () => Effect.fail(new SourceImportError('ARTICLE_IMPORT_TIMEOUT')),
    }),
  );
}

function articleImportWorkerUrl() {
  const currentDir = dirname(fileURLToPath(import.meta.url));
  const relativeWorkerPath =
    basename(currentDir) === 'chunks'
      ? '../article-import-worker.js'
      : './article-import-worker.js';
  return new URL(relativeWorkerPath, import.meta.url);
}

function registerArticleImportTask(requestId: string | undefined, controller: AbortController) {
  activeArticleImportControllers.add(controller);
  if (!requestId) return;
  const previous = articleImportTasks.get(requestId);
  if (previous) {
    activeArticleImportControllers.delete(previous.controller);
    previous.controller.abort();
  }
  articleImportTasks.set(requestId, { controller });
}

function unregisterArticleImportTask(requestId: string | undefined, controller: AbortController) {
  activeArticleImportControllers.delete(controller);
  if (!requestId) return;
  if (articleImportTasks.get(requestId)?.controller === controller) {
    articleImportTasks.delete(requestId);
  }
}

function withTimeoutSignalEffect<T>(
  timeoutMs: number,
  parentSignal: AbortSignal,
  run: (signal: AbortSignal) => Effect.Effect<T, unknown>,
) {
  return withTimeoutAbortSignalEffect(timeoutMs, [parentSignal], run);
}

function throwIfArticleImportCanceled(signal: AbortSignal) {
  if (signal.aborted) throw new SourceImportError(ARTICLE_IMPORT_CANCELED_CODE);
}

function throwIfArticleImportCanceledEffect(signal: AbortSignal) {
  return Effect.try({
    try: () => throwIfArticleImportCanceled(signal),
    catch: (error) => error,
  });
}

function errorFromUnknown(error: unknown, fallback: SourceImportErrorCode) {
  return error instanceof Error ? error : new SourceImportError(fallback);
}

function shouldFallbackToRenderedImport(rawHtml: string, article: ArticleRecord) {
  if (!isSpaShellHtml(rawHtml)) return false;
  return extractedHtmlTextLength(article.contentHtml || '') <= SPA_FALLBACK_MAX_TEXT_CHARS;
}

function isSpaShellHtml(html: string) {
  return /<script\b/i.test(html) && EMPTY_SPA_MOUNT_PATTERN.test(html);
}

function hasArticleImportContent(html = '') {
  return /<(?:img|video|audio|svg)\b/i.test(html) || extractedHtmlTextLength(html) > 0;
}

function extractedHtmlTextLength(html: string) {
  return html
    .replace(/<script\b[^>]*>[\s\S]*?<\/script>/gi, ' ')
    .replace(/<style\b[^>]*>[\s\S]*?<\/style>/gi, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&nbsp;/gi, ' ')
    .replace(/\s+/g, ' ')
    .trim().length;
}

function isChallengeHtml(html: string) {
  return (
    html.includes('mmbizwap:secitptpage/verify.html') ||
    html.includes('当前环境异常，完成验证后即可继续访问') ||
    html.includes('id="js_verify"') ||
    html.includes('SafeLineChallenge') ||
    html.includes('cf-browser-verification')
  );
}

function wait(ms: number, signal: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    if (signal.aborted) {
      reject(new SourceImportError(ARTICLE_IMPORT_CANCELED_CODE));
      return;
    }
    const timeout = setTimeout(() => {
      signal.removeEventListener('abort', abort);
      resolve();
    }, ms);
    const abort = () => {
      clearTimeout(timeout);
      reject(new SourceImportError(ARTICLE_IMPORT_CANCELED_CODE));
    };
    signal.addEventListener('abort', abort, { once: true });
  });
}
