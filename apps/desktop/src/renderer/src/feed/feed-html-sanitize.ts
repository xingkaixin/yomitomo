import { sanitizeArticleContentHtml } from '@yomitomo/core/article-content-html';

const PRIVATE_IPV4_PATTERNS = [
  /^0\./,
  /^10\./,
  /^127\./,
  /^169\.254\./,
  /^172\.(?:1[6-9]|2\d|3[01])\./,
  /^192\.168\./,
  /^(?:22[4-9]|23\d|24\d|25[0-5])\./,
];

const FORBIDDEN_PREVIEW_TAGS =
  'script, style, iframe, object, embed, form, input, button, textarea, select, link, meta, base';

export function isSafePublicFeedResourceUrl(rawUrl: string, baseUrl?: string): string | null {
  const trimmed = rawUrl.trim();
  if (!trimmed) return null;
  let parsed: URL;
  try {
    parsed = baseUrl ? new URL(trimmed, baseUrl) : new URL(trimmed);
  } catch {
    return null;
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return null;

  const host = parsed.hostname
    .toLowerCase()
    .replace(/^\[|\]$/g, '')
    .replace(/\.+$/, '');
  if (!host || host === 'localhost' || host.endsWith('.localhost')) return null;
  if (
    host === '::' ||
    host === '::1' ||
    host.startsWith('fe80:') ||
    host.startsWith('fc') ||
    host.startsWith('fd')
  ) {
    return null;
  }
  if (PRIVATE_IPV4_PATTERNS.some((pattern) => pattern.test(host))) return null;
  return parsed.href;
}

export function sanitizeFeedPreviewHtml(html: string, baseUrl?: string): string {
  if (!html.trim()) return '';
  if (typeof document === 'undefined') return '';

  const sanitized = sanitizeArticleContentHtml(
    document,
    html,
    baseUrl ?? 'https://example.invalid/',
  );
  const container = document.createElement('div');
  container.innerHTML = sanitized;

  container.querySelectorAll(FORBIDDEN_PREVIEW_TAGS).forEach((el) => el.remove());

  container.querySelectorAll<HTMLElement>('*').forEach((el) => {
    el.removeAttribute('style');
    el.removeAttribute('srcdoc');
    const tag = el.tagName.toLowerCase();

    if (tag === 'a') {
      const href = el.getAttribute('href');
      const safe = href ? isSafePublicFeedResourceUrl(href, baseUrl) : null;
      if (safe) {
        el.setAttribute('href', safe);
        el.setAttribute('rel', 'noopener noreferrer');
        el.setAttribute('target', '_blank');
      } else {
        el.removeAttribute('href');
      }
    }

    if (tag === 'img' || tag === 'source' || tag === 'video' || tag === 'audio') {
      const src = el.getAttribute('src');
      if (src !== null) {
        const safe = isSafePublicFeedResourceUrl(src, baseUrl);
        if (safe) {
          el.setAttribute('src', safe);
        } else {
          el.removeAttribute('src');
          if (tag === 'img') el.remove();
        }
      }
      if (el.hasAttribute('srcset')) {
        el.removeAttribute('srcset');
      }
      if (tag === 'img') {
        el.setAttribute('loading', 'lazy');
        el.setAttribute('referrerpolicy', 'no-referrer');
      }
    }
  });

  return container.innerHTML;
}
