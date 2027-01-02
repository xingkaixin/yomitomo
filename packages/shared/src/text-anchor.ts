import type { PdfRect, PdfTextAnchor, TextAnchor } from './types';

import { hashText } from './ids';

export type TextWhitespaceMapMode =
  | 'collapse-to-last-whitespace'
  | 'collapse-to-next-character'
  | 'remove';

export function textAnchorQuoteHash(text: string): string {
  return hashText(normalizeAnchorQuote(text));
}

export function createTextAnchor(text: string, start: number, end: number): TextAnchor {
  const safeStart = Math.max(0, Math.min(start, text.length));
  const safeEnd = Math.max(safeStart, Math.min(end, text.length));
  const exact = text.slice(safeStart, safeEnd);

  return {
    exact,
    prefix: text.slice(Math.max(0, safeStart - 48), safeStart),
    suffix: text.slice(safeEnd, Math.min(text.length, safeEnd + 48)),
    start: safeStart,
    end: safeEnd,
    quoteHash: exact ? textAnchorQuoteHash(exact) : undefined,
  };
}

export function createPdfTextAnchor({
  pageText,
  pageIndex,
  start,
  end,
  pageWidth,
  pageHeight,
  rects,
}: {
  pageText: string;
  pageIndex: number;
  start: number;
  end: number;
  pageWidth: number;
  pageHeight: number;
  rects: PdfRect[];
}): PdfTextAnchor {
  const anchor = createTextAnchor(pageText, start, end);
  return {
    ...anchor,
    kind: 'pdf-text',
    pageIndex,
    pageWidth,
    pageHeight,
    rects,
  };
}

export function isPdfTextAnchor(anchor: TextAnchor): anchor is PdfTextAnchor {
  return 'kind' in anchor && anchor.kind === 'pdf-text';
}

export function resolveTextAnchor(
  text: string,
  anchor: TextAnchor,
): { start: number; end: number } | null {
  if (!anchor.exact) return null;

  const direct = text.slice(anchor.start, anchor.end);
  if (textAnchorQuoteMatches(anchor, direct)) {
    return { start: anchor.start, end: anchor.end };
  }

  const exactMatches = findAll(text, anchor.exact);
  const exactPosition = selectTextAnchorMatch(
    text,
    exactMatches.map((start) => ({ start, end: start + anchor.exact.length })),
    anchor,
  );
  if (exactPosition) return exactPosition;

  return selectTextAnchorMatch(text, findWhitespaceNormalizedMatches(text, anchor.exact), anchor);
}

function selectTextAnchorMatch(
  text: string,
  matches: Array<{ start: number; end: number }>,
  anchor: TextAnchor,
) {
  if (matches.length === 0) return null;
  if (matches.length === 1) return matches[0];

  let bestMatch = matches[0];
  let bestScore = Number.NEGATIVE_INFINITY;
  for (const match of matches) {
    const { start, end } = match;
    const before = text.slice(Math.max(0, start - anchor.prefix.length), start);
    const after = text.slice(end, end + anchor.suffix.length);
    const score =
      commonSuffixLength(before, anchor.prefix) +
      commonPrefixLength(after, anchor.suffix) -
      Math.abs(start - anchor.start) / 100;
    if (score > bestScore) {
      bestScore = score;
      bestMatch = match;
    }
  }

  return bestMatch;
}

function findAll(text: string, exact: string): number[] {
  const starts: number[] = [];
  let cursor = text.indexOf(exact);
  while (cursor >= 0) {
    starts.push(cursor);
    cursor = text.indexOf(exact, cursor + Math.max(1, exact.length));
  }
  return starts;
}

function findWhitespaceNormalizedMatches(text: string, exact: string) {
  const normalizedText = normalizeTextWithMap(text);
  const normalizedExact = normalizeAnchorQuote(exact);
  if (!normalizedExact) return [];

  const matches: Array<{ start: number; end: number }> = [];
  let cursor = normalizedText.text.indexOf(normalizedExact);
  while (cursor >= 0) {
    const start = normalizedText.map[cursor];
    const end = normalizedText.map[cursor + normalizedExact.length - 1] + 1;
    matches.push({ start, end });
    cursor = normalizedText.text.indexOf(normalizedExact, cursor + normalizedExact.length);
  }
  return matches;
}

