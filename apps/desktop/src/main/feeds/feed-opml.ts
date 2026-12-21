import { JSDOM } from 'jsdom';
import type { FeedSubscription } from '@yomitomo/shared';
import { normalizeFeedUrl, resolveSafeFeedUrl } from './feed-parser';

export type ParsedOpmlFeedItem = {
  feedUrl: string;
  siteUrl?: string;
  title: string;
  folder?: string;
};

export type ParsedOpmlDocument = {
  items: ParsedOpmlFeedItem[];
  invalidCount: number;
};

export function parseOpml(xml: string): ParsedOpmlDocument {
  const trimmed = xml.trim();
  if (!trimmed) return { items: [], invalidCount: 0 };

  let doc: Document;
  try {
    const dom = new JSDOM(trimmed, { contentType: 'text/xml' });
    doc = dom.window.document;
  } catch {
    throw new Error('FEED_OPML_INVALID');
  }

  const root = doc.documentElement;
  if (!root || (root.localName || root.tagName).toLowerCase() !== 'opml') {
    throw new Error('FEED_OPML_INVALID');
  }

  const body = Array.from(root.children).find(
    (child) => (child.localName || child.tagName).toLowerCase() === 'body',
  );
  if (!body) return { items: [], invalidCount: 0 };

  const items: ParsedOpmlFeedItem[] = [];
  let invalidCount = 0;

  const visitOutline = (outline: Element, currentFolder?: string) => {
    const rawXmlUrl =
      outline.getAttribute('xmlUrl') ||
      outline.getAttribute('xmlurl') ||
      outline.getAttribute('url');
    const titleAttr =
      outline.getAttribute('title')?.trim() || outline.getAttribute('text')?.trim() || '';

    if (rawXmlUrl && rawXmlUrl.trim()) {
      const feedUrl = normalizeFeedUrl(rawXmlUrl);
      if (!feedUrl) {
        invalidCount += 1;
        return;
      }
      const rawHtmlUrl = outline.getAttribute('htmlUrl') || outline.getAttribute('htmlurl');
      const siteUrl = resolveSafeFeedUrl(rawHtmlUrl, feedUrl);
      items.push({
        feedUrl,
        siteUrl,
        title: titleAttr || hostnameFromUrl(feedUrl),
        folder: currentFolder,
      });
      return;
    }

    const childOutlines = Array.from(outline.children).filter(
      (child) => (child.localName || child.tagName).toLowerCase() === 'outline',
    );
    if (childOutlines.length === 0) return;

    const nextFolder = titleAttr || currentFolder;
    for (const child of childOutlines) {
      visitOutline(child, nextFolder);
    }
  };

  for (const child of Array.from(body.children)) {
    if ((child.localName || child.tagName).toLowerCase() === 'outline') {
      visitOutline(child, undefined);
    }
  }

  return { items, invalidCount };
}

export function serializeOpml(subscriptions: FeedSubscription[], title = 'Yomitomo Feeds'): string {
  const enabled = subscriptions.filter((sub) => sub.enabled);
  const byFolder = new Map<string, FeedSubscription[]>();
  const ungrouped: FeedSubscription[] = [];

  for (const sub of enabled) {
    const folder = sub.folder?.trim();
    if (folder) {
      const group = byFolder.get(folder) ?? [];
      group.push(sub);
      byFolder.set(folder, group);
    } else {
      ungrouped.push(sub);
    }
  }

  const lines: string[] = [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<opml version="2.0">',
    '  <head>',
    `    <title>${escapeXmlText(title)}</title>`,
    `    <dateCreated>${new Date().toUTCString()}</dateCreated>`,
    '  </head>',
    '  <body>',
  ];

  const sortedFolders = Array.from(byFolder.keys()).toSorted((a, b) => a.localeCompare(b));
  for (const folder of sortedFolders) {
    const feeds = (byFolder.get(folder) ?? []).toSorted((a, b) => a.title.localeCompare(b.title));
    lines.push(`    <outline text="${escapeXmlAttr(folder)}" title="${escapeXmlAttr(folder)}">`);
    for (const feed of feeds) {
      lines.push(`      ${serializeFeedOutline(feed)}`);
    }
    lines.push('    </outline>');
  }

  for (const feed of ungrouped.toSorted((a, b) => a.title.localeCompare(b.title))) {
    lines.push(`    ${serializeFeedOutline(feed)}`);
  }

  lines.push('  </body>', '</opml>', '');
  return lines.join('\n');
}

function serializeFeedOutline(feed: FeedSubscription): string {
  const attrs = [
    'type="rss"',
    `text="${escapeXmlAttr(feed.title)}"`,
    `title="${escapeXmlAttr(feed.title)}"`,
    `xmlUrl="${escapeXmlAttr(feed.feedUrl)}"`,
  ];
  if (feed.siteUrl) {
    attrs.push(`htmlUrl="${escapeXmlAttr(feed.siteUrl)}"`);
  }
  return `<outline ${attrs.join(' ')} />`;
}

function escapeXmlText(value: string): string {
  return value.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

function escapeXmlAttr(value: string): string {
  return escapeXmlText(value).replace(/"/g, '&quot;').replace(/'/g, '&apos;');
}

function hostnameFromUrl(rawUrl: string): string {
  try {
    return new URL(rawUrl).hostname;
  } catch {
    return rawUrl;
  }
}
