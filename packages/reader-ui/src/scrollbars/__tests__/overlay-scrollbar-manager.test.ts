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

  it('batches reads before writes on ancestor scroll and scopes leaf scrolls to the scrolled card', () => {
    const container = document.createElement('div');
    container.className = 'reader-surface';
    container.style.overflowY = 'auto';
    Object.defineProperty(container, 'clientHeight', { value: 600, configurable: true });
    Object.defineProperty(container, 'scrollHeight', { value: 1800, configurable: true });
    Object.defineProperty(container, 'scrollTop', { value: 0, writable: true, configurable: true });
    container.getBoundingClientRect = () => ({
      top: 0,
      bottom: 600,
      left: 0,
      right: 900,
      width: 900,
      height: 600,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    });
    document.body.appendChild(container);

    let shift = 0;
    const cards: HTMLDivElement[] = [];
    for (let i = 0; i < 6; i += 1) {
      const card = document.createElement('div');
      card.className = 'reader-note-body';
      Object.defineProperty(card, 'clientHeight', { value: 100, configurable: true });
      Object.defineProperty(card, 'scrollHeight', { value: 300, configurable: true });
      Object.defineProperty(card, 'scrollTop', { value: 0, writable: true, configurable: true });
      const baseTop = 10 + i * 90;
      card.getBoundingClientRect = () => ({
        top: baseTop - shift,
        bottom: baseTop - shift + 100,
        left: 600,
        right: 880,
        width: 280,
        height: 100,
        x: 600,
        y: baseTop - shift,
        toJSON: () => ({}),
      });
      container.appendChild(card);
      cards.push(card);
    }

    const rafQueue: FrameRequestCallback[] = [];
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
      rafQueue.push(cb);
      return rafQueue.length;
    });
    vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {
      rafQueue.length = 0;
    });

    const handle = installOverlayScrollbars(document);
    while (rafQueue.length) rafQueue.shift()?.(16);

    const ops: Array<'read' | 'write'> = [];
    const readElements: HTMLElement[] = [];
    const wrapRect = (el: HTMLElement) => {
      const orig = el.getBoundingClientRect.bind(el);
      el.getBoundingClientRect = () => {
        ops.push('read');
        readElements.push(el);
        return orig();
      };
    };
    wrapRect(container);
    for (const card of cards) wrapRect(card);

    for (const bar of document.querySelectorAll<HTMLElement>('.ym-overlay-vbar')) {
      for (const target of [bar, bar.querySelector<HTMLElement>('.ym-overlay-vthumb')]) {
        if (!target) continue;
        const realStyle = target.style;
        const proxied = new Proxy(realStyle, {
          set(obj, prop, value) {
            ops.push('write');
            Reflect.set(obj, prop, value);
            return true;
          },
          get(obj, prop) {
            const val = Reflect.get(obj, prop);
            return typeof val === 'function' ? val.bind(obj) : val;
          },
        });
        Object.defineProperty(target, 'style', { configurable: true, get: () => proxied });
      }
    }

    // Ancestor scroll must finish all layout reads before issuing any style write.
    shift = 20;
    container.scrollTop = 20;
    container.dispatchEvent(new Event('scroll', { bubbles: false }));
    while (rafQueue.length) rafQueue.shift()?.(32);

    const firstWriteIdx = ops.indexOf('write');
    const lastReadIdx = ops.lastIndexOf('read');
    expect(firstWriteIdx).toBeGreaterThan(0);
    expect(lastReadIdx).toBeLessThan(firstWriteIdx);

    // Leaf card scroll must only measure the scrolled card and never re-measure sibling cards.
    ops.length = 0;
    readElements.length = 0;
    cards[0].scrollTop = 60;
    cards[0].dispatchEvent(new Event('scroll', { bubbles: false }));
    while (rafQueue.length) rafQueue.shift()?.(48);

    expect(readElements).toContain(cards[0]);
    for (let i = 1; i < cards.length; i += 1) {
      expect(readElements).not.toContain(cards[i]);
    }
    const leafThumb = document
      .querySelectorAll<HTMLElement>('.ym-overlay-vbar')[1]
      ?.querySelector<HTMLElement>('.ym-overlay-vthumb');
    expect(leafThumb?.style.transform).not.toBe('translate3d(0, 0px, 0)');

    handle.dispose();
  });
});