type NormalizedTextWithMap = { text: string; map: number[] };

// Anchor fallbacks and selection drags normalize the same full text repeatedly; keep the last one.
let lastNormalizedText:
  | { source: string; mode: TextWhitespaceMapMode; result: NormalizedTextWithMap }
  | undefined;

export function normalizeTextWithMap(
  text: string,
  whitespaceMode: TextWhitespaceMapMode = 'collapse-to-last-whitespace',
): NormalizedTextWithMap {
  if (lastNormalizedText?.mode === whitespaceMode && lastNormalizedText.source === text) {
    return lastNormalizedText.result;
  }
  const result = buildNormalizedTextWithMap(text, whitespaceMode);
  lastNormalizedText = { source: text, mode: whitespaceMode, result };
  return result;
}

function isJsWhitespaceCode(code: number): boolean {
  if (code <= 0x20) {
    return code === 0x20 || (code >= 0x09 && code <= 0x0d);
  }
  if (code < 0xa0) return false;
  if (code === 0xa0 || code === 0x1680 || code === 0x3000 || code === 0xfeff) return true;
  if (code >= 0x2000 && code <= 0x200a) return true;
  return code === 0x2028 || code === 0x2029 || code === 0x202f || code === 0x205f;
}

function buildNormalizedTextWithMap(
  text: string,
  whitespaceMode: TextWhitespaceMapMode,
): NormalizedTextWithMap {
  const len = text.length;
  if (len === 0) return { text: '', map: [] };

  const chunks: string[] = [];
  const map: number[] = [];
  map.length = len;
  const removeWhitespace = whitespaceMode === 'remove';
  const mapToNext = whitespaceMode === 'collapse-to-next-character';
  let mapLen = 0;
  let pendingWhitespaceIndex = -1;
  let runStart = -1;

  for (let index = 0; index < len; index += 1) {
    const code = text.charCodeAt(index);
    if (isJsWhitespaceCode(code)) {
      if (runStart >= 0) {
        // Keep a single ASCII space inside the current slice so normal prose avoids per-word slicing.
        if (
          !removeWhitespace &&
          code === 0x20 &&
          index + 1 < len &&
          !isJsWhitespaceCode(text.charCodeAt(index + 1))
        ) {
          map[mapLen] = mapToNext ? index + 1 : index;
          mapLen += 1;
          continue;
        }
        chunks.push(text.slice(runStart, index));
        runStart = -1;
      }
      if (!removeWhitespace && mapLen > 0) {
        pendingWhitespaceIndex = index;
      }
      continue;
    }

    if (pendingWhitespaceIndex >= 0) {
      chunks.push(' ');
      map[mapLen] = mapToNext ? index : pendingWhitespaceIndex;
      mapLen += 1;
      pendingWhitespaceIndex = -1;
    }
    if (runStart < 0) runStart = index;
    map[mapLen] = index;
    mapLen += 1;
  }

  if (runStart >= 0) {
    chunks.push(text.slice(runStart, len));
  }

  if (mapLen === 0) return { text: '', map: [] };

  let finalMap: number[];
  if (mapLen < len >>> 1) {
    finalMap = map.slice(0, mapLen);
  } else {
    map.length = mapLen;
    finalMap = map;
  }

  return {
    text: chunks.length === 1 ? chunks[0] : chunks.join(''),
    map: finalMap,
  };
}

function textAnchorQuoteMatches(anchor: TextAnchor, text: string) {
  if (text === anchor.exact) return true;
  if (normalizeAnchorQuote(text) === normalizeAnchorQuote(anchor.exact)) return true;
  return Boolean(anchor.quoteHash && textAnchorQuoteHash(text) === anchor.quoteHash);
}

function normalizeAnchorQuote(text: string) {
  return text.replace(/\s+/g, ' ').trim();
}

function commonPrefixLength(left: string, right: string): number {
  const limit = Math.min(left.length, right.length);
  for (let index = 0; index < limit; index += 1) {
    if (left[index] !== right[index]) return index;
  }
  return limit;
}

function commonSuffixLength(left: string, right: string): number {
  const limit = Math.min(left.length, right.length);
  for (let index = 0; index < limit; index += 1) {
    if (left[left.length - 1 - index] !== right[right.length - 1 - index]) return index;
  }
  return limit;
}
