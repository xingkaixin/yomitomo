import { describe, expect, it } from 'vitest';
import { parseReadingListContent } from './reading-list-parser';

describe('parseReadingListContent', () => {
  it('parses Pocket, Instapaper, Readwise, Matter, and Raindrop CSV exports with deduplication', () => {
    const pocketCsv = [
      'title,url,time_added,cursor,tags,status',
      '"Deep Work, Notes",https://example.com/deep-work,1700000000,,productivity,unread',
      '"Duplicate",https://example.com/deep-work,1700000001,,productivity,unread',
      '"Local Script",javascript:alert(1),1700000002,,,unread',
    ].join('\n');

    const pocket = parseReadingListContent(pocketCsv, { fileName: 'pocket-export.csv' });
    expect(pocket.format).toBe('csv');
    expect(pocket.entries).toEqual([
      { url: 'https://example.com/deep-work', title: 'Deep Work, Notes' },
    ]);
    expect(pocket.duplicateCount).toBe(1);
    expect(pocket.invalidLines).toHaveLength(1);

    const instapaperCsv = [
      'URL,Title,Selection,Folder,Timestamp',
      'https://example.org/instapaper-1,"Instapaper Article","",Unread,1700000000',
    ].join('\n');
    const instapaper = parseReadingListContent(instapaperCsv, { fileName: 'instapaper.csv' });
    expect(instapaper.entries).toEqual([
      { url: 'https://example.org/instapaper-1', title: 'Instapaper Article' },
    ]);

    const readwiseCsv = [
      'Title,Source URL,Category',
      '"Readwise Essay",https://readwise.example.com/essay,article',
    ].join('\n');
    const readwise = parseReadingListContent(readwiseCsv, { fileName: 'readwise.csv' });
    expect(readwise.entries).toEqual([
      { url: 'https://readwise.example.com/essay', title: 'Readwise Essay' },
    ]);

    const raindropCsv = [
      'id,title,note,excerpt,url,folder,tags,created',
      '1,"Raindrop Item","","",https://raindrop.example.com/item,Unsorted,"",2026-01-01',
    ].join('\n');
    const raindrop = parseReadingListContent(raindropCsv, { fileName: 'raindrop.csv' });
    expect(raindrop.entries).toEqual([
      { url: 'https://raindrop.example.com/item', title: 'Raindrop Item' },
    ]);
  });

  it('parses OPML/XML reading lists and decodes XML entities', () => {
    const opml = `<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0">
  <body>
    <outline text="Tech" title="Tech">
      <outline text="Article &amp; Notes" htmlUrl="https://example.com/a?x=1&amp;y=2" />
      <outline title="Feed Only" xmlUrl="https://example.com/feed.xml" />
    </outline>
  </body>
</opml>`;

    const result = parseReadingListContent(opml, { fileName: 'subscriptions.opml' });
    expect(result.format).toBe('opml');
    expect(result.entries).toEqual([
      { url: 'https://example.com/a?x=1&y=2', title: 'Article & Notes' },
      { url: 'https://example.com/feed.xml', title: 'Feed Only' },
    ]);
  });

  it('parses Netscape browser bookmark HTML and ignores non-http(s) links', () => {
    const bookmarksHtml = `<!DOCTYPE NETSCAPE-Bookmark-file-1>
<DL><p>
  <DT><A HREF="https://example.com/bookmarked-1">First Bookmark</A>
  <DT><A HREF="javascript:alert(1)">Bookmarklet</A>
  <DT><A HREF="chrome://settings">Chrome Settings</A>
  <DT><A HREF="http://example.org/bookmarked-2">Second &amp; Final</A>
</DL><p>`;

    const result = parseReadingListContent(bookmarksHtml, { fileName: 'bookmarks.html' });
    expect(result.format).toBe('bookmarks-html');
    expect(result.entries).toEqual([
      { url: 'https://example.com/bookmarked-1', title: 'First Bookmark' },
      { url: 'http://example.org/bookmarked-2', title: 'Second & Final' },
    ]);
  });

  it('parses multi-line URL paste, flags invalid lines, deduplicates, and enforces maxUrls', () => {
    const input = [
      '# My reading list',
      'https://example.com/one',
      'not a valid url',
      'ftp://example.com/file',
      'https://example.com/one',
      'https://example.com/two',
      'https://example.com/three',
    ].join('\n');

    const result = parseReadingListContent(input, { format: 'lines', maxUrls: 2 });
    expect(result.entries).toEqual([
      { url: 'https://example.com/one' },
      { url: 'https://example.com/two' },
    ]);
    expect(result.duplicateCount).toBe(1);
    expect(result.truncated).toBe(true);
    expect(result.totalValidBeforeLimit).toBe(3);
    expect(result.invalidLines).toEqual([
      { lineNumber: 3, raw: 'not a valid url' },
      { lineNumber: 4, raw: 'ftp://example.com/file' },
    ]);
  });
});
