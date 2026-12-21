import { HugeiconsIcon } from '@hugeicons/react';
import {
  ArrowLeft01Icon,
  ArrowRight01Icon,
  Loading03Icon,
  SearchAddIcon,
} from '@hugeicons/core-free-icons';
import type React from 'react';
import { useStableCallback } from '@yomitomo/reader-ui/use-stable-callback';
import { useCallback, useMemo, useReducer, useRef } from 'react';
import i18next from 'i18next';
import { useTranslation } from 'react-i18next';
import type { PluginRegistry } from '@embedpdf/core';
import { EmbedPDF, useDocumentState } from '@embedpdf/core/react';
import { DocumentContent, DocumentManagerPlugin } from '@embedpdf/plugin-document-manager/react';
import {
  GlobalPointerProvider,
  PagePointerProvider,
} from '@embedpdf/plugin-interaction-manager/react';
import { Scroller } from '@embedpdf/plugin-scroll/react';
import { SelectionLayer } from '@embedpdf/plugin-selection/react';
import { Viewport } from '@embedpdf/plugin-viewport/react';
import { useZoom } from '@embedpdf/plugin-zoom/react';
import type { PdfEngine } from '@embedpdf/models';
import {
  createPdfTextAnchor,
  isPdfTextAnchor,
  type Annotation,
  type ArticleRecord,
  type ReaderQuestionContext,
} from '@yomitomo/shared';
import { activeTocIndexForOffset, selectionActionPosition, type TocItem } from '@yomitomo/core';
import { ReaderAppView } from '@yomitomo/reader-ui/reader-app-view';
import {
  ReaderToolbarAppearancePopover,
  ReaderToolbarSliderPopover,
} from '@yomitomo/reader-ui/reader-toolbar-controls';
import { ReaderTooltip } from '@yomitomo/reader-ui/reader-component-primitives';
import { readerDesktopEmbeddedBundleStyles } from '@yomitomo/reader-ui/reader-styles';
import { selectionActionShortcut } from '@yomitomo/reader-ui/reader-shortcuts';
import type { SourceBookcaseProps } from '../bookcase/source-bookcase-types';
import { saveAssistantArticleText } from '../bookcase/assistant-article-text';
import { useAssistantPassageReveal } from '../bookcase/use-assistant-passage-reveal';
import { useSourceReaderApp } from '../bookcase/use-source-reader-app';
import { useReaderAnnotationLine } from '../bookcase/use-reader-annotation-line';
import { useDesktopReaderSettings } from '../../settings/app-reader-settings';
import { getDesktopApi, getOptionalDesktopApi } from '../../shell/app-desktop-api';
import { appToast } from '../../shell/app-toast';
import { Button } from '../../components/ui/button';
import {
  useReaderPageTurnKeys,
  type ReaderPageTurnDirection,
} from '../../shell/use-reader-page-turn-keys';
import { formatPdfHeaderAuthors } from '../../shell/app-article-book';
import {
  computePdfFitPageZoom,
  computePdfFitWidthZoom,
  pdfiumAnnotationBoxes,
  pdfiumAnnotationNavigationState,
  pdfiumVisibleAnnotations,
  pdfiumPendingSelectionPresentation,
  pdfiumTemporaryBoxes,
  stepPdfZoom,
} from './pdfium-annotation-layout';
import { usePdfEyeCareMode, usePdfZoomShortcuts } from './pdf-reader-controls';
import { pdfiumRectsForTextRange } from './pdfium-geometry';
import { PdfiumPageCanvas } from './pdfium-page-canvas';
import {
  pageProgress,
  pdfPageProgressPercent,
} from './app-source-bookcase-pdfium-reading-progress';
import {
  pdfiumTocAnnotationStats,
  pdfReaderReadingSections,
  type PdfTextDocument,
} from './pdfium-text-document';
import { EmbedPdfSelectionBridge } from './app-source-bookcase-pdfium-selection-bridge';
import type { PdfOpenTrace } from './app-source-bookcase-pdfium-open-trace';
import { usePdfiumPageMetrics } from './app-source-bookcase-pdfium-page-metrics';
import { usePdfiumDocumentText } from './app-source-bookcase-pdfium-document-text';
import { usePdfiumReadingProgress } from './app-source-bookcase-pdfium-reading-progress';
import { usePdfiumNavigation } from './app-source-bookcase-pdfium-navigation';
import { useSourceReaderAppView } from '../bookcase/use-source-reader-app-view';
import {
  usePdfiumDocumentSource,
  usePdfiumEngineSource,
  type PdfiumEngineSource,
} from './use-pdfium-document-source';
import { usePdfiumPlugins } from './use-pdfium-plugins';
import { usePdfiumSelectionAdjustment } from './use-pdfium-selection-adjustment';
import { usePdfiumHighlightHitTesting } from './use-pdfium-highlight-hit-testing';
import { suppressPdfiumContinuousTextSelectionEvent } from './app-source-bookcase-pdfium-selection-events';
import { debugPdfLayout } from './pdfium-layout-debug';
import { usePdfiumReaderLayout } from './use-pdfium-reader-layout';
import { usePdfiumOpenLifecycle } from './use-pdfium-open-lifecycle';
import { usePdfiumBilingualTranslation } from './use-pdfium-bilingual-translation';

type PdfArticleRecord = ArticleRecord & { pdf: NonNullable<ArticleRecord['pdf']> };
type PdfiumBookcaseProps = SourceBookcaseProps<PdfArticleRecord>;

type PdfTocState = { items: TocItem[]; open: boolean; version: number };

