import { useCallback } from 'react';

export function useSmoothWidthRef(enabled = true) {
  return useCallback(
    (inner: HTMLElement | null) => {
      if (!enabled || !inner || typeof ResizeObserver === 'undefined') return;
      const button = inner.parentElement;
      if (!button) return;

      let initialized = false;
      let lastWidth = -1;

      const sync = (measuredInlineSize?: number) => {
        // Use untransformed layout dimensions so entrance/press scale transforms do not shrink width.
        const innerWidth = measuredInlineSize ?? inner.offsetWidth;
        if (innerWidth <= 0) return;
        const style = window.getComputedStyle(button);
        const horizontalChrome =
          style.boxSizing === 'border-box'
            ? (Number.parseFloat(style.paddingLeft) || 0) +
              (Number.parseFloat(style.paddingRight) || 0) +
              (Number.parseFloat(style.borderLeftWidth) || 0) +
              (Number.parseFloat(style.borderRightWidth) || 0)
            : 0;
        const targetWidth = Math.ceil(innerWidth + horizontalChrome);
        if (targetWidth === lastWidth) return;
        lastWidth = targetWidth;
        if (!initialized) {
          initialized = true;
          button.style.width = `${targetWidth}px`;
          return;
        }
        button.dataset.smoothWidthReady = 'true';
        button.style.width = `${targetWidth}px`;
      };

      sync();
      const observer = new ResizeObserver((entries) => {
        const inlineSize = entries[0]?.borderBoxSize?.[0]?.inlineSize;
        sync(inlineSize && inlineSize > 0 ? inlineSize : undefined);
      });
      observer.observe(inner);
      return () => {
        observer.disconnect();
        button.style.removeProperty('width');
        delete button.dataset.smoothWidthReady;
      };
    },
    [enabled],
  );
}
