import { JSDOM } from 'jsdom';
import { hashText, isRecord, stringField, type FeedFormat } from '@yomitomo/shared';
import { isAllowedRenderedImportUrl } from '../articles/article-import-url-guard';

export type ParsedFeedItem = {
  entryKey: string;
  url?: string;
  title: string;
  author?: string;
  summary?: string;
  contentHtml?: string;
  publishedAt?: string;
};

export type ParsedFeed = {
  format: FeedFormat;
  title: string;
  siteUrl?: string;
  description?: string;
  items: ParsedFeedItem[];
};

export type DiscoveredFeedLink = {
  url: string;
  title?: string;
  type?: string;
};

const FEED_LINK_TYPES = new Set([
  'application/rss+xml',
  'application/atom+xml',
  'application/feed+json',
  'application/json',
  'text/xml',
  'application/xml',
]);

export function normalizeFeedUrl(rawUrl: string): string | null {
  const trimmed = rawUrl.trim();
  if (!trimmed) return null;
  const candidate = /^[a-z][a-z0-9+.-]*:/i.test(trimmed) ? trimmed : `https://${trimmed}`;
  let parsed: URL;
  try {
    parsed = new URL(candidate);
  } catch {
    return null;
  }
  if (parsed.username || parsed.password) return null;
  parsed.hash = '';
  const href = parsed.href;
  return isAllowedRenderedImportUrl(href) ? href : null;
}

export function resolveSafeFeedUrl(
  rawUrl: string | null | undefined,
  baseUrl: string,
): string | undefined {
  const trimmed = rawUrl?.trim();
  if (!trimmed) return undefined;
  let parsed: URL;
  try {
    parsed = new URL(trimmed, baseUrl);
  } catch {
    return undefined;
  }
  if (parsed.username || parsed.password) return undefined;
  const href = parsed.href;
  return isAllowedRenderedImportUrl(href) ? href : undefined;
}

export function parseFeedDocument(
  rawText: string,
  feedUrl: string,
  contentType?: string,
): ParsedFeed | null {
  const trimmed = rawText.trim();
  if (!trimmed) return null;

  const loweredType = (contentType || '').toLowerCase();
  if (loweredType.includes('json') || trimmed.startsWith('{')) {
    const jsonFeed = tryParseJsonFeed(trimmed, feedUrl);
    if (jsonFeed) return jsonFeed;
  }

  return tryParseXmlFeed(trimmed, feedUrl);
}

export function discoverFeedLinksFromHtml(html: string, pageUrl: string): DiscoveredFeedLink[] {
  const dom = new JSDOM(html, { url: pageUrl });
  const document = dom.window.document;
  const links = Array.from(document.querySelectorAll('link[rel]'));
  const seen = new Set<string>();
  const discovered: DiscoveredFeedLink[] = [];

  for (const link of links) {
    const relTokens = (link.getAttribute('rel') || '').toLowerCase().split(/\s+/).filter(Boolean);
    if (!relTokens.includes('alternate')) continue;

    const rawType = (link.getAttribute('type') || '').toLowerCase().split(';')[0]?.trim() || '';
    if (!FEED_LINK_TYPES.has(rawType)) continue;

    const href = resolveSafeFeedUrl(link.getAttribute('href'), pageUrl);
    if (!href || seen.has(href)) continue;
    seen.add(href);

    discovered.push({
      url: href,
      title: link.getAttribute('title')?.trim() || undefined,
      type: rawType || undefined,
    });
  }

  // Prefer explicit RSS/Atom/JSON Feed types over generic XML/JSON
  return discovered.toSorted((a, b) => feedTypePriority(a.type) - feedTypePriority(b.type));
}

function feedTypePriority(type?: string): number {
  if (type === 'application/rss+xml') return 0;
  if (type === 'application/atom+xml') return 1;
  if (type === 'application/feed+json') return 2;
  if (type === 'application/json') return 3;
  return 4;
}

