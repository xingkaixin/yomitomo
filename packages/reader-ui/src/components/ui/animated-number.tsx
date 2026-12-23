import type React from 'react';
import { useCallback, useRef } from 'react';
import { useSmoothWidthRef } from '../../hooks/use-smooth-width-ref';
import { prefersReducedMotion } from '../../scrollbars/scrollbar-mode';

function defaultFormatNumber(value: number): string {
  return String(Math.round(value));
}

function shouldSkipMotion(): boolean {
  if (typeof window === 'undefined' || typeof document === 'undefined') return true;
  if (document.hidden) return true;
  return prefersReducedMotion(window);
}

/**
 * Animates numeric value transitions from the previous value to the next value without
 * animating on initial mount, interrupting smoothly when rapid updates arrive.
 */
export function CountUpNumber({
  className,
  duration = 320,
  format = defaultFormatNumber,
  smoothWidth = false,
  value,
}: {
  className?: string;
  duration?: number;
  format?: (value: number) => string;
  smoothWidth?: boolean;
  value: number;
}) {
  const formattedTarget = format(value);
  const trackerRef = useRef({ initialized: false, current: value, rafId: 0 });
  const widthRef = useSmoothWidthRef(smoothWidth);

  const attachValue = useCallback(
    (node: HTMLSpanElement | null) => {
      if (!node) return;
      const tracker = trackerRef.current;
      window.cancelAnimationFrame(tracker.rafId);

      if (!tracker.initialized) {
        tracker.initialized = true;
        tracker.current = value;
        node.textContent = format(value);
        return;
      }

      const from = tracker.current;
      if (
        from === value ||
        shouldSkipMotion() ||
        typeof window.requestAnimationFrame !== 'function'
      ) {
        tracker.current = value;
        node.textContent = format(value);
        return;
      }

      const startedAt = performance.now();
      const tick = (now: number) => {
        const progress = Math.min(1, (now - startedAt) / Math.max(1, duration));
        const eased = 1 - (1 - progress) ** 3;
        const current = from + (value - from) * eased;
        tracker.current = progress >= 1 ? value : current;
        node.textContent = format(tracker.current);
        if (progress < 1) {
          tracker.rafId = window.requestAnimationFrame(tick);
        }
      };

      tracker.rafId = window.requestAnimationFrame(tick);
      return () => {
        window.cancelAnimationFrame(tracker.rafId);
      };
    },
    [duration, format, value],
  );

  const combinedRef = useCallback(
    (node: HTMLSpanElement | null) => {
      const cleanupWidth = widthRef(node);
      const cleanupValue = attachValue(node);
      return () => {
        cleanupValue?.();
        cleanupWidth?.();
      };
    },
    [attachValue, widthRef],
  );

  return (
    <span
      className={smoothWidth ? `ym-num-smooth-host ${className ?? ''}`.trim() : className}
      aria-label={formattedTarget}
    >
      <span ref={combinedRef} className="ym-num-tabular">
        {formattedTarget}
      </span>
    </span>
  );
}

/**
 * Smoothly cross-morphs formatted values whose units or structure change (e.g. 45m -> 12h 30m,
 * 920 -> 14.8K) while easing container width so neighboring text glides instead of jumping.
 */
