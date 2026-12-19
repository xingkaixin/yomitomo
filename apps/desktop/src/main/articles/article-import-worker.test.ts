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

import { articleImportWorkerTestApi } from './article-import-worker';

describe('article import worker', () => {
  beforeEach(() => {
    dnsMocks.lookup.mockResolvedValue([{ address: '93.184.216.34', family: 4 }]);
  });

  afterEach(() => {
    dnsMocks.lookup.mockReset();
    undiciMocks.fetch.mockReset();
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it('gives urls with colliding short hashes distinct article ids', () => {
    expect(articleImportWorkerTestApi.webArticleId('https://example.com/articles/1r')).not.toBe(
      articleImportWorkerTestApi.webArticleId('https://example.com/articles/30'),
    );
  });

  it('cancels a stalled image body when its download times out', async () => {
    vi.useFakeTimers();
    const cancel = vi.fn();
    const body = new ReadableStream<Uint8Array>({ cancel });
    undiciMocks.fetch.mockResolvedValue(
      new Response(body, {
        headers: { 'content-type': 'image/png' },
      }),
    );

    const result = fetchImageDataUrl();
    await vi.advanceTimersByTimeAsync(10_000);

    await expect(result).resolves.toBeNull();
    expect(cancel).toHaveBeenCalledOnce();
  });

  it('rejects loopback URLs, private IP redirects, non-HTTP(S) redirects, and DNS answers resolving to loopback', async () => {
    await expect(fetchImageDataUrl('http://127.0.0.1/secret.png')).resolves.toBeNull();
    expect(undiciMocks.fetch).not.toHaveBeenCalled();

    undiciMocks.fetch.mockResolvedValueOnce(
      new Response('', {
        headers: { location: 'http://10.0.0.5/internal.png' },
        status: 302,
      }),
    );
    await expect(
      fetchImageDataUrl('https://cdn.example.com/redirect-private.png'),
    ).resolves.toBeNull();
    expect(undiciMocks.fetch).toHaveBeenCalledTimes(1);

    undiciMocks.fetch.mockResolvedValueOnce(
      new Response('', {
        headers: { location: 'file:///etc/passwd' },
        status: 302,
      }),
    );
    await expect(
      fetchImageDataUrl('https://cdn.example.com/redirect-file.png'),
    ).resolves.toBeNull();
    expect(undiciMocks.fetch).toHaveBeenCalledTimes(2);

    dnsMocks.lookup.mockResolvedValueOnce([{ address: '127.0.0.1', family: 4 }]);
    await expect(fetchImageDataUrl('https://rebind.example/image.png')).resolves.toBeNull();
    expect(undiciMocks.fetch).toHaveBeenCalledTimes(2);
  });
});

function fetchImageDataUrl(url = 'https://cdn.example.com/image.png') {
  return articleImportWorkerTestApi.fetchArticleImageDataUrl(
    url,
    'https://example.com/post',
    'Yomitomo Test',
  );
}
