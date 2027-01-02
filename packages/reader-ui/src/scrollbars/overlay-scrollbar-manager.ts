import {
  computeThumbGeometry,
  detectNativeScrollbarMode,
  isOverlayScrollbarEligible,
  prefersReducedMotion,
  type NativeScrollbarMode,
} from './scrollbar-mode';

export {
  computeThumbGeometry,
  detectNativeScrollbarMode,
  isOverlayScrollbarEligible,
  type NativeScrollbarMode,
  type ScrollbarThumbGeometry,
} from './scrollbar-mode';

const SCROLL_HIDE_DELAY_MS = 800;
const MENU_MAX_THUMB_RATIO = 0.4;
const MIN_THUMB_PX = 32;

const MENU_SCROLL_SELECTORS = [
  '.ui-select-scroll-area',
  '.distillation-filter-menu',
  '.provider-model-scroll',
  '.quick-search-results',
  '.annotation-discussion-capsule-list',
  '.settings-side-nav',
  '.reader-chat-session-menu',
  '.reader-agent-menu',
  '.annotation-discussion-mention-menu',
  '.annotation-discussion-ideas-mention-menu',
  '.library-item-collections-list',
  '.library-file-import-results',
  '.library-text-import-confirm',
  '.update-dialog-list',
  '.annotation-discussion-quote p',
  '.annotation-sedimentation-quote p',
  '.reader-chat-context blockquote',
  '.reading-relations-selection',
  '.onboarding-saved',
  '[data-ym-scrollbar="menu"]',
];

const PANEL_SCROLL_SELECTORS = [
  '.library-entity-scroll',
  '.distillation-library',
  '.reading-review',
  '.reading-library-question',
  '.reading-library-thought-dialog',
  '.reading-relations-body',
  '.settings-shell-content',
  '.settings-panel',
  '.weread-toc',
  '.weread-note-list',
  '.license-list',
  '.library-collection-picker-list',
  '.library-collection-picker-selection',
  '.provider-editor-dialog',
  '.agent-detail-body',
  '.user-profile-dialog',
  '.onboarding-screen',
  '.reader-surface',
  '.reader-toc',
  '.reader-chat-messages',
  '.pdfium-spike-viewport',
  '.reader-note-body',
  '.annotation-discussion-thread-scroll',
  '.annotation-discussion-ideas',
  '.annotation-discussion-idea-list',
  '.annotation-sedimentation-organize-body',
  '.annotation-sedimentation-review-list',
  '.annotation-sedimentation-draft-preview-text',
  '.annotation-sedimentation-draft-document',
  '[data-ym-scrollbar="panel"]',
];

const ALL_TRACKED_SELECTOR = [...MENU_SCROLL_SELECTORS, ...PANEL_SCROLL_SELECTORS].join(', ');
const MENU_SELECTOR = MENU_SCROLL_SELECTORS.join(', ');

type OverlayLayerKey = 'base' | 'dropdown' | 'panel' | 'modal';

const LAYER_Z_INDEX: Record<OverlayLayerKey, string> = {
  base: '75',
  dropdown: '165',
  panel: '245',
  modal: '325',
};

type TrackedEntry = {
  element: HTMLElement;
  variant: 'menu' | 'panel';
  layer: OverlayLayerKey;
  bar: HTMLDivElement;
  track: HTMLDivElement;
  thumb: HTMLDivElement;
  hideTimer: number | undefined;
  dragging: boolean;
  dragStartY: number;
  dragStartScrollTop: number;
  lastHidden: boolean;
  lastTop: number;
  lastLeft: number;
  lastTrackSize: number;
  lastBarWidth: number;
  lastHeight: number;
  lastOffset: number;
  cleanup: () => void;
};

type MeasuredEntry =
  | { entry: TrackedEntry; hidden: true }
  | {
      entry: TrackedEntry;
      hidden: false;
      layer: OverlayLayerKey;
      top: number;
      left: number;
      trackSize: number;
      barWidth: number;
      thumbSize: number;
      thumbOffset: number;
    };

type AncestorClipInfo = {
  clipX: boolean;
  clipY: boolean;
  rect: DOMRect | null;
};

export type OverlayScrollbarHandle = {
  dispose: () => void;
  refresh: () => void;
};

