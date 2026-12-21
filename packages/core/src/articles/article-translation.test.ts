// @vitest-environment jsdom

import { describe, expect, it } from 'vitest';
import {
  applyBilingualTranslation,
  articleHtmlWithBilingualTranslation,
  clearBilingualTranslation,
  createTranslationTextAnchor,
  extractBilingualTranslationBlocks,
  extractWebArticleTranslationBlocks,
  invalidateBilingualTranslationCache,
  patchBilingualTranslation,
  patchBilingualTranslationBlockIndicator,
  rangeIntersectsBilingualTranslation,
  rangeForTranslationTextAnchor,
  sourceTextContent,
  translationElementForRange,
} from './article-translation';
import type { ArticleTranslation } from '@yomitomo/shared';

function translationForBlock(
  block: ReturnType<typeof extractWebArticleTranslationBlocks>[number],
  patch: Partial<ArticleTranslation['segments'][number]>,
): ArticleTranslation {
  return {
    id: 'translation_1',
    articleId: 'article_1',
    sourceId: 'article',
    sourceContentHash: 'hash',
    targetLanguage: '简体中文',
    promptVersion: 1,
    status: 'translating',
    segments: [
      {
        id: 'segment_1',
        translationId: 'translation_1',
        sourceBlockId: block.id,
        sourceTextHash: block.textHash,
        sourceText: block.text,
        translatedText: undefined,
        status: 'translating',
        order: block.order,
        createdAt: '2026-06-14T00:00:00.000Z',
        updatedAt: '2026-06-14T00:00:00.000Z',
        ...patch,
      },
    ],
    createdAt: '2026-06-14T00:00:00.000Z',
    updatedAt: '2026-06-14T00:00:00.000Z',
  };
}

