import React, { useCallback, useReducer, useRef } from 'react';
import { useStableCallback } from '../hooks/use-stable-callback';
import type { ReaderSearchToolbarMatch } from '../shell/reader-app-view-types';
import { computeThumbGeometry, prefersReducedMotion } from './scrollbar-mode';

export type ConversationTurnMarker = {
  id: string;
  question: string;
  answerSnippet?: string;
  badge?: string;
};

/**
 * Enhances HTML tables inside an article with overflow edge fades and a sticky horizontal
 * scrollbar placed outside the table border so it never overlaps the last row.
 */
export function enhanceArticleTables(
  articleEl: HTMLElement,
  scrollContainer: HTMLElement,
): () => void {
  const doc = articleEl.ownerDocument;
  const win = doc.defaultView ?? window;
  const tables = Array.from(articleEl.querySelectorAll('table')).filter(
    (table) => !table.closest('.ym-table-wrap'),
  );
  if (tables.length === 0) return () => undefined;

  const cleanups: Array<() => void> = [];

  for (const table of tables) {
    const parent = table.parentNode;
    if (!parent) continue;

    const wrap = doc.createElement('div');
    wrap.className = 'ym-table-wrap';

    const frame = doc.createElement('div');
    frame.className = 'ym-table-frame';

    const fadeLeft = doc.createElement('div');
    fadeLeft.className = 'ym-x-fade-left';
    fadeLeft.setAttribute('aria-hidden', 'true');

    const fadeRight = doc.createElement('div');
    fadeRight.className = 'ym-x-fade-right';
    fadeRight.setAttribute('aria-hidden', 'true');

    const scroller = doc.createElement('div');
    scroller.className = 'ym-table-scroll';

    const slot = doc.createElement('div');
    slot.className = 'ym-hbar-slot';
    slot.setAttribute('aria-hidden', 'true');

    const hbar = doc.createElement('div');
    hbar.className = 'ym-hbar';

    const htrack = doc.createElement('div');
    htrack.className = 'ym-htrack';

    const hthumb = doc.createElement('div');
    hthumb.className = 'ym-hthumb';

    hbar.appendChild(htrack);
    hbar.appendChild(hthumb);
    slot.appendChild(hbar);

    parent.insertBefore(wrap, table);
    scroller.appendChild(table);
    frame.appendChild(fadeLeft);
    frame.appendChild(fadeRight);
    frame.appendChild(scroller);
    wrap.appendChild(frame);
    wrap.appendChild(slot);

    let dragging = false;
    let dragStartX = 0;
    let dragStartScrollLeft = 0;

    const update = () => {
      const clientWidth = scroller.clientWidth;
      const scrollWidth = scroller.scrollWidth;
      const maxScroll = Math.max(0, scrollWidth - clientWidth);

      frame.classList.toggle('can-scroll-left', scroller.scrollLeft > 4);
      frame.classList.toggle('can-scroll-right', scroller.scrollLeft < maxScroll - 4);

      if (maxScroll <= 1) {
        slot.hidden = true;
        slot.style.transform = '';
        hbar.classList.remove('is-floating');
        return;
      }

      slot.hidden = false;
      const trackWidth = hbar.clientWidth || Math.max(0, clientWidth - 8);
      const geometry = computeThumbGeometry({
        clientSize: clientWidth,
        scrollSize: scrollWidth,
        scrollOffset: scroller.scrollLeft,
        trackSize: trackWidth,
        minThumbPx: 36,
      });
      hthumb.style.width = `${geometry.size}px`;
      hthumb.style.transform = `translate3d(${geometry.offset}px, 0, 0)`;

      const containerRect = scrollContainer.getBoundingClientRect();
      const wrapRect = wrap.getBoundingClientRect();
      const frameRect = frame.getBoundingClientRect();
      const targetBottom = containerRect.bottom - 4;
      const maxShift = Math.max(0, frameRect.height - 44);
      const rawShift = Math.max(0, wrapRect.bottom - targetBottom);
      const shift = Math.min(rawShift, maxShift);

      slot.style.transform = shift > 1 ? `translateY(${-Math.round(shift)}px)` : '';
      hbar.classList.toggle('is-floating', shift > 2);
    };

    const onThumbPointerDown = (event: PointerEvent) => {
      if (event.button !== 0) return;
      event.preventDefault();
      dragging = true;
      dragStartX = event.clientX;
      dragStartScrollLeft = scroller.scrollLeft;
      hbar.classList.add('is-dragging');
      hthumb.setPointerCapture?.(event.pointerId);
    };

    const onThumbPointerMove = (event: PointerEvent) => {
      if (!dragging) return;
      const maxScroll = Math.max(1, scroller.scrollWidth - scroller.clientWidth);
      const usable = Math.max(1, hbar.clientWidth - hthumb.offsetWidth);
      scroller.scrollLeft =
        dragStartScrollLeft + ((event.clientX - dragStartX) / usable) * maxScroll;
    };

    const endDrag = () => {
      if (!dragging) return;
      dragging = false;
      hbar.classList.remove('is-dragging');
    };

    const onTrackPointerDown = (event: PointerEvent) => {
      if (event.button !== 0 || event.target === hthumb) return;
      event.preventDefault();
      const rect = htrack.getBoundingClientRect();
      const ratio = Math.min(1, Math.max(0, (event.clientX - rect.left) / Math.max(1, rect.width)));
      const targetLeft = ratio * Math.max(0, scroller.scrollWidth - scroller.clientWidth);
      if (typeof scroller.scrollTo === 'function') {
        scroller.scrollTo({
          left: targetLeft,
          behavior: prefersReducedMotion(win) ? 'auto' : 'smooth',
        });
      } else {
        scroller.scrollLeft = targetLeft;
      }
    };

    scroller.addEventListener('scroll', update, { passive: true });
    scrollContainer.addEventListener('scroll', update, { passive: true });
    win.addEventListener('resize', update, { passive: true });
    hthumb.addEventListener('pointerdown', onThumbPointerDown);
    hthumb.addEventListener('pointermove', onThumbPointerMove);
    hthumb.addEventListener('pointerup', endDrag);
    hthumb.addEventListener('pointercancel', endDrag);
    htrack.addEventListener('pointerdown', onTrackPointerDown);

    const ro = typeof ResizeObserver === 'function' ? new ResizeObserver(update) : null;
    ro?.observe(scroller);
    ro?.observe(scrollContainer);
    const rafId = win.requestAnimationFrame(update);

    cleanups.push(() => {
      win.cancelAnimationFrame(rafId);
      ro?.disconnect();
      scroller.removeEventListener('scroll', update);
      scrollContainer.removeEventListener('scroll', update);
      win.removeEventListener('resize', update);
      hthumb.removeEventListener('pointerdown', onThumbPointerDown);
      hthumb.removeEventListener('pointermove', onThumbPointerMove);
      hthumb.removeEventListener('pointerup', endDrag);
      hthumb.removeEventListener('pointercancel', endDrag);
      htrack.removeEventListener('pointerdown', onTrackPointerDown);
      if (wrap.parentNode) {
        wrap.parentNode.insertBefore(table, wrap);
        wrap.remove();
      }
    });
  }

  return () => {
    for (const cleanup of cleanups) cleanup();
  };
}

