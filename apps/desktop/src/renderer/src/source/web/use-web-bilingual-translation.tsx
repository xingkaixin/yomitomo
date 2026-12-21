import { useCallback, useMemo, useRef, type RefObject } from 'react';
import { useStableCallback } from '@yomitomo/reader-ui/use-stable-callback';
import { useMountEffect } from '@yomitomo/reader-ui/use-mount-effect';
import { useTranslation } from 'react-i18next';
import type { Annotation, ArticleRecord, ArticleTranslation } from '@yomitomo/shared';
import {
  clearBilingualTranslation,
  extractWebArticleTranslationBlocks,
  getArticleSelection,
  invalidateBilingualTranslationCache,
  isRangeInsideArticle,
  patchBilingualTranslation,
  patchBilingualTranslationBlockIndicator,
  scrollReaderSurfaceToRect,
} from '@yomitomo/core';
import { appToast } from '../../shell/app-toast';
import {
  useSourceBilingualTranslation,
  type TranslationSurfaceAdapter,
} from '../bookcase/use-source-bilingual-translation';
import {
  describeArticleTranslationDom,
  logReaderSelectionDebug,
} from './web-reader-selection-debug';

const translationSelectionToastThrottleMs = 2000;
const translationSuccessFeedbackDurationMs = 2000;
const emptyTranslationSuccessBlockIds = new Set<string>();

type WebTranslationPatchRequest = {
  contentHtml: string;
  retryLabel: string;
  style: string;
  translation: ArticleTranslation | null;
  visible: boolean;
};

const webTranslationPatchIds = new WeakMap<WebTranslationPatchRequest, number>();
let nextWebTranslationPatchId = 0;

function webTranslationPatchId(request: WebTranslationPatchRequest) {
  let id = webTranslationPatchIds.get(request);
  if (id === undefined) {
    nextWebTranslationPatchId += 1;
    id = nextWebTranslationPatchId;
    webTranslationPatchIds.set(request, id);
  }
  return id;
}

function webTranslationRootElement(articleElement: HTMLElement | null) {
  if (!articleElement) return null;
  return articleElement.querySelector<HTMLElement>('.reader-article-body') ?? articleElement;
}

type UseWebBilingualTranslationInput = {
  annotations: Annotation[];
  article: ArticleRecord;
  articleRef: RefObject<HTMLElement | null>;
  contentHtml: string;
  deleteAnnotation: (annotationId: string) => Promise<void>;
  onTranslationLayoutChanged?: () => void;
  scrollRef: RefObject<HTMLElement | null>;
  style: string;
  targetLanguage?: string;
};

