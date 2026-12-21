// @vitest-environment jsdom
import { describe, expect, it } from 'vitest';
import { isSafePublicFeedResourceUrl, sanitizeFeedPreviewHtml } from './feed-html-sanitize';

describe('feed-html-sanitize', () => {
  it('blocks localhost, private IPv4/IPv6, IPv4-mapped IPv6, credentials, and non-http(s) URLs', () => {
    expect(isSafePublicFeedResourceUrl('https://example.org/post/1')).toBe(
      'https://example.org/post/1',
    );
    expect(isSafePublicFeedResourceUrl('https://fc.example.com/article')).toBe(
      'https://fc.example.com/article',
    );
    expect(isSafePublicFeedResourceUrl('/post/2', 'https://example.org/post/1')).toBe(
      'https://example.org/post/2',
    );
    expect(isSafePublicFeedResourceUrl('http://localhost:3000/secret')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://127.0.0.1/pixel.gif')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://192.168.1.5/admin')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://169.254.169.254/latest')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://[::1]/secret')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://[0:0:0:0:0:0:0:1]/secret')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://[::ffff:127.0.0.1]/secret')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://[::ffff:169.254.169.254]/latest')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://[febf::1]/link-local')).toBeNull();
    expect(isSafePublicFeedResourceUrl('http://[ff02::1]/multicast')).toBeNull();
    expect(isSafePublicFeedResourceUrl('https://user:pass@example.org/private')).toBeNull();
    expect(isSafePublicFeedResourceUrl('javascript:alert(1)')).toBeNull();
    expect(isSafePublicFeedResourceUrl('file:///etc/passwd')).toBeNull();
  });

  it('strips scripts, styles, SVG/media outbound resources, and private-network links', () => {
    const dirty = `
      <div style="background:red" onclick="alert(1)">
        <script>window.pwned = true;</script>
        <iframe src="https://evil.example/embed"></iframe>
        <svg><image href="http://127.0.0.1/ssrf.svg" /></svg>
        <video poster="https://tracker.example/poster.jpg" src="https://tracker.example/v.mp4"></video>
        <picture><source srcset="https://tracker.example/2x.jpg 2x" /><img src="https://cdn.example.org/photo.jpg" alt="remote" /></picture>
        <p>Hello <a href="javascript:alert(1)">bad link</a>, <a href="http://[::ffff:127.0.0.1]/admin">ssrf link</a>, and <a href="/article">good link</a></p>
      </div>
    `;

    const clean = sanitizeFeedPreviewHtml(dirty, 'https://example.org/post');
    expect(clean).not.toContain('<script');
    expect(clean).not.toContain('<iframe');
    expect(clean).not.toContain('<svg');
    expect(clean).not.toContain('<image');
    expect(clean).not.toContain('<video');
    expect(clean).not.toContain('<picture');
    expect(clean).not.toContain('<img');
    expect(clean).not.toContain('poster=');
    expect(clean).not.toContain('onclick');
    expect(clean).not.toContain('style=');
    expect(clean).not.toContain('javascript:');
    expect(clean).not.toContain('127.0.0.1');
    expect(clean).not.toContain('cdn.example.org');
    expect(clean).not.toContain('tracker.example');
    expect(clean).toContain('href="https://example.org/article"');
    expect(clean).toContain('rel="noopener noreferrer"');
  });
});
