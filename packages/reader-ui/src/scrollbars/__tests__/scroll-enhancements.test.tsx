// @vitest-environment jsdom
import { cleanup, fireEvent, render } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { enhanceArticleTables, ReaderSearchTrackMarkers } from '../scroll-enhancements';

afterEach(() => {
  cleanup();
  document.body.innerHTML = '';
});

describe('enhanceArticleTables', () => {
  it('wraps article tables with an external horizontal scrollbar slot and unwraps cleanly on cleanup', () => {
    const surface = document.createElement('section');
    const article = document.createElement('article');
    article.innerHTML = '<table><tbody><tr><td>Cell 1</td><td>Cell 2</td></tr></tbody></table>';
    surface.appendChild(article);
    document.body.appendChild(surface);

    const teardown = enhanceArticleTables(article, surface);
    const wrap = article.querySelector('.ym-table-wrap');
    const frame = wrap?.querySelector('.ym-table-frame');
    const slot = wrap?.querySelector('.ym-hbar-slot');

    expect(wrap).not.toBeNull();
    expect(frame?.contains(article.querySelector('table'))).toBe(true);
    // Horizontal bar sits outside the table frame so it never slices across the last table row.
    expect(frame?.contains(slot ?? null)).toBe(false);
    expect(slot?.getAttribute('aria-hidden')).toBe('true');

    teardown();
    expect(article.querySelector('.ym-table-wrap')).toBeNull();
    expect(article.querySelector('table')).not.toBeNull();
  });
});

describe('ReaderSearchTrackMarkers', () => {
  it('selects the clicked match index and keeps track markers hidden from assistive tech', () => {
    const onSelectMatch = vi.fn();
    const { container } = render(
      <ReaderSearchTrackMarkers
        activeMatchIndex={0}
        query="note"
        textLength={1000}
        matches={[
          { id: 'm1', start: 100, end: 104, preview: 'First note in context' },
          { id: 'm2', start: 750, end: 754, preview: 'Second note further down' },
        ]}
        onSelectMatch={onSelectMatch}
      />,
    );

    const track = container.querySelector('.ym-search-track');
    expect(track?.getAttribute('aria-hidden')).toBe('true');

    const ticks = container.querySelectorAll<HTMLButtonElement>('.ym-search-tick');
    expect(ticks).toHaveLength(2);
    expect(ticks[0]?.tabIndex).toBe(-1);

    if (!ticks[1]) throw new Error('expected second tick');
    fireEvent.click(ticks[1]);
    expect(onSelectMatch).toHaveBeenCalledWith(1);
  });
});
