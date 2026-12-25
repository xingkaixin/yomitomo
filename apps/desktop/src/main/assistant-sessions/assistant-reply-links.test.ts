import { afterEach, describe, expect, it, vi } from 'vitest';
import * as core from '@yomitomo/core';
import type { Annotation, ArticleRecord } from '@yomitomo/shared';
import * as readableRanges from './assistant-readable-ranges';
import {
  resolveArticleReplyLinks,
  resolveReplyLinks,
  type ReplyDiscussion,
} from './assistant-reply-links';

const { buildEpubBookIndex } = core;

afterEach(() => {
  vi.restoreAllMocks();
});

const snapshot = { text: '第一段。\n\n游戏#1：搞笑版', sections: [] };
const findDiscussion = (id: string): ReplyDiscussion | undefined => {
  if (id === 'comment_1' || id === 'annotation_1') {
    return {
      annotationId: 'annotation_1',
      quote: '一句话故事的四个要素',
      anchor: { exact: '第一段。', prefix: '', suffix: '', start: 0, end: 4 },
    };
  }
  if (id === 'comment_future' || id === 'annotation_future') {
    return {
      annotationId: 'annotation_future',
      quote: '后章秘密剧透',
      anchor: { exact: '游戏#1：搞笑版', prefix: '', suffix: '', start: 6, end: 14 },
    };
  }
  return undefined;
};

