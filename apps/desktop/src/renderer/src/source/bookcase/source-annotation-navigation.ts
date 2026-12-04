import type { Annotation } from '@yomitomo/shared';
import type { HighlightBox } from '@yomitomo/core';
import { annotationNavigationForReferenceIndex } from '@yomitomo/reader-ui/reader-navigation';

export function navigationForActiveAnnotation(annotations: Annotation[], activeId: string | null) {
  if (!activeId) return null;
  const activeIndex = annotations.findIndex((annotation) => annotation.id === activeId);
  return activeIndex >= 0 ? annotationNavigationForReferenceIndex(annotations, activeIndex) : null;
}

type ViewportPosition = { annotationId: string; index: number; top: number; bottom: number };
type CachedViewportPositions = { offsetTop: number; positions: ViewportPosition[] };

const viewportPositionsCache = new WeakMap<
  Annotation[],
  WeakMap<HighlightBox[], CachedViewportPositions>
>();

export function annotationViewportPositions(
  annotations: Annotation[],
  boxes: HighlightBox[],
  canvasOffsetTop: number,
): ViewportPosition[] {
  let byBoxes = viewportPositionsCache.get(annotations);
  const cached = byBoxes?.get(boxes);
  if (cached && cached.offsetTop === canvasOffsetTop) return cached.positions;

  const indexById = new Map(annotations.map((annotation, index) => [annotation.id, index]));
  const positions = new Map<string, ViewportPosition>();

  for (const box of boxes) {
    const index = indexById.get(box.annotationId);
    if (index === undefined) continue;

    const top = canvasOffsetTop + box.top;
    const bottom = top + box.height;
    const current = positions.get(box.annotationId);
    if (current) {
      if (top < current.top) current.top = top;
      if (bottom > current.bottom) current.bottom = bottom;
    } else {
      positions.set(box.annotationId, {
        annotationId: box.annotationId,
        index,
        top,
        bottom,
      });
    }
  }

  const sorted = Array.from(positions.values()).toSorted(
    (left, right) => left.top - right.top || left.index - right.index,
  );
  if (!byBoxes) {
    byBoxes = new WeakMap();
    viewportPositionsCache.set(annotations, byBoxes);
  }
  byBoxes.set(boxes, { offsetTop: canvasOffsetTop, positions: sorted });
  return sorted;
}