type SearchHoverState = {
  index: number;
  topPercent: number;
} | null;

type SearchHoverEvent = { type: 'entered'; index: number; topPercent: number } | { type: 'left' };

function searchHoverReducer(_state: SearchHoverState, event: SearchHoverEvent): SearchHoverState {
  return event.type === 'entered' ? { index: event.index, topPercent: event.topPercent } : null;
}

function renderHighlightedPreview(preview: string, query: string): React.ReactNode {
  const trimmed = query.trim();
  if (!trimmed) return preview;
  const lowerPreview = preview.toLowerCase();
  const lowerQuery = trimmed.toLowerCase();
  const hitAt = lowerPreview.indexOf(lowerQuery);
  if (hitAt === -1) return preview;
  return (
    <>
      {preview.slice(0, hitAt)}
      <mark>{preview.slice(hitAt, hitAt + trimmed.length)}</mark>
      {preview.slice(hitAt + trimmed.length)}
    </>
  );
}

export function ReaderSearchTrackMarkers({
  activeMatchIndex,
  matches,
  query,
  textLength,
  onSelectMatch,
}: {
  activeMatchIndex: number;
  matches: readonly ReaderSearchToolbarMatch[];
  query: string;
  textLength: number;
  onSelectMatch: (index: number) => void;
}) {
  const [hovered, dispatchHover] = useReducer(searchHoverReducer, null);
  if (matches.length === 0 || textLength <= 0) return null;

  const hoveredMatch = hovered ? matches[hovered.index] : null;
  const previewTop = hovered ? Math.min(84, Math.max(16, hovered.topPercent)) : 50;

  return (
    <div
      className="ym-search-track"
      aria-hidden="true"
      onPointerLeave={() => dispatchHover({ type: 'left' })}
    >
      {matches.map((match, index) => {
        const ratio = Math.min(0.97, Math.max(0.03, match.start / Math.max(1, textLength)));
        const topPercent = Number((ratio * 100).toFixed(2));
        return (
          <button
            key={match.id}
            type="button"
            tabIndex={-1}
            className={index === activeMatchIndex ? 'ym-search-tick is-current' : 'ym-search-tick'}
            style={{ top: `${topPercent}%` }}
            onPointerEnter={() => dispatchHover({ type: 'entered', index, topPercent })}
            onClick={() => onSelectMatch(index)}
          />
        );
      })}
      <div
        className={hoveredMatch ? 'ym-track-preview is-open' : 'ym-track-preview'}
        style={{ top: `${previewTop}%` }}
      >
        {hoveredMatch ? renderHighlightedPreview(hoveredMatch.preview, query) : null}
      </div>
    </div>
  );
}

