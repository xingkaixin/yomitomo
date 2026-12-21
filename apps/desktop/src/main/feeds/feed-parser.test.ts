import { describe, expect, it } from 'vitest';
import { discoverFeedLinksFromHtml, parseFeedDocument } from './feed-parser';

describe('feed-parser', () => {
  it('parses RSS 2.0 feeds with CDATA content, guid, author, and categories', () => {
    const xml = `<?xml version="1.0" encoding="UTF-8"?>
      <rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/" xmlns:dc="http://purl.org/dc/elements/1.1/">
        <channel>
          <title>Local-First Engineering</title>
          <link>https://example.org/blog</link>
          <description>Notes on local-first software</description>
          <item>
            <guid>post-1</guid>
            <title>Designing Calm Triage Inboxes</title>
            <link>https://example.org/blog/calm-triage</link>
            <dc:creator>Ada Lovelace</dc:creator>
            <pubDate>Tue, 10 Dec 2026 09:00:00 GMT</pubDate>
            <description>Short summary of the post.</description>
            <content:encoded><![CDATA[<p>Full <strong>HTML</strong> body.</p>]]></content:encoded>
            <category>Design</category>
          </item>
        </channel>
      </rss>`;

    const parsed = parseFeedDocument(xml, 'https://example.org/rss.xml');
    expect(parsed).not.toBeNull();
    if (!parsed) return;
    expect(parsed.format).toBe('rss');
    expect(parsed.title).toBe('Local-First Engineering');
    expect(parsed.siteUrl).toBe('https://example.org/blog');
    expect(parsed.items).toHaveLength(1);
    expect(parsed.items[0]).toMatchObject({
      entryKey: 'post-1',
      url: 'https://example.org/blog/calm-triage',
      title: 'Designing Calm Triage Inboxes',
      author: 'Ada Lovelace',
      summary: 'Short summary of the post.',
      contentHtml: '<p>Full <strong>HTML</strong> body.</p>',
    });
    expect(parsed.items[0].publishedAt).toBe('2026-12-10T09:00:00.000Z');
  });

  it('parses Atom 1.0 feeds with alternate links and entry content', () => {
    const xml = `<?xml version="1.0" encoding="utf-8"?>
      <feed xmlns="http://www.w3.org/2005/Atom">
        <title>Systems Craft</title>
        <link href="https://systems.example.com/" rel="alternate" />
        <subtitle>Deep dives into storage engines</subtitle>
        <entry>
          <id>urn:uuid:1234</id>
          <title>SQLite B-Tree Indexing</title>
          <link rel="alternate" href="/posts/sqlite-btree" />
          <author><name>Grace Hopper</name></author>
          <published>2026-12-12T12:30:00Z</published>
          <summary>Why standard B-tree indexes suffice for triage.</summary>
          <content type="html">&lt;p&gt;Indexed queries stay fast.&lt;/p&gt;</content>
        </entry>
      </feed>`;

    const parsed = parseFeedDocument(xml, 'https://systems.example.com/atom.xml');
    expect(parsed).not.toBeNull();
    if (!parsed) return;
    expect(parsed.format).toBe('atom');
    expect(parsed.title).toBe('Systems Craft');
    expect(parsed.items).toHaveLength(1);
    expect(parsed.items[0]).toMatchObject({
      entryKey: 'urn:uuid:1234',
      url: 'https://systems.example.com/posts/sqlite-btree',
      title: 'SQLite B-Tree Indexing',
      author: 'Grace Hopper',
      contentHtml: '<p>Indexed queries stay fast.</p>',
    });
  });

  it('parses JSON Feed 1.1 documents', () => {
    const json = JSON.stringify({
      version: 'https://jsonfeed.org/version/1.1',
      title: 'JSON Dispatch',
      home_page_url: 'https://dispatch.example.net',
      items: [
        {
          id: 'item-42',
          url: 'https://dispatch.example.net/42',
          title: 'Conditional Requests with ETag',
          content_html: '<p>Send If-None-Match.</p>',
          summary: 'Save bandwidth with 304 responses.',
          date_published: '2026-12-14T08:00:00Z',
          authors: [{ name: 'Ken Thompson' }],
        },
      ],
    });

    const parsed = parseFeedDocument(json, 'https://dispatch.example.net/feed.json');
    expect(parsed).not.toBeNull();
    if (!parsed) return;
    expect(parsed.format).toBe('json');
    expect(parsed.title).toBe('JSON Dispatch');
    expect(parsed.items).toHaveLength(1);
    expect(parsed.items[0]).toMatchObject({
      entryKey: 'item-42',
      url: 'https://dispatch.example.net/42',
      author: 'Ken Thompson',
      contentHtml: '<p>Send If-None-Match.</p>',
    });
  });

  it('drops entry URLs pointing to localhost or private networks', () => {
    const json = JSON.stringify({
      version: 'https://jsonfeed.org/version/1.1',
      title: 'Mixed Feed',
      items: [
        {
          id: 'private-item',
          url: 'http://127.0.0.1:8080/internal-admin',
          title: 'Private Target',
        },
        {
          id: 'public-item',
          url: 'https://public.example.org/article',
          title: 'Public Target',
        },
      ],
    });

    const parsed = parseFeedDocument(json, 'https://public.example.org/feed.json');
    expect(parsed).not.toBeNull();
    if (!parsed) return;
    expect(parsed.items[0].url).toBeUndefined();
    expect(parsed.items[1].url).toBe('https://public.example.org/article');
  });

  it('discovers public alternate feed links from HTML while filtering private URLs', () => {
    const html = `<!doctype html>
      <html>
        <head>
          <link rel="alternate" type="application/rss+xml" title="Blog RSS" href="/rss.xml" />
          <link rel="alternate" type="application/feed+json" href="https://blog.example.org/feed.json" />
          <link rel="alternate" type="application/atom+xml" href="http://localhost:3000/atom.xml" />
          <link rel="stylesheet" href="/style.css" />
        </head>
      </html>`;

    const links = discoverFeedLinksFromHtml(html, 'https://blog.example.org/posts');
    expect(links.map((link) => link.url)).toEqual([
      'https://blog.example.org/rss.xml',
      'https://blog.example.org/feed.json',
    ]);
  });
});
