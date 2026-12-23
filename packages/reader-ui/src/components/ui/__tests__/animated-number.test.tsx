// @vitest-environment jsdom
import { cleanup, render } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { CountUpNumber, PopNumber, renderLocalizedCount, SlideNumber } from '../animated-number';

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('animated-number primitives', () => {
  it('applies directional slide classes for discrete changes and skips animation when instant', () => {
    const { container, rerender } = render(<SlideNumber value={18} />);
    const valEl = () => container.querySelector('.ym-num-slide-val');
    expect(valEl()?.textContent).toBe('18');
    expect(valEl()?.classList.contains('is-slide-up')).toBe(false);

    rerender(<SlideNumber value={19} />);
    expect(valEl()?.textContent).toBe('19');
    expect(valEl()?.classList.contains('is-slide-up')).toBe(true);

    rerender(<SlideNumber value={17} />);
    expect(valEl()?.textContent).toBe('17');
    expect(valEl()?.classList.contains('is-slide-down')).toBe(true);

    rerender(<SlideNumber instant value={22} />);
    expect(valEl()?.textContent).toBe('22');
    expect(valEl()?.classList.contains('is-slide-up')).toBe(false);
    expect(valEl()?.classList.contains('is-slide-down')).toBe(false);
  });

  it('settles CountUpNumber immediately when prefers-reduced-motion is enabled and keeps text copyable', () => {
    vi.spyOn(window, 'matchMedia').mockImplementation(
      (query: string) =>
        ({
          matches: query.includes('prefers-reduced-motion'),
          media: query,
          addEventListener: () => undefined,
          removeEventListener: () => undefined,
        }) as unknown as MediaQueryList,
    );

    const { container, rerender } = render(<CountUpNumber value={12} />);
    rerender(<CountUpNumber value={128} />);

    expect(container.textContent).toBe('128');
  });

  it('pops only when PopNumber increments', () => {
    const { container, rerender } = render(<PopNumber value={3} />);
    const popEl = () => container.querySelector('.ym-num-pop');
    expect(popEl()?.classList.contains('is-popping')).toBe(false);

    rerender(<PopNumber value={4} />);
    expect(popEl()?.classList.contains('is-popping')).toBe(true);

    rerender(<PopNumber value={2} />);
    expect(popEl()?.classList.contains('is-popping')).toBe(false);
  });

  it('wraps only the count token inside localized strings without altering surrounding words', () => {
    const { container } = render(
      <p>
        {renderLocalizedCount('已选 12 项', 12, (token) => (
          <strong data-count>{token}</strong>
        ))}
      </p>,
    );

    expect(container.textContent).toBe('已选 12 项');
    expect(container.querySelector('[data-count]')?.textContent).toBe('12');
  });
});