function tryParseJsonFeed(rawText: string, feedUrl: string): ParsedFeed | null {
  let parsed: unknown;
  try {
    parsed = JSON.parse(rawText);
  } catch {
    return null;
  }
  if (!isRecord(parsed)) return null;
  const version = stringField(parsed.version);
  if (!version.startsWith('https://jsonfeed.org/version/')) return null;

  const title = stringField(parsed.title).trim() || hostnameFallback(feedUrl);
  const siteUrl = resolveSafeFeedUrl(stringField(parsed.home_page_url), feedUrl);
  const description = stringField(parsed.description).trim() || undefined;
  const rawItems = Array.isArray(parsed.items) ? parsed.items : [];
  const items: ParsedFeedItem[] = [];

  for (const rawItem of rawItems) {
    if (!isRecord(rawItem)) continue;
    const url = resolveSafeFeedUrl(
      stringField(rawItem.url) || stringField(rawItem.external_url),
      siteUrl || feedUrl,
    );
    const contentHtml = stringField(rawItem.content_html).trim() || undefined;
    const contentText = stringField(rawItem.content_text).trim() || undefined;
    const summaryText =
      stringField(rawItem.summary).trim() ||
      extractPlainExcerpt(contentHtml || contentText) ||
      undefined;
    const itemTitle =
      stringField(rawItem.title).trim() || truncateText(summaryText || url || 'Untitled', 120);
    const rawId = stringField(rawItem.id).trim();
    const entryKey = rawId || url || hashText(`${itemTitle}\n${summaryText || ''}`);
    const author = extractJsonFeedAuthor(rawItem);
    const publishedAt = normalizeDate(
      stringField(rawItem.date_published) || stringField(rawItem.date_modified),
    );

    items.push({
      entryKey,
      url,
      title: itemTitle,
      author,
      summary: summaryText,
      contentHtml: contentHtml || (contentText ? plainTextToHtml(contentText) : undefined),
      publishedAt,
    });
  }

  return {
    format: 'json',
    title,
    siteUrl,
    description,
    items,
  };
}

function extractJsonFeedAuthor(rawItem: Record<string, unknown>): string | undefined {
  if (Array.isArray(rawItem.authors)) {
    const names = rawItem.authors
      .map((author) => (isRecord(author) ? stringField(author.name).trim() : ''))
      .filter(Boolean);
    if (names.length > 0) return names.join(', ');
  }
  if (isRecord(rawItem.author)) {
    const name = stringField(rawItem.author.name).trim();
    if (name) return name;
  }
  return undefined;
}

function tryParseXmlFeed(rawText: string, feedUrl: string): ParsedFeed | null {
  let doc: Document;
  try {
    const dom = new JSDOM(rawText, { contentType: 'text/xml' });
    doc = dom.window.document;
  } catch {
    return null;
  }

  const root = doc.documentElement;
  if (!root) return null;
  const rootName = localTagName(root);

  if (rootName === 'feed') {
    return parseAtomDocument(root, feedUrl);
  }
  if (rootName === 'rss' || rootName === 'rdf') {
    return parseRssDocument(root, feedUrl);
  }
  return null;
}

function parseAtomDocument(root: Element, feedUrl: string): ParsedFeed {
  const title = childText(root, 'title') || hostnameFallback(feedUrl);
  const description = childText(root, 'subtitle') || undefined;
  const siteUrl = findAtomLink(root, feedUrl);
  const feedAuthor = extractAtomAuthor(root);
  const entries = directChildrenByLocalName(root, 'entry');
  const items: ParsedFeedItem[] = [];

  for (const entry of entries) {
    const url = findAtomLink(entry, siteUrl || feedUrl);
    const contentEl = firstChildByLocalName(entry, 'content');
    const summaryEl = firstChildByLocalName(entry, 'summary');
    const contentRaw = contentEl?.textContent?.trim() || undefined;
    const summaryRaw = summaryEl?.textContent?.trim() || undefined;
    const contentHtml =
      contentRaw && (contentEl?.getAttribute('type') || 'text').toLowerCase() !== 'text'
        ? contentRaw
        : contentRaw
          ? plainTextToHtml(contentRaw)
          : summaryRaw
            ? (summaryEl?.getAttribute('type') || 'text').toLowerCase() !== 'text'
              ? summaryRaw
              : plainTextToHtml(summaryRaw)
            : undefined;
    const summary = extractPlainExcerpt(summaryRaw || contentRaw) || undefined;
    const itemTitle = childText(entry, 'title') || truncateText(summary || url || 'Untitled', 120);
    const id = childText(entry, 'id');
    const entryKey = id || url || hashText(`${itemTitle}\n${summary || ''}`);
    const author = extractAtomAuthor(entry) || feedAuthor;
    const publishedAt = normalizeDate(childText(entry, 'published') || childText(entry, 'updated'));

    items.push({
      entryKey,
      url,
      title: itemTitle,
      author,
      summary,
      contentHtml,
      publishedAt,
    });
  }

  return {
    format: 'atom',
    title,
    siteUrl,
    description,
    items,
  };
}