describe('resolveReplyLinks', () => {
  it('replaces paragraph ids embedded in link labels, including saved links', () => {
    expect(
      resolveReplyLinks(
        '见[第 b2 段](#b2)，以及[段落 b1–b2](#passage:0-14)，[序言](#passage:0-4)。',
        snapshot,
        findDiscussion,
      ),
    ).toBe(
      '见[「游戏#1：搞笑版」](#passage:6-14)，以及[「第一段。 游戏#1：搞笑版」](#passage:0-14)，[序言](#passage:0-4)。',
    );
  });

  it('turns paragraph ranges into one source link with a readable label', () => {
    expect(
      resolveReplyLinks('b1-b2、B1–B2、[b1-b2]、[两段证据](#b1-b2)', snapshot, findDiscussion),
    ).toBe(
      '[「第一段。」](#passage:0-14)、[「第一段。」](#passage:0-14)、[「第一段。」](#passage:0-14)、[两段证据](#passage:0-14)',
    );
  });

  it('turns paragraph and discussion links into in-app links', () => {
    const text = resolveReplyLinks(
      '见[小标题](#b2)，也见[另一条讨论](#comment_1)，[旧段落](#b9) 已不存在。',
      snapshot,
      findDiscussion,
    );

    expect(text).toBe(
      '见[小标题](#passage:6-14)，也见[另一条讨论](#discussion:annotation_1)，旧段落 已不存在。',
    );
  });

  it('labels bare and bracketed ids with the text they cite', () => {
    const text = resolveReplyLinks(
      '原文在 b2 只给了标题，[b1] 到 [b2](#b2) 之间，批注 comment_1 也提到，b9 和 web3 不变。',
      snapshot,
      findDiscussion,
    );

    expect(text).toBe(
      '原文在 [「游戏#1：搞笑版」](#passage:6-14) 只给了标题，[「第一段。」](#passage:0-4) 到 ' +
        '[「游戏#1：搞笑版」](#passage:6-14) 之间，批注 [「一句话故事的四个要素」](#discussion:annotation_1) 也提到，' +
        'b9 和 web3 不变。',
    );
  });

  it('does not resolve out-of-range passages or discussions when visibleRanges is set', () => {
    const text = resolveReplyLinks(
      '可读 b1 和 comment_1；超范围 b2、[后章](#b2)、b1-b2、comment_future、[后章讨论](#comment_future)、[剧透](#passage:6-14)、[剧透讨论](#discussion:annotation_future)。',
      snapshot,
      findDiscussion,
      [{ textStart: 0, textEnd: 4 }],
    );

    expect(text).toBe(
      '可读 [「第一段。」](#passage:0-4) 和 [「一句话故事的四个要素」](#discussion:annotation_1)；' +
        '超范围 b2、后章、b1-b2、comment_future、后章讨论、剧透、剧透讨论。',
    );
    expect(text).not.toContain('游戏#1：搞笑版');
    expect(text).not.toContain('后章秘密剧透');
    expect(text).not.toContain('#passage:6-14');
    expect(text).not.toContain('#discussion:annotation_future');
  });

  it('keeps future references restricted when reopening an EPUB annotation', () => {
    const timestamp = '2026-08-01T00:00:00.000Z';
    const annotation: Annotation = {
      id: 'annotation_1',
      anchor: findDiscussion('annotation_1')!.anchor!,
      author: { kind: 'user', username: 'reader' },
      color: '#888888',
      createdAt: timestamp,
      updatedAt: timestamp,
      comments: [
        {
          id: 'comment_agent',
          author: { kind: 'agent', agentId: 'agent_1', username: 'assistant' },
          content: resolveReplyLinks('见 b1、b2 和 comment_future', snapshot, findDiscussion, [
            { textStart: 0, textEnd: 4 },
          ]),
          createdAt: timestamp,
        },
      ],
    };
    const article: ArticleRecord = {
      id: 'book',
      url: 'local://book',
      canonicalUrl: 'local://book',
      title: 'Book',
      sourceType: 'ebook',
      contentHash: 'book',
      createdAt: timestamp,
      updatedAt: timestamp,
      ebook: {
        metadata: { format: 'epub', fileName: 'book.epub', fileSize: 1 },
        chapters: [],
        index: buildEpubBookIndex({
          articleId: 'book',
          chapters: [
            { id: 'c1', title: 'First', paragraphs: ['第一段。'] },
            { id: 'c2', title: 'Future', paragraphs: ['游戏#1：搞笑版'] },
          ],
        }),
      },
      annotations: [
        annotation,
        {
          ...annotation,
          id: 'annotation_future',
          anchor: findDiscussion('annotation_future')!.anchor!,
          comments: [{ ...annotation.comments[0], id: 'comment_future', content: '后章讨论' }],
        },
        {
          ...annotation,
          id: 'annotation_saved',
          comments: [
            { ...annotation.comments[0], id: 'comment_plain', content: '先说第一段。' },
            { ...annotation.comments[0], id: 'comment_saved', content: '[后文](#passage:6-14)' },
          ],
        },
      ],
    };

    const reopened = resolveArticleReplyLinks(article, snapshot);
    expect(reopened.annotations[0].comments[0].content).toBe(annotation.comments[0].content);
    expect(reopened.annotations[2].comments[1].content).toBe('后文');
  });

  it('clips partially visible blocks and drops whitespace-only slices', () => {
    const partialSnapshot = { text: 'Alpha   Beta\n\nGamma   Delta', sections: [] };
    // Range covers "  Beta" (6..12) inside b1 (0..12) and "Gamma  " (14..21) inside b2 (14..27).
    expect(
      resolveReplyLinks('见 b1、b2 和 b1-b2', partialSnapshot, () => undefined, [
        { textStart: 6, textEnd: 12 },
        { textStart: 14, textEnd: 21 },
      ]),
    ).toBe(
      '见 [「Beta」](#passage:8-12)、[「Gamma」](#passage:14-19) 和 [「Beta」](#passage:8-19)',
    );

    // Range covers only the spaces between Alpha and Beta (5..8): trimmed slice is empty, so drop.
    expect(
      resolveReplyLinks('见 b1 和 [空白](#b1)', partialSnapshot, () => undefined, [
        { textStart: 5, textEnd: 8 },
      ]),
    ).toBe('见 b1 和 空白');
  });

  it('shares one text index, uses first-match-wins discussion map, and skips user-only annotations', () => {
    const timestamp = '2026-08-01T00:00:00.000Z';
    const indexSpy = vi.spyOn(core, 'createArticleTextIndex');
    const visibleRangesSpy = vi.spyOn(readableRanges, 'visibleRanges');

    const userOnly: Annotation = {
      id: 'annotation_user_only',
      anchor: { exact: '用户划线', prefix: '', suffix: '', start: 0, end: 4 },
      author: { kind: 'user', username: 'reader' },
      color: '#888888',
      createdAt: timestamp,
      updatedAt: timestamp,
      comments: [
        {
          id: 'comment_dup',
          author: { kind: 'user', username: 'reader' },
          content: '保持 b1 原样不改写',
          createdAt: timestamp,
        },
      ],
    };
    const firstAgent: Annotation = {
      id: 'annotation_1',
      anchor: { exact: '第一段。', prefix: '', suffix: '', start: 0, end: 4 },
      author: { kind: 'user', username: 'reader' },
      color: '#888888',
      createdAt: timestamp,
      updatedAt: timestamp,
      comments: [
        {
          id: 'comment_agent_1',
          author: { kind: 'agent', agentId: 'agent_1', username: 'assistant' },
          content: '参考 b1 和 comment_dup',
          createdAt: timestamp,
        },
      ],
    };
    const secondAgent: Annotation = {
      id: 'annotation_2',
      anchor: { exact: '游戏#1：搞笑版', prefix: '', suffix: '', start: 6, end: 14 },
      author: { kind: 'user', username: 'reader' },
      color: '#888888',
      createdAt: timestamp,
      updatedAt: timestamp,
      comments: [
        {
          id: 'comment_dup',
          author: { kind: 'user', username: 'reader' },
          content: '重复 comment id 晚于 userOnly',
          createdAt: timestamp,
        },
        {
          id: 'comment_agent_2',
          author: { kind: 'agent', agentId: 'agent_1', username: 'assistant' },
          content: '参考 b2、annotation_1 和 comment_dup',
          createdAt: timestamp,
        },
      ],
    };
    const article: ArticleRecord = {
      id: 'article-multi',
      url: 'https://example.com/multi',
      canonicalUrl: 'https://example.com/multi',
      title: 'Multi',
      sourceType: 'web',
      contentHash: 'multi',
      createdAt: timestamp,
      updatedAt: timestamp,
      annotations: [userOnly, firstAgent, secondAgent],
    };

    const resolved = resolveArticleReplyLinks(article, snapshot);

    expect(resolved.annotations[0]).toBe(userOnly);
    expect(resolved.annotations[1].comments[0].content).toBe(
      '参考 [「第一段。」](#passage:0-4) 和 [「用户划线」](#discussion:annotation_user_only)',
    );
    expect(resolved.annotations[2].comments[1].content).toBe(
      '参考 [「游戏#1：搞笑版」](#passage:6-14)、[「第一段。」](#discussion:annotation_1) 和 [「用户划线」](#discussion:annotation_user_only)',
    );
    expect(indexSpy).toHaveBeenCalledTimes(1);
    expect(visibleRangesSpy).toHaveBeenCalledTimes(2);
  });

  it('does not build the text index when agent comments contain no block citations', () => {
    const timestamp = '2026-08-01T00:00:00.000Z';
    const indexSpy = vi.spyOn(core, 'createArticleTextIndex');
    const article: ArticleRecord = {
      id: 'article-no-blocks',
      url: 'https://example.com/no-blocks',
      canonicalUrl: 'https://example.com/no-blocks',
      title: 'No Blocks',
      sourceType: 'web',
      contentHash: 'no-blocks',
      createdAt: timestamp,
      updatedAt: timestamp,
      annotations: [
        {
          id: 'annotation_1',
          anchor: { exact: '第一段。', prefix: '', suffix: '', start: 0, end: 4 },
          author: { kind: 'user', username: 'reader' },
          color: '#888888',
          createdAt: timestamp,
          updatedAt: timestamp,
          comments: [
            {
              id: 'comment_1',
              author: { kind: 'user', username: 'reader' },
              content: '问题',
              createdAt: timestamp,
            },
            {
              id: 'comment_agent_1',
              author: { kind: 'agent', agentId: 'agent_1', username: 'assistant' },
              content: '只引用讨论 comment_1，不引用段落块。',
              createdAt: timestamp,
            },
          ],
        },
      ],
    };

    const resolved = resolveArticleReplyLinks(article, snapshot);

    expect(resolved.annotations[0].comments[1].content).toBe(
      '只引用讨论 [「第一段。」](#discussion:annotation_1)，不引用段落块。',
    );
    expect(indexSpy).not.toHaveBeenCalled();
  });

  it('clips partially visible EPUB blocks while sharing one text index across annotations', () => {
    const timestamp = '2026-08-01T00:00:00.000Z';
    const indexSpy = vi.spyOn(core, 'createArticleTextIndex');
    const epubSnapshot = { text: '第一章正文  第二章剧透', sections: [] };
    const bookIndex = buildEpubBookIndex({
      articleId: 'epub-partial',
      chapters: [
        { id: 'c1', title: 'Chapter 1', paragraphs: ['第一章正文'] },
        { id: 'c2', title: 'Chapter 2', paragraphs: ['第二章剧透'] },
      ],
    });
    const article: ArticleRecord = {
      id: 'epub-partial',
      url: 'local://epub-partial',
      canonicalUrl: 'local://epub-partial',
      title: 'EPUB Partial',
      sourceType: 'ebook',
      contentHash: 'epub-partial',
      createdAt: timestamp,
      updatedAt: timestamp,
      ebook: {
        metadata: { format: 'epub', fileName: 'partial.epub', fileSize: 1 },
        chapters: [],
        index: bookIndex,
      },
      annotations: [
        {
          id: 'annotation_c1',
          anchor: { exact: '第一章正文', prefix: '', suffix: '', start: 0, end: 5 },
          author: { kind: 'user', username: 'reader' },
          color: '#888888',
          createdAt: timestamp,
          updatedAt: timestamp,
          comments: [
            {
              id: 'comment_c1',
              author: { kind: 'agent', agentId: 'agent_1', username: 'assistant' },
              content: '见 b1',
              createdAt: timestamp,
            },
          ],
        },
        {
          id: 'annotation_c2',
          anchor: { exact: '第二章剧透', prefix: '', suffix: '', start: 7, end: 12 },
          author: { kind: 'user', username: 'reader' },
          color: '#888888',
          createdAt: timestamp,
          updatedAt: timestamp,
          comments: [
            {
              id: 'comment_c2',
              author: { kind: 'agent', agentId: 'agent_1', username: 'assistant' },
              content: '见 b1',
              createdAt: timestamp,
            },
          ],
        },
      ],
    };

    const resolved = resolveArticleReplyLinks(article, epubSnapshot);

    // Chapter 1 annotation sees only [0, 5) of b1 ("第一章正文"), never "第二章剧透".
    expect(resolved.annotations[0].comments[0].content).toBe('见 [「第一章正文」](#passage:0-5)');
    // Chapter 2 annotation sees the full b1 ("第一章正文  第二章剧透").
    expect(resolved.annotations[1].comments[0].content).toBe(
      '见 [「第一章正文 第二章剧透」](#passage:0-12)',
    );
    expect(indexSpy).toHaveBeenCalledTimes(1);
  });
});
