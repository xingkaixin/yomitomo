// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { isSafePublicFeedResourceUrl, sanitizeFeedPreviewHtml } from './feed-html-sanitize';

describe('feed-html-sanitize', () => {
  it('blocks localhost, private IPv4/IPv6, and non-http(s) URLs', () => {
    expect(isSafePublicFeedResourceUrl('https://example.org/image.png')).toBe(
      'https://example.org/image.png',
    );
    expect(isSafePublicFeedResourceUrl('/img/cover.png', 'https://example.org/post/1')).toBe(
      'https://example.org/img/cover.png',
    );
    expect(isSafePublicFeedResourceUrl('http://localhost:3000/secret')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://127.0.0.1/pixel.gif')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://192.168.1.5/admin')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://169.254.169.254/latest')).toBeNull();
    expect(isSafePublicFeedResourceUrl('javascript:alert(1)')).toBeNull();
    expect(isSafePublicFeedResourceUrl('file:///etc/passwd')).toBeNull();
  });

  it('strips scripts, inline styles, event handlers, iframes, and private-network resources', () => {
    const dirty = `
      <div style="background:red" onclick="alert(1)">
        <script>window.pwned = true;</script>
        <iframe src="https://evil.example/embed"></iframe>
        <p>Hello <a href="javascript:alert(1)">bad link</a> and <a href="/article">good link</a></p>
        <img src="http://127.0.0.1/tracker.png" alt="bad" />
        <img src="https://cdn.example.org/photo.jpg" srcset="http://127.0.0.1/2x.jpg 2x" alt="good" />
      </div>
    `;

    const clean = sanitizeFeedPreviewHtml(dirty, 'https://example.org/post');
    expect(clean).not.toContain('<script');
    expect(clean).not.toContain('<iframe');
    expect(clean).not.toContain('onclick');
    expect(clean).not.toContain('style=');
    expect(clean).not.toContain('javascript:');
    expect(clean).not.toContain('127.0.0.1');
    expect(clean).not.toContain('srcset');
    expect(clean).toContain('href="https://example.org/article"');
    expect(clean).toContain('rel="noopener noreferrer"');
    expect(clean).toContain('src="https://cdn.example.org/photo.jpg"');
    expect(clean).toContain('referrerpolicy="no-referrer"');
  });
});
