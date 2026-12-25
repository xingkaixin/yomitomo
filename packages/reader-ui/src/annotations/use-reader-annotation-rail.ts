import React from 'react';
import { useStableCallback } from '../hooks/use-stable-callback';
import type { HighlightBox } from '@yomitomo/core';
import type { Annotation } from '@yomitomo/shared';
import {
  buildAnnotationRailItems,
  type AnnotationRailItem,
  type AnnotationRailLayout,
  type AnnotationRailSide,
} from './annotation-rail-layout';
import { animateRailChanges } from './annotation-rail-motion';
import { useInterval } from '../hooks/use-interval';
import { useMountEffect } from '../hooks/use-mount-effect';

const RAIL_PAINT_OVERSCAN_PX = 1000;
const RAIL_MOUNT_OVERSCAN_PX = 1400;
const RAIL_MOUNT_SAFE_MARGIN_PX = 700;
const DEFAULT_ESTIMATED_CARD_HEIGHT = 240;
const FILTERED_NOTE_EXIT_MS = 190;

type ViewportBand = {
  bottom: number;
  top: number;
};

function initialViewportBand(): ViewportBand {
  const height = typeof window !== 'undefined' && window.innerHeight > 0 ? window.innerHeight : 900;
  return {
    top: -RAIL_MOUNT_OVERSCAN_PX,
    bottom: height + RAIL_MOUNT_OVERSCAN_PX,
  };
}

function stringArraysEqual(left: string[], right: string[]): boolean {
  return left.length === right.length && left.every((item, index) => item === right[index]);
}

function stringSetsEqual(left: Set<string>, right: Set<string>): boolean {
  if (left.size !== right.size) return false;
  for (const item of left) {
    if (!right.has(item)) return false;
  }
  return true;
}

type RailState = {
  agedExitIds: Set<string>;
  exitingIds: Set<string>;
  ids: string[];
  noteHeights: Record<string, number>;
  sourceIds: string[];
  stackFrontId: string | null;
  viewportBand: ViewportBand;
  visibleIds: string[];
};

type RailEvent =
  | { type: 'exitTicked' }
  | { type: 'noteHeightsMeasured'; heights: Iterable<[string, number]> }
  | { type: 'railAnnotationsChanged'; sourceIds: string[]; visibleIds: string[] }
  | { type: 'stackFrontChanged'; annotationId: string }
  | { type: 'viewportMoved'; height: number; top: number };

function railReducer(state: RailState, event: RailEvent): RailState {
  switch (event.type) {
    case 'exitTicked': {
      // A note survives one full interval, so one that starts exiting mid-interval still fades out.
      const exitingIds = new Set([...state.exitingIds].filter((id) => !state.agedExitIds.has(id)));
      const renderedIds = new Set([...state.visibleIds, ...exitingIds]);
      return {
        ...state,
        agedExitIds: exitingIds,
        exitingIds,
        ids: state.sourceIds.filter((id) => renderedIds.has(id)),
      };
    }
    case 'noteHeightsMeasured': {
      let noteHeights = state.noteHeights;
      for (const [annotationId, height] of event.heights) {
        if (state.noteHeights[annotationId] === height) continue;
        if (noteHeights === state.noteHeights) noteHeights = { ...state.noteHeights };
        noteHeights[annotationId] = height;
      }
      return noteHeights === state.noteHeights ? state : { ...state, noteHeights };
    }
    case 'railAnnotationsChanged': {
      const sourceIdSet = new Set(event.sourceIds);
      const visibleIdSet = new Set(event.visibleIds);
      const currentIds = state.ids.length > 0 ? state.ids : event.sourceIds;
      const exitingIds = currentIds.filter((id) => sourceIdSet.has(id) && !visibleIdSet.has(id));
      const renderedIds = new Set([...event.visibleIds, ...exitingIds]);
      const ids = event.sourceIds.filter((id) => renderedIds.has(id));
      const nextExitingIds = new Set(exitingIds);
      const unchanged =
        stringArraysEqual(state.ids, ids) && stringSetsEqual(state.exitingIds, nextExitingIds);
      return {
        ...state,
        exitingIds: unchanged ? state.exitingIds : nextExitingIds,
        ids: unchanged ? state.ids : ids,
        sourceIds: event.sourceIds,
        visibleIds: event.visibleIds,
      };
    }
    case 'stackFrontChanged':
      return { ...state, stackFrontId: event.annotationId };
    case 'viewportMoved': {
      if (event.height <= 0) return state;
      const safeTop = event.top - RAIL_MOUNT_SAFE_MARGIN_PX;
      const safeBottom = event.top + event.height + RAIL_MOUNT_SAFE_MARGIN_PX;
      if (state.viewportBand.top <= safeTop && state.viewportBand.bottom >= safeBottom) {
        return state;
      }
      return {
        ...state,
        viewportBand: {
          top: event.top - RAIL_MOUNT_OVERSCAN_PX,
          bottom: event.top + event.height + RAIL_MOUNT_OVERSCAN_PX,
        },
      };
    }
  }
}

