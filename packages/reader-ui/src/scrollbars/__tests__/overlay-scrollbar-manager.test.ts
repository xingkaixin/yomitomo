// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { computeThumbGeometry, installOverlayScrollbars } from '../overlay-scrollbar-manager';

describe('computeThumbGeometry', () => {
  it('clamps menu thumbs to 40% maximum when content barely overflows', () => {
    const geometry = computeThumbGeometry({
      clientSize: 240,
      scrollSize: 280,
      scrollOffset: 0,
      trackSize: 232,
      minThumbPx: 32,
      maxThumbRatio: 0.4,
    });

    expect(geometry.hidden).toBe(false);
    expect(geometry.size).toBe(Math.round(232 * 0.4));
    expect(geometry.offset).toBe(0);
  });

  it('enforces the 32px minimum thumb size on very long lists and tracks bottom scroll', () => {
    const geometry = computeThumbGeometry({
      clientSize: 240,
      scrollSize: 12000,
      scrollOffset: 11760,
      trackSize: 232,
      minThumbPx: 32,
      maxThumbRatio: 0.4,
    });

    expect(geometry.hidden).toBe(false);
    expect(geometry.size).toBe(32);
    expect(geometry.offset).toBe(200);
  });

  it('hides the scrollbar when content fits inside the container', () => {
    expect(
      computeThumbGeometry({
        clientSize: 240,
        scrollSize: 240,
        scrollOffset: 0,
        trackSize: 232,
      }).hidden,
    ).toBe(true);
  });
});

describe('installOverlayScrollbars', () => {
  afterEach(() => {
    document.body.innerHTML = '';
    delete document.documentElement.dataset.ymScrollbars;
    delete document.documentElement.dataset.ymScrollbarMode;
    vi.restoreAllMocks();
  });

  it('falls back to native scrollbars in forced-colors high-contrast mode', () => {
    vi.spyOn(window, 'matchMedia').mockImplementation(
      (query: string) =>
        ({
          matches: query.includes('forced-colors'),
          media: query,
          addEventListener: () => undefined,
          removeEventListener: () => undefined,
        }) as unknown as MediaQueryList,
    );

    const handle = installOverlayScrollbars(document);
    expect(document.documentElement.dataset.ymScrollbars).toBe('native');
    handle.dispose();
  });

  it('mounts aria-hidden overlay bars for tracked scroll containers and removes them on dispose', () => {
    const menu = document.createElement('div');
    menu.className = 'ui-select-scroll-area';
    Object.defineProperty(menu, 'clientHeight', { value: 200, configurable: true });
    Object.defineProperty(menu, 'scrollHeight', { value: 240, configurable: true });
    menu.getBoundingClientRect = () => ({
      top: 20,
      bottom: 220,
      left: 20,
      right: 260,
      width: 240,
      height: 200,
      x: 20,
      y: 20,
      toJSON: () => ({}),
    });
    document.body.appendChild(menu);

    const handle = installOverlayScrollbars(document);
    expect(document.documentElement.dataset.ymScrollbars).toBe('overlay');

    const overlayBar = document.querySelector<HTMLElement>('.ym-overlay-vbar.is-menu');
    expect(overlayBar).not.toBeNull();
    expect(overlayBar?.getAttribute('aria-hidden')).toBe('true');
    expect(overlayBar?.hidden).toBe(false);

    handle.dispose();
    expect(document.querySelector('.ym-overlay-scrollbar-layer')).toBeNull();
    expect(document.documentElement.dataset.ymScrollbars).toBeUndefined();
  });
});
