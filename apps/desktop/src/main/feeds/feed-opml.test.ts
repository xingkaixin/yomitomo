import { describe, expect, it } from 'vitest';
import type { FeedSubscription } from '@yomitomo/shared';
import { parseOpml, serializeOpml } from './feed-opml';

describe('feed-opml', () => {
  it('parses nested OPML folders and rejects private/local URLs', () => {
    const opml = `<?xml version="1.0" encoding="UTF-8"?>
      <opml version="2.0">
        <head><title>Reader Subscriptions</title></head>
        <body>
          <outline text="Engineering" title="Engineering">
            <outline text="Systems Blog" title="Systems Blog" type="rss" xmlUrl="https://systems.example.org/rss.xml" htmlUrl="https://systems.example.org" />
            <outline text="Local SSRF" type="rss" xmlUrl="http://127.0.0.1/feed.xml" />
          </outline>
          <outline text="Ungrouped Feed" type="rss" xmlUrl="https://essays.example.com/atom.xml" />
        </body>
      </opml>`;

    const result = parseOpml(opml);
    expect(result.invalidCount).toBe(1);
    expect(result.items).toEqual([
      {
        feedUrl: 'https://systems.example.org/rss.xml',
        siteUrl: 'https://systems.example.org/',
        title: 'Systems Blog',
        folder: 'Engineering',
      },
      {
        feedUrl: 'https://essays.example.com/atom.xml',
        siteUrl: undefined,
        title: 'Ungrouped Feed',
        folder: undefined,
      },
    ]);
  });

  it('serializes subscriptions to valid OPML 2.0 and round-trips folders and titles', () => {
    const subscriptions: FeedSubscription[] = [
      {
        id: 'sub-1',
        feedUrl: 'https://design.example.org/rss.xml',
        siteUrl: 'https://design.example.org/',
        title: 'Design & Craft',
        folder: 'Design',
        pollIntervalMinutes: 60,
        enabled: true,
        unreadCount: 3,
        createdAt: '2026-12-01T00:00:00.000Z',
        updatedAt: '2026-12-01T00:00:00.000Z',
      },
      {
        id: 'sub-2',
        feedUrl: 'https://notes.example.net/feed.json',
        title: 'Independent Notes',
        pollIntervalMinutes: 60,
        enabled: true,
        unreadCount: 0,
        createdAt: '2026-12-01T00:00:00.000Z',
        updatedAt: '2026-12-01T00:00:00.000Z',
      },
    ];

    const xml = serializeOpml(subscriptions);
    expect(xml).toContain('<opml version="2.0">');
    expect(xml).toContain('Design &amp; Craft');

    const reparsed = parseOpml(xml);
    expect(reparsed.invalidCount).toBe(0);
    expect(reparsed.items).toEqual([
      {
        feedUrl: 'https://design.example.org/rss.xml',
        siteUrl: 'https://design.example.org/',
        title: 'Design & Craft',
        folder: 'Design',
      },
      {
        feedUrl: 'https://notes.example.net/feed.json',
        siteUrl: undefined,
        title: 'Independent Notes',
        folder: undefined,
      },
    ]);
  });
});