export function useWebBilingualTranslation({
  annotations,
  article,
  articleRef,
  contentHtml,
  deleteAnnotation,
  onTranslationLayoutChanged,
  scrollRef,
  style,
  targetLanguage,
}: UseWebBilingualTranslationInput) {
  const { t } = useTranslation();
  const frozenRef = useRef(false);
  const pendingPatchRef = useRef(false);
  const latestPatchRef = useRef<WebTranslationPatchRequest | null>(null);
  const lastAppliedContentHtmlRef = useRef<string | null>(null);
  const successBlockIdsRef = useRef(new Set<string>());
  const htmlRenderFlushTimerRef = useRef<number | null>(null);
  const translationSuccessTimerRef = useRef(new Map<string, number>());
  const selectionToastAtRef = useRef(0);
  const readAnnotations = useStableCallback(() => annotations);
  const notifyTranslationLayoutChanged = useStableCallback(() => {
    onTranslationLayoutChanged?.();
  });

  const scrollTranslationBlockIntoView = useCallback(
    (blockId: string) => {
      const articleElement = articleRef.current;
      const scrollElement = scrollRef.current;
      if (!articleElement || !scrollElement) return;
      const target = translationBlockElement(
        articleElement,
        '[data-reader-translation-block-id]',
        blockId,
      );
      const source = translationBlockElement(
        articleElement,
        '[data-reader-source-block-id]',
        blockId,
      );
      const element = target || source;
      if (!element) return;
      scrollReaderSurfaceToRect(scrollElement, element.getBoundingClientRect(), 82);
      if (target instanceof HTMLButtonElement) target.focus();
    },
    [articleRef, scrollRef],
  );

  const translationSurface = useMemo<TranslationSurfaceAdapter<WebTranslationPatchRequest>>(
    () => ({
      applyTranslation: (translation, visible) => ({
        contentHtml,
        retryLabel: t('readerTranslation.common.retryTranslationSegment'),
        style,
        translation,
        visible,
      }),
      extractBlocks: () =>
        extractWebArticleTranslationBlocks(document, contentHtml).map(({ id, text }) => ({
          id,
          text,
        })),
      scrollToBlock: scrollTranslationBlockIntoView,
    }),
    [contentHtml, scrollTranslationBlockIntoView, style, t],
  );

  const countTranslationAnnotations = useCallback(
    (blockIds: ReadonlySet<string>) =>
      translationAnnotationsForBlocks(annotations, blockIds).length,
    [annotations],
  );
  const prepareTranslationAnnotationRemoval = useCallback(
    (blockIds: ReadonlySet<string>) => {
      const affected = translationAnnotationsForBlocks(readAnnotations(), blockIds);
      return async () => {
        for (const annotation of affected) await deleteAnnotation(annotation.id);
      };
    },
    [deleteAnnotation],
  );
  const translationAnnotations = useMemo(
    () => ({
      count: countTranslationAnnotations,
      prepareRemoval: prepareTranslationAnnotationRemoval,
    }),
    [countTranslationAnnotations, prepareTranslationAnnotationRemoval],
  );

  const patchTargetBlockSuccessIndicator = useCallback(
    (blockId: string, status: 'ready' | 'success') => {
      const articleElement = articleRef.current;
      const targetRoot = webTranslationRootElement(articleElement);
      if (!articleElement || !targetRoot) return;
      if (frozenRef.current || shouldFreezeWebArticleHtml(articleElement)) {
        frozenRef.current = true;
        pendingPatchRef.current = true;
        return;
      }
      const patch = latestPatchRef.current;
      if (!patch?.visible || !patch.translation || patch.translation.status === 'translating') {
        return;
      }
      const segment = patch.translation.segments.find((item) => item.sourceBlockId === blockId);
      if (!segment || segment.status !== 'ready') return;
      patchBilingualTranslationBlockIndicator(targetRoot, blockId, status);
    },
    [articleRef],
  );

  const clearTranslationSuccessFeedback = useCallback((blockIds: Iterable<string> | 'all') => {
    const timers = translationSuccessTimerRef.current;
    const ids = blockIds === 'all' ? [...successBlockIdsRef.current] : [...blockIds];
    for (const blockId of blockIds === 'all' ? [...timers.keys()] : ids) {
      window.clearTimeout(timers.get(blockId));
      timers.delete(blockId);
    }
    if (blockIds === 'all') {
      successBlockIdsRef.current.clear();
    } else {
      for (const blockId of ids) successBlockIdsRef.current.delete(blockId);
    }
  }, []);

  const showTranslationSuccessFeedback = useCallback(
    (blockId: string) => {
      const timers = translationSuccessTimerRef.current;
      window.clearTimeout(timers.get(blockId));
      successBlockIdsRef.current.add(blockId);
      timers.set(
        blockId,
        window.setTimeout(() => {
          timers.delete(blockId);
          successBlockIdsRef.current.delete(blockId);
          patchTargetBlockSuccessIndicator(blockId, 'ready');
        }, translationSuccessFeedbackDurationMs),
      );
    },
    [patchTargetBlockSuccessIndicator],
  );

  const receiveTranslation = useCallback(
    (translation: ArticleTranslation, previous: ArticleTranslation | null) => {
      if (!previous) clearTranslationSuccessFeedback('all');
      const previousStatuses = new Map(
        previous?.segments.map((segment) => [segment.sourceBlockId, segment.status] as const),
      );
      const clearedBlockIds = new Set<string>(previousStatuses.keys());
      for (const segment of translation.segments) {
        const previousStatus = previousStatuses.get(segment.sourceBlockId);
        if (previousStatus === 'translating' && segment.status === 'ready') {
          showTranslationSuccessFeedback(segment.sourceBlockId);
        }
        if (segment.status === 'ready') clearedBlockIds.delete(segment.sourceBlockId);
        else clearedBlockIds.add(segment.sourceBlockId);
      }
      if (clearedBlockIds.size > 0) clearTranslationSuccessFeedback(clearedBlockIds);
    },
    [clearTranslationSuccessFeedback, showTranslationSuccessFeedback],
  );

  const session = useSourceBilingualTranslation({
    articleId: article.id,
    contentKind: 'article',
    onTranslationReceived: receiveTranslation,
    surface: translationSurface,
    targetLanguage,
    translationAnnotations,
  });
  const patchRequest = session.surfaceOutput;
  const readPatchRequest = useStableCallback(() => patchRequest);
  const isSelectionDisabled = session.visible && session.translationInProgress;

  const debugContext = useStableCallback(() => ({
    translationVisible: session.visible,
    hasTranslation: Boolean(session.translation),
    translationStatus: session.translation?.status ?? null,
    translationSegmentCount: session.translation?.segments.length ?? 0,
    articleHtmlFrozen: frozenRef.current,
    pendingArticleHtml: frozenRef.current && pendingPatchRef.current,
    translationSelectionDisabled: isSelectionDisabled,
  }));

  const applyPatchToDom = useCallback(
    (articleElement: HTMLElement, targetRoot: HTMLElement, patch: WebTranslationPatchRequest) => {
      if (lastAppliedContentHtmlRef.current !== patch.contentHtml) {
        invalidateBilingualTranslationCache(targetRoot);
        lastAppliedContentHtmlRef.current = patch.contentHtml;
      }
      const activeSuccessBlockIds =
        patch.translation?.status === 'translating'
          ? emptyTranslationSuccessBlockIds
          : successBlockIdsRef.current;
      const changed =
        patch.visible && patch.translation
          ? patchBilingualTranslation(targetRoot, patch.translation, {
              retryLabel: patch.retryLabel,
              style: patch.style,
              successBlockIds: activeSuccessBlockIds,
            })
          : clearBilingualTranslation(targetRoot);
      pendingPatchRef.current = false;
      if (changed) notifyTranslationLayoutChanged();
      logReaderSelectionDebug('article-dom:rendered', () => ({
        ...debugContext(),
        contentHtmlChars: patch.contentHtml.length,
        renderedTranslationStatus: patch.translation?.status ?? null,
        renderedTranslationSegmentCount: patch.translation?.segments.length ?? 0,
        dom: describeArticleTranslationDom(articleElement),
      }));
    },
    [debugContext, notifyTranslationLayoutChanged],
  );

  const flushHtmlRendering = useCallback(
    (reason: string) => {
      const hadPending = pendingPatchRef.current;
      frozenRef.current = false;
      if (!hadPending) return;
      const articleElement = articleRef.current;
      const targetRoot = webTranslationRootElement(articleElement);
      const patch = latestPatchRef.current;
      if (articleElement && targetRoot && patch) {
        applyPatchToDom(articleElement, targetRoot, patch);
      }
      logReaderSelectionDebug('article-html:flush', () => ({
        ...debugContext(),
        reason,
        htmlChars: patch?.contentHtml.length ?? 0,
      }));
    },
    [applyPatchToDom, articleRef, debugContext],
  );

  const finishSelection = useCallback(
    (reason: string) => {
      if (htmlRenderFlushTimerRef.current) {
        window.clearTimeout(htmlRenderFlushTimerRef.current);
      }
      htmlRenderFlushTimerRef.current = window.setTimeout(() => {
        htmlRenderFlushTimerRef.current = null;
        flushHtmlRendering(reason);
      }, 0);
    },
    [flushHtmlRendering],
  );

  const startSelection = useCallback(
    (reason: string) => {
      if (frozenRef.current) return;
      frozenRef.current = true;
      if (htmlRenderFlushTimerRef.current) {
        window.clearTimeout(htmlRenderFlushTimerRef.current);
        htmlRenderFlushTimerRef.current = null;
      }
      logReaderSelectionDebug('article-html:freeze', () => ({
        ...debugContext(),
        reason,
        htmlChars: latestPatchRef.current?.contentHtml.length ?? 0,
      }));
    },
    [debugContext],
  );

  const applyTranslationPatch = useCallback(
    (marker: HTMLElement | null) => {
      const patch = readPatchRequest();
      if (!marker || !patch) return;
      latestPatchRef.current = patch;
      const articleElement = articleRef.current;
      const targetRoot = webTranslationRootElement(articleElement);
      if (!articleElement || !targetRoot) return;
      if (frozenRef.current || shouldFreezeWebArticleHtml(articleElement)) {
        frozenRef.current = true;
        pendingPatchRef.current = true;
        return;
      }
      applyPatchToDom(articleElement, targetRoot, patch);
    },
    [applyPatchToDom, articleRef],
  );

  useMountEffect(() => () => {
    if (htmlRenderFlushTimerRef.current) {
      window.clearTimeout(htmlRenderFlushTimerRef.current);
      htmlRenderFlushTimerRef.current = null;
    }
    for (const timer of translationSuccessTimerRef.current.values()) window.clearTimeout(timer);
    translationSuccessTimerRef.current.clear();
  });

  const showSelectionDisabledToast = useCallback(() => {
    const now = Date.now();
    if (now - selectionToastAtRef.current < translationSelectionToastThrottleMs) return;
    selectionToastAtRef.current = now;
    appToast.warning(t('readerTranslation.article.translationSelectionDisabledToast'), {
      description: t('readerTranslation.article.translationSelectionDisabledToastDescription'),
    });
  }, [t]);

  return {
    diagnostics: {
      context: debugContext,
    },
    dialog: session.dialog,
    // Rendered after the reader surface, so it patches the article body that was just committed.
    renderedMarker: patchRequest ? (
      <span hidden key={webTranslationPatchId(patchRequest)} ref={applyTranslationPatch} />
    ) : null,
    retryBlock: session.retryBlock,
    selection: {
      finish: finishSelection,
      isDisabled: isSelectionDisabled,
      showDisabledToast: showSelectionDisabledToast,
      start: startSelection,
    },
    toolbar: session.toolbar,
  };
}

function shouldFreezeWebArticleHtml(articleElement: HTMLElement | null) {
  if (!articleElement) return false;
  const selection = getArticleSelection(articleElement);
  if (!selection || selection.rangeCount === 0 || selection.isCollapsed) return false;
  return isRangeInsideArticle(selection.getRangeAt(0), articleElement);
}

function translationAnnotationsForBlocks(annotations: Annotation[], blockIds: ReadonlySet<string>) {
  return annotations.filter(
    (annotation) => annotation.anchor.segmentId && blockIds.has(annotation.anchor.segmentId),
  );
}

function translationBlockElement(root: HTMLElement, selector: string, blockId: string) {
  return Array.from(root.querySelectorAll<HTMLElement>(selector)).find(
    (element) =>
      element.getAttribute('data-reader-translation-block-id') === blockId ||
      element.getAttribute('data-reader-source-block-id') === blockId,
  );
}