type PdfTocEvent =
  | { type: 'bookmarksLoaded'; items: TocItem[] }
  | { type: 'tocToggled' }
  | { type: 'tocClosed' };

function sameTocItems(left: TocItem[], right: TocItem[]) {
  if (left.length !== right.length) return false;
  return left.every((item, index) => {
    const other = right[index];
    return (
      other !== undefined &&
      item.index === other.index &&
      item.text === other.text &&
      item.depth === other.depth &&
      item.start === other.start &&
      item.end === other.end
    );
  });
}

function pdfTocReducer(state: PdfTocState, event: PdfTocEvent): PdfTocState {
  switch (event.type) {
    case 'bookmarksLoaded':
      if (sameTocItems(state.items, event.items)) return state;
      return { ...state, items: event.items, version: state.version + 1 };
    case 'tocToggled':
      return { ...state, open: !state.open };
    case 'tocClosed':
      return state.open ? { ...state, open: false } : state;
  }
}

// The PDFium engine runs in a worker that outlives article switches; each article gets its own reader.
export function PdfiumBookcase(props: PdfiumBookcaseProps) {
  const engineSource = usePdfiumEngineSource();
  return (
    <PdfiumArticleReader key={props.content.article.id} {...props} engineSource={engineSource} />
  );
}

function PdfiumArticleReader({
  annotationActions: { onArticleChange, onFocusedAnnotation, onOpenAnnotation },
  articleActions,
  content: { agents, annotations: articleAnnotations, article, collections, userProfile },
  presentation: {
    distillationAnimation,
    messageSendShortcut,
    settings,
    selectionActionShortcuts,
    uiLanguage,
  },
  readerControl: { focusAnnotationId, onClose, onOpenEvidenceSource, selectedAnnotationId },
  viewportOverlay,
  engineSource,
}: PdfiumBookcaseProps & { engineSource: PdfiumEngineSource }) {
  const { t } = useTranslation();
  const [toc, dispatchToc] = useReducer(pdfTocReducer, { items: [], open: false, version: 0 });
  const documentSource = usePdfiumDocumentSource(article, engineSource);
  const {
    engine,
    engineError,
    fileReady,
    isSourceMissing,
    reload,
    isLoading,
    loadError,
    openTrace,
    readBuffer,
    releaseBuffer,
  } = documentSource;
  const [relinking, dispatchRelinking] = useReducer(
    (_busy: boolean, event: { type: 'started' | 'finished' }) => event.type === 'started',
    false,
  );
  const documentId = `embedpdf-${article.id}`;
  const plugins = usePdfiumPlugins();
  const openInitialDocument = useStableCallback(async (registry: PluginRegistry) => {
    const buffer = readBuffer();
    if (!buffer) return;
    const documentManager = registry
      .getPlugin<DocumentManagerPlugin>(DocumentManagerPlugin.id)
      ?.provides();
    if (!documentManager) return;
    documentManager
      .openDocumentBuffer({
        autoActivate: true,
        buffer,
        documentId,
        name: article.title,
        scale: 1,
      })
      .wait(
        ({ task }) => {
          task.wait(
            () => {
              if (!registry.isDestroyed()) releaseBuffer();
            },
            () => {
              if (!registry.isDestroyed()) releaseBuffer();
            },
          );
        },
        () => {
          if (!registry.isDestroyed()) releaseBuffer();
        },
      );
  });

  const handleRelinkSource = useCallback(async () => {
    if (relinking) return;
    dispatchRelinking({ type: 'started' });
    try {
      const result = await getDesktopApi().article.relinkSourceFile(article.id);
      if (!result.canceled) {
        appToast.success(t('pdfReader.relinkSuccess'));
        reload();
      }
    } catch {
      appToast.error(t('pdfReader.relinkFailed'));
    } finally {
      dispatchRelinking({ type: 'finished' });
    }
  }, [article.id, relinking, reload, t]);

  const status =
    loadError ||
    (engineError ? engineError.message : '') ||
    (isLoading || !engine || !fileReady ? t('pdfReader.initializing') : '');

  return (
    <section className="source-bookcase source-pdf-reader-shell source-pdfium-spike-shell">
      <div className="pdf-reader-main pdfium-spike-main">
        {status ? (
          <div
            className={`pdf-reader-status${loadError || engineError ? ' is-error' : ''}${
              isSourceMissing ? ' is-recoverable' : ''
            }`}
            role="status"
          >
            <div className="pdf-reader-status-row">
              {!loadError && !engineError ? (
                <HugeiconsIcon icon={Loading03Icon} className="is-spinning" size={18} />
              ) : null}
              <span>{status}</span>
            </div>
            {isSourceMissing ? (
              <div className="pdf-reader-status-actions">
                <Button
                  type="button"
                  size="sm"
                  disabled={relinking}
                  onClick={() => void handleRelinkSource()}
                >
                  {t('pdfReader.relinkSource')}
                </Button>
                <Button type="button" size="sm" variant="secondary" onClick={onClose}>
                  {t('common.backToLibrary')}
                </Button>
              </div>
            ) : null}
          </div>
        ) : null}
        {engine && fileReady ? (
          <EmbedPDF engine={engine} onInitialized={openInitialDocument} plugins={plugins}>
            {({ activeDocumentId }) =>
              activeDocumentId ? (
                <DocumentContent documentId={activeDocumentId}>
                  {({ isLoaded, isError, documentState }) =>
                    isLoaded ? (
                      <PdfiumDocument
                        viewportOverlay={viewportOverlay}
                        actions={{
                          article: articleActions,
                          onClose,
                          onArticleChange,
                          onFocusedAnnotation,
                          onOpenEvidenceSource,
                          onOpenAnnotation,
                        }}
                        document={{
                          documentId: activeDocumentId,
                          engine,
                          openTrace,
                          pageCount:
                            documentState.document?.pageCount || article.pdf.metadata.pageCount,
                        }}
                        source={{
                          agents,
                          annotations: articleAnnotations,
                          article,
                          collections,
                          distillationAnimation,
                          focusAnnotationId,
                          messageSendShortcut,
                          selectedAnnotationId,
                          settings,
                          selectionActionShortcuts,
                          uiLanguage,
                          userProfile,
                        }}
                        toc={{
                          items: toc.items,
                          open: toc.open,
                          version: toc.version,
                          onClose: () => dispatchToc({ type: 'tocClosed' }),
                          onSetItems: (items) => dispatchToc({ type: 'bookmarksLoaded', items }),
                          onToggle: () => dispatchToc({ type: 'tocToggled' }),
                        }}
                      />
                    ) : isError ? (
                      <div className="pdf-reader-status is-error" role="status">
                        <span>{t('pdfReader.embedLoadFailed')}</span>
                      </div>
                    ) : (
                      <div className="pdf-reader-status" role="status">
                        <HugeiconsIcon icon={Loading03Icon} className="is-spinning" size={18} />
                        <span>{t('pdfReader.loadingEmbedDocument')}</span>
                      </div>
                    )
                  }
                </DocumentContent>
              ) : (
                <div className="pdf-reader-status" role="status">
                  <HugeiconsIcon icon={Loading03Icon} className="is-spinning" size={18} />
                  <span>{t('pdfReader.loadingEmbedDocument')}</span>
                </div>
              )
            }
          </EmbedPDF>
        ) : null}
      </div>
      {documentSource.marker}
    </section>
  );
}

