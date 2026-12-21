import { asc } from 'drizzle-orm';
import type {
  Annotation,
  ResolvedAppSettings,
  ArticleReadingProgress,
  ArticleRecord,
  ArticleStatsRecord,
  ArticleUpsertPatch,
  Comment,
  ReadingStatsSnapshot,
} from '@yomitomo/shared';
import * as schema from '../db/schema';
import type {
  ArticleMetadataUpdateInput,
  ArticleReaderChatStateSaveInput,
  ArticleLibraryListInput,
  ArticleLibraryListResult,
} from '../../ipc-contract';
import { logError } from '../app/logger';
import {
  deleteAnnotationRowsWithMemoryLifecycle,
  deleteArticleRowsWithMemoryLifecycle,
  deleteCommentRowsWithMemoryLifecycle,
} from '../articles/article-repository-lifecycle';
import type { ArticleIdentity } from '../articles/article-repository-columns';
import {
  findArticleByIdentityRows,
  readArticleCoverRows,
  readArticleRows,
  readArticleSiteIconRawRows,
  readArticleSummaryRows,
  updateArticleSiteIconRows,
} from '../articles/article-row-queries';
import {
  saveAnnotationColorRows,
  saveAnnotationDistillationRows,
  upsertAnnotationRows,
  upsertCommentRows,
} from '../articles/article-annotation-upsert';
import { readArticleLibraryListRows } from '../articles/article-library-queries';
import { readArticleStatsSummaryRows, readReadingStatsSnapshot } from '../articles/article-stats';
import {
  saveArticleReaderChatStateRows,
  saveArticleReadingProgressRows,
  selectArticleChatAssistantRows,
} from '../articles/article-reading-state';
import {
  buildArticleUpsertPatch,
  saveArticleRows,
  touchArticleRows,
  updateArticleEbookFormatRows,
  updateArticleMetadataRows,
} from '../articles/article-row-writes';
import {
  deleteArticleTranslationRows,
  finalizeArticleTranslationRows,
  initializeArticleTranslationRows,
  readCurrentArticleTranslationRows,
  recoverInterruptedArticleTranslationRows,
  updateArticleTranslationSegmentRows,
} from '../articles/article-translation-repository';
import type { ArticleTranslationIdentity } from '../articles/article-translation-identity';
import type {
  ArticleTranslationInitializeInput,
  ArticleTranslationSegmentUpdateInput,
} from '../articles/article-translation-repository';
import { getDatabase, readDatabaseLifecycle, withDatabaseLease } from './store-db';
import { ArticleSourcePayloadError } from './store-normalizers';
import { migrateProviderApiKeys } from './store-provider-key-migration';
import {
  backfillArticleAnnotationMemory,
  getReadingMemorySqliteExecutor,
} from './store-reading-memory-lifecycle';
import { readImportSettings as readImportSettingsRows } from './settings-repository';

export async function readArticle(id: string): Promise<ArticleRecord | null> {
  const database = getDatabase();
  await migrateProviderApiKeys(database);
  try {
    const article = readArticleRows(database, id);
    if (article?.sourceType === 'pdf') backfillArticleAnnotationMemory(article);
    return article;
  } catch (error) {
    if (error instanceof ArticleSourcePayloadError) {
      logError('article.source_payload_invalid', error, {
        articleId: error.articleId,
        sourceType: error.sourceType,
      });
    }
    throw error;
  }
}

export function listAnnotatedArticleIds(): string[] {
  const database = getDatabase();
  return database
    .selectDistinct({ articleId: schema.annotations.articleId })
    .from(schema.annotations)
    .orderBy(asc(schema.annotations.articleId))
    .all()
    .map((row) => row.articleId);
}

export function readArticleForExport(id: string): ArticleRecord | null {
  return readArticleRows(getDatabase(), id);
}

export async function listLibraryArticles(
  input: ArticleLibraryListInput,
): Promise<ArticleLibraryListResult> {
  const database = getDatabase();
  await migrateProviderApiKeys(database);
  return readArticleLibraryListRows(database, input);
}

export async function readArticleStatsSummaries(): Promise<ArticleStatsRecord[]> {
  const database = getDatabase();
  await migrateProviderApiKeys(database);
  return readArticleStatsSummaryRows(database);
}

export async function readArticleStatsSnapshot(): Promise<ReadingStatsSnapshot> {
  const database = getDatabase();
  await migrateProviderApiKeys(database);
  return readReadingStatsSnapshot(database);
}

export async function readCurrentArticleTranslation(input: ArticleTranslationIdentity) {
  return readCurrentArticleTranslationRows(getDatabase(), input);
}

export async function initializeArticleTranslation(input: ArticleTranslationInitializeInput) {
  return initializeArticleTranslationRows(getDatabase(), input);
}

export async function updateArticleTranslationSegment(input: ArticleTranslationSegmentUpdateInput) {
  return updateArticleTranslationSegmentRows(getDatabase(), input);
}

export async function finalizeArticleTranslation(input: {
  translationId: string;
  updatedAt: string;
}) {
  return finalizeArticleTranslationRows(getDatabase(), input);
}

