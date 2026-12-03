import { enableTouchActiveStates, setupFoldableBar, setupSafariTopStrip } from './bottom-bar';

const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
const canHover = window.matchMedia('(hover: hover)').matches;

function pressOnly(buttons: Iterable<HTMLElement>, active: HTMLElement) {
  for (const button of buttons) {
    button.classList.toggle('is-on', button === active);
    button.setAttribute('aria-pressed', String(button === active));
  }
}

function setupCompanions() {
  const people = [...document.querySelectorAll<HTMLElement>('[data-person]')];
  const notes = [...document.querySelectorAll<HTMLElement>('.say .note')];
  for (const person of people) {
    person.addEventListener('click', () => {
      pressOnly(people, person);
      for (const note of notes) {
        const active = note.dataset.k === person.dataset.person;
        note.classList.toggle('is-active', active);
        if (active) note.removeAttribute('aria-hidden');
        else note.setAttribute('aria-hidden', 'true');
      }
    });
  }
}

function setupFloatingNav() {
  const stage = document.querySelector('[data-hero-stage]');
  const nav = document.querySelector('[data-home-nav]');
  if (!stage || !nav) return;
  const desktopNav = window.matchMedia('(min-width: 641px)');
  const sync = () =>
    nav.classList.toggle('is-float', desktopNav.matches && stage.getBoundingClientRect().top <= 0);
  window.addEventListener('scroll', sync, { passive: true });
  desktopNav.addEventListener('change', sync);
  sync();
}

function setupBento() {
  if (reducedMotion) return;
  const playingUntil = new WeakMap<HTMLElement, number>();
  let nextAt = 0;

  const setState = (tile: HTMLElement, ...states: string[]) => {
    tile.classList.remove('hold', 'seen', 'play', 'blur');
    tile.classList.add(...states);
  };
  const play = (tile: HTMLElement) => {
    playingUntil.set(tile, performance.now() + 3000);
    setState(tile, 'seen', 'play');
  };
  const replay = (tile: HTMLElement) => {
    if (performance.now() < (playingUntil.get(tile) ?? 0)) return;
    playingUntil.set(tile, performance.now() + 3200);
    setState(tile, 'seen', 'play', 'blur');
    window.setTimeout(() => {
      setState(tile, 'seen', 'blur');
      // Two frames so the removed animation commits before it is re-added.
      requestAnimationFrame(() => requestAnimationFrame(() => setState(tile, 'seen', 'play')));
    }, 160);
  };

  const observer = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        observer.unobserve(entry.target);
        const now = performance.now();
        nextAt = Math.max(now + 200, nextAt + 250);
        window.setTimeout(() => play(entry.target as HTMLElement), nextAt - now);
      }
    },
    { threshold: 0.7 },
  );

  for (const tile of document.querySelectorAll<HTMLElement>('[data-tile]')) {
    setState(tile, 'hold');
    observer.observe(tile);
    tile.addEventListener('focus', () => replay(tile));
    if (canHover) tile.addEventListener('mouseenter', () => replay(tile));
  }
}

enableTouchActiveStates();
setupSafariTopStrip();
setupFoldableBar(document.querySelector<HTMLElement>('[data-fold-bar]'));
setupCompanions();
setupFloatingNav();
setupBento();
