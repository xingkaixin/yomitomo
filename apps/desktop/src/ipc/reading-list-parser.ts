import { MAX_BULK_URL_IMPORT_COUNT } from './article-import-boundary';

export type ReadingListFormat = 'lines' | 'csv' | 'opml' | 'bookmarks-html';

export type ParsedReadingListEntry = {
  url: string;
  title?: string;
};

export type ParsedReadingListInvalidLine = {
  lineNumber: number;
  raw: string;
};

export type ParsedReadingList = {
  format: ReadingListFormat;
  entries: ParsedReadingListEntry[];
  duplicateCount: number;
  invalidLines: ParsedReadingListInvalidLine[];
  truncated: boolean;
  totalValidBeforeLimit: number;
};

const CSV_URL_HEADER_PATTERN =
  /^(url|link|href|source[_\s-]?url|given[_\s-]?url|resolved[_\s-]?url|address|uri|webpage)$/i;
const CSV_TITLE_HEADER_PATTERN = /^(title|name|article[_\s-]?title|headline)$/i;

export function normalizeBulkImportUrl(input: string): string | null {
  const raw = input.trim();
  if (!raw) return null;
  const candidate = /^[a-z][a-z0-9+.-]*:/i.test(raw) ? raw : `https://${raw}`;
  let parsed: URL;
  try {
    parsed = new URL(candidate);
  } catch {
    return null;
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    return null;
  }
  if (!parsed.hostname || (!parsed.hostname.includes('.') && parsed.hostname !== 'localhost')) {
    return null;
  }
  return parsed.href;
}

export function detectReadingListFormat(content: string, fileName?: string): ReadingListFormat {
  const lowerName = fileName?.trim().toLowerCase() ?? '';
  if (lowerName.endsWith('.csv')) return 'csv';
  if (lowerName.endsWith('.opml') || lowerName.endsWith('.xml')) return 'opml';
  if (lowerName.endsWith('.html') || lowerName.endsWith('.htm')) return 'bookmarks-html';

  const trimmed = stripBom(content).trimStart();
  if (/^<!DOCTYPE\s+NETSCAPE-Bookmark-file/i.test(trimmed) || /<a\s+[^>]*href\s*=/i.test(trimmed)) {
    return 'bookmarks-html';
  }
  if (/^<\?xml\b/i.test(trimmed) || /<opml\b/i.test(trimmed) || /<outline\b/i.test(trimmed)) {
    return 'opml';
  }
  return 'lines';
}

export function parseReadingListContent(
  content: string,
  options: { fileName?: string; format?: ReadingListFormat; maxUrls?: number } = {},
): ParsedReadingList {
  const clean = stripBom(content);
  const format = options.format ?? detectReadingListFormat(clean, options.fileName);
  const maxUrls = options.maxUrls ?? MAX_BULK_URL_IMPORT_COUNT;

  switch (format) {
    case 'csv':
      return finalizeParsedEntries('csv', parseCsvReadingList(clean), maxUrls);
    case 'opml':
      return finalizeParsedEntries('opml', parseOpmlReadingList(clean), maxUrls);
    case 'bookmarks-html':
      return finalizeParsedEntries('bookmarks-html', parseBookmarksHtmlReadingList(clean), maxUrls);
    case 'lines':
      return finalizeParsedEntries('lines', parseLineReadingList(clean), maxUrls);
  }
}

type RawParseOutput = {
  candidates: ParsedReadingListEntry[];
  invalidLines: ParsedReadingListInvalidLine[];
};

function finalizeParsedEntries(
  format: ReadingListFormat,
  raw: RawParseOutput,
  maxUrls: number,
): ParsedReadingList {
  const seen = new Set<string>();
  const unique: ParsedReadingListEntry[] = [];
  let duplicateCount = 0;

  for (const candidate of raw.candidates) {
    if (seen.has(candidate.url)) {
      duplicateCount += 1;
      continue;
    }
    seen.add(candidate.url);
    unique.push(candidate);
  }

  const totalValidBeforeLimit = unique.length;
  const truncated = unique.length > maxUrls;
  const entries = truncated ? unique.slice(0, maxUrls) : unique;

  return {
    format,
    entries,
    duplicateCount,
    invalidLines: raw.invalidLines,
    truncated,
    totalValidBeforeLimit,
  };
}

function parseLineReadingList(content: string): RawParseOutput {
  const lines = content.split(/\r?\n/);
  const candidates: ParsedReadingListEntry[] = [];
  const invalidLines: ParsedReadingListInvalidLine[] = [];

  for (let index = 0; index < lines.length; index += 1) {
    const raw = lines[index].trim();
    if (!raw || raw.startsWith('#')) continue;
    const normalized = normalizeBulkImportUrl(raw);
    if (!normalized) {
      invalidLines.push({ lineNumber: index + 1, raw });
      continue;
    }
    candidates.push({ url: normalized });
  }

  return { candidates, invalidLines };
}