type PdfiumDocumentProps = {
  viewportOverlay?: PdfiumBookcaseProps['viewportOverlay'];
  actions: {
    article: PdfiumBookcaseProps['articleActions'];
    onClose: PdfiumBookcaseProps['readerControl']['onClose'];
    onArticleChange: PdfiumBookcaseProps['annotationActions']['onArticleChange'];
    onFocusedAnnotation: PdfiumBookcaseProps['annotationActions']['onFocusedAnnotation'];
    onOpenEvidenceSource: PdfiumBookcaseProps['readerControl']['onOpenEvidenceSource'];
    onOpenAnnotation: PdfiumBookcaseProps['annotationActions']['onOpenAnnotation'];
  };
  document: {
    documentId: string;
    engine: PdfEngine;
    openTrace: PdfOpenTrace;
    pageCount: number;
  };
  source: {
    agents: PdfiumBookcaseProps['content']['agents'];
    annotations: PdfiumBookcaseProps['content']['annotations'];
    article: PdfArticleRecord;
    collections: PdfiumBookcaseProps['content']['collections'];
    distillationAnimation: PdfiumBookcaseProps['presentation']['distillationAnimation'];
    focusAnnotationId: PdfiumBookcaseProps['readerControl']['focusAnnotationId'];
    messageSendShortcut: PdfiumBookcaseProps['presentation']['messageSendShortcut'];
    selectedAnnotationId: PdfiumBookcaseProps['readerControl']['selectedAnnotationId'];
    settings: PdfiumBookcaseProps['presentation']['settings'];
    selectionActionShortcuts: PdfiumBookcaseProps['presentation']['selectionActionShortcuts'];
    uiLanguage: PdfiumBookcaseProps['presentation']['uiLanguage'];
    userProfile: PdfiumBookcaseProps['content']['userProfile'];
  };
  toc: {
    items: TocItem[];
    open: boolean;
    version: number;
    onClose: () => void;
    onSetItems: (items: TocItem[]) => void;
    onToggle: () => void;
  };
};