function initialRailState({
  sourceIds,
  visibleIds,
}: {
  sourceIds: string[];
  visibleIds: string[];
}) {
  return railReducer(
    {
      agedExitIds: new Set(),
      exitingIds: new Set(),
      ids: sourceIds,
      noteHeights: {},
      sourceIds,
      stackFrontId: null,
      viewportBand: initialViewportBand(),
      visibleIds,
    },
    { type: 'railAnnotationsChanged', sourceIds, visibleIds },
  );
}

// Layerizing grows with every transformed card that paints, so back cards far from view stop painting.
function markNotesOffscreen(entries: IntersectionObserverEntry[]) {
  for (const entry of entries) {
    entry.target.toggleAttribute('data-rail-offscreen', !entry.isIntersecting);
  }
}

export type UseReaderAnnotationRailOptions = {
  activeId: string | null;
  annotationRailLayout?: AnnotationRailLayout;
  annotations: Annotation[];
  boxes: HighlightBox[];
  canvasRef?: React.RefObject<HTMLElement | null>;
  filteredAnnotations: Annotation[];
  noteRefs: React.RefObject<Map<string, HTMLElement>>;
  onAnnotationLayoutChange?: () => void;
  surfaceRef?: React.RefObject<HTMLElement | null>;
};

export type ReaderAnnotationRailState = {
  annotationRailItems: ReturnType<typeof buildAnnotationRailItems>;
  exitingAnnotationIds: Set<string>;
  /** Attach to an element that contains the rail; reports rail layout changes after each commit. */
  layoutChangeRef: (element: HTMLElement | null) => void;
  mountedAnnotationRailItems: ReturnType<typeof buildAnnotationRailItems>;
  noteRefForAnnotation: (annotationId: string) => (element: HTMLElement | null) => void;
  visibleAnnotationIds: Set<string>;
  visibleAnnotations: Annotation[];
  visibleRailAnnotations: Annotation[];
};