function parseCsvReadingList(content: string): RawParseOutput {
  const rows = parseCsvRows(content);
  const candidates: ParsedReadingListEntry[] = [];
  const invalidLines: ParsedReadingListInvalidLine[] = [];
  if (rows.length === 0) return { candidates, invalidLines };

  const headerRow = rows[0].map((cell) => cell.trim());
  const urlColIndex = headerRow.findIndex((header) => CSV_URL_HEADER_PATTERN.test(header));
  const titleColIndex = headerRow.findIndex((header) => CSV_TITLE_HEADER_PATTERN.test(header));
  const hasHeader = urlColIndex !== -1 || titleColIndex !== -1;
  const startRow = hasHeader ? 1 : 0;

  for (let rowIndex = startRow; rowIndex < rows.length; rowIndex += 1) {
    const row = rows[rowIndex];
    if (row.every((cell) => !cell.trim())) continue;

    let rawUrl = urlColIndex >= 0 ? (row[urlColIndex] ?? '').trim() : '';
    if (!rawUrl) {
      // Fallback: find the first cell containing an explicit http(s) URL.
      const detected = row.find((cell) => /^https?:\/\//i.test(cell.trim()));
      rawUrl = detected?.trim() ?? '';
    }

    if (!rawUrl) {
      invalidLines.push({ lineNumber: rowIndex + 1, raw: row.join(',') });
      continue;
    }

    const normalized = normalizeBulkImportUrl(rawUrl);
    if (!normalized) {
      invalidLines.push({ lineNumber: rowIndex + 1, raw: rawUrl });
      continue;
    }

    const rawTitle = titleColIndex >= 0 ? (row[titleColIndex] ?? '').trim() : '';
    candidates.push(rawTitle ? { url: normalized, title: rawTitle } : { url: normalized });
  }

  return { candidates, invalidLines };
}

function parseCsvRows(content: string): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let field = '';
  let inQuotes = false;

  for (let i = 0; i < content.length; i += 1) {
    const ch = content[i];
    if (inQuotes) {
      if (ch === '"') {
        if (content[i + 1] === '"') {
          field += '"';
          i += 1;
        } else {
          inQuotes = false;
        }
      } else {
        field += ch;
      }
      continue;
    }

    if (ch === '"') {
      inQuotes = true;
    } else if (ch === ',') {
      row.push(field);
      field = '';
    } else if (ch === '\r') {
      if (content[i + 1] === '\n') i += 1;
      row.push(field);
      rows.push(row);
      row = [];
      field = '';
    } else if (ch === '\n') {
      row.push(field);
      rows.push(row);
      row = [];
      field = '';
    } else {
      field += ch;
    }
  }

  if (field.length > 0 || row.length > 0) {
    row.push(field);
    rows.push(row);
  }
  return rows;
}

function parseOpmlReadingList(content: string): RawParseOutput {
  const candidates: ParsedReadingListEntry[] = [];
  const invalidLines: ParsedReadingListInvalidLine[] = [];
  const outlinePattern = /<outline\b([^>]*?)\/?>/gi;
  let match: RegExpExecArray | null;

  while ((match = outlinePattern.exec(content)) !== null) {
    const attrs = parseXmlAttributes(match[1]);
    const rawUrl = attrs.htmlurl || attrs.url || attrs.xmlurl || '';
    if (!rawUrl) continue;
    const normalized = normalizeBulkImportUrl(rawUrl);
    if (!normalized) continue;
    const title = (attrs.title || attrs.text || '').trim();
    candidates.push(title ? { url: normalized, title } : { url: normalized });
  }

  return { candidates, invalidLines };
}

function parseBookmarksHtmlReadingList(content: string): RawParseOutput {
  const candidates: ParsedReadingListEntry[] = [];
  const invalidLines: ParsedReadingListInvalidLine[] = [];
  const anchorPattern = /<a\b([^>]*)>([\s\S]*?)<\/a>/gi;
  let match: RegExpExecArray | null;

  while ((match = anchorPattern.exec(content)) !== null) {
    const attrs = parseXmlAttributes(match[1]);
    const rawHref = attrs.href || '';
    if (!rawHref) continue;
    // Only consider explicit http/https links in bookmark HTML (ignore javascript:, place:, chrome:, etc.).
    if (!/^https?:\/\//i.test(rawHref.trim())) continue;
    const normalized = normalizeBulkImportUrl(rawHref);
    if (!normalized) continue;
    const rawTitle = decodeXmlEntities(match[2].replace(/<[^>]+>/g, '')).trim();
    candidates.push(rawTitle ? { url: normalized, title: rawTitle } : { url: normalized });
  }

  return { candidates, invalidLines };
}

function parseXmlAttributes(rawAttrs: string): Record<string, string> {
  const attrs: Record<string, string> = {};
  const attrPattern = /([a-zA-Z_:][\w:.-]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>`]+))/g;
  let match: RegExpExecArray | null;
  while ((match = attrPattern.exec(rawAttrs)) !== null) {
    const name = match[1].toLowerCase();
    const rawValue = match[2] ?? match[3] ?? match[4] ?? '';
    attrs[name] = decodeXmlEntities(rawValue).trim();
  }
  return attrs;
}

function decodeXmlEntities(value: string): string {
  return value.replace(
    /&(#x[0-9a-fA-F]+|#\d+|amp|lt|gt|quot|apos|#39);/g,
    (_full, entity: string) => {
      switch (entity) {
        case 'amp':
          return '&';
        case 'lt':
          return '<';
        case 'gt':
          return '>';
        case 'quot':
          return '"';
        case 'apos':
        case '#39':
          return "'";
        default: {
          if (entity.startsWith('#x') || entity.startsWith('#X')) {
            const code = Number.parseInt(entity.slice(2), 16);
            return Number.isFinite(code) ? String.fromCodePoint(code) : _full;
          }
          if (entity.startsWith('#')) {
            const code = Number.parseInt(entity.slice(1), 10);
            return Number.isFinite(code) ? String.fromCodePoint(code) : _full;
          }
          return _full;
        }
      }
    },
  );
}

function stripBom(value: string): string {
  return value.charCodeAt(0) === 0xfeff ? value.slice(1) : value;
}
