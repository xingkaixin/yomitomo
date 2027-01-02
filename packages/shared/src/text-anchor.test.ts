import { describe, expect, it } from 'vitest';
import { normalizeTextWithMap, type TextWhitespaceMapMode } from './text-anchor';

function referenceNormalizeTextWithMap(text: string, whitespaceMode: TextWhitespaceMapMode) {
  let normalized = '';
  const map: number[] = [];
  let pendingWhitespaceIndex = -1;

  for (let index = 0; index < text.length; index += 1) {
    const char = text[index];
    if (/\s/.test(char)) {
      if (whitespaceMode !== 'remove' && normalized.length > 0) {
        pendingWhitespaceIndex = index;
      }
      continue;
    }

    if (pendingWhitespaceIndex >= 0) {
      normalized += ' ';
      map.push(whitespaceMode === 'collapse-to-next-character' ? index : pendingWhitespaceIndex);
      pendingWhitespaceIndex = -1;
    }
    normalized += char;
    map.push(index);
  }

  return { text: normalized, map };
}

describe('normalizeTextWithMap', () => {
  it('matches JavaScript /\\s/ across all 65,536 UTF-16 code units', () => {
    const allUnits = Array.from({ length: 0x10000 }, (_, code) => String.fromCharCode(code)).join(
      '',
    );
    const actual = normalizeTextWithMap(allUnits, 'remove');
    const expected = referenceNormalizeTextWithMap(allUnits, 'remove');

    expect(actual.text).toBe(expected.text);
    expect(actual.map).toEqual(expected.map);
  });

  it('produces identical text and index maps across all whitespace modes and edge cases', () => {
    const samples = [
      '',
      '   \t\r\n\u00a0\u3000\ufeff',
      'single',
      'alpha beta gamma',
      '  leading  and\t\tmultiple\r\nspaces\u00a0\u2003\u3000trailing  ',
      '中文\u3000段落\n\n混排 English   words\u2028line\u2029sep',
      `unpaired\ud800surrogate \udfff end`,
    ];
    const modes: TextWhitespaceMapMode[] = [
      'collapse-to-last-whitespace',
      'collapse-to-next-character',
      'remove',
    ];

    for (const mode of modes) {
      for (const sample of samples) {
        const actual = normalizeTextWithMap(sample, mode);
        const expected = referenceNormalizeTextWithMap(sample, mode);
        expect(actual.text).toBe(expected.text);
        expect(Array.isArray(actual.map)).toBe(true);
        expect(actual.map).toEqual(expected.map);
      }
    }
  });
});
