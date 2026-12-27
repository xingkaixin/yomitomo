import {
  extractArticleFromDocument,
  type ExtractedArticle,
} from '@yomitomo/core/article-extraction';

type ExtractorFetchRequest = {
  url: string;
  method?: string;
  headers?: Record<string, string>;
  body?: string;
};

type ExtractorFetchResponse = {
  status: number;
  contentType?: string;
  body: string;
};

type ExtractArticleInput = {
  html: string;
  url: string;
};

type ExtractArticleOutput = { ok: true; article: ExtractedArticle } | { ok: false; error: string };

interface MyGoExtractorRuntime {
  call: (method: string, ...args: unknown[]) => Promise<unknown>;
}

declare global {
  interface Window {
    yomitomoExtractArticle?: (input: ExtractArticleInput) => Promise<ExtractArticleOutput>;
  }
}

function normalizeHeaders(headers?: HeadersInit): Record<string, string> {
  if (!headers) return {};
  const result: Record<string, string> = {};
  if (headers instanceof Headers) {
    headers.forEach((value, key) => {
      result[key] = value;
    });
    return result;
  }
  if (Array.isArray(headers)) {
    for (const [key, value] of headers) {
      result[key] = value;
    }
    return result;
  }
  for (const [key, value] of Object.entries(headers)) {
    if (typeof value === 'string') result[key] = value;
  }
  return result;
}

function createMyGoExtractorFetch(runtime: MyGoExtractorRuntime): typeof fetch {
  return async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const signal = init?.signal;
    if (signal?.aborted) {
      throw new DOMException('Aborted', 'AbortError');
    }
    const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
    const method = (
      init?.method || (input instanceof Request ? input.method : 'GET')
    ).toUpperCase();
    const headers = normalizeHeaders(
      init?.headers ?? (input instanceof Request ? input.headers : undefined),
    );
    const body = typeof init?.body === 'string' ? init.body : undefined;

    const req: ExtractorFetchRequest = { url, method, headers, body };
    const callPromise = runtime.call(
      'DesktopIPC.ExtractorFetch',
      req,
    ) as Promise<ExtractorFetchResponse>;
    const raw = await (signal
      ? new Promise<ExtractorFetchResponse>((resolve, reject) => {
          const onAbort = () => reject(new DOMException('Aborted', 'AbortError'));
          signal.addEventListener('abort', onAbort, { once: true });
          callPromise.then(
            (res) => {
              signal.removeEventListener('abort', onAbort);
              resolve(res);
            },
            (err) => {
              signal.removeEventListener('abort', onAbort);
              reject(err);
            },
          );
        })
      : callPromise);

    const responseHeaders = new Headers();
    if (raw.contentType) {
      responseHeaders.set('content-type', raw.contentType);
    }
    return new Response(raw.body ?? '', {
      status: raw.status || 200,
      headers: responseHeaders,
    });
  };
}

export async function extractArticleHtml(
  html: string,
  url: string,
  customFetch?: typeof fetch,
): Promise<ExtractedArticle> {
  const doc = new DOMParser().parseFromString(html, 'text/html');
  // Set base URI so Readability and link resolution use the source URL rather than mygo://localhost.
  if (doc.head && !doc.querySelector('base[href]')) {
    const base = doc.createElement('base');
    base.setAttribute('href', url);
    doc.head.prepend(base);
  }
  return extractArticleFromDocument(doc, url, customFetch ? { fetch: customFetch } : undefined);
}

window.yomitomoExtractArticle = async (
  input: ExtractArticleInput,
): Promise<ExtractArticleOutput> => {
  try {
    const runtime = (window as unknown as { mygo?: MyGoExtractorRuntime }).mygo;
    const fetcher = runtime ? createMyGoExtractorFetch(runtime) : undefined;
    const article = await extractArticleHtml(input.html, input.url, fetcher);
    return { ok: true, article };
  } catch (error) {
    return {
      ok: false,
      error: error instanceof Error ? error.message : String(error),
    };
  }
};
