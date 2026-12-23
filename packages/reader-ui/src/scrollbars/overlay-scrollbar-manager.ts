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
  lastHeight: number;
  cleanup: () => void;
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

  const syncEntry = (entry: TrackedEntry) => {
    const { element, bar, thumb, variant } = entry;
    if (!enabled || !element.isConnected || element.closest('[inert], [aria-hidden="true"]')) {
      bar.hidden = true;
      return;
    }

    const rect = clippedRect(element, win);
    if (!rect || rect.height < 28 || rect.width < 28) {
      bar.hidden = true;
      return;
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
      bar.hidden = true;
      return;
    }

    const desiredLayer = resolveLayer(element);
    if (desiredLayer !== entry.layer) {
      entry.layer = desiredLayer;
      ensureLayer(desiredLayer).appendChild(bar);
    }

    const barWidth = variant === 'menu' ? 12 : 16;
    const rightInset = variant === 'menu' ? 1 : 2;
    bar.hidden = false;
    bar.style.top = `${Math.round(rect.top + insetY)}px`;
    bar.style.left = `${Math.round(rect.right - barWidth - rightInset)}px`;
    bar.style.height = `${trackSize}px`;
    bar.style.width = `${barWidth}px`;

    if (entry.lastHeight !== geometry.size) {
      thumb.style.height = `${geometry.size}px`;
      entry.lastHeight = geometry.size;
    }
    thumb.style.transform = `translate3d(0, ${geometry.offset}px, 0)`;
  };

  const scheduleSyncAll = () => {
    if (disposed || rafId) return;
    rafId = win.requestAnimationFrame(() => {
      rafId = 0;
      if (disposed) return;
      for (const [element, entry] of entries) {
        if (!element.isConnected) {
          untrackElement(element);
          continue;
        }
        syncEntry(entry);
      }
    });
  };

  const resizeObserver =
    typeof ResizeObserver === 'function' ? new ResizeObserver(() => scheduleSyncAll()) : null;

  const trackElement = (element: HTMLElement) => {
    if (entries.has(element) || element.dataset.nativeScrollbar === 'true') return;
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
      lastHeight: -1,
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
      syncEntry(entry);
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
    syncEntry(entry);
  };

  const untrackElement = (element: HTMLElement) => {
    const entry = entries.get(element);
    if (!entry) return;
    entry.cleanup();
    entries.delete(element);
  };

  const scanRoot = (container: ParentNode) => {
    if (!enabled) return;
    if (container instanceof HTMLElement && container.matches(ALL_TRACKED_SELECTOR)) {
      trackElement(container);
    }
    const nodes = container.querySelectorAll<HTMLElement>(ALL_TRACKED_SELECTOR);
    for (const node of nodes) trackElement(node);
  };

  const syncEnvironment = () => {
    const eligible = isOverlayScrollbarEligible(win);
    enabled = eligible;
    if (!eligible) {
      root.dataset.ymScrollbars = 'native';
      delete root.dataset.ymScrollbarMode;
      for (const entry of entries.values()) entry.bar.hidden = true;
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
  const onCaptureScroll = () => scheduleSyncAll();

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

function clippedRect(element: HTMLElement, win: Window) {
  const rect = element.getBoundingClientRect();
  let top = Math.max(0, rect.top);
  let bottom = Math.min(win.innerHeight, rect.bottom);
  let left = Math.max(0, rect.left);
  let right = Math.min(win.innerWidth, rect.right);

  let parent = element.parentElement;
  while (parent && parent !== element.ownerDocument.body) {
    const style = win.getComputedStyle(parent);
    if (
      style.overflowY === 'hidden' ||
      style.overflowY === 'clip' ||
      style.overflowY === 'auto' ||
      style.overflowY === 'scroll'
    ) {
      const parentRect = parent.getBoundingClientRect();
      top = Math.max(top, parentRect.top);
      bottom = Math.min(bottom, parentRect.bottom);
    }
    if (
      style.overflowX === 'hidden' ||
      style.overflowX === 'clip' ||
      style.overflowX === 'auto' ||
      style.overflowX === 'scroll'
    ) {
      const parentRect = parent.getBoundingClientRect();
      left = Math.max(left, parentRect.left);
      right = Math.min(right, parentRect.right);
    }
    parent = parent.parentElement;
  }

  const width = right - left;
  const height = bottom - top;
  if (width <= 0 || height <= 0) return null;
  return { top, bottom, left, right, width, height };
}
