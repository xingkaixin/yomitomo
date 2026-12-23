export type NativeScrollbarMode = 'always' | 'scrolling';

export type ScrollbarThumbGeometry = {
  hidden: boolean;
  size: number;
  offset: number;
};

export function detectNativeScrollbarMode(doc: Document = document): NativeScrollbarMode {
  if (!doc.body) return 'scrolling';
  const probe = doc.createElement('div');
  probe.setAttribute('aria-hidden', 'true');
  probe.style.cssText =
    'position:fixed;top:-9999px;left:-9999px;width:96px;height:96px;overflow:scroll;visibility:hidden;pointer-events:none;';
  doc.body.appendChild(probe);
  const scrollbarWidth = probe.offsetWidth - probe.clientWidth;
  probe.remove();
  return scrollbarWidth > 0 ? 'always' : 'scrolling';
}

export function isOverlayScrollbarEligible(win: Window = window): boolean {
  if (typeof win.matchMedia !== 'function') return true;
  if (win.matchMedia('(forced-colors: active)').matches) return false;
  if (win.matchMedia('(pointer: coarse) and (hover: none)').matches) return false;
  return true;
}

export function prefersReducedMotion(win: Window = window): boolean {
  return (
    typeof win.matchMedia === 'function' &&
    win.matchMedia('(prefers-reduced-motion: reduce)').matches
  );
}

export function computeThumbGeometry(input: {
  clientSize: number;
  scrollSize: number;
  scrollOffset: number;
  trackSize: number;
  minThumbPx?: number;
  maxThumbRatio?: number;
}): ScrollbarThumbGeometry {
  const {
    clientSize,
    scrollSize,
    scrollOffset,
    trackSize,
    minThumbPx = 32,
    maxThumbRatio = 1,
  } = input;
  const maxScroll = scrollSize - clientSize;
  if (maxScroll <= 1 || trackSize <= 0 || clientSize <= 0 || scrollSize <= 0) {
    return { hidden: true, size: 0, offset: 0 };
  }

  const rawRatio = Math.min(1, clientSize / scrollSize);
  const cappedRatio = Math.min(rawRatio, maxThumbRatio);
  const effectiveMin = Math.min(minThumbPx, Math.max(16, trackSize * 0.5));
  const size = Math.max(effectiveMin, Math.min(trackSize, Math.round(trackSize * cappedRatio)));
  const usableTrack = Math.max(1, trackSize - size);
  const progress = Math.min(1, Math.max(0, scrollOffset / maxScroll));
  const offset = Math.round(progress * usableTrack);

  return { hidden: false, size, offset };
}
