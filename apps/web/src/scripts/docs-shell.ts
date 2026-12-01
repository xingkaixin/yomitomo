import { enableTouchActiveStates, setupFoldableBar } from './bottom-bar';

const scrollMode = window.matchMedia('(prefers-reduced-motion: reduce)').matches
  ? 'auto'
  : 'smooth';

function keepInList(link: HTMLElement) {
  const list = link.closest('ul');
  if (list && list.scrollHeight > list.clientHeight) {
    list.scrollTop = link.offsetTop - list.offsetTop - list.clientHeight / 2;
  }
}

function setupScrollSync() {
  const bar = document.querySelector('[data-float-bar]');
  const banner = document.querySelector('[data-docs-banner]');
  const links = [...document.querySelectorAll<HTMLAnchorElement>('[data-head]')];
  const heads = [...new Set(links.map((link) => link.dataset.head ?? ''))].flatMap((id) => {
    const head = document.getElementById(id);
    return head ? [head] : [];
  });

  const desktopBar = window.matchMedia('(min-width: 641px)');
  const syncBar = () => {
    if (bar && banner) {
      bar.toggleAttribute(
        'data-show',
        desktopBar.matches && banner.getBoundingClientRect().bottom <= 0,
      );
    }
  };

  const syncOutline = () => {
    const line = window.innerHeight * 0.2;
    let current: HTMLElement | undefined;
    for (const head of heads) {
      if (head.getBoundingClientRect().top > line) break;
      current = head;
    }
    for (const link of links) {
      if (current && link.dataset.head === current.id) {
        if (!link.hasAttribute('aria-current')) keepInList(link);
        link.setAttribute('aria-current', 'location');
      } else {
        link.removeAttribute('aria-current');
      }
    }
  };

  const sync = () => {
    syncBar();
    syncOutline();
  };

  let queued = false;
  window.addEventListener(
    'scroll',
    () => {
      if (queued) return;
      queued = true;
      requestAnimationFrame(() => {
        queued = false;
        sync();
      });
    },
    { passive: true },
  );
  window.addEventListener('resize', sync);
  desktopBar.addEventListener('change', sync);
  sync();
}

function setupPageList() {
  const wrap = document.querySelector<HTMLElement>('[data-pages-wrap]');
  const pages = document.querySelector<HTMLElement>('[data-pages]');
  if (!wrap || !pages) return;

  const sync = () => {
    wrap.toggleAttribute('data-more-above', pages.scrollTop > 1);
    wrap.toggleAttribute(
      'data-more-below',
      pages.scrollTop + pages.clientHeight < pages.scrollHeight - 1,
    );
  };
  pages.addEventListener('scroll', sync, { passive: true });
  new ResizeObserver(sync).observe(pages);

  const scrollPages = (direction: number) =>
    pages.scrollBy({ top: direction * pages.clientHeight * 0.6, behavior: scrollMode });
  wrap.querySelector('[data-pages-up]')?.addEventListener('click', () => scrollPages(-1));
  wrap.querySelector('[data-pages-down]')?.addEventListener('click', () => scrollPages(1));

  window.addEventListener('pagehide', () => {
    try {
      sessionStorage.setItem(`docs-pages:${pages.dataset.scrollKey}`, String(pages.scrollTop));
    } catch {
      // Storage can be blocked; the list then falls back to centering the current page.
    }
  });
}

function setupSheets() {
  const scrim = document.querySelector<HTMLElement>('[data-docs-scrim]');
  let activeSheet: HTMLDialogElement | null = null;

  const syncScrim = () => {
    if (!scrim || !activeSheet) return;
    // Positioned in page coordinates rather than fixed to the window so iOS 26+ Safari toolbar never retains a grey band.
    scrim.style.top = `${window.scrollY}px`;
    scrim.style.height = `${window.innerHeight}px`;
  };

  const blockOutsideTouchMove = (event: TouchEvent) => {
    if (!activeSheet) return;
    if (!(event.target instanceof Element) || !event.target.closest('.docs-sheet ul')) {
      event.preventDefault();
    }
  };

  const lockPageScroll = (sheet: HTMLDialogElement) => {
    activeSheet = sheet;
    document.documentElement.style.overflow = 'hidden';
    document.body.style.overflow = 'hidden';
    document.addEventListener('touchmove', blockOutsideTouchMove, { passive: false });
    window.addEventListener('resize', syncScrim);
    syncScrim();
    scrim?.classList.add('is-open');
  };

  const unlockPageScroll = () => {
    activeSheet = null;
    document.documentElement.style.overflow = '';
    document.body.style.overflow = '';
    document.removeEventListener('touchmove', blockOutsideTouchMove);
    window.removeEventListener('resize', syncScrim);
    scrim?.classList.remove('is-open');
  };

  for (const trigger of document.querySelectorAll<HTMLElement>('[data-sheet-open]')) {
    const sheet = document.querySelector<HTMLDialogElement>(
      `[data-sheet="${trigger.dataset.sheetOpen}"]`,
    );
    if (!sheet) continue;

    const tabs = [...sheet.querySelectorAll<HTMLButtonElement>('[data-sheet-tab]')];
    const panels = [...sheet.querySelectorAll<HTMLElement>('[data-sheet-panel]')];

    const selectTab = (name: string) => {
      for (const tab of tabs) {
        const active = tab.dataset.sheetTab === name;
        tab.classList.toggle('is-on', active);
        tab.setAttribute('aria-pressed', String(active));
      }
      for (const panel of panels) {
        panel.hidden = panel.dataset.sheetPanel !== name;
      }
      const activePanel = panels.find((panel) => !panel.hidden);
      activePanel?.querySelector('[aria-current]')?.scrollIntoView({ block: 'center' });
    };

    for (const tab of tabs) {
      tab.addEventListener('click', () => {
        if (tab.dataset.sheetTab) selectTab(tab.dataset.sheetTab);
      });
    }

    let closedByPointer = false;

    trigger.addEventListener('click', () => {
      closedByPointer = false;
      lockPageScroll(sheet);
      // WebKit does not focus buttons on pointer click; focus before showModal() so Esc restores focus to trigger.
      trigger.focus({ preventScroll: true });
      sheet.showModal();
      sheet.focus();
      const activePanel = panels.find((panel) => !panel.hidden) ?? sheet;
      activePanel.querySelector('[aria-current]')?.scrollIntoView({ block: 'center' });
    });

    sheet.addEventListener('close', () => {
      unlockPageScroll();
      if (closedByPointer && document.activeElement === trigger) {
        trigger.blur();
      }
      closedByPointer = false;
    });
    sheet.querySelector('.sheet-close')?.addEventListener('click', (event) => {
      closedByPointer = (event as MouseEvent).detail !== 0;
      sheet.close();
    });
    sheet.addEventListener('click', (event) => {
      const target = event.target as HTMLElement;
      if (target === sheet || target.closest('a')) {
        closedByPointer = event.detail !== 0;
        sheet.close();
      }
    });
  }
}

enableTouchActiveStates();
setupFoldableBar(document.querySelector<HTMLElement>('[data-docs-fold-bar]'));
setupScrollSync();
setupPageList();
setupSheets();