export function installOverlayScrollbars(doc: Document = document): OverlayScrollbarHandle {
  const win = doc.defaultView ?? window;
  const root = doc.documentElement;
  const entries = new Map<HTMLElement, TrackedEntry>();
  const layers = new Map<OverlayLayerKey, HTMLDivElement>();
  const dirtyEntries = new Set<TrackedEntry>();
  let syncAllPending = false;
  let rafId = 0;
  let enabled = false;
  let disposed = false;

  const ensureLayer = (key: OverlayLayerKey): HTMLDivElement => {
    const existing = layers.get(key);
    if (existing && existing.isConnected) return existing;
    const host = doc.createElement('div');
    host.className = 'ym-overlay-scrollbar-layer';
    host.dataset.ymScrollbarLayer = key;
    host.setAttribute('aria-hidden', 'true');
    host.style.zIndex = LAYER_Z_INDEX[key];
    doc.body.appendChild(host);
    layers.set(key, host);
    return host;
  };

  const resolveLayer = (element: HTMLElement): OverlayLayerKey => {
    if (
      element.closest(
        '[role="dialog"], [role="alertdialog"], .provider-editor-dialog, .user-profile-dialog, .agent-detail-body, .quick-search-dialog, .reading-relations-panel, .reading-library-thought-dialog, .update-dialog-list',
      )
    ) {
      return 'modal';
    }
    if (element.closest('.reader-chat-panel, .reader-toc.is-overlay')) {
      return 'panel';
    }
    if (
      element.closest(
        '[role="listbox"], [role="menu"], .ui-select-scroll-area, .distillation-filter-menu, .reader-chat-session-menu, .reader-agent-menu, .annotation-discussion-mention-menu, .annotation-discussion-ideas-mention-menu, .annotation-discussion-capsule-list',
      )
    ) {
      return 'dropdown';
    }
    return 'base';
  };

  const measureEntry = (
    entry: TrackedEntry,
    ancestorCache?: Map<HTMLElement, AncestorClipInfo>,
  ): MeasuredEntry => {
    const { element, variant } = entry;
    if (!enabled || !element.isConnected || element.closest('[inert], [aria-hidden="true"]')) {
      return { entry, hidden: true };
    }

    const rect = clippedRect(element, win, ancestorCache);
    if (!rect || rect.height < 28 || rect.width < 28) {
      return { entry, hidden: true };
    }

    const insetY = variant === 'menu' ? 4 : 6;
    const trackSize = Math.max(0, Math.round(rect.height - insetY * 2));
    const geometry = computeThumbGeometry({
      clientSize: element.clientHeight,
      scrollSize: element.scrollHeight,
      scrollOffset: element.scrollTop,
      trackSize,
      minThumbPx: MIN_THUMB_PX,
      maxThumbRatio: variant === 'menu' ? MENU_MAX_THUMB_RATIO : 1,
    });

    if (geometry.hidden) {
      return { entry, hidden: true };
    }

    const barWidth = variant === 'menu' ? 12 : 16;
    const rightInset = variant === 'menu' ? 1 : 2;
    return {
      entry,
      hidden: false,
      layer: resolveLayer(element),
      top: Math.round(rect.top + insetY),
      left: Math.round(rect.right - barWidth - rightInset),
      trackSize,
      barWidth,
      thumbSize: geometry.size,
      thumbOffset: geometry.offset,
    };
  };

  const applyMeasuredEntry = (measured: MeasuredEntry) => {
    const { entry } = measured;
    const { bar, thumb } = entry;
    if (measured.hidden) {
      if (!entry.lastHidden) {
        bar.hidden = true;
        entry.lastHidden = true;
      }
      return;
    }

    if (measured.layer !== entry.layer) {
      entry.layer = measured.layer;
      ensureLayer(measured.layer).appendChild(bar);
    }

    if (entry.lastHidden) {
      bar.hidden = false;
      entry.lastHidden = false;
    }
    if (entry.lastTop !== measured.top) {
      bar.style.top = `${measured.top}px`;
      entry.lastTop = measured.top;
    }
    if (entry.lastLeft !== measured.left) {
      bar.style.left = `${measured.left}px`;
      entry.lastLeft = measured.left;
    }
    if (entry.lastTrackSize !== measured.trackSize) {
      bar.style.height = `${measured.trackSize}px`;
      entry.lastTrackSize = measured.trackSize;
    }
    if (entry.lastBarWidth !== measured.barWidth) {
      bar.style.width = `${measured.barWidth}px`;
      entry.lastBarWidth = measured.barWidth;
    }
    if (entry.lastHeight !== measured.thumbSize) {
      thumb.style.height = `${measured.thumbSize}px`;
      entry.lastHeight = measured.thumbSize;
    }
    if (entry.lastOffset !== measured.thumbOffset) {
      thumb.style.transform = `translate3d(0, ${measured.thumbOffset}px, 0)`;
      entry.lastOffset = measured.thumbOffset;
    }
  };

  // Batch reads before writes so syncing N scrollbars causes zero interleaved forced reflows.
  const syncBatch = (targets: TrackedEntry[]) => {
    if (targets.length === 0) return;
    const ancestorCache = targets.length > 1 ? new Map<HTMLElement, AncestorClipInfo>() : undefined;
    const measured: MeasuredEntry[] = [];
    for (let i = 0; i < targets.length; i += 1) {
      measured.push(measureEntry(targets[i], ancestorCache));
    }
    for (let i = 0; i < measured.length; i += 1) {
      applyMeasuredEntry(measured[i]);
    }
  };

  const scheduleFlush = () => {
    if (disposed || rafId) return;
    rafId = win.requestAnimationFrame(() => {
      rafId = 0;
      if (disposed) return;

      const syncAll = syncAllPending;
      syncAllPending = false;

      const disconnected: HTMLElement[] = [];
      const targets: TrackedEntry[] = [];
      if (syncAll) {
        dirtyEntries.clear();
        for (const [element, entry] of entries) {
          if (!element.isConnected) {
            disconnected.push(element);
          } else {
            targets.push(entry);
          }
        }
      } else {
        for (const entry of dirtyEntries) {
          if (!entry.element.isConnected) {
            disconnected.push(entry.element);
          } else if (entries.get(entry.element) === entry) {
            targets.push(entry);
          }
        }
        dirtyEntries.clear();
      }

      const ancestorCache =
        targets.length > 1 ? new Map<HTMLElement, AncestorClipInfo>() : undefined;
      const measured: MeasuredEntry[] = [];
      for (let i = 0; i < targets.length; i += 1) {
        measured.push(measureEntry(targets[i], ancestorCache));
      }
      for (let i = 0; i < disconnected.length; i += 1) {
        untrackElement(disconnected[i]);
      }
      for (let i = 0; i < measured.length; i += 1) {
        applyMeasuredEntry(measured[i]);
      }
    });
  };

  const scheduleSyncAll = () => {
    if (disposed) return;
    syncAllPending = true;
    scheduleFlush();
  };

  const scheduleSyncEntry = (entry: TrackedEntry) => {
    if (disposed) return;
    if (!syncAllPending) {
      dirtyEntries.add(entry);
    }
    scheduleFlush();
  };

  const resizeObserver =
    typeof ResizeObserver === 'function' ? new ResizeObserver(() => scheduleSyncAll()) : null;

  const trackElement = (element: HTMLElement): TrackedEntry | null => {
    if (entries.has(element) || element.dataset.nativeScrollbar === 'true') return null;
    const variant: 'menu' | 'panel' = element.matches(MENU_SELECTOR) ? 'menu' : 'panel';
    const layer = resolveLayer(element);

    const bar = doc.createElement('div');
    bar.className = `ym-overlay-vbar is-${variant}`;
    bar.setAttribute('aria-hidden', 'true');
    bar.hidden = true;

    const track = doc.createElement('div');
    track.className = 'ym-overlay-vtrack';

    const thumb = doc.createElement('div');
    thumb.className = 'ym-overlay-vthumb';

    bar.appendChild(track);
    bar.appendChild(thumb);
    ensureLayer(layer).appendChild(bar);

    const entry: TrackedEntry = {
      element,
      variant,
      layer,
      bar,
      track,
      thumb,
      hideTimer: undefined,
      dragging: false,
      dragStartY: 0,
      dragStartScrollTop: 0,
      lastHidden: true,
      lastTop: Number.NaN,
      lastLeft: Number.NaN,
      lastTrackSize: -1,
      lastBarWidth: -1,
      lastHeight: -1,
      lastOffset: Number.NaN,
      cleanup: () => {},
    };

    const wake = () => {
      bar.classList.add('is-scrolling');
      win.clearTimeout(entry.hideTimer);
      entry.hideTimer = win.setTimeout(() => {
        if (!entry.dragging) bar.classList.remove('is-scrolling');
      }, SCROLL_HIDE_DELAY_MS);
    };

    const onScroll = () => {
      scheduleSyncEntry(entry);
      wake();
    };

    const onThumbPointerDown = (event: PointerEvent) => {
      if (event.button !== 0) return;
      event.preventDefault();
      event.stopPropagation();
      entry.dragging = true;
      entry.dragStartY = event.clientY;
      entry.dragStartScrollTop = element.scrollTop;
      bar.classList.add('is-dragging');
      thumb.setPointerCapture?.(event.pointerId);
    };

    const onThumbPointerMove = (event: PointerEvent) => {
      if (!entry.dragging) return;
      const maxScroll = Math.max(1, element.scrollHeight - element.clientHeight);
      const trackSize = bar.clientHeight;
      const thumbSize = thumb.offsetHeight;
      const usable = Math.max(1, trackSize - thumbSize);
      const deltaY = event.clientY - entry.dragStartY;
      element.scrollTop = entry.dragStartScrollTop + (deltaY / usable) * maxScroll;
    };

    const endDrag = () => {
      if (!entry.dragging) return;
      entry.dragging = false;
      bar.classList.remove('is-dragging');
      wake();
    };

    const onTrackPointerDown = (event: PointerEvent) => {
      if (event.button !== 0 || event.target === thumb) return;
      event.preventDefault();
      const rect = track.getBoundingClientRect();
      const ratio = Math.min(1, Math.max(0, (event.clientY - rect.top) / Math.max(1, rect.height)));
      const targetTop = ratio * Math.max(0, element.scrollHeight - element.clientHeight);
      if (typeof element.scrollTo === 'function') {
        element.scrollTo({
          top: targetTop,
          behavior: prefersReducedMotion(win) ? 'auto' : 'smooth',
        });
      } else {
        element.scrollTop = targetTop;
      }
      wake();
    };

    element.addEventListener('scroll', onScroll, { passive: true });
    thumb.addEventListener('pointerdown', onThumbPointerDown);
    thumb.addEventListener('pointermove', onThumbPointerMove);
    thumb.addEventListener('pointerup', endDrag);
    thumb.addEventListener('pointercancel', endDrag);
    track.addEventListener('pointerdown', onTrackPointerDown);
    resizeObserver?.observe(element);

    entry.cleanup = () => {
      win.clearTimeout(entry.hideTimer);
      element.removeEventListener('scroll', onScroll);
      thumb.removeEventListener('pointerdown', onThumbPointerDown);
      thumb.removeEventListener('pointermove', onThumbPointerMove);
      thumb.removeEventListener('pointerup', endDrag);
      thumb.removeEventListener('pointercancel', endDrag);
      track.removeEventListener('pointerdown', onTrackPointerDown);
      resizeObserver?.unobserve(element);
      bar.remove();
    };

    entries.set(element, entry);
    return entry;
  };

  const untrackElement = (element: HTMLElement) => {
    const entry = entries.get(element);
    if (!entry) return;
    dirtyEntries.delete(entry);
    entry.cleanup();
    entries.delete(element);
  };

  const scanRoot = (container: ParentNode) => {
    if (!enabled) return;
    const added: TrackedEntry[] = [];
    if (container instanceof HTMLElement && container.matches(ALL_TRACKED_SELECTOR)) {
      const entry = trackElement(container);
      if (entry) added.push(entry);
    }
    const nodes = container.querySelectorAll<HTMLElement>(ALL_TRACKED_SELECTOR);
    for (const node of nodes) {
      const entry = trackElement(node);
      if (entry) added.push(entry);
    }
    syncBatch(added);
  };

  const syncEnvironment = () => {
    const eligible = isOverlayScrollbarEligible(win);
    enabled = eligible;
    if (!eligible) {
      root.dataset.ymScrollbars = 'native';
      delete root.dataset.ymScrollbarMode;
      for (const entry of entries.values()) {
        if (!entry.lastHidden) {
          entry.bar.hidden = true;
          entry.lastHidden = true;
        }
      }
      return;
    }

    const mode: NativeScrollbarMode = detectNativeScrollbarMode(doc);
    root.dataset.ymScrollbars = 'overlay';
    root.dataset.ymScrollbarMode = mode;
    scanRoot(doc);
    scheduleSyncAll();
  };

  const mutationObserver =
    typeof MutationObserver === 'function'
      ? new MutationObserver((records) => {
          if (!enabled) return;
          let changed = false;
          for (const record of records) {
            for (const node of record.addedNodes) {
              if (
                node instanceof HTMLElement &&
                !node.classList.contains('ym-overlay-scrollbar-layer')
              ) {
                scanRoot(node);
                changed = true;
              }
            }
            for (const node of record.removedNodes) {
              if (node instanceof HTMLElement) changed = true;
            }
          }
          if (changed) scheduleSyncAll();
        })
      : null;

  if (doc.body) {
    mutationObserver?.observe(doc.body, { childList: true, subtree: true });
  }

  const onWindowFocus = () => syncEnvironment();
  const onWindowResize = () => syncEnvironment();
  const onCaptureScroll = (event: Event) => {
    const target = event.target;
    if (!(target instanceof HTMLElement) || target === doc.documentElement || target === doc.body) {
      scheduleSyncAll();
      return;
    }
    if (syncAllPending) {
      scheduleFlush();
      return;
    }
    let hasAffected = false;
    for (const [el, entry] of entries) {
      if (el !== target && target.contains(el)) {
        dirtyEntries.add(entry);
        hasAffected = true;
      }
    }
    if (hasAffected) {
      const selfEntry = entries.get(target);
      if (selfEntry) dirtyEntries.add(selfEntry);
      scheduleFlush();
    }
  };

  win.addEventListener('focus', onWindowFocus);
  win.addEventListener('resize', onWindowResize, { passive: true });
  doc.addEventListener('scroll', onCaptureScroll, { capture: true, passive: true });

  const mediaQueries =
    typeof win.matchMedia === 'function'
      ? [
          win.matchMedia('(forced-colors: active)'),
          win.matchMedia('(pointer: coarse) and (hover: none)'),
        ]
      : [];
  for (const mq of mediaQueries) mq.addEventListener?.('change', syncEnvironment);

  syncEnvironment();

  return {
    refresh: () => {
      syncEnvironment();
    },
    dispose: () => {
      disposed = true;
      if (rafId) win.cancelAnimationFrame(rafId);
      mutationObserver?.disconnect();
      resizeObserver?.disconnect();
      win.removeEventListener('focus', onWindowFocus);
      win.removeEventListener('resize', onWindowResize);
      doc.removeEventListener('scroll', onCaptureScroll, { capture: true });
      for (const mq of mediaQueries) mq.removeEventListener?.('change', syncEnvironment);
      for (const entry of entries.values()) entry.cleanup();
      entries.clear();
      for (const layer of layers.values()) layer.remove();
      layers.clear();
      delete root.dataset.ymScrollbars;
      delete root.dataset.ymScrollbarMode;
    },
  };
}