describe('article bilingual translation', () => {
  it('extracts stable paragraph blocks and skips code-like content', () => {
    const blocks = extractWebArticleTranslationBlocks(
      document,
      `
        <h2>Intro</h2>
        <p>Hello world, this paragraph should be translated.</p>
        <pre>const value = 1</pre>
        <p><code>npm install</code></p>
        <p>https://example.com/article</p>
      `,
    );

    expect(blocks.map((block) => block.text)).toEqual([
      'Intro',
      'Hello world, this paragraph should be translated.',
    ]);
    expect(blocks[0]?.id).toMatch(/^block_1_/);
    expect(blocks[1]?.id).toMatch(/^block_2_/);
  });

  it('inserts translated paragraphs without changing source text content', () => {
    const html = '<p>Hello world, this paragraph should be translated.</p><p>Short</p>';
    const [block] = extractWebArticleTranslationBlocks(document, html);
    const translation = translationForBlock(block, {
      status: 'ready',
      translatedText: '你好世界，这一段应该被翻译。',
    });

    const rendered = articleHtmlWithBilingualTranslation(document, html, translation);
    const container = document.createElement('article');
    container.innerHTML = rendered;

    expect(container.querySelector('[data-reader-translation]')?.textContent).toBe(
      '你好世界，这一段应该被翻译。',
    );
    expect(sourceTextContent(container)).toBe(
      'Hello world, this paragraph should be translated.Short',
    );
  });

  it('updates a live document without duplicating injected translation nodes', () => {
    const root = document.createElement('article');
    root.innerHTML = '<p>Hello world, this paragraph should be translated.</p>';
    const [block] = extractBilingualTranslationBlocks(root);
    const translation = translationForBlock(block, {
      status: 'ready',
      translatedText: '你好世界，这一段应该被翻译。',
    });

    expect(applyBilingualTranslation(root, translation)).toBe(true);
    expect(applyBilingualTranslation(root, translation)).toBe(true);
    expect(root.querySelectorAll('[data-reader-translation]')).toHaveLength(1);
    expect(sourceTextContent(root)).toBe('Hello world, this paragraph should be translated.');

    expect(clearBilingualTranslation(root)).toBe(true);
    expect(root.querySelector('[data-reader-translation]')).toBeNull();
    expect(root.querySelector('[data-reader-source-block-id]')).toBeNull();
  });

  it('detects ranges that cross injected translations', () => {
    const root = document.createElement('article');
    root.innerHTML =
      '<p>Hello world, this paragraph should be translated.</p><p>Another source paragraph.</p>';
    const [block] = extractBilingualTranslationBlocks(root);
    applyBilingualTranslation(
      root,
      translationForBlock(block, {
        status: 'ready',
        translatedText: '你好世界，这一段应该被翻译。',
      }),
    );
    const source = root.querySelector('p')?.firstChild;
    const translation = root.querySelector('[data-reader-translation]')?.firstChild;
    if (!source || !translation) throw new Error('missing translation test nodes');
    const range = document.createRange();
    range.setStart(source, 0);
    range.setEnd(translation, 2);

    expect(rangeIntersectsBilingualTranslation(range)).toBe(true);
  });

  it('creates and resolves anchors inside translated paragraphs', () => {
    const html = '<p>Hello world, this paragraph should be translated.</p>';
    const [block] = extractWebArticleTranslationBlocks(document, html);
    const translation = translationForBlock(block, {
      status: 'ready',
      translatedText: '你好世界，这一段应该被翻译。',
    });
    const rendered = articleHtmlWithBilingualTranslation(document, html, translation);
    const container = document.createElement('article');
    container.innerHTML = rendered;
    const translationElement = container.querySelector<HTMLElement>('[data-reader-translation]');
    const textNode = translationElement?.firstChild;
    expect(translationElement).toBeTruthy();
    expect(textNode?.nodeType).toBe(Node.TEXT_NODE);

    const selectionRange = document.createRange();
    selectionRange.setStart(textNode as Text, 5);
    selectionRange.setEnd(textNode as Text, 12);

    expect(translationElementForRange(selectionRange)).toBe(translationElement);
    const anchor = createTranslationTextAnchor(selectionRange, translationElement as HTMLElement);
    expect(anchor).toMatchObject({
      exact: '这一段应该被翻',
      segmentId: block.id,
      start: 5,
      end: 12,
    });

    const resolvedRange = rangeForTranslationTextAnchor(container, anchor!);
    expect(resolvedRange?.toString()).toBe('这一段应该被翻');
  });

  it('patches a single streamed segment in place without replacing untouched sibling nodes', () => {
    const root = document.createElement('article');
    root.innerHTML = [
      '<p>First paragraph that should be translated in place.</p>',
      '<p>Second paragraph that should remain untouched during streaming.</p>',
      '<p>Third paragraph that will finish last.</p>',
    ].join('');
    const blocks = extractBilingualTranslationBlocks(root);
    expect(blocks).toHaveLength(3);

    const baseTranslation: ArticleTranslation = {
      id: 'translation_stream',
      articleId: 'article_1',
      sourceId: 'article',
      sourceContentHash: 'hash',
      targetLanguage: '简体中文',
      promptVersion: 1,
      status: 'translating',
      segments: blocks.map((block, index) => ({
        id: `segment_${index}`,
        translationId: 'translation_stream',
        sourceBlockId: block.id,
        sourceTextHash: block.textHash,
        sourceText: block.text,
        translatedText: index === 1 ? '第二段已经完成的译文。' : undefined,
        status: index === 1 ? 'ready' : 'translating',
        order: block.order,
        createdAt: '2026-06-14T00:00:00.000Z',
        updatedAt: '2026-06-14T00:00:00.000Z',
      })),
      createdAt: '2026-06-14T00:00:00.000Z',
      updatedAt: '2026-06-14T00:00:00.000Z',
    };

    expect(patchBilingualTranslation(root, baseTranslation)).toBe(true);
    const sourceNodesBefore = Array.from(root.querySelectorAll('p'));
    const translationNodesBefore = Array.from(
      root.querySelectorAll<HTMLElement>('[data-reader-translation]'),
    );
    expect(translationNodesBefore).toHaveLength(3);

    // Stream an update for only the first segment.
    const nextSegments = baseTranslation.segments.slice();
    nextSegments[0] = {
      ...nextSegments[0],
      status: 'ready',
      translatedText: '第一段刚刚流式完成的译文。',
    };
    const nextTranslation: ArticleTranslation = {
      ...baseTranslation,
      segments: nextSegments,
    };
    expect(patchBilingualTranslation(root, nextTranslation)).toBe(true);
    // Calling again with identical state is a no-op.
    expect(patchBilingualTranslation(root, nextTranslation)).toBe(false);

    const sourceNodesAfter = Array.from(root.querySelectorAll('p'));
    const translationNodesAfter = Array.from(
      root.querySelectorAll<HTMLElement>('[data-reader-translation]'),
    );
    expect(sourceNodesAfter[0]).toBe(sourceNodesBefore[0]);
    expect(sourceNodesAfter[1]).toBe(sourceNodesBefore[1]);
    expect(sourceNodesAfter[2]).toBe(sourceNodesBefore[2]);
    expect(translationNodesAfter[0]).toBe(translationNodesBefore[0]);
    expect(translationNodesAfter[1]).toBe(translationNodesBefore[1]);
    expect(translationNodesAfter[2]).toBe(translationNodesBefore[2]);
    expect(translationNodesAfter[0]?.textContent).toBe('第一段刚刚流式完成的译文。');
    expect(translationNodesAfter[1]?.textContent).toBe('第二段已经完成的译文。');
  });

  it('toggles successBlockIds and single-block indicators without replacing article body or siblings', () => {
    const root = document.createElement('article');
    root.innerHTML = [
      '<p>First paragraph that should flash a success indicator.</p>',
      '<p>Second paragraph that stays completely untouched.</p>',
    ].join('');
    const blocks = extractBilingualTranslationBlocks(root);
    const translation: ArticleTranslation = {
      id: 'translation_success',
      articleId: 'article_1',
      sourceId: 'article',
      sourceContentHash: 'hash',
      targetLanguage: '简体中文',
      promptVersion: 1,
      status: 'ready',
      segments: blocks.map((block, index) => ({
        id: `segment_${index}`,
        translationId: 'translation_success',
        sourceBlockId: block.id,
        sourceTextHash: block.textHash,
        sourceText: block.text,
        translatedText: `第 ${index + 1} 段译文。`,
        status: 'ready',
        order: block.order,
        createdAt: '2026-06-14T00:00:00.000Z',
        updatedAt: '2026-06-14T00:00:00.000Z',
      })),
      createdAt: '2026-06-14T00:00:00.000Z',
      updatedAt: '2026-06-14T00:00:00.000Z',
    };

    patchBilingualTranslation(root, translation, {
      successBlockIds: new Set([blocks[0].id]),
    });
    const firstSource = root.querySelectorAll('p')[0];
    const secondSource = root.querySelectorAll('p')[1];
    const [firstTranslation, secondTranslation] = Array.from(
      root.querySelectorAll<HTMLElement>('[data-reader-translation]'),
    );
    expect(
      firstSource?.querySelector('.reader-bilingual-translation-indicator.is-success'),
    ).toBeTruthy();
    expect(secondSource?.querySelector('.reader-bilingual-translation-indicator')).toBeNull();

    // Clear success indicator directly on target block.
    expect(patchBilingualTranslationBlockIndicator(root, blocks[0].id, 'ready')).toBe(true);
    expect(firstSource?.querySelector('.reader-bilingual-translation-indicator')).toBeNull();
    expect(root.querySelectorAll('p')[0]).toBe(firstSource);
    expect(root.querySelectorAll('p')[1]).toBe(secondSource);
    expect(root.querySelectorAll('[data-reader-translation]')[0]).toBe(firstTranslation);
    expect(root.querySelectorAll('[data-reader-translation]')[1]).toBe(secondTranslation);

    // Re-enable via successBlockIds option on patchBilingualTranslation.
    expect(
      patchBilingualTranslation(root, translation, {
        successBlockIds: new Set([blocks[1].id]),
      }),
    ).toBe(true);
    expect(
      secondSource?.querySelector('.reader-bilingual-translation-indicator.is-success'),
    ).toBeTruthy();
    expect(root.querySelectorAll('[data-reader-translation]')[0]).toBe(firstTranslation);
    expect(root.querySelectorAll('[data-reader-translation]')[1]).toBe(secondTranslation);
  });

  it('drops stale cached state after external innerHTML replacement without false positives', () => {
    const root = document.createElement('article');
    root.innerHTML = '<p>Original paragraph to translate before replacement.</p>';
    const blocks = extractBilingualTranslationBlocks(root);
    const translation: ArticleTranslation = {
      id: 'translation_replace',
      articleId: 'article_1',
      sourceId: 'article',
      sourceContentHash: 'hash',
      targetLanguage: '简体中文',
      promptVersion: 1,
      status: 'ready',
      segments: [
        {
          id: 'segment_0',
          translationId: 'translation_replace',
          sourceBlockId: blocks[0].id,
          sourceTextHash: blocks[0].textHash,
          sourceText: blocks[0].text,
          translatedText: '已翻译内容。',
          status: 'ready',
          order: blocks[0].order,
          createdAt: '2026-06-14T00:00:00.000Z',
          updatedAt: '2026-06-14T00:00:00.000Z',
        },
      ],
      createdAt: '2026-06-14T00:00:00.000Z',
      updatedAt: '2026-06-14T00:00:00.000Z',
    };

    expect(patchBilingualTranslation(root, translation)).toBe(true);
    root.innerHTML = '<p>Fresh replacement paragraph with no translation nodes.</p>';

    expect(clearBilingualTranslation(root)).toBe(false);
    invalidateBilingualTranslationCache(root);
    expect(patchBilingualTranslation(root, translation)).toBe(false);
  });
});
