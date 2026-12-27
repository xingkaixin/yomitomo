// @vitest-environment jsdom

import { afterEach, describe, expect, it } from 'vitest';
import { extractArticleFromDocument, fallbackCurrentArticle } from './article-extraction';

afterEach(() => {
  document.head.innerHTML = '';
  document.body.innerHTML = '';
});

describe('article extraction', () => {
  it('normalizes fallback article html and canonical url', () => {
    document.title = '页面标题';
    document.head.innerHTML = `
      <link rel="canonical" href="https://example.com/post#canonical" />
      <meta property="og:site_name" content="示例站点" />
      <meta property="og:image" content="/images/cover.jpg" />
      <meta name="theme-color" content="#516d4f" />
      <link rel="apple-touch-icon" href="/apple-touch-icon.png" />
    `;
    document.body.innerHTML = `
      <h1>文章标题</h1>
      <article>
        <p style="color:red" width="320">安全正文</p>
        <img src="/images/inline.jpg" srcset="/images/inline@2x.jpg 2x" />
        <script>bad()</script>
        <custom-card><strong>保留文本</strong></custom-card>
      </article>
    `;

    const article = fallbackCurrentArticle();

    expect(article.title).toBe('文章标题');
    expect(article.canonicalUrl).toBe('https://example.com/post#canonical');
    expect(article.siteName).toBe('示例站点');
    expect(article.siteIconUrl).toBe('https://example.com/apple-touch-icon.png');
    expect(article.leadImageUrl).toBe('https://example.com/images/cover.jpg');
    expect(article.themeColor).toBe('#516d4f');
    expect(article.content).toContain('<p>安全正文</p>');
    expect(article.content).toContain('src="https://example.com/images/inline.jpg"');
    expect(article.content).toContain('srcset="https://example.com/images/inline@2x.jpg 2x"');
    expect(article.content).toContain('<strong>保留文本</strong>');
    expect(article.content).not.toContain('script');
    expect(article.content).not.toContain('style=');
    expect(article.contentHash).toMatch(/^[a-z0-9]+$/);
  });

  it('forwards custom fetch into Defuddle async extractors for detached documents', async () => {
    const html =
      '<!doctype html><html><head><title>X</title></head><body><div id="loading-x-anim-svgs"><svg aria-hidden="true"></svg></div><noscript>JavaScript is not available.</noscript></body></html>';
    const parsed = new DOMParser().parseFromString(html, 'text/html');
    let requestedUrl = '';
    const customFetch = (async (input: RequestInfo | URL) => {
      requestedUrl =
        typeof input === 'string' ? input : input instanceof URL ? input.href : input.url;
      return new Response(
        JSON.stringify({
          code: 200,
          tweet: {
            url: 'https://x.com/mitchellh/status/2052397933522506079',
            id: '2052397933522506079',
            text: 'First paragraph.\n\nSecond paragraph.',
            author: { screen_name: 'mitchellh', name: 'Mitchell Hashimoto' },
            created_at: 'Thu May 07 14:39:33 +0000 2026',
          },
        }),
        { status: 200, headers: { 'content-type': 'application/json' } },
      );
    }) as typeof fetch;

    const article = await extractArticleFromDocument(
      parsed,
      'https://x.com/mitchellh/status/2052397933522506079',
      { fetch: customFetch },
    );

    expect(requestedUrl).toBe('https://api.fxtwitter.com/mitchellh/status/2052397933522506079');
    expect(article.title).toBe('Post by @mitchellh on X');
    expect(article.byline).toBe('@mitchellh');
    expect(article.siteName).toBe('X (Twitter)');
    expect(article.content).toContain('<p>First paragraph.</p>');
    expect(article.content).toContain('<p>Second paragraph.</p>');
  });
});
