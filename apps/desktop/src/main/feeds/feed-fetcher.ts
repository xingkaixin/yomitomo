import {
  isArticleImportRedirectStatus,
  readArticleImportResponseBytes,
} from '../articles/article-import-response';
import { isAllowedRenderedImportUrl } from '../articles/article-import-url-guard';
import {
  discoverFeedLinksFromHtml,
  normalizeFeedUrl,
  parseFeedDocument,
  type ParsedFeed,
} from './feed-parser';

export const MAX_FEED_RESPONSE_BYTES = 5_000_000;
const FEED_FETCH_TIMEOUT_MS = 15_000;
const MAX_FEED_REDIRECTS = 5;
const MAX_DISCOVERED_FEED_CANDIDATES = 5;
const FEED_USER_AGENT = 'Yomitomo/1.0 (+https://yomitomo.app)';

export type FeedFetchFn = typeof fetch;

export type ConditionalFeedFetchOptions = {
  etag?: string;
  lastModified?: string;
  signal?: AbortSignal;
  fetchFn?: FeedFetchFn;
  maxBytes?: number;
};

export type ConditionalFeedFetchResult =
  | {
      status: 'not-modified';
      finalUrl: string;
      etag?: string;
      lastModified?: string;
    }
  | {
      status: 'ok';
      finalUrl: string;
      etag?: string;
      lastModified?: string;
      feed: ParsedFeed;
    };

export type DiscoveredFeedFetchResult = {
  feedUrl: string;
  etag?: string;
  lastModified?: string;
  feed: ParsedFeed;
};

type RawSafeResponse = {
  finalUrl: string;
  status: number;
  contentType: string;
  etag?: string;
  lastModified?: string;
  bodyText: string;
};

export async function fetchFeedConditional(
  rawUrl: string,
  options: ConditionalFeedFetchOptions = {},
): Promise<ConditionalFeedFetchResult> {
  const url = normalizeFeedUrl(rawUrl);
  if (!url) throw new Error('FEED_URL_BLOCKED');

  const raw = await safeFetchText(url, options);
  if (raw.status === 304) {
    return {
      status: 'not-modified',
      finalUrl: raw.finalUrl,
      etag: raw.etag ?? options.etag,
      lastModified: raw.lastModified ?? options.lastModified,
    };
  }

  const feed = parseFeedDocument(raw.bodyText, raw.finalUrl, raw.contentType);
  if (!feed) {
    throw new Error('FEED_PARSE_FAILED');
  }

  return {
    status: 'ok',
    finalUrl: raw.finalUrl,
    etag: raw.etag,
    lastModified: raw.lastModified,
    feed,
  };
}

export async function discoverAndFetchFeed(
  rawUrl: string,
  options: Omit<ConditionalFeedFetchOptions, 'etag' | 'lastModified'> = {},
): Promise<DiscoveredFeedFetchResult> {
  const url = normalizeFeedUrl(rawUrl);
  if (!url) throw new Error('FEED_URL_BLOCKED');

  const raw = await safeFetchText(url, options);
  const directFeed = parseFeedDocument(raw.bodyText, raw.finalUrl, raw.contentType);
  if (directFeed) {
    return {
      feedUrl: raw.finalUrl,
      etag: raw.etag,
      lastModified: raw.lastModified,
      feed: directFeed,
    };
  }

  const candidates = discoverFeedLinksFromHtml(raw.bodyText, raw.finalUrl).slice(
    0,
    MAX_DISCOVERED_FEED_CANDIDATES,
  );
  for (const candidate of candidates) {
    try {
      const result = await fetchFeedConditional(candidate.url, options);
      if (result.status === 'ok') {
        return {
          feedUrl: result.finalUrl,
          etag: result.etag,
          lastModified: result.lastModified,
          feed: result.feed,
        };
      }
    } catch {
      // Try next discovered feed link
    }
  }

  throw new Error('FEED_NOT_FOUND');
}

async function safeFetchText(
  initialUrl: string,
  options: ConditionalFeedFetchOptions,
): Promise<RawSafeResponse> {
  const fetchFn = options.fetchFn ?? fetch;
  const maxBytes = options.maxBytes ?? MAX_FEED_RESPONSE_BYTES;
  const timeoutSignal = AbortSignal.timeout(FEED_FETCH_TIMEOUT_MS);
  const signal = options.signal ? AbortSignal.any([options.signal, timeoutSignal]) : timeoutSignal;

  let currentUrl = initialUrl;
  for (let hop = 0; hop <= MAX_FEED_REDIRECTS; hop += 1) {
    if (!isAllowedRenderedImportUrl(currentUrl)) {
      throw new Error('FEED_URL_BLOCKED');
    }

    const headers: Record<string, string> = {
      Accept:
        'application/rss+xml, application/atom+xml, application/feed+json, application/xml, text/xml, text/html;q=0.8, */*;q=0.5',
      'User-Agent': FEED_USER_AGENT,
    };
    if (hop === 0 && options.etag) {
      headers['If-None-Match'] = options.etag;
    }
    if (hop === 0 && options.lastModified) {
      headers['If-Modified-Since'] = options.lastModified;
    }

    const response = await fetchFn(currentUrl, {
      method: 'GET',
      headers,
      redirect: 'manual',
      signal,
    });

    if (isArticleImportRedirectStatus(response.status)) {
      const location = response.headers.get('location');
      await response.body?.cancel().catch(() => undefined);
      if (!location) {
        throw new Error('FEED_REDIRECT_INVALID');
      }
      let nextParsed: URL;
      try {
        nextParsed = new URL(location, currentUrl);
      } catch {
        throw new Error('FEED_REDIRECT_INVALID');
      }
      if (
        nextParsed.username ||
        nextParsed.password ||
        !isAllowedRenderedImportUrl(nextParsed.href)
      ) {
        throw new Error('FEED_URL_BLOCKED');
      }
      currentUrl = nextParsed.href;
      continue;
    }

    const etag = response.headers.get('etag')?.trim() || undefined;
    const lastModified = response.headers.get('last-modified')?.trim() || undefined;

    if (response.status === 304) {
      await response.body?.cancel().catch(() => undefined);
      return {
        finalUrl: currentUrl,
        status: 304,
        contentType: '',
        etag,
        lastModified,
        bodyText: '',
      };
    }

    if (!response.ok) {
      await response.body?.cancel().catch(() => undefined);
      throw new Error(`FEED_HTTP_${response.status}`);
    }

    const bytes = await readArticleImportResponseBytes(response, maxBytes, signal);
    const bodyText = new TextDecoder('utf-8', { fatal: false }).decode(bytes);
    return {
      finalUrl: currentUrl,
      status: response.status,
      contentType: response.headers.get('content-type') || '',
      etag,
      lastModified,
      bodyText,
    };
  }

  throw new Error('FEED_TOO_MANY_REDIRECTS');
}
