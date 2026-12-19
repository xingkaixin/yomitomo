import { Buffer } from 'node:buffer';
import { createHash } from 'node:crypto';
import { parentPort, workerData } from 'node:worker_threads';
import { JSDOM } from 'jsdom';
import {
  articleRecordFromExtractedArticle,
  extractArticleFromDocument,
} from '@yomitomo/core/article-extraction';
import { inlineArticleFavicon, inlineArticleImages } from '@yomitomo/core/article-images';
import { isRecord, stringField } from '@yomitomo/shared';
import { isSourceImportError, SourceImportError } from '../../ipc/article-import-boundary';
import {
  isArticleImportRedirectStatus,
  readArticleImportResponseBytes,
} from './article-import-response';
import { fetchValidatedOutboundUrl } from './outbound-url';

const ARTICLE_IMAGE_TIMEOUT_MS = 10_000;
const ARTICLE_FAVICON_TIMEOUT_MS = 3_000;
const MAX_ARTICLE_IMAGE_BYTES = 2_000_000;
const MAX_ARTICLE_IMAGE_REDIRECTS = 5;

type ArticleImportWorkerData = {
  html: string;
  inlineImages: boolean;
  url: string;
  userAgent?: string;
};

type ArticleImageResponse = {
  response: Response;
  url: string;
};

type ArticleImportWorkerPort = {
  postMessage(message: unknown): void;
};

if (parentPort) {
  void postArticleImportWorkerResult(workerData, parentPort);
}

async function postArticleImportWorkerResult(input: unknown, port: ArticleImportWorkerPort) {
  try {
    const article = await extractArticleRecord(input);
    // oxlint-disable-next-line unicorn/require-post-message-target-origin
    port.postMessage({ ok: true, article });
  } catch (error) {
    // oxlint-disable-next-line unicorn/require-post-message-target-origin
    port.postMessage({ ok: false, error: workerError(error) });
  }
}

async function extractArticleRecord(input: unknown) {
  const data = articleImportWorkerData(input);
  // Reserve time for serializing the article before the main process terminates the worker at 60s.
  const imageBudget = AbortSignal.timeout(45_000);
  const dom = new JSDOM(data.html, { url: data.url });

  try {
    let article = await extractArticleFromDocument(dom.window.document, data.url);
    const fetcher = (imageUrl: string, signal?: AbortSignal) =>
      fetchArticleImageDataUrl(
        imageUrl,
        article.url,
        data.userAgent,
        signal ? AbortSignal.any([signal, imageBudget]) : imageBudget,
        // favicon 最先提交，慢响应会挡住全部正文图的提交。
        imageUrl === article.siteIconUrl ? ARTICLE_FAVICON_TIMEOUT_MS : ARTICLE_IMAGE_TIMEOUT_MS,
      );
    if (data.inlineImages) {
      article = await inlineArticleImages(article, {
        articleDocument: dom.window.document,
        fetcher,
      });
    } else {
      // 不内联正文图片时也单独把 favicon 落成 data URI，展示离线可用。
      article = await inlineArticleFavicon(article, fetcher);
    }
    return articleRecordFromExtractedArticle(
      article,
      webArticleId(article.canonicalUrl || article.contentHash),
    );
  } finally {
    dom.window.close();
  }
}

function webArticleId(identity: string) {
  return `web_${createHash('sha256').update(identity).digest('hex')}`;
}

function articleImportWorkerData(input: unknown): ArticleImportWorkerData {
  if (!isRecord(input)) throw new SourceImportError('ARTICLE_IMPORT_INVALID_TASK');
  const html = stringField(input.html);
  const url = stringField(input.url);
  const userAgent = stringField(input.userAgent) || undefined;
  if (!html || !url) throw new SourceImportError('ARTICLE_IMPORT_INVALID_TASK');
  return {
    html,
    inlineImages: input.inlineImages === true,
    url,
    userAgent,
  };
}

async function fetchArticleImageDataUrl(
  url: string,
  articleUrl: string,
  userAgent: string | undefined,
  parentSignal?: AbortSignal,
  timeoutMs = ARTICLE_IMAGE_TIMEOUT_MS,
) {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), timeoutMs);
  const signal = parentSignal
    ? AbortSignal.any([controller.signal, parentSignal])
    : controller.signal;

  try {
    const { response } = await fetchArticleImageResponse(url, articleUrl, userAgent, signal);
    try {
      if (!response.ok) return null;

      const contentType = imageContentType(response.headers.get('content-type'));
      if (!contentType) return null;

      const buffer = await readArticleImportResponseBytes(
        response,
        MAX_ARTICLE_IMAGE_BYTES,
        signal,
      );

      return `data:${contentType};base64,${Buffer.from(buffer).toString('base64')}`;
    } finally {
      if (!response.bodyUsed) await response.body?.cancel().catch(() => undefined);
    }
  } catch {
    return null;
  } finally {
    clearTimeout(timeout);
  }
}

async function fetchArticleImageResponse(
  initialUrl: string,
  articleUrl: string,
  userAgent: string | undefined,
  signal: AbortSignal,
): Promise<ArticleImageResponse> {
  let url = initialUrl;

  for (let redirectCount = 0; redirectCount <= MAX_ARTICLE_IMAGE_REDIRECTS; redirectCount += 1) {
    const response = await fetchValidatedOutboundUrl(url, {
      headers: imageHeaders(articleUrl, userAgent),
      signal,
    });

    if (!isArticleImportRedirectStatus(response.status)) return { response, url };
    if (redirectCount === MAX_ARTICLE_IMAGE_REDIRECTS) {
      await response.body?.cancel().catch(() => undefined);
      throw new Error('ARTICLE_IMAGE_TOO_MANY_REDIRECTS');
    }

    const location = response.headers.get('location');
    if (!location) {
      await response.body?.cancel().catch(() => undefined);
      throw new Error('ARTICLE_IMAGE_INVALID_REDIRECT');
    }
    await response.body?.cancel().catch(() => undefined);
    url = new URL(location, url).href;
  }

  throw new Error('ARTICLE_IMAGE_TOO_MANY_REDIRECTS');
}

function imageHeaders(articleUrl: string, userAgent: string | undefined): HeadersInit {
  return {
    accept: 'image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8',
    'accept-language': 'zh-CN,zh;q=0.9,en;q=0.8',
    referer: articleUrl,
    ...(userAgent ? { 'user-agent': userAgent } : {}),
  };
}

function imageContentType(value: string | null) {
  const contentType = value?.split(';')[0]?.trim().toLowerCase();
  return contentType?.startsWith('image/') ? contentType : '';
}

function workerError(error: unknown) {
  return {
    code: isSourceImportError(error) ? error.importCode : 'ARTICLE_IMPORT_PARSE_FAILED',
  };
}

export const articleImportWorkerTestApi = {
  extractArticleRecord,
  fetchArticleImageDataUrl,
  postArticleImportWorkerResult,
  webArticleId,
  workerError,
};
