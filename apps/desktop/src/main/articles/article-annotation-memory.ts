import { and, eq, getTableColumns, ne, sql } from 'drizzle-orm';
import type { ArticleRecord, ReadingMemoryEntry } from '@yomitomo/shared';
import { readingMemoryEntriesFromAnnotationThread } from '@yomitomo/core';
import * as schema from '../db/schema';
import { getSqliteExecutor, type StoreDatabase } from '../store/store-db';
import {
  upsertReadingMemoryEntries,
  type ReadingMemorySqliteExecutor,
} from '../reading-memory/reading-memory-store';
import { sortByCreatedAt } from '../store/store-normalizers';
import { groupAnnotationsByArticle } from './article-annotation-hydration';

export function trySyncArticleAnnotationMemoryEntries(
  article: Pick<ArticleRecord, 'id' | 'annotations'>,
  executor?: ReadingMemorySqliteExecutor,
) {
  try {
    return syncArticleAnnotationMemoryEntries(article, executor);
  } catch (error) {
    console.warn('[reading-memory] sync annotation memory entries failed', {
      articleId: article.id,
      error,
    });
    return 0;
  }
}

export function syncArticleAnnotationMemoryEntries(
  article: Pick<ArticleRecord, 'id' | 'annotations'>,
  executor?: ReadingMemorySqliteExecutor,
) {
  const entries = articleAnnotationMemoryEntries(article);
  upsertReadingMemoryEntries(entries, executor || getSqliteExecutor());
  return entries.length;
}

export type AnnotationMemoryBackfillResult = {
  articleCount: number;
  annotationCount: number;
  entryCount: number;
};

export function backfillStoredArticleAnnotationMemoryEntries(
  database: StoreDatabase,
  executor: ReadingMemorySqliteExecutor,
  options: { includePdf?: boolean; articleIds?: string[] } = {},
): AnnotationMemoryBackfillResult {
  if (options.articleIds && options.articleIds.length === 0) {
    return emptyAnnotationMemoryBackfillResult();
  }

  const articleMatch = eq(schema.annotations.articleId, schema.articles.id);
  const filter = and(
    options.includePdf ? undefined : ne(schema.articles.sourceType, 'pdf'),
    options.articleIds
      ? sql`${schema.annotations.articleId} IN (SELECT value FROM json_each(${JSON.stringify(options.articleIds)}))`
      : undefined,
  );
  const annotationRows = database
    .select(getTableColumns(schema.annotations))
    .from(schema.annotations)
    .innerJoin(schema.articles, articleMatch)
    .where(filter)
    .all();
  if (annotationRows.length === 0) return emptyAnnotationMemoryBackfillResult();

  const commentRows = database
    .select(getTableColumns(schema.comments))
    .from(schema.comments)
    .innerJoin(schema.annotations, eq(schema.comments.annotationId, schema.annotations.id))
    .innerJoin(schema.articles, articleMatch)
    .where(filter)
    .all();
  const articles = Array.from(
    groupAnnotationsByArticle(annotationRows, commentRows),
    ([id, annotations]) => ({ id, annotations: sortByCreatedAt(annotations) }),
  );
  return writeAnnotationMemoryBackfill(articles, executor);
}

export function backfillArticleAnnotationMemoryEntries(
  articles: Array<Pick<ArticleRecord, 'id' | 'sourceType' | 'annotations'>>,
  executor: ReadingMemorySqliteExecutor,
  options: { includePdf?: boolean } = {},
): AnnotationMemoryBackfillResult {
  return writeAnnotationMemoryBackfill(
    options.includePdf ? articles : articles.filter((article) => article.sourceType !== 'pdf'),
    executor,
  );
}

function writeAnnotationMemoryBackfill(
  articles: Array<Pick<ArticleRecord, 'id' | 'annotations'>>,
  executor: ReadingMemorySqliteExecutor,
): AnnotationMemoryBackfillResult {
  const entries: ReadingMemoryEntry[] = [];
  const result = emptyAnnotationMemoryBackfillResult();
  for (const article of articles) {
    const articleEntries = articleAnnotationMemoryEntries(article);
    if (articleEntries.length === 0) continue;

    result.articleCount += 1;
    result.annotationCount += article.annotations.length;
    result.entryCount += articleEntries.length;
    for (const entry of articleEntries) entries.push(entry);
  }
  upsertReadingMemoryEntries(entries, executor);
  return result;
}

function emptyAnnotationMemoryBackfillResult(): AnnotationMemoryBackfillResult {
  return { articleCount: 0, annotationCount: 0, entryCount: 0 };
}

function articleAnnotationMemoryEntries(
  article: Pick<ArticleRecord, 'id' | 'annotations'>,
): ReadingMemoryEntry[] {
  return article.annotations.flatMap((annotation) =>
    readingMemoryEntriesFromAnnotationThread({
      articleId: article.id,
      annotation,
    }),
  );
}