export function useReaderAnnotationRail({
  activeId,
  annotationRailLayout,
  annotations,
  boxes,
  canvasRef,
  filteredAnnotations,
  noteRefs,
  onAnnotationLayoutChange,
  surfaceRef,
}: UseReaderAnnotationRailOptions): ReaderAnnotationRailState {
  const visibleAnnotations = filteredAnnotations;
  const visibleAnnotationIds = React.useMemo(
    () => new Set(visibleAnnotations.map((annotation) => annotation.id)),
    [visibleAnnotations],
  );
  const visibleRailAnnotations = React.useMemo(
    () => annotations.filter((annotation) => visibleAnnotationIds.has(annotation.id)),
    [annotations, visibleAnnotationIds],
  );
  const sourceIds = React.useMemo(
    () => annotations.map((annotation) => annotation.id),
    [annotations],
  );
  const visibleIds = React.useMemo(
    () => visibleRailAnnotations.map((annotation) => annotation.id),
    [visibleRailAnnotations],
  );
  const [rail, dispatch] = React.useReducer(
    railReducer,
    { sourceIds, visibleIds },
    initialRailState,
  );
  if (
    !stringArraysEqual(rail.sourceIds, sourceIds) ||
    !stringArraysEqual(rail.visibleIds, visibleIds)
  ) {
    dispatch({ type: 'railAnnotationsChanged', sourceIds, visibleIds });
  }
  if (activeId && rail.stackFrontId !== activeId) {
    dispatch({ type: 'stackFrontChanged', annotationId: activeId });
  }
  const { exitingIds, ids: railIds, noteHeights, viewportBand } = rail;
  // Clearing the selection releases the highlight only; the stack keeps its order instead of reshuffling.
  const stackFrontId = activeId ?? rail.stackFrontId;
  const noteElementsRef = React.useRef(new Map<string, HTMLElement>());
  const noteRefCallbacksRef = React.useRef(
    new Map<string, (element: HTMLElement | null) => void>(),
  );
  const noteResizeObserverRef = React.useRef<ResizeObserver | null>(null);
  const noteViewportObserverRef = React.useRef<IntersectionObserver | null>(null);
  const pendingNoteHeightsRef = React.useRef(new Map<string, number>());
  const noteHeightFrameRef = React.useRef(0);
  const placedItemsRef = React.useRef(new Map<string, AnnotationRailItem>());
  const heldSidesRef = React.useRef(new Map<string, AnnotationRailSide>());
  const notifyAnnotationLayoutChange = useStableCallback(() => {
    onAnnotationLayoutChange?.();
  });

  const railAnnotationById = React.useMemo(
    () => new Map(annotations.map((annotation) => [annotation.id, annotation])),
    [annotations],
  );
  const railAnnotations = React.useMemo(
    () =>
      railIds
        .map((id) => railAnnotationById.get(id))
        .filter((annotation): annotation is Annotation => Boolean(annotation)),
    [railIds, railAnnotationById],
  );
  const documentAnnotationRailLayout = React.useMemo(() => {
    if (!annotationRailLayout) return undefined;
    const layout: AnnotationRailLayout = {
      articleCenterX: annotationRailLayout.articleCenterX,
      leftRailLeft: annotationRailLayout.leftRailLeft,
      mode: annotationRailLayout.mode,
      railWidth: annotationRailLayout.railWidth,
      rightRailLeft: annotationRailLayout.rightRailLeft,
    };
    if (annotationRailLayout.articleWidth !== undefined)
      layout.articleWidth = annotationRailLayout.articleWidth;
    return layout;
  }, [
    annotationRailLayout?.articleCenterX,
    annotationRailLayout?.articleWidth,
    annotationRailLayout?.leftRailLeft,
    annotationRailLayout?.mode,
    annotationRailLayout?.railWidth,
    annotationRailLayout?.rightRailLeft,
  ]);
  const annotationRailItems = React.useMemo(() => {
    const laidOutItems = new Map(
      buildAnnotationRailItems(
        railAnnotations.filter((annotation) => !exitingIds.has(annotation.id)),
        boxes,
        stackFrontId,
        noteHeights,
        documentAnnotationRailLayout,
        heldSidesRef.current,
      ).map((item) => [item.annotation.id, item]),
    );
    // Exiting notes fade where they last sat. Source order keeps React from moving notes in the
    // DOM, which would cancel their running transitions.
    return railAnnotations.flatMap(
      ({ id }) => laidOutItems.get(id) ?? placedItemsRef.current.get(id) ?? [],
    );
  }, [stackFrontId, documentAnnotationRailLayout, boxes, exitingIds, noteHeights, railAnnotations]);

  // The shell reports width 0 before measurement. A stacked PDF can omit articleWidth.
  const mountAllCards =
    !annotationRailLayout ||
    (annotationRailLayout.mode === 'stacked' && annotationRailLayout.articleWidth !== 0);
  const mountedAnnotationRailItems = React.useMemo(() => {
    if (mountAllCards) return annotationRailItems;
    return annotationRailItems.filter((item) => {
      const id = item.annotation.id;
      if (id === activeId || exitingIds.has(id)) return true;
      const height = noteHeights[id] ?? DEFAULT_ESTIMATED_CARD_HEIGHT;
      const itemTop = Math.min(item.top, item.anchorTop);
      const itemBottom = Math.max(item.top + height, item.anchorTop);
      return itemTop <= viewportBand.bottom && itemBottom >= viewportBand.top;
    });
  }, [activeId, annotationRailItems, exitingIds, mountAllCards, noteHeights, viewportBand]);

  useInterval(
    () => dispatch({ type: 'exitTicked' }),
    exitingIds.size > 0 ? FILTERED_NOTE_EXIT_MS : null,
  );

  useMountEffect(() => {
    const surface = surfaceRef?.current;
    let viewportFrame = 0;
    const syncViewport = () => {
      viewportFrame = 0;
      const currentSurface = surfaceRef?.current;
      if (!currentSurface) return;
      const canvasOffsetTop = canvasRef?.current?.offsetTop ?? 0;
      dispatch({
        type: 'viewportMoved',
        top: currentSurface.scrollTop - canvasOffsetTop,
        height: currentSurface.clientHeight,
      });
    };
    const scheduleViewportSync = () => {
      if (viewportFrame) return;
      viewportFrame = window.requestAnimationFrame(syncViewport);
    };

    syncViewport();
    surface?.addEventListener('scroll', scheduleViewportSync, { passive: true });
    let surfaceResizeObserver: ResizeObserver | null = null;
    if (surface && typeof ResizeObserver !== 'undefined') {
      surfaceResizeObserver = new ResizeObserver(scheduleViewportSync);
      surfaceResizeObserver.observe(surface);
    }

    return () => {
      if (viewportFrame) window.cancelAnimationFrame(viewportFrame);
      surface?.removeEventListener('scroll', scheduleViewportSync);
      surfaceResizeObserver?.disconnect();
      noteResizeObserverRef.current?.disconnect();
      noteViewportObserverRef.current?.disconnect();
      if (noteHeightFrameRef.current) window.cancelAnimationFrame(noteHeightFrameRef.current);
    };
  });

  const flushPendingNoteHeights = React.useCallback(() => {
    noteHeightFrameRef.current = 0;
    if (pendingNoteHeightsRef.current.size === 0) return;

    const heights = pendingNoteHeightsRef.current;
    pendingNoteHeightsRef.current = new Map();
    dispatch({ type: 'noteHeightsMeasured', heights });
  }, []);

  const queueNoteHeight = React.useCallback(
    (annotationId: string, height: number) => {
      const nextHeight = Math.ceil(height);
      if (nextHeight <= 0) return;
      pendingNoteHeightsRef.current.set(annotationId, nextHeight);
      if (noteHeightFrameRef.current) return;
      noteHeightFrameRef.current = window.requestAnimationFrame(flushPendingNoteHeights);
    },
    [flushPendingNoteHeights],
  );

  const registerNoteElement = React.useCallback(
    (annotationId: string, element: HTMLElement | null) => {
      const existing = noteElementsRef.current.get(annotationId);
      if (existing && existing !== element) {
        noteResizeObserverRef.current?.unobserve(existing);
        noteViewportObserverRef.current?.unobserve(existing);
      }

      if (!element) {
        noteElementsRef.current.delete(annotationId);
        noteRefCallbacksRef.current.delete(annotationId);
        noteRefs.current.delete(annotationId);
        pendingNoteHeightsRef.current.delete(annotationId);
        return;
      }

      noteElementsRef.current.set(annotationId, element);
      noteRefs.current.set(annotationId, element);

      if (typeof IntersectionObserver !== 'undefined') {
        noteViewportObserverRef.current ??= new IntersectionObserver(markNotesOffscreen, {
          scrollMargin: `${RAIL_PAINT_OVERSCAN_PX}px 0px`,
        });
        noteViewportObserverRef.current.observe(element);
      }

      if (typeof ResizeObserver === 'undefined') {
        const height = Math.ceil(element.getBoundingClientRect().height);
        if (height > 0)
          dispatch({ type: 'noteHeightsMeasured', heights: [[annotationId, height]] });
        return;
      }
      if (!noteResizeObserverRef.current) {
        noteResizeObserverRef.current = new ResizeObserver((entries) => {
          for (const entry of entries) {
            const id = entry.target.getAttribute('data-annotation-id');
            if (id) queueNoteHeight(id, entry.contentRect.height);
          }
        });
      }
      noteResizeObserverRef.current.observe(element);
    },
    [noteRefs, queueNoteHeight],
  );

  const noteRefForAnnotation = React.useCallback(
    (annotationId: string) => {
      const existing = noteRefCallbacksRef.current.get(annotationId);
      if (existing) return existing;

      const callback = (element: HTMLElement | null) => {
        registerNoteElement(annotationId, element);
      };
      noteRefCallbacksRef.current.set(annotationId, callback);
      return callback;
    },
    [registerNoteElement],
  );

  // Recreated when rail items or note heights change, so the layout is reported after that commit.
  const layoutChangeRef = React.useCallback(
    (element: HTMLElement | null) => {
      if (!element) return;
      animateRailChanges(placedItemsRef.current, annotationRailItems, noteElementsRef.current, {
        animateMoves: annotationRailLayout?.mode !== 'stacked',
      });
      placedItemsRef.current = new Map(
        annotationRailItems.map((item) => [item.annotation.id, item]),
      );
      // Cards on screen keep their rail so neighbors entering above them cannot send them across
      // the article. Sides picked from estimated heights stay provisional until the card is measured.
      heldSidesRef.current = new Map(
        annotationRailLayout?.mode === 'both'
          ? annotationRailItems
              .filter((item) => noteHeights[item.annotation.id])
              .map((item) => [item.annotation.id, item.railSide])
          : [],
      );
      notifyAnnotationLayoutChange();
    },
    [annotationRailItems, annotationRailLayout?.mode, noteHeights],
  );

  return React.useMemo(
    () => ({
      annotationRailItems,
      exitingAnnotationIds: exitingIds,
      layoutChangeRef,
      mountedAnnotationRailItems,
      noteRefForAnnotation,
      visibleAnnotationIds,
      visibleAnnotations,
      visibleRailAnnotations,
    }),
    [
      annotationRailItems,
      exitingIds,
      layoutChangeRef,
      mountedAnnotationRailItems,
      noteRefForAnnotation,
      visibleAnnotationIds,
      visibleAnnotations,
      visibleRailAnnotations,
    ],
  );
}