export function MorphText({ className, value }: { className?: string; value: string }) {
  const prevRef = useRef<{ initialized: boolean; value: string; width: number }>({
    initialized: false,
    value,
    width: 0,
  });

  const attachHost = useCallback(
    (host: HTMLSpanElement | null) => {
      if (!host) return;
      const textNode = host.firstElementChild as HTMLElement | null;
      const prev = prevRef.current;

      if (!prev.initialized) {
        prev.initialized = true;
        prev.value = value;
        prev.width = host.getBoundingClientRect().width;
        return;
      }

      if (prev.value === value || shouldSkipMotion()) {
        prev.value = value;
        host.style.removeProperty('width');
        textNode?.classList.remove('is-morphing');
        prev.width = host.getBoundingClientRect().width;
        return;
      }

      const oldWidth = prev.width;
      host.style.removeProperty('width');
      const nextWidth = host.getBoundingClientRect().width;
      prev.value = value;
      prev.width = nextWidth;

      let rafId = 0;
      let timerId = 0;

      if (oldWidth > 0 && nextWidth > 0 && Math.abs(nextWidth - oldWidth) > 0.5) {
        host.style.width = `${Math.ceil(oldWidth)}px`;
        rafId = window.requestAnimationFrame(() => {
          host.dataset.morphWidthReady = 'true';
          host.style.width = `${Math.ceil(nextWidth)}px`;
        });
        timerId = window.setTimeout(() => {
          host.style.removeProperty('width');
          delete host.dataset.morphWidthReady;
        }, 260);
      }

      if (textNode) {
        textNode.classList.remove('is-morphing');
        textNode.getBoundingClientRect();
        textNode.classList.add('is-morphing');
      }

      return () => {
        window.cancelAnimationFrame(rafId);
        window.clearTimeout(timerId);
      };
    },
    [value],
  );

  return (
    <span ref={attachHost} className={`ym-num-morph ${className ?? ''}`.trim()}>
      <span className="ym-num-morph-text ym-num-tabular">{value}</span>
    </span>
  );
}

/**
 * Directional vertical slide for user-triggered steppers and counters (increase moves up,
 * decrease moves down). Pass `instant={true}` during continuous range dragging.
 */
export function SlideNumber({
  className,
  format = defaultFormatNumber,
  instant = false,
  value,
}: {
  className?: string;
  format?: (value: number) => string;
  instant?: boolean;
  value: number;
}) {
  const formatted = format(value);
  const prevRef = useRef<{ initialized: boolean; value: number }>({
    initialized: false,
    value,
  });

  const attachVal = useCallback(
    (node: HTMLSpanElement | null) => {
      if (!node) return;
      const prev = prevRef.current;

      if (!prev.initialized) {
        prev.initialized = true;
        prev.value = value;
        return;
      }

      const delta = value - prev.value;
      prev.value = value;
      node.classList.remove('is-slide-up', 'is-slide-down');
      if (instant || delta === 0 || shouldSkipMotion()) return;

      node.getBoundingClientRect();
      node.classList.add(delta > 0 ? 'is-slide-up' : 'is-slide-down');
    },
    [instant, value],
  );

  return (
    <span className={`ym-num-slide ${className ?? ''}`.trim()}>
      <span ref={attachVal} className="ym-num-slide-val ym-num-tabular">
        {formatted}
      </span>
    </span>
  );
}

/**
 * Restrained scale pop + soft halo pulse on positive increments (completions / additions).
 */
export function PopNumber({
  className,
  format = defaultFormatNumber,
  value,
}: {
  className?: string;
  format?: (value: number) => string;
  value: number;
}) {
  const formatted = format(value);
  const prevRef = useRef<{ initialized: boolean; value: number }>({
    initialized: false,
    value,
  });

  const attachVal = useCallback(
    (node: HTMLSpanElement | null) => {
      if (!node) return;
      const prev = prevRef.current;

      if (!prev.initialized) {
        prev.initialized = true;
        prev.value = value;
        return;
      }

      const increased = value > prev.value;
      prev.value = value;
      node.classList.remove('is-popping');
      if (!increased || shouldSkipMotion()) return;

      node.getBoundingClientRect();
      node.classList.add('is-popping');
    },
    [value],
  );

  return (
    <span ref={attachVal} className={`ym-num-pop ym-num-tabular ${className ?? ''}`.trim()}>
      {formatted}
    </span>
  );
}

/**
 * Preserves i18next plural rules and locale word order by wrapping only the numeric token inside
 * an already-localized template string.
 */
export function renderLocalizedCount(
  localizedText: string,
  count: number,
  renderCount: (formattedCount: string) => React.ReactNode,
  locale?: string,
): React.ReactNode {
  const candidates = [String(count)];
  try {
    const formatted = new Intl.NumberFormat(locale).format(count);
    if (formatted !== candidates[0]) candidates.unshift(formatted);
  } catch {
    // Fall back to plain decimal formatting when locale is unavailable.
  }

  for (const token of candidates) {
    const index = localizedText.indexOf(token);
    if (index !== -1) {
      return (
        <>
          {localizedText.slice(0, index)}
          {renderCount(token)}
          {localizedText.slice(index + token.length)}
        </>
      );
    }
  }

  return localizedText;
}