/** Stays synchronous so a new session cannot start after the runtime's active-session check. */
export function recoverInterruptedArticleTranslation(input: ArticleTranslationIdentity) {
  return recoverInterruptedArticleTranslationRows(getDatabase(), input, new Date().toISOString());
}

export async function deleteCurrentArticleTranslation(input: ArticleTranslationIdentity) {
  const translation = readCurrentArticleTranslationRows(getDatabase(), input);
  if (!translation) return null;
  deleteArticleTranslationRows(getDatabase(), translation.id);
  return translation;
}

export function readImportSettings(): Pick<ResolvedAppSettings, 'saveArticleImages'> {
  return readImportSettingsRows(getDatabase());
}

export function findArticleByIdentity(identity: ArticleIdentity): ArticleIdentity | null {
  return findArticleByIdentityRows(getDatabase(), identity);
}

export async function readArticleCover(id: string): Promise<string> {
  return readArticleCoverRows(getDatabase(), id);
}

// 返回本地化的 data URI favicon；存量文章首次访问时按需回填（一次性、非热路径），之后永久命中。
export async function ensureArticleSiteIcon(id: string): Promise<string> {
  const { raw, generation } = await withDatabaseLease(async () => ({
    raw: readArticleSiteIconRawRows(getDatabase(), id),
    generation: readDatabaseLifecycle().generation,
  }));
  if (raw.startsWith('data:image/')) return raw;
  if (!/^https?:\/\//i.test(raw)) return '';

  const { fetchFaviconDataUrl } = await import('../articles/article-favicon');
  const dataUrl = await fetchFaviconDataUrl(raw);
  await withDatabaseLease(
    async () => updateArticleSiteIconRows(getDatabase(), id, dataUrl),
    generation,
  );
  return dataUrl;
}

export async function saveArticle(input: ArticleRecord) {
  return saveArticleRows(input);
}

export async function saveArticleAnnotation(input: {
  articleId: string;
  annotation: Annotation;
  updatedAt?: string;
}) {
  return upsertAnnotationRows(getDatabase(), input, getReadingMemorySqliteExecutor());
}

export async function saveArticleAnnotationColor(
  input: Parameters<typeof saveAnnotationColorRows>[1],
) {
  return saveAnnotationColorRows(getDatabase(), input);
}

export async function saveArticleAnnotationDistillation(input: {
  articleId: string;
  annotationId: string;
  distillation: Annotation['distillation'];
  expectedDistillationUpdatedAt: string | null;
  updatedAt?: string;
}) {
  return saveAnnotationDistillationRows(getDatabase(), input, getReadingMemorySqliteExecutor());
}

export async function saveArticleComment(input: {
  articleId: string;
  annotationId: string;
  comment: Comment;
  updatedAt?: string;
}) {
  return upsertCommentRows(getDatabase(), input, getReadingMemorySqliteExecutor());
}

export async function saveArticleReadingProgress(
  articleId: string,
  progress: ArticleReadingProgress,
) {
  return saveArticleReadingProgressRows(getDatabase(), articleId, progress);
}

export async function saveArticleReaderChatState(input: ArticleReaderChatStateSaveInput) {
  if ('selectedAssistantId' in input) return selectArticleChatAssistantRows(getDatabase(), input);
  return saveArticleReaderChatStateRows(getDatabase(), input.articleId, input.readerChatState);
}

export async function updateArticleMetadata(input: ArticleMetadataUpdateInput) {
  return updateArticleMetadataRows(getDatabase(), input);
}

export async function updateArticleEbookFormat(
  articleId: string,
  format: 'epub' | 'azw3' | 'mobi',
) {
  return updateArticleEbookFormatRows(getDatabase(), articleId, format);
}

export async function deleteArticle(id: string) {
  return deleteArticleRowsWithMemoryLifecycle(getReadingMemorySqliteExecutor(), id);
}

export async function deleteArticleAnnotation(input: {
  articleId: string;
  annotationId: string;
  updatedAt?: string;
}): Promise<ArticleUpsertPatch | null> {
  const updatedAt = input.updatedAt || new Date().toISOString();
  deleteAnnotationRowsWithMemoryLifecycle(getReadingMemorySqliteExecutor(), {
    ...input,
    deletedAt: updatedAt,
  });
  touchArticleRows(getDatabase(), input.articleId, updatedAt);
  const article = readArticleSummaryRows(getDatabase(), input.articleId);
  return article ? buildArticleUpsertPatch(article) : null;
}

export async function deleteArticleComment(input: {
  articleId: string;
  annotationId: string;
  commentId: string;
  updatedAt?: string;
}): Promise<ArticleUpsertPatch | null> {
  const updatedAt = input.updatedAt || new Date().toISOString();
  deleteCommentRowsWithMemoryLifecycle(getReadingMemorySqliteExecutor(), {
    ...input,
    deletedAt: updatedAt,
  });
  touchArticleRows(getDatabase(), input.articleId, updatedAt);
  const article = readArticleSummaryRows(getDatabase(), input.articleId);
  return article ? buildArticleUpsertPatch(article) : null;
}