function clippedRect(
  element: HTMLElement,
  win: Window,
  ancestorCache?: Map<HTMLElement, AncestorClipInfo>,
) {
  const rect = element.getBoundingClientRect();
  let top = Math.max(0, rect.top);
  let bottom = Math.min(win.innerHeight, rect.bottom);
  let left = Math.max(0, rect.left);
  let right = Math.min(win.innerWidth, rect.right);

  let parent = element.parentElement;
  while (parent && parent !== element.ownerDocument.body) {
    let info = ancestorCache?.get(parent);
    if (!info) {
      const style = win.getComputedStyle(parent);
      const clipY =
        style.overflowY === 'hidden' ||
        style.overflowY === 'clip' ||
        style.overflowY === 'auto' ||
        style.overflowY === 'scroll';
      const clipX =
        style.overflowX === 'hidden' ||
        style.overflowX === 'clip' ||
        style.overflowX === 'auto' ||
        style.overflowX === 'scroll';
      info = {
        clipX,
        clipY,
        rect: clipX || clipY ? parent.getBoundingClientRect() : null,
      };
      ancestorCache?.set(parent, info);
    }
    if (info.rect) {
      if (info.clipY) {
        top = Math.max(top, info.rect.top);
        bottom = Math.min(bottom, info.rect.bottom);
      }
      if (info.clipX) {
        left = Math.max(left, info.rect.left);
        right = Math.min(right, info.rect.right);
      }
    }
    parent = parent.parentElement;
  }

  const width = right - left;
  const height = bottom - top;
  if (width <= 0 || height <= 0) return null;
  return { top, bottom, left, right, width, height };
}
