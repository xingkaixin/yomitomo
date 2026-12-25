import { describe, expect, it } from 'vitest';
import { createReaderSearch, findReaderSearchMatches } from './search';

describe('findReaderSearchMatches', () => {
  it('normalizes whitespace while preserving original offsets', () => {
    expect(findReaderSearchMatches('one\n\n  two three', 'one two').matches[0]).toMatchObject({
      start: 0,
      end: 10,
    });
  });

  it('keeps offsets after characters that lengthen when lowercased', () => {
    const text = 'İstanbul and Ankara and İzmir and Ankara';
    const slices = findReaderSearchMatches(text, 'ankara').matches.map(({ start, end }) =>
      text.slice(start, end),
    );

    expect(slices).toEqual(['Ankara', 'Ankara']);
  });

  it('highlights the whole original letter for matches inside a lowercase expansion', () => {
    const text = '…xİ\u00a0\r\n\tΣy… İ Σ';
    const search = createReaderSearch(text);

    expect(search('\u0307 σ', { limit: 1, previewRadius: 1 })).toMatchObject({
      limited: true,
      matches: [{ start: 2, end: 8, preview: '...xİ Σy...' }],
    });
    expect(search('i').matches.map(({ start, end }) => text.slice(start, end))).toEqual(['İ', 'İ']);
  });

  it('compares UTF-16 units independently of word endings and surrogate pairs', () => {
    const text = 'ΟΣ ος οσ 𐐀 𐐨';
    const search = createReaderSearch(text);
    const hits = (query: string) =>
      search(query).matches.map(({ start, end }) => text.slice(start, end));

    expect(hits('οσ')).toEqual(['ΟΣ', 'οσ']);
    expect(hits('𐐀')).toEqual(['𐐀']);
  });
});