type TurnRailState = {
  activeIndex: number;
  hoveredIndex: number | null;
  hoveredTopPercent: number;
  revealed: boolean;
  scrollable: boolean;
};

type TurnRailEvent =
  | { type: 'activeMeasured'; activeIndex: number; scrollable: boolean }
  | { type: 'hovered'; index: number; topPercent: number }
  | { type: 'hoverCleared' }
  | { type: 'revealedChanged'; revealed: boolean };

function turnRailReducer(state: TurnRailState, event: TurnRailEvent): TurnRailState {
  switch (event.type) {
    case 'activeMeasured':
      if (state.activeIndex === event.activeIndex && state.scrollable === event.scrollable) {
        return state;
      }
      return { ...state, activeIndex: event.activeIndex, scrollable: event.scrollable };
    case 'hovered':
      return { ...state, hoveredIndex: event.index, hoveredTopPercent: event.topPercent };
    case 'hoverCleared':
      return state.hoveredIndex === null ? state : { ...state, hoveredIndex: null };
    case 'revealedChanged':
      return state.revealed === event.revealed ? state : { ...state, revealed: event.revealed };
  }
}

const initialTurnRailState: TurnRailState = {
  activeIndex: 0,
  hoveredIndex: null,
  hoveredTopPercent: 50,
  revealed: false,
  scrollable: false,
};

