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

import { fetchFaviconDataUrl, fetchFaviconResponse } from './article-favicon';

describe('article favicon', () => {
  beforeEach(() => {
    dnsMocks.lookup.mockResolvedValue([{ address: '93.184.216.34', family: 4 }]);
  });

  afterEach(() => {
    dnsMocks.lookup.mockReset();
    undiciMocks.fetch.mockReset();
    vi.restoreAllMocks();
  });

  it('rejects non-HTTP(S) initial URLs even when fetchFaviconResponse is called directly', async () => {
    const controller = new AbortController();
    for (const url of [
      'file:///etc/passwd',
      'ftp://example.com/favicon.ico',
      'data:image/png;base64,AA==',
    ]) {
      await expect(fetchFaviconResponse(url, controller.signal)).rejects.toMatchObject({
        importCode: 'ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL',
      });
    }
    expect(undiciMocks.fetch).not.toHaveBeenCalled();
  });

  it('rejects loopback URLs, private IP redirects, non-HTTP(S) redirects, and DNS resolving to loopback', async () => {
    const controller = new AbortController();

    await expect(
      fetchFaviconResponse('http://127.0.0.1/favicon.ico', controller.signal),
    ).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_BLOCKED_HOST',
    });
    expect(undiciMocks.fetch).not.toHaveBeenCalled();

    undiciMocks.fetch.mockResolvedValueOnce(
      new Response('', {
        headers: { location: 'http://192.168.1.10/favicon.ico' },
        status: 302,
      }),
    );
    await expect(
      fetchFaviconResponse('https://example.com/favicon.ico', controller.signal),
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
    await expect(
      fetchFaviconResponse('https://example.com/favicon.ico', controller.signal),
    ).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL',
    });
    expect(undiciMocks.fetch).toHaveBeenCalledTimes(2);

    dnsMocks.lookup.mockResolvedValueOnce([{ address: '127.0.0.1', family: 4 }]);
    await expect(
      fetchFaviconResponse('https://rebind.example/favicon.ico', controller.signal),
    ).rejects.toMatchObject({
      importCode: 'ARTICLE_IMPORT_BLOCKED_HOST',
    });
    expect(undiciMocks.fetch).toHaveBeenCalledTimes(2);
  });

  it('fails closed to an empty string for blocked favicons and returns data URIs for public redirects', async () => {
    await expect(fetchFaviconDataUrl('http://127.0.0.1/favicon.ico')).resolves.toBe('');
    await expect(fetchFaviconDataUrl('file:///etc/passwd')).resolves.toBe('');
    expect(undiciMocks.fetch).not.toHaveBeenCalled();

    undiciMocks.fetch
      .mockResolvedValueOnce(
        new Response('', {
          headers: { location: 'https://cdn.example.com/icon.png' },
          status: 302,
        }),
      )
      .mockResolvedValueOnce(
        new Response(new Uint8Array([1, 2, 3]), {
          headers: { 'content-type': 'image/png' },
        }),
      );

    await expect(fetchFaviconDataUrl('https://example.com/favicon.ico')).resolves.toBe(
      'data:image/png;base64,AQID',
    );
    expect(undiciMocks.fetch).toHaveBeenCalledTimes(2);
  });
});
