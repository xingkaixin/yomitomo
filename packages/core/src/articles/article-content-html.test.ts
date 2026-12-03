// @vitest-environment jsdom

import { describe, expect, it } from 'vitest';
import { sanitizeArticleContentHtml } from './article-content-html';

describe('article content html', () => {
  it('sanitizes reader html with a narrow URI allowlist', () => {
    const html = sanitizeArticleContentHtml(
      document,
      `
        <p>正文</p>
        <a href="https://example.com/safe">https</a>
        <a href="/relative/path">relative</a>
        <a href="mailto:hello@example.com">mailto</a>
        <a href="data:text/html,<script>alert(1)</script>">data html</a>
        <img src="data:image/png;base64,abc" />
        <img srcset="javascript:alert(1) 1x, /safe.jpg 2x" />
        <form><button formaction="javascript:alert(1)">bad form</button></form>
        <svg><use xlink:href="javascript:alert(1)"></use></svg>
      `,
      'https://example.com/articles/story',
    );

    expect(html).toContain('href="https://example.com/safe"');
    expect(html).toContain('href="/relative/path"');
    expect(html).toContain('src="data:image/png;base64,abc"');
    expect(html).not.toContain('srcset=');
    expect(html).not.toContain('mailto:');
    expect(html).not.toContain('data:text/html');
    expect(html).not.toContain('javascript:');
    expect(html).not.toContain('formaction');
    expect(html).not.toContain('xlink:href');
  });

  it('preserves valid intrinsic dimensions on media elements while stripping others', () => {
    const html = sanitizeArticleContentHtml(
      document,
      `
        <img src="/cover.webp" width="1800px" height="1200" />
        <img src="/percent.webp" width="100%" height="200" />
        <img src="/single-axis.webp" width="600" />
        <video src="/clip.mp4" width="1280" height="720"></video>
        <table width="800" height="400"><tr><td>cell</td></tr></table>
      `,
      'https://example.com/articles/story',
    );

    const container = document.createElement('div');
    container.innerHTML = html;
    const images = container.querySelectorAll('img');
    expect(images[0]?.getAttribute('width')).toBe('1800');
    expect(images[0]?.getAttribute('height')).toBe('1200');
    expect(images[1]?.hasAttribute('width')).toBe(false);
    expect(images[1]?.hasAttribute('height')).toBe(false);
    expect(images[2]?.hasAttribute('width')).toBe(false);
    expect(images[2]?.hasAttribute('height')).toBe(false);

    const video = container.querySelector('video');
    expect(video?.getAttribute('width')).toBe('1280');
    expect(video?.getAttribute('height')).toBe('720');

    const table = container.querySelector('table');
    expect(table?.hasAttribute('width')).toBe(false);
    expect(table?.hasAttribute('height')).toBe(false);
  });
});
