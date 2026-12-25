export type ReaderSearchMatch = {
  id: string;
  start: number;
  end: number;
  preview: string;
};

export type ReaderSearchResult = {
  limited: boolean;
  matches: ReaderSearchMatch[];
};

export type ReaderSearchOptions = {
  caseSensitive?: boolean;
  limit?: number;
  previewRadius?: number;
};

const DEFAULT_LIMIT = 500;
const DEFAULT_PREVIEW_RADIUS = 32;

export function findReaderSearchMatches(
  text: string,
  query: string,
  options: ReaderSearchOptions = {},
): ReaderSearchResult {
  return createReaderSearch(text, options.caseSensitive)(query, options);
}

export function createReaderSearch(text: string, caseSensitive = false) {
  let normalizedText: ReturnType<typeof normalizeSearchText> | undefined;
  return (query: string, options: Omit<ReaderSearchOptions, 'caseSensitive'> = {}) => {
    const normalizedQuery = normalizeSearchText(query.trim(), caseSensitive);
    if (!text || !normalizedQuery.text) return { limited: false, matches: [] };

    normalizedText ??= normalizeSearchText(text, caseSensitive);
    return searchMatches(text, normalizedText, normalizedQuery.text, options);
  };
}

function searchMatches(
  text: string,
  normalizedText: ReturnType<typeof normalizeSearchText>,
  query: string,
  options: Omit<ReaderSearchOptions, 'caseSensitive'>,
): ReaderSearchResult {
  const limit = positiveLimit(options.limit);
  const previewRadius = positiveInteger(options.previewRadius, DEFAULT_PREVIEW_RADIUS);
  const matches: ReaderSearchMatch[] = [];
  let cursor = normalizedText.text.indexOf(query);

  while (cursor >= 0) {
    const endCursor = cursor + query.length;
    const start = normalizedText.originalIndex(cursor);
    const end = normalizedText.originalIndex(endCursor - 1) + 1;

    matches.push({
      id: `search-${start}-${end}-${matches.length}`,
      start,
      end,
      preview: searchPreview(text, start, end, previewRadius),
    });

    if (matches.length >= limit) {
      const nextCursor = normalizedText.text.indexOf(query, cursor + Math.max(1, query.length));
      return { limited: nextCursor >= 0, matches };
    }

    cursor = normalizedText.text.indexOf(query, cursor + Math.max(1, query.length));
  }

  return { limited: false, matches };
}

function normalizeSearchText(text: string, caseSensitive: boolean) {
  const fold = (part: string) => (caseSensitive ? part : part.toLowerCase());
  const changes: { at: number; shift: number }[] = [];
  let normalized = '';
  let from = 0;

  // A single space already matches. Isolate expanding İ and contextual Σ, and leave
  // surrogates unchanged to preserve the original per-UTF-16-unit case conversion.
  const edits = /( \s+|[^\S ]\s*)|[İΣ]|[\uD800-\uDFFF]+/g;
  for (let match; (match = edits.exec(text));) {
    const raw = match[0];
    normalized += fold(text.slice(from, match.index));
    const start = normalized.length;
    const replacement = match[1] ? ' ' : raw.length === 1 ? fold(raw) : raw;
    normalized += replacement;
    from = edits.lastIndex;
    if (raw.length !== replacement.length) {
      // Both units of 'i' + U+0307 must map back to the same İ.
      changes.push({ at: start + 1, shift: from - normalized.length });
    }
  }
  normalized += fold(text.slice(from));

  function originalIndex(index: number) {
    let low = 0;
    let high = changes.length;
    while (low < high) {
      const middle = (low + high) >>> 1;
      if (changes[middle].at <= index) low = middle + 1;
      else high = middle;
    }
    return index + (changes[low - 1]?.shift ?? 0);
  }

  return { text: normalized, originalIndex };
}

function searchPreview(text: string, start: number, end: number, radius: number) {
  const previewStart = Math.max(0, start - radius);
  const previewEnd = Math.min(text.length, end + radius);
  const prefix = previewStart > 0 ? '...' : '';
  const suffix = previewEnd < text.length ? '...' : '';
  return `${prefix}${text.slice(previewStart, previewEnd).replace(/\s+/g, ' ').trim()}${suffix}`;
}

function positiveLimit(value: number | undefined) {
  return positiveInteger(value, DEFAULT_LIMIT);
}

function positiveInteger(value: number | undefined, fallback: number) {
  if (value === undefined) return fallback;
  if (!Number.isFinite(value)) return fallback;
  return Math.max(1, Math.trunc(value));
}