export function ConversationTurnRail({
  itemAttribute = 'data-turn-id',
  scrollContainerRef,
  turns,
}: {
  itemAttribute?: string;
  scrollContainerRef: React.RefObject<HTMLElement | null>;
  turns: readonly ConversationTurnMarker[];
}) {
  const [state, dispatch] = useReducer(turnRailReducer, initialTurnRailState);
  const railRef = useRef<HTMLDivElement | null>(null);
  const revealTimerRef = useRef<number | undefined>(undefined);

  const measureActive = useStableCallback(() => {
    const container = scrollContainerRef.current;
    if (!container) return;
    const scrollable = container.scrollHeight - container.clientHeight > 48;
    const threshold = container.scrollTop + 48;
    let activeIndex = 0;
    for (let index = 0; index < turns.length; index += 1) {
      const turn = turns[index];
      if (!turn) continue;
      const target = container.querySelector<HTMLElement>(
        `[${itemAttribute}="${CSS.escape(turn.id)}"]`,
      );
      if (target && target.offsetTop <= threshold) activeIndex = index;
    }
    dispatch({ type: 'activeMeasured', activeIndex, scrollable });
  });

  const attachRail = useCallback(
    (rail: HTMLDivElement | null) => {
      railRef.current = rail;
      const container = scrollContainerRef.current;
      if (!rail || !container) return;

      const onScroll = () => {
        measureActive();
        dispatch({ type: 'revealedChanged', revealed: true });
        window.clearTimeout(revealTimerRef.current);
        revealTimerRef.current = window.setTimeout(() => {
          dispatch({ type: 'revealedChanged', revealed: false });
        }, 900);
      };

      container.addEventListener('scroll', onScroll, { passive: true });
      const ro = typeof ResizeObserver === 'function' ? new ResizeObserver(measureActive) : null;
      ro?.observe(container);
      const rafId = window.requestAnimationFrame(measureActive);

      return () => {
        window.cancelAnimationFrame(rafId);
        window.clearTimeout(revealTimerRef.current);
        container.removeEventListener('scroll', onScroll);
        ro?.disconnect();
      };
    },
    [measureActive, scrollContainerRef, turns.length],
  );

  if (turns.length < 3) return null;

  const hoveredTurn = state.hoveredIndex !== null ? turns[state.hoveredIndex] : null;
  const previewTop = Math.min(82, Math.max(18, state.hoveredTopPercent));

  function updateDockWidths(clientY: number | null) {
    const rail = railRef.current;
    if (!rail) return;
    const ticks = rail.querySelectorAll<HTMLButtonElement>('.ym-turn-tick');
    if (clientY === null || prefersReducedMotion()) {
      for (const tick of ticks) tick.style.removeProperty('width');
      return;
    }
    for (const tick of ticks) {
      const rect = tick.getBoundingClientRect();
      const distance = Math.abs(clientY - (rect.top + rect.height / 2));
      const boost = Math.max(0, 1 - distance / 58);
      const base = tick.classList.contains('is-active') ? 12 : 8;
      tick.style.width = `${Math.round(base + boost * 10)}px`;
    }
  }

  function jumpToTurn(turnId: string) {
    const container = scrollContainerRef.current;
    if (!container) return;
    const target = container.querySelector<HTMLElement>(
      `[${itemAttribute}="${CSS.escape(turnId)}"]`,
    );
    if (!target) return;
    const targetTop = Math.max(0, target.offsetTop - 10);
    if (typeof container.scrollTo === 'function') {
      container.scrollTo({
        top: targetTop,
        behavior: prefersReducedMotion() ? 'auto' : 'smooth',
      });
    } else {
      container.scrollTop = targetTop;
    }
  }

  return (
    <div
      ref={attachRail}
      className={state.revealed ? 'ym-turn-rail is-revealed' : 'ym-turn-rail'}
      hidden={!state.scrollable}
      aria-hidden="true"
      onPointerMove={(event) => updateDockWidths(event.clientY)}
      onPointerLeave={() => {
        updateDockWidths(null);
        dispatch({ type: 'hoverCleared' });
      }}
    >
      {turns.map((turn, index) => (
        <button
          key={turn.id}
          type="button"
          tabIndex={-1}
          className={index === state.activeIndex ? 'ym-turn-tick is-active' : 'ym-turn-tick'}
          style={{ transitionDelay: `${Math.min(index * 16, 160)}ms` }}
          onPointerEnter={(event) => {
            const railRect = railRef.current?.getBoundingClientRect();
            const tickRect = event.currentTarget.getBoundingClientRect();
            const topPercent =
              railRect && railRect.height > 0
                ? ((tickRect.top + tickRect.height / 2 - railRect.top) / railRect.height) * 100
                : 50;
            dispatch({ type: 'hovered', index, topPercent });
          }}
          onClick={() => jumpToTurn(turn.id)}
        />
      ))}
      <div
        className={hoveredTurn ? 'ym-track-preview is-open' : 'ym-track-preview'}
        style={{ top: `${previewTop}%`, right: '32px' }}
      >
        {hoveredTurn ? (
          <>
            {hoveredTurn.badge ? (
              <span className="ym-track-preview-badge">{hoveredTurn.badge}</span>
            ) : null}
            <div className="ym-track-preview-title">{hoveredTurn.question}</div>
            {hoveredTurn.answerSnippet ? (
              <div className="ym-track-preview-snippet">{hoveredTurn.answerSnippet}</div>
            ) : null}
          </>
        ) : null}
      </div>
    </div>
  );
}