function PdfiumDocument({ actions, document, source, toc, viewportOverlay }: PdfiumDocumentProps) {
  const {
    agents,
    annotations: articleAnnotations,
    article,
    collections,
    distillationAnimation,
    focusAnnotationId,
    messageSendShortcut,
    selectedAnnotationId,
    settings,
    selectionActionShortcuts,
    uiLanguage,
    userProfile,
  } = source;
  const { documentId, engine, openTrace, pageCount } = document;
  const {
    article: articleActions,
    onClose,
    onArticleChange,
    onFocusedAnnotation,
    onOpenEvidenceSource,
    onOpenAnnotation,
  } = actions;
  const { saveArticleReadingProgress } = articleActions;
  const {
    items: tocItems,
    open: tocOpen,
    version: tocVersion,
    onClose: onCloseToc,
    onSetItems: onSetTocItems,
    onToggle: onToggleToc,
  } = toc;
  const { t } = useTranslation();
  const documentState = useDocumentState(documentId);
  const { provides: zoomControls } = useZoom(documentId);
  const zoom = documentState?.scale || 1;
  const loadedDocument = documentState?.document ?? undefined;
  const pdfBaseWidth = useMemo(() => {
    const pages = loadedDocument?.pages;
    if (!pages || pages.length === 0) return 0;
    return pages.reduce((max, page) => Math.max(max, page.size.width), 0);
  }, [loadedDocument]);
  const readingProgress = usePdfiumReadingProgress({
    article,
    documentId,
    documentReady: Boolean(loadedDocument),
    openTrace,
    pageCount,
    onSaveArticleReadingProgress: saveArticleReadingProgress,
  });
  const {
    currentPage,
    initialPageNumber,
    jumpToPdfiumPage,
    markInitialPageReady,
    restoringInitialPage,
    scroll,
  } = readingProgress;
  const documentText = usePdfiumDocumentText({
    currentPageIndex: currentPage - 1,
    document: loadedDocument,
    engine,
    openTrace,
  });
  const {
    cachedPdfiumPageText,
    ensurePdfTextDocument,
    extractPdfiumPageText,
    markPdfiumFirstPageReady,
    pdfFirstPageReady,
    pdfTextDocument,
    pdfTextIndexPreparing,
  } = documentText;
  const pdfTranslation = usePdfiumBilingualTranslation({
    articleId: article.id,
    currentPageIndex: currentPage - 1,
    document: loadedDocument,
    engine,
    extractPageText: extractPdfiumPageText,
    jumpToPage: jumpToPdfiumPage,
    targetLanguage: settings?.bilingualTranslationTargetLanguage,
  });
  const [readerSettings, updateReaderSettings] = useDesktopReaderSettings();
  const [pdfEyeCareEnabled, setPdfEyeCareEnabled] = usePdfEyeCareMode();
  const annotationLine = useReaderAnnotationLine(userProfile);
  const sourceReaderApp = useSourceReaderApp({
    articleActions,
    collections,
    onOpenEvidenceSource,
    messageSendShortcut,
    selectionActionShortcuts,
    settings,
    session: {
      agents,
      annotations: articleAnnotations,
      article,
      clearPendingOnArticleChange: true,
      clearPendingOnDeleteAnnotation: true,
      onArticleChange,
      uiLanguage,
      onOpenAnnotation,
      userProfile,
    },
  });
  const {
    canvasRef,
    handleRef: readerSurfaceRef,
    railRef: notesRef,
    viewportRef: surfaceRef,
  } = sourceReaderApp.surface;
  const pageMetricsSource = usePdfiumPageMetrics({ canvasRef, pageCount });
  const {
    annotationRailViewportHeight,
    annotationRailViewportWidth,
    pageMetrics,
    pageMetricsRef,
    schedulePageMetricsUpdate,
  } = pageMetricsSource;
  const {
    askSelection,
    newAnnotationIds,
    session: sourceReaderSession,
    setStatusMessage,
    statusMessage,
    workspace: sourceReaderWorkspace,
  } = sourceReaderApp;
  const { annotations, annotationAgents } = sourceReaderSession;
  const { actionShortcuts, selection } = sourceReaderWorkspace;
  const {
    temporaryBoxes,
    setHighlightChoice,
    selectionAction,
    composer,
    clearSelection,
    openSelectionAction,
    setSelectionAction,
    setTemporaryBoxes,
    requestSelectionCopy,
    openComposer,
  } = selection;
  const {
    preparePdfiumSelectionAdjustmentSource,
    startPdfiumSelectionAdjustment,
    updatePdfiumSelectionAdjustment,
    finishPdfiumSelectionAdjustment,
  } = usePdfiumSelectionAdjustment({
    canvasRef,
    contributorId: userProfile.id,
    document: loadedDocument,
    engine,
    extractPageText: extractPdfiumPageText,
    pageMetricsRef,
    selectionAction,
    setSelectionAction,
    setTemporaryBoxes,
  });
  const boxes = useMemo(
    () => pdfiumAnnotationBoxes(annotations, pageMetrics, userProfile, annotationAgents),
    [annotationAgents, annotations, pageMetrics, userProfile],
  );
  const pendingSelectionPresentation = useMemo(() => {
    const anchor = selectionAction?.anchor;
    const canvas = canvasRef.current;
    if (!selectionAction || !anchor || !isPdfTextAnchor(anchor) || !canvas) return null;
    return pdfiumPendingSelectionPresentation(
      selectionAction,
      pageMetrics[anchor.pageIndex],
      canvas.getBoundingClientRect(),
      userProfile.id,
    );
  }, [canvasRef, pageMetrics, selectionAction, userProfile.id]);
  const visibleTemporaryBoxes = selectionAction
    ? (pendingSelectionPresentation?.boxes ?? [])
    : temporaryBoxes;
  const { handleHighlightClick, handlePdfiumCanvasClickCapture } = usePdfiumHighlightHitTesting({
    boxes,
    canvasRef,
    selectionAction,
    composer,
    onOpenAnnotation,
    setHighlightChoice,
  });
  const visiblePdfAnnotations = useMemo(
    () => pdfiumVisibleAnnotations(annotations, boxes),
    [annotations, boxes],
  );
  const readerLayout = usePdfiumReaderLayout({
    annotationCount: annotations.length,
    articleId: article.id,
    canvasRef,
    documentScale: documentState?.scale,
    notesRef,
    pageMetrics,
    pdfBaseWidth,
    // EmbedPDF zooms around the viewport center by default, which scrolls a just-opened document
    // down and pushes the top of the first page out of view.
    requestZoom: zoomControls
      ? (scale) => zoomControls.requestZoom(scale, { vx: 0, vy: 0 })
      : undefined,
    schedulePageMetricsUpdate,
    surfaceRef,
    viewportHeight: annotationRailViewportHeight,
    viewportWidth: annotationRailViewportWidth,
    visibleAnnotationCount: visiblePdfAnnotations.length,
    zoom,
  });
  const { annotationRailLayout, disableAutoZoom } = readerLayout;
  const navigation = usePdfiumNavigation({
    annotations,
    documentId,
    extractPageText: extractPdfiumPageText,
    focusAnnotationId,
    pageCount,
    scroll,
    onCloseToc,
    onFocusedAnnotation,
    onOpenAnnotation,
    onSetTocItems,
  });
  const { scrollToAnnotation, scrollToTocItem } = navigation;
  const activeTocIndex = useMemo(
    () => activeTocIndexForOffset(tocItems, currentPage - 1),
    [currentPage, tocItems],
  );

  const openLifecycleMarkers = usePdfiumOpenLifecycle({
    annotationCount: annotations.length,
    boxCount: boxes.length,
    currentPage,
    initialPageNumber,
    loadedDocumentPageCount: documentState?.document?.pageCount,
    markInitialPageReady,
    markPdfiumFirstPageReady,
    openTrace,
    pageMetrics,
    restoringInitialPage,
    schedulePageMetricsUpdate,
    scroll,
  });

  const turnPdfPageFromKeyboard = useCallback(
    (direction: ReaderPageTurnDirection) => {
      if (direction === 'left') {
        if (currentPage > 1) scroll?.scrollToPreviousPage('smooth');
        return;
      }
      if (currentPage < pageCount) scroll?.scrollToNextPage('smooth');
    },
    [currentPage, pageCount, scroll],
  );

  useReaderPageTurnKeys({
    enabled: Boolean(scroll && documentState?.document),
    onTurnPage: turnPdfPageFromKeyboard,
  });

  const applyManualPdfZoom = useCallback(
    (scale: number) => {
      disableAutoZoom();
      zoomControls?.requestZoom(scale);
    },
    [disableAutoZoom, zoomControls],
  );

  const fitPdfWidth = useCallback(() => {
    const pageSize = loadedDocument?.pages[currentPage - 1]?.size ?? loadedDocument?.pages[0]?.size;
    const baseWidth = pageSize?.width || pdfBaseWidth;
    const nextZoom = computePdfFitWidthZoom({
      viewportWidth: annotationRailViewportWidth,
      baseWidth,
    });
    if (nextZoom !== null) applyManualPdfZoom(nextZoom);
  }, [annotationRailViewportWidth, applyManualPdfZoom, currentPage, loadedDocument, pdfBaseWidth]);

  const fitPdfPage = useCallback(() => {
    const pageSize = loadedDocument?.pages[currentPage - 1]?.size ?? loadedDocument?.pages[0]?.size;
    if (!pageSize) return;
    const nextZoom = computePdfFitPageZoom({
      viewportWidth: annotationRailViewportWidth,
      viewportHeight: annotationRailViewportHeight,
      baseWidth: pageSize.width,
      baseHeight: pageSize.height,
    });
    if (nextZoom === null) return;
    applyManualPdfZoom(nextZoom);
    requestAnimationFrame(() =>
      scroll?.scrollToPage({ pageNumber: currentPage, behavior: 'instant', alignY: 0 }),
    );
  }, [
    scroll,
    annotationRailViewportHeight,
    annotationRailViewportWidth,
    applyManualPdfZoom,
    currentPage,
    loadedDocument,
  ]);

  usePdfZoomShortcuts({
    enabled: Boolean(zoomControls && loadedDocument),
    onZoomIn: () => applyManualPdfZoom(stepPdfZoom(zoom, 'in')),
    onZoomOut: () => applyManualPdfZoom(stepPdfZoom(zoom, 'out')),
    onZoomReset: () => applyManualPdfZoom(1),
  });

  function handleKeyDown(event: React.KeyboardEvent<HTMLElement>) {
    if (!selectionAction || composer) return;
    const shortcut = selectionActionShortcut(event, actionShortcuts);
    if (!shortcut) return;
    event.preventDefault();
    if (shortcut === 'copy') {
      requestSelectionCopy();
      return;
    }
    if (shortcut === 'ask') {
      askSelection(selectionAction, readerQuestionContext);
      return;
    }
    openComposer(selectionAction);
  }

  function handleSelection(anchor: ReturnType<typeof createPdfTextAnchor> | null) {
    if (!anchor?.exact.trim()) {
      // Embedpdf clears its selection on pointerdown/focus changes; while our
      // selection menu or composer owns the highlight, blank-click clearing is
      // handled by the reader shell pointer capture instead.
      if (!selectionAction && !composer) clearSelection();
      return;
    }
    const metric = pageMetrics[anchor.pageIndex];
    const lastRect = anchor.rects[anchor.rects.length - 1];
    const canvas = canvasRef.current;
    if (!metric || !lastRect || !canvas) return;
    const lastDomRect = new DOMRect(
      metric.left + lastRect.x * metric.width,
      metric.top + lastRect.y * metric.height,
      Math.max(1, lastRect.width * metric.width),
      Math.max(2, lastRect.height * metric.height),
    );
    openSelectionAction(
      {
        ...selectionActionPosition(lastDomRect, canvas.getBoundingClientRect()),
        anchor,
        adjustable: true,
      },
      pdfiumTemporaryBoxes(anchor, metric, userProfile.id),
    );
    void preparePdfiumSelectionAdjustmentSource(anchor.pageIndex);
  }

  function readerQuestionContext(anchor: Annotation['anchor']): ReaderQuestionContext {
    return {
      sourceType: 'pdf',
      quote: anchor.exact,
      title: article.title,
      locationLabel: isPdfTextAnchor(anchor)
        ? i18next.t('pdfReader.pageLabel', { page: anchor.pageIndex + 1 })
        : undefined,
      anchor,
      nearbyText: isPdfTextAnchor(anchor) ? cachedPdfiumPageText(anchor.pageIndex) : undefined,
    };
  }

  function revealReaderChatContext(context: ReaderQuestionContext) {
    const anchor = context.anchor;
    if (!anchor || !isPdfTextAnchor(anchor)) return;
    scroll?.scrollToPage({
      pageNumber: anchor.pageIndex + 1,
      behavior: 'smooth',
    });
  }

  function handleAnnotationLayoutChange() {
    debugPdfLayout('annotation-layout-change', {
      mode: annotationRailLayout?.mode,
      railWidth: annotationRailLayout?.railWidth,
      zoom,
    });
  }

  function showStatusMessage(message: string) {
    setStatusMessage(message);
    window.setTimeout(() => setStatusMessage(''), 1800);
  }

  const revealPdfiumSearchMatch = useCallback(
    async (match: { id: string; start: number; end: number }) => {
      if (!pdfTextDocument || !loadedDocument) return [];
      const page = pdfTextDocument.pages.find(
        (item) => match.start >= item.bodyStart && match.end <= item.bodyEnd,
      );
      if (!page) return [];

      if (currentPage !== page.pageIndex + 1) {
        jumpToPdfiumPage(page.pageIndex + 1);
        schedulePageMetricsUpdate();
        return [];
      }

      const metric = pageMetrics[page.pageIndex];
      const pdfPage = loadedDocument.pages[page.pageIndex];
      if (!metric || !pdfPage) {
        schedulePageMetricsUpdate();
        return [];
      }

      const geometry = await engine.getPageGeometry(loadedDocument, pdfPage).toPromise();
      const rects = pdfiumRectsForTextRange(
        geometry,
        match.start - page.bodyStart,
        match.end - page.bodyStart,
        pdfPage.size.width,
        pdfPage.size.height,
      );
      return rects.map((rect, index) => {
        return {
          id: `${match.id}-${index}`,
          top: metric.top + rect.y * metric.height,
          left: metric.left + rect.x * metric.width,
          width: Math.max(1, rect.width * metric.width),
          height: Math.max(2, rect.height * metric.height),
        };
      });
    },
    [
      currentPage,
      engine,
      jumpToPdfiumPage,
      loadedDocument,
      pageMetrics,
      pdfTextDocument,
      schedulePageMetricsUpdate,
    ],
  );

  const tocStats = useMemo(
    () =>
      pdfiumTocAnnotationStats(
        tocItems,
        annotations,
        userProfile,
        annotationAgents,
        pdfTextDocument,
      ),
    [annotationAgents, annotations, pdfTextDocument, tocItems, userProfile],
  );

  const passageReveal = useAssistantPassageReveal({
    articleId: article.id,
    ready: Boolean(loadedDocument && pdfFirstPageReady),
    reveal: async (start, end) => {
      if (!loadedDocument) return [];
      const textDocument = pdfTextDocument ?? (await ensurePdfTextDocument());
      const page = textDocument.pages.find((item) => start < item.textEnd);
      if (!page) return [];

      const pdfPage = loadedDocument.pages[page.pageIndex];
      if (!pdfPage) return [];
      const rangeStart = Math.max(0, start - page.bodyStart);
      const rangeEnd = Math.max(rangeStart, Math.min(end, page.bodyEnd) - page.bodyStart);
      if (rangeEnd <= rangeStart) return [];

      const geometry = await engine.getPageGeometry(loadedDocument, pdfPage).toPromise();
      const rects = pdfiumRectsForTextRange(
        geometry,
        rangeStart,
        rangeEnd,
        pdfPage.size.width,
        pdfPage.size.height,
      );
      const first = rects[0];
      if (!first || !scroll) return [];
      scroll.scrollToPage({
        pageNumber: page.pageIndex + 1,
        pageCoordinates: { x: first.x * pdfPage.size.width, y: first.y * pdfPage.size.height },
        alignY: 25,
        behavior: 'instant',
      });
      // The virtual list mounts a distant page after the viewport applies the scroll.
      let metric;
      for (let frame = 0; frame < 12 && !metric; frame += 1) {
        await new Promise<void>((resolve) => window.requestAnimationFrame(() => resolve()));
        pageMetricsSource.updatePageMetrics();
        metric = pageMetricsRef.current[page.pageIndex];
      }
      if (!metric) return [];
      return rects.map((rect, index) => ({
        id: `passage-flash-${index}`,
        top: metric.top + rect.y * metric.height,
        left: metric.left + rect.x * metric.width,
        width: Math.max(1, rect.width * metric.width),
        height: Math.max(2, rect.height * metric.height),
      }));
    },
  });

  const pdfHeaderByline = formatPdfHeaderAuthors(article.pdf.metadata.author || '');
  const { searchOpen, viewProps: readerAppViewProps } = useSourceReaderAppView({
    app: sourceReaderApp,
    adapter: {
      navigation: {
        onNavigateAnnotation: (annotationId) => scrollToAnnotation(annotationId),
        onResolveAnnotationNavigation: () =>
          pdfiumAnnotationNavigationState(annotations, selectedAnnotationId, currentPage),
        onScrollToHighlight: scrollToAnnotation,
        onScrollToHeading: scrollToTocItem,
      },
      onHighlightClick: handleHighlightClick,
      onAnnotationLayoutChange: handleAnnotationLayoutChange,
      onRevealReaderChatContext: revealReaderChatContext,
      questionContext: readerQuestionContext,
      search: {
        externalPreparing: pdfTextIndexPreparing,
        revealSearchMatch: revealPdfiumSearchMatch,
        text: pdfTextDocument?.text || '',
      },
      selection: {
        onMouseUp: () => undefined,
        onSelectionHandleDrag: updatePdfiumSelectionAdjustment,
        onSelectionHandleDragEnd: finishPdfiumSelectionAdjustment,
        onSelectionHandleDragStart: startPdfiumSelectionAdjustment,
      },
    },
    annotations: {
      activeId: selectedAnnotationId,
      annotations,
      boxes,
      distillationAnimation,
      filteredAnnotations: visiblePdfAnnotations,
      newAnnotationIds,
      passageFlashBoxes: passageReveal.flashBoxes,
      railLayoutOverride: annotationRailLayout,
      temporaryBoxes: visibleTemporaryBoxes,
    },
    article: {
      content: (
        <div
          className="pdfium-spike-canvas"
          onClickCapture={handlePdfiumCanvasClickCapture}
          onDoubleClickCapture={suppressPdfiumContinuousTextSelectionEvent}
          onMouseDownCapture={suppressPdfiumContinuousTextSelectionEvent}
        >
          <GlobalPointerProvider documentId={documentId}>
            <Viewport className="pdfium-spike-viewport" documentId={documentId}>
              <Scroller
                documentId={documentId}
                renderPage={({ pageIndex, rotatedWidth, rotatedHeight }) => (
                  <div
                    className="pdfium-spike-page-shell"
                    data-pdfium-page-index={pageIndex}
                    style={{ width: rotatedWidth, height: rotatedHeight }}
                  >
                    <PagePointerProvider
                      className="pdfium-spike-page"
                      documentId={documentId}
                      pageIndex={pageIndex}
                    >
                      <PdfiumPageCanvas documentId={documentId} pageIndex={pageIndex} />
                      <SelectionLayer
                        documentId={documentId}
                        pageIndex={pageIndex}
                        textStyle={{ background: 'rgb(77 155 114 / 0.18)' }}
                      />
                      {pdfTranslation.renderPageOverlay(pageIndex, rotatedWidth)}
                    </PagePointerProvider>
                  </div>
                )}
              />
            </Viewport>
          </GlobalPointerProvider>
        </div>
      ),
      extracted: {
        title: article.title,
        byline: article.pdf.metadata.author,
        content: '',
      },
      id: article.id,
    },
    shell: {
      onClose,
      onCloseFloatingPanels: onCloseToc,
      onCloseResponsivePanels: onCloseToc,
      onToggleSettings: () => undefined,
      settingsOpen: false,
      showSettings: false,
    },
    toc: {
      activeIndex: activeTocIndex,
      annotationStats: tocStats,
      items: tocItems,
      open: tocOpen,
      onClose: onCloseToc,
      onToggle: onToggleToc,
    },
    toolbar: {
      controls: (
        <>
          <div className="reader-floating-control-group">
            <ReaderTooltip content={t('readerControls.previousPage')} side="bottom">
              <button
                aria-label={t('readerControls.previousPage')}
                className="reader-icon-button"
                disabled={currentPage <= 1}
                type="button"
                onClick={() => scroll?.scrollToPreviousPage('smooth')}
              >
                <HugeiconsIcon icon={ArrowLeft01Icon} size={16} />
              </button>
            </ReaderTooltip>
            <span className="reader-floating-value is-wide">
              {currentPage} / {pageCount}
            </span>
            <input
              aria-label={t('readerControls.jumpPdfPage')}
              className="ebook-progress-slider reader-floating-slider pdfium-page-slider"
              max={pageCount}
              min="1"
              step="1"
              style={
                {
                  '--ebook-progress-percent': `${pdfPageProgressPercent(currentPage, pageCount)}%`,
                } as React.CSSProperties
              }
              type="range"
              value={currentPage}
              onChange={(event) => jumpToPdfiumPage(Number(event.currentTarget.value))}
            />
            <ReaderTooltip content={t('readerControls.nextPage')} side="bottom">
              <button
                aria-label={t('readerControls.nextPage')}
                className="reader-icon-button"
                disabled={currentPage >= pageCount}
                type="button"
                onClick={() => scroll?.scrollToNextPage('smooth')}
              >
                <HugeiconsIcon icon={ArrowRight01Icon} size={16} />
              </button>
            </ReaderTooltip>
          </div>
          {pdfTranslation.toolbar}
          <ReaderToolbarSliderPopover
            footer={
              <div
                className="pdfium-zoom-presets"
                role="group"
                aria-label={t('readerControls.pdfZoom')}
              >
                <button type="button" onClick={fitPdfWidth}>
                  {t('readerControls.pdfFitWidth')}
                </button>
                <button type="button" onClick={fitPdfPage}>
                  {t('readerControls.pdfFitPage')}
                </button>
                <button type="button" onClick={() => applyManualPdfZoom(1)}>
                  {t('readerControls.pdfActualSize')}
                </button>
              </div>
            }
            icon={<HugeiconsIcon icon={SearchAddIcon} size={16} />}
            label={t('readerControls.pdfZoom')}
            max={200}
            min={50}
            step={5}
            unit="%"
            value={Math.round(zoom * 100)}
            onChange={(value) => applyManualPdfZoom(value / 100)}
          />
          <ReaderToolbarAppearancePopover
            annotationLine={annotationLine}
            extraSections={
              <div className="reader-appearance-section">
                <span className="reader-appearance-label">{t('readerControls.pdfEyeCare')}</span>
                <div
                  className="pdfium-eye-care-toggle"
                  role="radiogroup"
                  aria-label={t('readerControls.pdfEyeCare')}
                >
                  <button
                    type="button"
                    role="radio"
                    aria-checked={!pdfEyeCareEnabled}
                    className={!pdfEyeCareEnabled ? 'is-active' : undefined}
                    onClick={() => setPdfEyeCareEnabled(false)}
                  >
                    {t('readerControls.pdfEyeCareOriginal')}
                  </button>
                  <button
                    type="button"
                    role="radio"
                    aria-checked={pdfEyeCareEnabled}
                    className={pdfEyeCareEnabled ? 'is-active' : undefined}
                    onClick={() => setPdfEyeCareEnabled(true)}
                  >
                    {t('readerControls.pdfEyeCareDark')}
                  </button>
                </div>
              </div>
            }
            labels={{
              annotationColor: t('readerUi.annotationLineColor'),
              appearance: t('readerUi.readerAppearance'),
              articleWidth: t('readerUi.articleWidth'),
              distillationColor: t('readerUi.distillationColor'),
              fontSize: t('readerUi.fontSize'),
              paper: t('readerUi.readerPaper'),
            }}
            settings={readerSettings}
            showPaper={false}
            onChange={updateReaderSettings}
          />
        </>
      ),
      headerMeta: {
        title: article.title,
        byline: pdfHeaderByline,
      },
      readingProgress: pageProgress(currentPage - 1, pageCount),
    },
    userProfile,
  });
  const lastSyncedAssistantTextRef = useRef<{
    textDocument: PdfTextDocument;
    tocVersion: number;
  } | null>(null);
  const readAssistantTextInput = useStableCallback(() => ({
    articleId: article.id,
    ensurePdfTextDocument,
    loadedDocument,
    pdfTextDocument,
    tocItems,
    tocVersion,
  }));
  const saveAssistantText = useCallback((marker: HTMLElement | null) => {
    const input = readAssistantTextInput();
    const { loadedDocument: textSourceDocument } = input;
    if (!marker || !textSourceDocument) return;
    let cancelled = false;
    void (async () => {
      const hasArticleText = getOptionalDesktopApi()?.assistant?.hasArticleText;
      // Full-text extraction is slow on long PDFs, so it runs only until main has a copy.
      if (!hasArticleText) return;
      if (
        !lastSyncedAssistantTextRef.current &&
        (await hasArticleText(input.articleId).catch(() => true))
      ) {
        return;
      }
      const textDocument = input.pdfTextDocument ?? (await input.ensurePdfTextDocument());
      if (cancelled) return;
      const latest = readAssistantTextInput();
      if (
        lastSyncedAssistantTextRef.current?.textDocument === textDocument &&
        lastSyncedAssistantTextRef.current.tocVersion === latest.tocVersion
      ) {
        return;
      }
      lastSyncedAssistantTextRef.current = { textDocument, tocVersion: latest.tocVersion };
      saveAssistantArticleText(latest.articleId, {
        text: textDocument.text,
        sections: pdfReaderReadingSections(
          textDocument,
          latest.tocItems,
          textSourceDocument.pages.length,
        ),
      });
    })().catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, []);
  const readSearchTextInput = useStableCallback(() => ({
    ensurePdfTextDocument,
    setStatusMessage,
  }));
  const prepareSearchText = useCallback((marker: HTMLElement | null) => {
    if (!marker) return;
    const input = readSearchTextInput();
    let cancelled = false;
    void input.ensurePdfTextDocument().catch(() => {
      if (!cancelled) input.setStatusMessage(i18next.t('pdfReader.readFailed'));
    });
    return () => {
      cancelled = true;
    };
  }, []);
  const visibleReaderAppViewProps = selectionAction
    ? {
        ...readerAppViewProps,
        selection: {
          ...readerAppViewProps.selection,
          selectionAction: pendingSelectionPresentation?.action ?? null,
        },
      }
    : readerAppViewProps;

  return (
    <section
      className={[
        'source-pdfium-spike-reader',
        restoringInitialPage ? 'is-restoring-initial-page' : '',
        pdfEyeCareEnabled ? 'is-pdf-eye-care' : '',
      ]
        .filter(Boolean)
        .join(' ')}
      onKeyDown={handleKeyDown}
    >
      <style>{readerDesktopEmbeddedBundleStyles}</style>
      <EmbedPdfSelectionBridge
        documentId={documentId}
        engine={engine}
        onInvalidSelection={showStatusMessage}
        onSelection={handleSelection}
      />
      {restoringInitialPage ? (
        <div className="pdf-reader-status" role="status">
          <HugeiconsIcon icon={Loading03Icon} className="is-spinning" size={18} />
          <span>{t('pdfReader.restoringPage', { page: initialPageNumber })}</span>
        </div>
      ) : null}
      {statusMessage ? (
        <div className="pdf-reader-status" role="status">
          <span>{statusMessage}</span>
        </div>
      ) : null}
      <ReaderAppView
        {...visibleReaderAppViewProps}
        ref={readerSurfaceRef}
        viewportOverlay={viewportOverlay}
      />
      {readingProgress.markers}
      {documentText.prefetchMarker}
      {pageMetricsSource.marker}
      {readerLayout.markers}
      {navigation.markers}
      {openLifecycleMarkers}
      {passageReveal.marker}
      {loadedDocument && pdfFirstPageReady ? (
        <span
          hidden
          key={`${pdfTextDocument ? 'text' : 'pending'}:${tocVersion}`}
          ref={saveAssistantText}
        />
      ) : null}
      {searchOpen && loadedDocument ? <span hidden ref={prepareSearchText} /> : null}
      {pdfTranslation.dialog}
    </section>
  );
}
