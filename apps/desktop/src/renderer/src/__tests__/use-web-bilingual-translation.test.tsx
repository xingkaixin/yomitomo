// @vitest-environment jsdom

import React from 'react';
import { act, cleanup, render, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  Annotation,
  ArticleRecord,
  ArticleTranslation,
  ArticleTranslationUpdateEvent,
} from '@yomitomo/shared';
import {
  extractWebArticleTranslationBlocks,
  rangeForTranslationTextAnchor,
  sourceTextContent,
} from '@yomitomo/core';
import { initializeAppI18n } from '../i18n/app-i18n';
import { useWebBilingualTranslation } from '../source/web/use-web-bilingual-translation';

const toastMocks = vi.hoisted(() => ({
  dismiss: vi.fn(),
  error: vi.fn(),
  complete: vi.fn(),
  progress: vi.fn(() => 1),
  updateProgress: vi.fn(),
  warning: vi.fn(),
}));

vi.mock('../shell/app-toast', () => ({ appToast: toastMocks }));

const now = '2026-07-18T12:00:00.000Z';
const contentHtml = '<p>Hello world, this paragraph should be translated.</p>';

beforeEach(() => initializeAppI18n('zh-CN'));

afterEach(() => {
  cleanup();
  document.body.replaceChildren();
  Reflect.deleteProperty(window, 'yomitomoDesktop');
  vi.clearAllMocks();
});

function webArticle(): ArticleRecord {
  return {
    id: 'article-1',
    url: 'https://example.com/article',
    canonicalUrl: 'https://example.com/article',
    sourceType: 'web',
    title: 'Translation test',
    byline: '',
    siteName: 'Example',
    contentHtml,
    contentHash: 'article-hash',
    annotations: [],
    createdAt: now,
    updatedAt: now,
  };
}

function translationFor(translatedText = '你好世界，这一段应该被翻译。') {
  const block = extractWebArticleTranslationBlocks(document, contentHtml)[0];
  if (!block) throw new Error('translation source block missing');
  return {
    id: 'translation-1',
    articleId: 'article-1',
    sourceId: 'article',
    sourceContentHash: 'article-hash',
    targetLanguage: '简体中文',
    promptVersion: 1,
    providerId: 'provider-1',
    providerName: 'Provider',
    modelName: 'model',
    status: 'ready',
    createdAt: now,
    updatedAt: now,
    segments: [
      {
        id: 'segment-1',
        translationId: 'translation-1',
        sourceBlockId: block.id,
        sourceTextHash: block.textHash,
        sourceText: block.text,
        translatedText,
        status: 'ready',
        order: 0,
        createdAt: now,
        updatedAt: now,
      },
    ],
  } satisfies ArticleTranslation;
}

function installDesktopApi(current: ArticleTranslation | null) {
  const callbacks: Array<(update: ArticleTranslationUpdateEvent) => void> = [];
  const deleteCurrentArticleTranslation = vi.fn(async () => null);
  const getCurrentArticleTranslation = vi.fn(async () => current);
  const translateArticle = vi.fn(async () => translationFor('请求生成的文章译文。'));
  Object.defineProperty(window, 'yomitomoDesktop', {
    configurable: true,
    value: {
      article: {
        translation: {
          deleteCurrent: deleteCurrentArticleTranslation,
          getCurrent: getCurrentArticleTranslation,
          onUpdated: (callback: (update: ArticleTranslationUpdateEvent) => void) => {
            callbacks.push(callback);
            return () => callbacks.splice(callbacks.indexOf(callback), 1);
          },
          translate: translateArticle,
        },
      },
    },
  });
  return {
    callbacks,
    deleteCurrentArticleTranslation,
    getCurrentArticleTranslation,
    translateArticle,
  };
}

type WebTranslationState = ReturnType<typeof useWebBilingualTranslation>;

function renderTranslationHook({
  annotations = [],
  deleteAnnotation = vi.fn(async () => {}),
  html = contentHtml,
  onTranslationLayoutChanged = vi.fn<() => void>(),
}: {
  annotations?: Annotation[];
  deleteAnnotation?: (annotationId: string) => Promise<void>;
  html?: string;
  onTranslationLayoutChanged?: ReturnType<typeof vi.fn<() => void>>;
} = {}) {
  const articleElement = document.createElement('article');
  articleElement.innerHTML = `<div class="reader-article-body">${html}</div>`;
  const scrollElement = document.createElement('div');
  const articleRef = { current: articleElement };
  const scrollRef = { current: scrollElement };
  document.body.append(scrollElement, articleElement);
  const result = { current: null as unknown as WebTranslationState };
  function TranslationProbe({ targetLanguage }: { targetLanguage: string }) {
    result.current = useWebBilingualTranslation({
      annotations,
      article: { ...webArticle(), contentHtml: html },
      articleRef,
      contentHtml: html,
      deleteAnnotation,
      onTranslationLayoutChanged,
      scrollRef,
      style: 'dashedLine',
      targetLanguage,
    });
    return result.current.renderedMarker;
  }
  const view = render(<TranslationProbe targetLanguage="zh-CN" />, {
    container: document.createElement('div'),
  });
  return {
    articleElement,
    onTranslationLayoutChanged,
    rerender: ({ targetLanguage }: { targetLanguage: string }) =>
      view.rerender(<TranslationProbe targetLanguage={targetLanguage} />),
    result,
  };
}

