function enhanceDocTables() {
  if (typeof window === 'undefined') return;
  if (window.matchMedia?.('(forced-colors: active)').matches) return;
  if (window.matchMedia?.('(pointer: coarse) and (hover: none)').matches) return;

  const reducedMotion = () => window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  const tables = document.querySelectorAll<HTMLTableElement>('.sl-markdown-content table');
  for (const table of tables) {
    if (table.closest('.doc-table-wrap') || !table.parentNode) continue;

    const wrap = document.createElement('div');
    wrap.className = 'doc-table-wrap';

    const frame = document.createElement('div');
    frame.className = 'doc-table-frame';

    const fadeLeft = document.createElement('div');
    fadeLeft.className = 'doc-table-fade-left';
    fadeLeft.setAttribute('aria-hidden', 'true');

    const fadeRight = document.createElement('div');
    fadeRight.className = 'doc-table-fade-right';
    fadeRight.setAttribute('aria-hidden', 'true');

    const scroller = document.createElement('div');
    scroller.className = 'doc-table-scroll';

    const slot = document.createElement('div');
    slot.className = 'doc-hbar-slot';
    slot.setAttribute('aria-hidden', 'true');

    const hbar = document.createElement('div');
    hbar.className = 'doc-hbar';

    const htrack = document.createElement('div');
    htrack.className = 'doc-htrack';

    const hthumb = document.createElement('div');
    hthumb.className = 'doc-hthumb';

    hbar.append(htrack, hthumb);
    slot.appendChild(hbar);

    table.parentNode.insertBefore(wrap, table);
    scroller.appendChild(table);
    frame.append(fadeLeft, fadeRight, scroller);
    wrap.append(frame, slot);

    let dragging = false;
    let dragStartX = 0;
    let dragStartLeft = 0;

    const update = () => {
      const clientWidth = scroller.clientWidth;
      const scrollWidth = scroller.scrollWidth;
      const maxScroll = Math.max(0, scrollWidth - clientWidth);

      frame.classList.toggle('can-left', scroller.scrollLeft > 4);
      frame.classList.toggle('can-right', scroller.scrollLeft < maxScroll - 4);

      if (maxScroll <= 1) {
        slot.hidden = true;
        return;
      }

      slot.hidden = false;
      const trackWidth = hbar.clientWidth || Math.max(1, clientWidth - 8);
      const thumbWidth = Math.max(36, Math.round((clientWidth / scrollWidth) * trackWidth));
      const usable = Math.max(1, trackWidth - thumbWidth);
      const offset = Math.round((scroller.scrollLeft / maxScroll) * usable);

      hthumb.style.width = `${thumbWidth}px`;
      hthumb.style.transform = `translate3d(${offset}px, 0, 0)`;

      const wrapRect = wrap.getBoundingClientRect();
      const slotRect = slot.getBoundingClientRect();
      hbar.classList.toggle('is-floating', wrapRect.bottom - slotRect.bottom > 2);
    };

    scroller.addEventListener('scroll', update, { passive: true });
    window.addEventListener('scroll', update, { passive: true });
    window.addEventListener('resize', update, { passive: true });

    hthumb.addEventListener('pointerdown', (event) => {
      if (event.button !== 0) return;
      event.preventDefault();
      dragging = true;
      dragStartX = event.clientX;
      dragStartLeft = scroller.scrollLeft;
      hbar.classList.add('is-dragging');
      hthumb.setPointerCapture?.(event.pointerId);
    });

    hthumb.addEventListener('pointermove', (event) => {
      if (!dragging) return;
      const maxScroll = Math.max(1, scroller.scrollWidth - scroller.clientWidth);
      const usable = Math.max(1, hbar.clientWidth - hthumb.offsetWidth);
      scroller.scrollLeft = dragStartLeft + ((event.clientX - dragStartX) / usable) * maxScroll;
    });

    const endDrag = () => {
      if (!dragging) return;
      dragging = false;
      hbar.classList.remove('is-dragging');
    };
    hthumb.addEventListener('pointerup', endDrag);
    hthumb.addEventListener('pointercancel', endDrag);

    htrack.addEventListener('pointerdown', (event) => {
      if (event.button !== 0 || event.target === hthumb) return;
      event.preventDefault();
      const rect = htrack.getBoundingClientRect();
      const ratio = Math.min(1, Math.max(0, (event.clientX - rect.left) / Math.max(1, rect.width)));
      scroller.scrollTo({
        left: ratio * Math.max(0, scroller.scrollWidth - scroller.clientWidth),
        behavior: reducedMotion() ? 'auto' : 'smooth',
      });
    });

    if (typeof ResizeObserver === 'function') {
      const ro = new ResizeObserver(update);
      ro.observe(scroller);
    }
    requestAnimationFrame(update);
  }
}

function enhanceDocLinks() {
  const nav = document.getElementById('doclinks');
  const wrap = nav?.parentElement;
  if (!nav || !wrap?.classList.contains('doclinks-wrap')) return;

  const update = () => {
    const maxScroll = Math.max(0, nav.scrollWidth - nav.clientWidth);
    wrap.classList.toggle('can-left', nav.scrollLeft > 4);
    wrap.classList.toggle('can-right', nav.scrollLeft < maxScroll - 4);
  };

  nav.addEventListener('scroll', update, { passive: true });
  window.addEventListener('resize', update, { passive: true });
  if (typeof ResizeObserver === 'function') {
    const ro = new ResizeObserver(update);
    ro.observe(nav);
  }
  requestAnimationFrame(update);
}

enhanceDocTables();
enhanceDocLinks();