function parseRssDocument(root: Element, feedUrl: string): ParsedFeed | null {
  const channel = firstChildByLocalName(root, 'channel') || root;
  const title = childText(channel, 'title') || hostnameFallback(feedUrl);
  const description = childText(channel, 'description') || undefined;
  const siteUrl = resolveSafeFeedUrl(childText(channel, 'link'), feedUrl);

  const channelItems = directChildrenByLocalName(channel, 'item');
  const rdfItems = channelItems.length > 0 ? channelItems : directChildrenByLocalName(root, 'item');
  const items: ParsedFeedItem[] = [];

  for (const item of rdfItems) {
    const url = resolveSafeFeedUrl(childText(item, 'link'), siteUrl || feedUrl);
    const encoded = childText(item, 'encoded');
    const descriptionRaw = childText(item, 'description');
    const contentHtml = encoded || descriptionRaw || undefined;
    const summary = extractPlainExcerpt(descriptionRaw || encoded) || undefined;
    const itemTitle = childText(item, 'title') || truncateText(summary || url || 'Untitled', 120);
    const guid = childText(item, 'guid');
    const entryKey = guid || url || hashText(`${itemTitle}\n${summary || ''}`);
    const author = childText(item, 'creator') || childText(item, 'author') || undefined;
    const publishedAt = normalizeDate(
      childText(item, 'pubDate') || childText(item, 'date') || childText(item, 'published'),
    );

    items.push({
      entryKey,
      url,
      title: itemTitle,
      author,
      summary,
      contentHtml,
      publishedAt,
    });
  }

  return {
    format: 'rss',
    title,
    siteUrl,
    description,
    items,
  };
}

function findAtomLink(parent: Element, baseUrl: string): string | undefined {
  const links = directChildrenByLocalName(parent, 'link');
  let fallbackHref: string | undefined;
  for (const link of links) {
    const href = resolveSafeFeedUrl(link.getAttribute('href'), baseUrl);
    if (!href) continue;
    const rel = (link.getAttribute('rel') || 'alternate').toLowerCase();
    if (rel === 'alternate') return href;
    if (!fallbackHref && rel !== 'self') fallbackHref = href;
  }
  return fallbackHref;
}

function extractAtomAuthor(parent: Element): string | undefined {
  const authors = directChildrenByLocalName(parent, 'author');
  const names = authors
    .map((author) => childText(author, 'name') || author.textContent?.trim() || '')
    .filter(Boolean);
  return names.length > 0 ? names.join(', ') : undefined;
}

function localTagName(element: Element): string {
  const raw = element.localName || element.tagName || '';
  const colonIndex = raw.indexOf(':');
  return (colonIndex === -1 ? raw : raw.slice(colonIndex + 1)).toLowerCase();
}

function directChildrenByLocalName(parent: Element, name: string): Element[] {
  const target = name.toLowerCase();
  const result: Element[] = [];
  for (const child of Array.from(parent.children)) {
    if (localTagName(child) === target) result.push(child);
  }
  return result;
}

function firstChildByLocalName(parent: Element, name: string): Element | undefined {
  const target = name.toLowerCase();
  for (const child of Array.from(parent.children)) {
    if (localTagName(child) === target) return child;
  }
  return undefined;
}

function childText(parent: Element, name: string): string {
  return firstChildByLocalName(parent, name)?.textContent?.trim() || '';
}

function normalizeDate(raw: string): string | undefined {
  const trimmed = raw.trim();
  if (!trimmed) return undefined;
  const timestamp = Date.parse(trimmed);
  if (!Number.isFinite(timestamp)) return undefined;
  return new Date(timestamp).toISOString();
}

function extractPlainExcerpt(raw?: string): string {
  if (!raw) return '';
  const stripped = raw
    .replace(/<script\b[\s\S]*?<\/script>/gi, ' ')
    .replace(/<style\b[\s\S]*?<\/style>/gi, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/&nbsp;/gi, ' ')
    .replace(/&amp;/gi, '&')
    .replace(/&lt;/gi, '<')
    .replace(/&gt;/gi, '>')
    .replace(/&quot;/gi, '"')
    .replace(/&#39;/gi, "'")
    .replace(/\s+/g, ' ')
    .trim();
  return truncateText(stripped, 280);
}

function truncateText(value: string, maxLength: number): string {
  if (value.length <= maxLength) return value;
  return `${value.slice(0, maxLength - 1).trimEnd()}…`;
}

function plainTextToHtml(text: string): string {
  const escaped = text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  return escaped
    .split(/\n{2,}/)
    .map((paragraph) => `<p>${paragraph.replace(/\n/g, '<br />')}</p>`)
    .join('');
}

function hostnameFallback(rawUrl: string): string {
  try {
    return new URL(rawUrl).hostname;
  } catch {
    return rawUrl;
  }
}