function renderedTranslationText(articleElement: HTMLElement) {
  return articleElement.querySelector('[data-reader-translation]')?.textContent;
}

describe('useWebBilingualTranslation', () => {
  it.each([
    ['keeps', 'before', 0],
    ['removes', 'after', 1],
  ] as const)(
    '%s translation annotations when retranslation fails %s it starts',
    async (_outcome, failurePoint, deletedCount) => {
      const cached = translationFor();
      const api = installDesktopApi(cached);
      const blockId = cached.segments[0]?.sourceBlockId;
      const annotation: Annotation = {
        id: 'annotation-1',
        anchor: { exact: '你好', prefix: '', suffix: '', start: 0, end: 2, segmentId: blockId },
        author: { kind: 'user', username: 'reader' },
        color: 'yellow',
        comments: [],
        createdAt: now,
        updatedAt: now,
      };
      const deleteAnnotation = vi.fn(async () => {});
      api.translateArticle.mockImplementationOnce(async () => {
        if (failurePoint === 'after') {
          api.callbacks.forEach((receive) =>
            receive({ type: 'snapshot', translation: { ...cached, status: 'translating' } }),
          );
        }
        throw new Error('TRANSLATION_FAILED');
      });
      const { articleElement, result } = renderTranslationHook({
        annotations: [annotation],
        deleteAnnotation,
      });
      await waitFor(() => expect(renderedTranslationText(articleElement)).toBeDefined());

      const dialog = result.current.dialog as React.ReactElement<{
        onConfirm: (action: 'retranslate') => Promise<void>;
      }>;
      await act(() => dialog.props.onConfirm('retranslate'));

      expect(deleteAnnotation).toHaveBeenCalledTimes(deletedCount);
    },
  );

  it.each([
    ['en', 'English'],
    ['ja', '日本語'],
  ])(
    'ignores old-language events after switching to %s',
    async (targetLanguage, canonicalLanguage) => {
      const api = installDesktopApi(translationFor());
      const { articleElement, rerender } = renderTranslationHook();
      await waitFor(() =>
        expect(renderedTranslationText(articleElement)).toBe('你好世界，这一段应该被翻译。'),
      );
      const current = {
        ...translationFor('Current translation'),
        targetLanguage: canonicalLanguage,
      };
      api.getCurrentArticleTranslation.mockResolvedValue(current);
      rerender({ targetLanguage });
      await waitFor(() =>
        expect(renderedTranslationText(articleElement)).toBe('Current translation'),
      );
      act(() =>
        api.callbacks.forEach((receive) =>
          receive({ type: 'snapshot', translation: translationFor('迟到的中文译文') }),
        ),
      );
      expect(renderedTranslationText(articleElement)).toBe('Current translation');
      act(() =>
        api.callbacks.forEach((receive) =>
          receive({
            type: 'snapshot',
            translation: {
              ...translationFor('Updated current translation'),
              targetLanguage: canonicalLanguage,
            },
          }),
        ),
      );
      expect(renderedTranslationText(articleElement)).toBe('Updated current translation');
    },
  );

  it('merges incremental segment broadcast patches in place without replacing sibling nodes', async () => {
    const twoBlockHtml = [
      '<p>Hello world, this paragraph should be translated.</p>',
      '<p>Second paragraph remains stable while the first streams.</p>',
    ].join('');
    const blocks = extractWebArticleTranslationBlocks(document, twoBlockHtml);
    const pendingSnapshot: ArticleTranslation = {
      ...translationFor(''),
      status: 'translating',
      segments: blocks.map((block, index) => ({
        id: `segment-${index + 1}`,
        translationId: 'translation-1',
        sourceBlockId: block.id,
        sourceTextHash: block.textHash,
        sourceText: block.text,
        translatedText: index === 1 ? '第二段已完成的译文。' : undefined,
        status: index === 1 ? 'ready' : 'translating',
        order: block.order,
        createdAt: now,
        updatedAt: now,
      })),
    };
    const api = installDesktopApi(null);
    const { articleElement, onTranslationLayoutChanged } = renderTranslationHook({
      html: twoBlockHtml,
    });
    await waitFor(() => expect(api.getCurrentArticleTranslation).toHaveBeenCalledOnce());

    act(() => {
      api.callbacks.forEach((receive) =>
        receive({ type: 'snapshot', translation: pendingSnapshot }),
      );
    });
    const sourceNodesBefore = Array.from(articleElement.querySelectorAll('p'));
    const translationNodesBefore = Array.from(
      articleElement.querySelectorAll<HTMLElement>('[data-reader-translation]'),
    );
    expect(translationNodesBefore[0]?.textContent).toBe('');
    expect(translationNodesBefore[1]?.textContent).toBe('第二段已完成的译文。');

    const completedSegment = {
      ...pendingSnapshot.segments[0],
      status: 'ready' as const,
      translatedText: '增量推送的译文。',
      updatedAt: '2026-07-18T12:01:00.000Z',
    };
    act(() => {
      api.callbacks.forEach((receive) =>
        receive({
          type: 'segment',
          translationId: pendingSnapshot.id,
          articleId: pendingSnapshot.articleId,
          sourceId: pendingSnapshot.sourceId,
          targetLanguage: pendingSnapshot.targetLanguage,
          status: 'ready',
          updatedAt: completedSegment.updatedAt,
          segment: completedSegment,
        }),
      );
    });

    const sourceNodesAfter = Array.from(articleElement.querySelectorAll('p'));
    const translationNodesAfter = Array.from(
      articleElement.querySelectorAll<HTMLElement>('[data-reader-translation]'),
    );
    expect(sourceNodesAfter[0]).toBe(sourceNodesBefore[0]);
    expect(sourceNodesAfter[1]).toBe(sourceNodesBefore[1]);
    expect(translationNodesAfter[0]).toBe(translationNodesBefore[0]);
    expect(translationNodesAfter[1]).toBe(translationNodesBefore[1]);
    expect(translationNodesAfter[0]?.textContent).toBe('增量推送的译文。');
    expect(onTranslationLayoutChanged).toHaveBeenCalled();

    // Verify translation anchor resolves cleanly after streaming completes.
    const resolvedRange = rangeForTranslationTextAnchor(articleElement, {
      exact: '增量推送',
      prefix: '',
      suffix: '的译文。',
      start: 0,
      end: 4,
      segmentId: blocks[0].id,
    });
    expect(resolvedRange?.toString()).toBe('增量推送');
    expect(sourceTextContent(articleElement)).toContain(
      'Hello world, this paragraph should be translated.',
    );
  });

  it('patches the 2000ms success indicator directly on the target block without replacing article body', async () => {
    vi.useFakeTimers();
    try {
      const api = installDesktopApi(null);
      const { articleElement, onTranslationLayoutChanged } = renderTranslationHook();
      await act(async () => {
        await Promise.resolve();
      });
      const initial = translationFor('');
      const pendingSegment: ArticleTranslation['segments'][number] = {
        ...initial.segments[0],
        status: 'translating',
        translatedText: undefined,
      };
      const pendingSnapshot: ArticleTranslation = {
        ...initial,
        status: 'translating',
        segments: [pendingSegment],
      };

      act(() => {
        api.callbacks.forEach((receive) =>
          receive({ type: 'snapshot', translation: pendingSnapshot }),
        );
      });

      const bodyBefore = articleElement.querySelector('.reader-article-body');
      const sourceBefore = articleElement.querySelector('p');
      const translationBefore = articleElement.querySelector('[data-reader-translation]');

      act(() => {
        api.callbacks.forEach((receive) =>
          receive({
            type: 'segment',
            translationId: pendingSnapshot.id,
            articleId: pendingSnapshot.articleId,
            sourceId: pendingSnapshot.sourceId,
            targetLanguage: pendingSnapshot.targetLanguage,
            status: 'ready',
            updatedAt: '2026-07-18T12:01:00.000Z',
            segment: {
              ...pendingSnapshot.segments[0],
              status: 'ready',
              translatedText: '完成译文。',
            },
          }),
        );
      });

      expect(
        articleElement.querySelector('.reader-bilingual-translation-indicator.is-success'),
      ).toBeTruthy();
      const layoutCallsBeforeExpiry = onTranslationLayoutChanged.mock.calls.length;

      act(() => {
        vi.advanceTimersByTime(2000);
      });

      expect(articleElement.querySelector('.reader-bilingual-translation-indicator')).toBeNull();
      expect(articleElement.querySelector('.reader-article-body')).toBe(bodyBefore);
      expect(articleElement.querySelector('p')).toBe(sourceBefore);
      expect(articleElement.querySelector('[data-reader-translation]')).toBe(translationBefore);
      expect(onTranslationLayoutChanged.mock.calls.length).toBe(layoutCallsBeforeExpiry);
    } finally {
      vi.useRealTimers();
    }
  });

  it('defers DOM patching while web selection is frozen and flushes when selection finishes', async () => {
    vi.useFakeTimers();
    try {
      const api = installDesktopApi(translationFor('初始译文。'));
      const { articleElement, result } = renderTranslationHook();
      await act(async () => {
        await Promise.resolve();
      });
      expect(renderedTranslationText(articleElement)).toBe('初始译文。');

      act(() => {
        result.current.selection.start('pointerdown');
      });

      act(() => {
        api.callbacks.forEach((receive) =>
          receive({ type: 'snapshot', translation: translationFor('选择期间到达的新译文。') }),
        );
      });
      // Still frozen at old text while selection gesture is active.
      expect(renderedTranslationText(articleElement)).toBe('初始译文。');

      act(() => {
        result.current.selection.finish('pointerup');
        vi.runAllTimers();
      });
      expect(renderedTranslationText(articleElement)).toBe('选择期间到达的新译文。');
    } finally {
      vi.useRealTimers();
    }
  });
});
