import {
  projectableReadingCommentAuthorKind,
  selectProjectableReadingJudgments,
} from '@yomitomo/core';
import type { ReadingEvidenceScope } from '@yomitomo/shared';
import {
  finiteNumberFieldOrZero,
  recordField,
  stringField,
  uniqueNonEmptyStrings,
} from '@yomitomo/shared';
import type { ReadingMemorySqliteExecutor } from './reading-memory-store-types';

export const collectionArticleIdsSql = `SELECT member_id FROM collection_members
WHERE collection_id = ? AND member_kind = 'article'`;

export function readReadingLibraryScopeIdentity(
  executor: ReadingMemorySqliteExecutor,
  requestedScope: ReadingEvidenceScope,
) {
  const scope = normalizeScope(requestedScope);
  let collectionName: string | undefined;
  if (scope.kind === 'collection') {
    const collection = executor
      .prepare('SELECT name FROM collections WHERE id = ?')
      .get(scope.collectionId);
    if (!collection) throw new Error('READING_MEMORY_SCOPE_NOT_FOUND');
    collectionName = stringField(recordField(collection, 'name'));
  }

  return { scope, ...(collectionName === undefined ? {} : { collectionName }) };
}

export function readReadingLibraryScope(
  executor: ReadingMemorySqliteExecutor,
  requestedScope: ReadingEvidenceScope,
) {
  const identity = readReadingLibraryScopeIdentity(executor, requestedScope);
  const articles = scopedArticles(identity.scope);
  const count = executor
    .prepare(`SELECT COUNT(*) AS count FROM (${articles.sql})`)
    .get(...articles.values);
  const sourceCount = finiteNumberFieldOrZero(recordField(count, 'count'));
  const result = {
    ...identity,
    sourceCount,
    judgmentCount: 0,
  };
  if (sourceCount === 0) return result;

  const annotations = readScopeRows(
    executor,
    `SELECT distillation_status, distillation_content
FROM annotations
WHERE article_id IN (${articles.sql}) AND distillation_content IS NOT NULL`,
    articles.values,
  );
  for (const row of annotations) {
    const { distillationContent } = selectProjectableReadingJudgments({
      comments: [],
      distillation: {
        status:
          recordField(row, 'distillation_status') === 'published' ? 'published' : 'unpublished',
        content: stringField(recordField(row, 'distillation_content')),
      },
    });
    if (distillationContent) result.judgmentCount += 1;
  }

  const commentRows = readScopeRows(
    executor,
    `SELECT comment.annotation_id, comment.author, comment.content, comment.pending
FROM annotations AS annotation
INNER JOIN comments AS comment ON comment.annotation_id = annotation.id
WHERE annotation.article_id IN (${articles.sql})`,
    articles.values,
  );
  const commentsByAnnotation = new Map<string, { count: number; hasUser: boolean }>();
  for (const row of commentRows) {
    const authorKind = projectableReadingCommentAuthorKind(commentFromRow(row));
    if (authorKind === null) continue;
    const annotationId = stringField(recordField(row, 'annotation_id'));
    const comments = commentsByAnnotation.get(annotationId) || { count: 0, hasUser: false };
    comments.count += 1;
    comments.hasUser ||= authorKind === 'user';
    commentsByAnnotation.set(annotationId, comments);
  }
  for (const comments of commentsByAnnotation.values()) {
    if (comments.hasUser) result.judgmentCount += comments.count;
  }
  return result;
}

function readScopeRows(executor: ReadingMemorySqliteExecutor, query: string, values: string[]) {
  // Counts can stream in index order. Paging by id would re-sort the matches for every batch.
  const statement: ReturnType<typeof executor.prepare> & {
    iterate?(...values: string[]): Iterable<unknown>;
  } = executor.prepare(query);
  return statement.iterate?.(...values) ?? statement.all(...values);
}

function normalizeScope(scope: ReadingEvidenceScope): ReadingEvidenceScope {
  if (scope.kind === 'library') return { kind: 'library' };
  if (scope.kind === 'collection') return { kind: 'collection', collectionId: scope.collectionId };
  return {
    kind: 'sources',
    sources: uniqueNonEmptyStrings(
      scope.sources.flatMap((source) => (source.kind === 'article' ? [source.id] : [])),
    )
      .toSorted()
      .map((id) => ({ kind: 'article', id })),
  };
}

function scopedArticles(scope: ReadingEvidenceScope) {
  if (scope.kind === 'library') return { sql: 'SELECT id FROM articles', values: [] };
  if (scope.kind === 'collection') {
    return {
      sql: `SELECT id FROM articles WHERE id IN (${collectionArticleIdsSql})`,
      values: [scope.collectionId],
    };
  }
  return {
    sql: 'SELECT id FROM articles WHERE id IN (SELECT value FROM json_each(?))',
    values: [JSON.stringify(scope.sources.map((source) => source.id))],
  };
}

function commentFromRow(row: unknown) {
  const pending = recordField(row, 'pending');
  return {
    author: {
      kind: recordField(row, 'author') === 'ai' ? ('agent' as const) : ('user' as const),
    },
    content: stringField(recordField(row, 'content')),
    pending: pending === true || pending === 1,
  };
}
