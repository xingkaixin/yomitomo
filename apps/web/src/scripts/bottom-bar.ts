const FOLD_THRESHOLD = 8;
const TOP_EXPAND_ZONE = 48;
const LOCK_MS = 320;

let touchActiveBound = false;

export function enableTouchActiveStates() {
  if (touchActiveBound) return;
  touchActiveBound = true;
  // iOS Safari only applies :active on touch when the document has a touchstart listener.
  document.addEventListener('touchstart', () => {}, { passive: true });
}

export function setupSafariTopStrip() {
  const strip = document.querySelector<HTMLElement>('[data-safari-top-strip]');
  if (!strip) return;
  const banner = document.querySelector<HTMLElement>('[data-locale-banner]');

  const sync = () => {
    const atTop = window.scrollY <= 4;
    strip.classList.toggle('is-hidden', !atTop);
    if (banner) {
      strip.classList.toggle('has-banner', !banner.hidden);
    }
  };

  window.addEventListener('scroll', sync, { passive: true });
  banner?.querySelector('[data-locale-dismiss]')?.addEventListener('click', () => {
    requestAnimationFrame(sync);
  });
  sync();
}

export function setupFoldableBar(bar: HTMLElement | null) {
  if (!bar) return;
  const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  const expandBtn = bar.querySelector<HTMLButtonElement>('[data-bar-expand]');
  const expandedParts = [...bar.querySelectorAll<HTMLElement>('[data-bar-expanded]')];
  const currentLink = bar.querySelector<HTMLAnchorElement>('[aria-current="page"]');

  let folded = false;
  let lockedUntil = 0;
  let pending: boolean | null = null;
  let unlockTimer = 0;
  let lastY = Math.max(window.scrollY, 0);
  let accum = 0;

  const hasKeyboardFocus = () => bar.querySelector(':focus-visible') !== null;

  const syncInteractivity = () => {
    for (const part of expandedParts) {
      part.inert = folded;
      part.setAttribute('aria-hidden', String(folded));
    }
    if (expandBtn) {
      expandBtn.inert = !folded;
      expandBtn.setAttribute('aria-hidden', String(!folded));
    }
  };

  const setFolded = (next: boolean, force = false) => {
    if (next === folded) {
      pending = null;
      return;
    }
    if (next && hasKeyboardFocus()) return;

    const now = performance.now();
    if (!force && !reducedMotion && now < lockedUntil) {
      pending = next;
      return;
    }

    folded = next;
    pending = null;
    bar.classList.toggle('is-folded', folded);
    syncInteractivity();

    if (!reducedMotion) {
      lockedUntil = now + LOCK_MS;
      window.clearTimeout(unlockTimer);
      unlockTimer = window.setTimeout(() => {
        if (pending !== null && pending !== folded) {
          const target = pending;
          pending = null;
          setFolded(target, true);
        }
      }, LOCK_MS);
    }
  };

  const onScroll = () => {
    const maxScroll = Math.max(document.documentElement.scrollHeight - window.innerHeight, 0);
    const y = window.scrollY;
    // Ignore rubber-band bounce past top or bottom edges.
    if (y < 0 || y > maxScroll) {
      lastY = Math.min(Math.max(y, 0), maxScroll);
      accum = 0;
      return;
    }

    const delta = y - lastY;
    lastY = y;

    // Ignore programmatic jumps larger than a viewport height.
    if (Math.abs(delta) > window.innerHeight) {
      accum = 0;
      if (y < TOP_EXPAND_ZONE) setFolded(false);
      return;
    }

    if (y < TOP_EXPAND_ZONE) {
      accum = 0;
      setFolded(false);
      return;
    }

    if ((delta > 0 && accum < 0) || (delta < 0 && accum > 0)) {
      accum = 0;
    }
    accum += delta;

    if (accum >= FOLD_THRESHOLD) {
      accum = 0;
      setFolded(true);
    } else if (accum <= -FOLD_THRESHOLD) {
      accum = 0;
      setFolded(false);
    }
  };

  let queued = false;
  window.addEventListener(
    'scroll',
    () => {
      if (queued) return;
      queued = true;
      requestAnimationFrame(() => {
        queued = false;
        onScroll();
      });
    },
    { passive: true },
  );

  expandBtn?.addEventListener('click', (event) => {
    const viaKeyboard = event.detail === 0 || expandBtn.matches(':focus-visible');
    accum = 0;
    setFolded(false, true);
    if (viaKeyboard) {
      const firstControl = bar.querySelector<HTMLElement>(
        '[data-bar-expanded] a[href], [data-bar-expanded] button, button[data-bar-expanded]',
      );
      firstControl?.focus();
    } else {
      expandBtn.blur();
    }
  });

  currentLink?.addEventListener('click', (event) => {
    if (window.scrollY > 0) {
      event.preventDefault();
      window.scrollTo({ top: 0, behavior: reducedMotion ? 'auto' : 'smooth' });
    }
  });

  syncInteractivity();
}
