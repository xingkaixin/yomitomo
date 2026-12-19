import { basename } from 'node:path/posix';
import {
  buildEpubBookIndex,
  epubIndexText,
  performanceStart,
  type EpubBookIndexChapterInput,
} from '@yomitomo/core';
import {
  EPUB_TITLE_CLEANUP_VERSION,
  hashText,
  type EbookChapterRecord,
  type EbookFormat,
} from '@yomitomo/shared';
import type { ImportedEbookArticle } from './ebook-import-types';
import { ebookSourceIdentity } from './ebook-source-identity';

export const EBOOK_BLOCK_SELECTOR = 'h1,h2,h3,h4,h5,h6,p,li,blockquote,pre,figcaption,td,th';
export const MAX_EBOOK_CHAPTER_TEXT_CHARS = 1_500_000;
export const MAX_EBOOK_TOTAL_TEXT_CHARS = 6_000_000;
export const MAX_EBOOK_COVER_BYTES = 2_000_000;

export type ImportedEbookChapter = EbookChapterRecord & {
  paragraphs: string[];
};

export type AssembleImportedEbookArticleInput = {
  data: ArrayBuffer;
  fileName: string;
  fileSize: number;
  format: EbookFormat;
  siteName: string;
  title: string;
  originalTitle?: string;
  displayTitle: string;
  byline?: string;
  language?: string;
  publisher?: string;
  description?: string;
  leadImageUrl?: string;
  legacyIdPrefix: string;
  importedChapters: ImportedEbookChapter[];
  importStartedAt: number;
  logTiming: (phase: 'index' | 'total', startedAt: number, data: Record<string, unknown>) => void;
  totalTimingData?: Record<string, unknown>;
};

export function leafTextBlocks(root: Element) {
  return Array.from(root.querySelectorAll(EBOOK_BLOCK_SELECTOR)).filter(
    (element) => !Array.from(element.children).some((child) => child.matches(EBOOK_BLOCK_SELECTOR)),
  );
}

export function chapterParagraphs(root: Element) {
  const paragraphs = leafTextBlocks(root).flatMap((element) => {
    const text = cleanString(element.textContent);
    return text ? [text] : [];
  });
  if (paragraphs.length > 0) return paragraphs;
  const text = cleanString(root.textContent);
  return text ? [text] : [];
}

export function ebookChapterRecord(chapter: ImportedEbookChapter): EbookChapterRecord {
  return {
    id: chapter.id,
    title: chapter.title,
    href: chapter.href,
    html: chapter.html,
    textLength: chapter.textLength,
  };
}

export function cleanString(value: unknown) {
  return typeof value === 'string' ? value.replace(/\s+/g, ' ').trim() || undefined : undefined;
}

export function fileTitle(fileName: string, extensionPattern: RegExp) {
  return basename(fileName).replace(extensionPattern, '') || 'Untitled';
}

export function assembleImportedEbookArticle(
  input: AssembleImportedEbookArticleInput,
): ImportedEbookArticle {
  const indexStartedAt = performanceStart();
  const chapters = input.importedChapters.map(ebookChapterRecord);
  const indexChapters = input.importedChapters.map<EpubBookIndexChapterInput>((chapter) => ({
    id: chapter.id,
    title: chapter.title,
    href: chapter.href,
    paragraphs: chapter.paragraphs,
  }));
  const fullText = epubIndexText(indexChapters);
  const { id, contentHash } = ebookSourceIdentity(input.data);
  const legacyId = hashText(`${input.legacyIdPrefix}:${hashText(fullText.slice(0, 12000))}`);
  const index = buildEpubBookIndex({ articleId: id, chapters: indexChapters });
  input.logTiming('index', indexStartedAt, {
    fileName: input.fileName,
    fileSize: input.fileSize,
    chapterCount: chapters.length,
    paragraphCount: index.paragraphs.length,
    segmentCount: index.segments.length,
    textChars: fullText.length,
    chapterHtmlChars: chapters.reduce((total, chapter) => total + chapter.html.length, 0),
  });

  const now = new Date().toISOString();
  input.logTiming('total', input.importStartedAt, {
    fileName: input.fileName,
    fileSize: input.fileSize,
    chapterCount: chapters.length,
    paragraphCount: index.paragraphs.length,
    segmentCount: index.segments.length,
    textChars: fullText.length,
    ...input.totalTimingData,
  });

  return {
    id,
    legacyId,
    url: `ebook:${id}`,
    canonicalUrl: `ebook:${id}`,
    sourceType: 'ebook',
    title: input.title,
    byline: input.byline,
    excerpt: input.description,
    siteName: input.siteName,
    leadImageUrl: input.leadImageUrl,
    contentHash,
    ebook: {
      metadata: {
        format: input.format,
        fileName: input.fileName,
        fileSize: input.fileSize,
        originalTitle: input.originalTitle,
        displayTitle: input.displayTitle,
        titleCleanupVersion: EPUB_TITLE_CLEANUP_VERSION,
        language: input.language,
        publisher: input.publisher,
        description: input.description,
      },
      chapters,
      index,
    },
    annotations: [],
    createdAt: now,
    updatedAt: now,
  };
}
