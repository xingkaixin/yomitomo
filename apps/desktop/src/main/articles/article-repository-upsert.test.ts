import SQLiteDatabase from 'better-sqlite3';
import { eq } from 'drizzle-orm';
import { drizzle } from 'drizzle-orm/better-sqlite3';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createPdfTextAnchor, type Annotation, type Comment } from '@yomitomo/shared';
import { validateDesktopIpcInvokeArgs } from '../../ipc-schemas';
import { migrations } from '../db/migrations';
import * as schema from '../db/schema';
import type { StoreDatabase } from '../store/store-db';
import { runReadingMemoryEvidenceProjectionBatch } from '../reading-memory/reading-memory-evidence-projection-batch';
import { searchReadingEvidence } from '../reading-memory/reading-memory-evidence-search';
import {
  readReadingMemoryEntries,
  type ReadingMemorySqliteExecutor,
} from '../reading-memory/reading-memory-store';
import { readReadingMemoryProjectionJobs } from '../reading-memory/reading-memory-projection-job-store';

import {
  saveAnnotationColorRows,
  saveAnnotationDistillationRows,
  upsertAnnotationRows,
  upsertCommentRows,
} from './article-annotation-upsert';
import { deleteCommentRowsWithMemoryLifecycle } from './article-repository-lifecycle';
import { readArticleRows } from './article-row-queries';

const openDatabases: SQLiteDatabase.Database[] = [];

describe('article repository local child row writes', () => {
  afterEach(() => {
    for (const database of openDatabases) database.close();
    openDatabases.length = 0;
    vi.restoreAllMocks();
  });

  it('changes a comment revision for direct edits without reviving an A to B to A version', () => {
    const { database, memory } = repositoryDatabase();
    const original = comment({
      content: 'A',
      author: { kind: 'user', userId: 'reader', username: 'reader' },
    });
    upsertAnnotationRows(
      database,
      { articleId: 'article_1', annotation: annotation({ comments: [original] }) },
      memory,
    );
    const revision = () =>
      database.select().from(schema.comments).where(eq(schema.comments.id, original.id)).get()
        ?.assetRevision;
    const initial = revision();

    upsertCommentRows(
      database,
      {
        articleId: 'article_1',
        annotationId: 'annotation_1',
        comment: { ...original, content: 'B' },
      },
      memory,
    );
    const changed = revision();
    upsertCommentRows(
      database,
      { articleId: 'article_1', annotationId: 'annotation_1', comment: original },
      memory,
    );

    expect(changed).not.toBe(initial);
    expect(revision()).not.toBe(initial);
    expect(revision()).not.toBe(changed);
  });

  it('keeps comment revisions for display, sibling, and distillation edits', () => {
    const { database, memory } = repositoryDatabase();
    const original = comment({ author: { kind: 'user', userId: 'reader', username: 'reader' } });
    upsertAnnotationRows(
      database,
      { articleId: 'article_1', annotation: annotation({ comments: [original] }) },
      memory,
    );
    const before = storedCommentRevision(database, original.id);

    upsertAnnotationRows(
      database,
      {
        articleId: 'article_1',
        annotation: annotation({
          color: '#000000',
          comments: [
            {
              ...original,
              author: {
                kind: 'user',
                userId: 'reader',
                username: 'renamed',
                nickname: 'New display name',
                avatar: 'new-avatar',
              },
            },
            comment({ id: 'new-sibling', content: 'another judgment' }),
          ],
          distillation: { status: 'published', content: 'another asset' },
        }),
      },
      memory,
    );

    expect(storedCommentRevision(database, original.id)).toBe(before);
  });

  it('versions distillation content and publication changes but not its AI editing session', () => {
    const { database, memory } = repositoryDatabase();
    const original: NonNullable<Annotation['distillation']> = { status: 'published', content: 'A' };
    upsertAnnotationRows(
      database,
      {
        articleId: 'article_1',
        annotation: annotation({ comments: [comment()], distillation: original }),
      },
      memory,
    );
    const revision = () =>
      database
        .select()
        .from(schema.annotations)
        .where(eq(schema.annotations.id, 'annotation_1'))
        .get()?.distillationRevision;
    const commentRevision = storedCommentRevision(database, 'comment_1');
    const initial = revision();
    const save = (distillation: NonNullable<Annotation['distillation']>) => {
      const stored = database
        .select()
        .from(schema.annotations)
        .where(eq(schema.annotations.id, 'annotation_1'))
        .get();
      saveAnnotationDistillationRows(
        database,
        {
          articleId: 'article_1',
          annotationId: 'annotation_1',
          expectedDistillationUpdatedAt: stored?.distillationUpdatedAt ?? null,
          distillation,
        },
        memory,
      );
    };

    save({
      ...original,
      updatedAt: '2026-06-04T01:00:00.000Z',
      reviewSessions: [
        {
          id: 'session',
          agentId: 'agent',
          agentUsername: 'assistant',
          messages: [
            {
              id: 'message',
              author: { kind: 'agent', agentId: 'agent', username: 'assistant' },
              content: 'suggestion only',
              createdAt: '2026-06-04T01:00:00.000Z',
            },
          ],
          createdAt: '2026-06-04T01:00:00.000Z',
          updatedAt: '2026-06-04T01:00:00.000Z',
        },
      ],
    });
    expect(revision()).toBe(initial);
    const revisions = [initial];
    for (const distillation of [
      { ...original, content: 'B' },
      original,
      { ...original, status: 'unpublished' as const },
      original,
    ]) {
      save(distillation);
      revisions.push(revision());
    }
    expect(new Set(revisions).size).toBe(revisions.length);
    expect(storedCommentRevision(database, 'comment_1')).toBe(commentRevision);
  });

  it('removes only deleted comment histories and retains unpublished distillation history until removal', () => {
    const { database, memory } = repositoryDatabase();
    const target = annotation({
      comments: [comment(), comment({ id: 'removed' })],
      distillation: { status: 'published', content: 'original distillation' },
    });
    upsertAnnotationRows(database, { articleId: 'article_1', annotation: target }, memory);
    database
      .insert(schema.readingMemoryReviews)
      .values([
        reviewRow('retained-comment', 'comment', 'comment_1'),
        reviewRow('removed-comment', 'comment', 'removed'),
        reviewRow('old-distillation', 'distillation', 'annotation_1'),
        {
          ...reviewRow('new-distillation', 'distillation', 'annotation_1'),
          assetVersion: 'version-2',
        },
      ])
      .run();
    const revision = storedCommentRevision(database, 'comment_1');

    upsertAnnotationRows(
      database,
      { articleId: 'article_1', annotation: { ...target, comments: [comment()] } },
      memory,
    );
    expect(
      database
        .select({ id: schema.readingMemoryReviews.id })
        .from(schema.readingMemoryReviews)
        .all(),
    ).toHaveLength(3);
    expect(storedCommentRevision(database, 'comment_1')).toBe(revision);
    saveAnnotationDistillationRows(
      database,
      {
        articleId: 'article_1',
        annotationId: 'annotation_1',
        expectedDistillationUpdatedAt: null,
        distillation: { status: 'unpublished', content: 'original distillation' },
      },
      memory,
    );
    expect(database.select().from(schema.readingMemoryReviews).all()).toHaveLength(3);

    saveAnnotationDistillationRows(
      database,
      {
        articleId: 'article_1',
        annotationId: 'annotation_1',
        expectedDistillationUpdatedAt: null,
        distillation: undefined,
      },
      memory,
    );

    expect(
      database
        .select({ id: schema.readingMemoryReviews.id })
        .from(schema.readingMemoryReviews)
        .all(),
    ).toEqual([{ id: 'retained-comment' }]);
    expect(
      database
        .select()
        .from(schema.annotations)
        .where(eq(schema.annotations.id, 'annotation_1'))
        .get()?.distillationContent,
    ).toBeNull();
  });

  it('retains validated PDF anchor geometry through a SQLite write and read', () => {
    const { database, memory } = repositoryDatabase();
    const anchor = createPdfTextAnchor({
      pageText: 'Reading memory connects saved judgments',
      pageIndex: 0,
      start: 0,
      end: 39,
      pageWidth: 600,
      pageHeight: 400,
      rects: [{ x: 0.03, y: 0.18, width: 0.7, height: 0.05 }],
    });
    const [input] = validateDesktopIpcInvokeArgs('article:save-annotation', [
      {
        articleId: 'article_1',
        annotation: annotation({ anchor }),
      },
    ]);

    upsertAnnotationRows(database, input, memory);

    expect(
      readArticleRows(database, input.articleId)?.annotations.find(
        (item) => item.id === input.annotation.id,
      )?.anchor,
    ).toMatchObject(anchor);
  });

  it.each(['annotation', 'comment'] as const)(
    'keeps the %s write and projection job when its compatibility mirror fails',
    (operation) => {
      const { database, memory } = repositoryDatabase();
      const target = annotation({ comments: [comment({ content: 'original comment' })] });
      upsertAnnotationRows(database, { articleId: 'article_1', annotation: target }, memory);
      const memoryBefore = readReadingMemoryEntries({ articleId: 'article_1', executor: memory });
      const projectionJobsBefore = readReadingMemoryProjectionJobs(memory, 10);
      const ftsBefore = memory
        .prepare('SELECT * FROM reading_memory_entry_fts ORDER BY entry_id')
        .all();
      const updatedAt = '2026-06-04T03:00:00.000Z';
      const updatedComment = comment({ content: 'updated comment', createdAt: updatedAt });
      const save = () =>
        operation === 'annotation'
          ? upsertAnnotationRows(
              database,
              {
                articleId: 'article_1',
                annotation: { ...target, color: '#96c7ff', comments: [updatedComment], updatedAt },
              },
              memory,
            )
          : upsertCommentRows(
              database,
              {
                articleId: 'article_1',
                annotationId: target.id,
                comment: updatedComment,
                updatedAt,
              },
              memory,
            );
      memory.exec(`
        CREATE TRIGGER fail_comment_memory_insert
        BEFORE INSERT ON reading_memory_entries
        WHEN NEW.id = 'comment_memory_comment_1'
        BEGIN SELECT RAISE(ABORT, 'injected memory write failure'); END;
      `);
      const warning = vi.spyOn(console, 'warn').mockImplementation(() => undefined);

      expect(save()?.article.updatedAt).toBe(updatedAt);
      expect(
        readArticleRows(database, 'article_1')?.annotations.find((item) => item.id === target.id)
          ?.comments[0]?.content,
      ).toBe('updated comment');
      expect(readReadingMemoryEntries({ articleId: 'article_1', executor: memory })).toEqual(
        memoryBefore,
      );
      expect(projectionJobFor(memory, target.id)?.sourceVersion).not.toBe(
        projectionJobsBefore.find((job) => job.targetId === target.id)?.sourceVersion,
      );
      expect(
        memory.prepare('SELECT * FROM reading_memory_entry_fts ORDER BY entry_id').all(),
      ).toEqual(ftsBefore);
      expect(warning).toHaveBeenCalledWith(
        '[reading-memory] sync annotation memory entries failed',
        expect.objectContaining({ articleId: 'article_1' }),
      );

      memory.exec('DROP TRIGGER fail_comment_memory_insert');
      expect(save()?.article.updatedAt).toBe(updatedAt);
      expect(
        readArticleRows(database, 'article_1')?.annotations.find((item) => item.id === target.id)
          ?.comments[0]?.content,
      ).toBe('updated comment');
      expect(
        readReadingMemoryEntries({ articleId: 'article_1', executor: memory }).find(
          (entry) => entry.id === 'comment_memory_comment_1',
        )?.payload,
      ).toMatchObject({ content: 'updated comment' });
    },
  );

  it('upserts one annotation without replacing sibling annotations', () => {
    const { database, memory } = repositoryDatabase();
    const target = annotation({
      id: 'annotation_1',
      comments: [comment({ id: 'comment_1', content: 'first local memory' })],
      updatedAt: '2026-06-04T01:00:00.000Z',
    });
    upsertAnnotationRows(database, { articleId: 'article_1', annotation: target }, memory);

    const patch = upsertAnnotationRows(
      database,
      {
        articleId: 'article_1',
        annotation: {
          ...target,
          color: '#96c7ff',
          comments: [comment({ id: 'comment_1', content: 'updated local memory' })],
          updatedAt: '2026-06-04T02:00:00.000Z',
        },
      },
      memory,
    );

    const article = readArticleRows(database, 'article_1');
    expect(patch?.article).not.toHaveProperty('annotations');
    expect(patch?.article).toMatchObject({
      id: 'article_1',
      counts: {
        annotationCount: 2,
        thoughtCount: 2,
        discussionCommentCount: 2,
      },
      updatedAt: '2026-06-04T02:00:00.000Z',
    });
    expect(article?.annotations.map((item) => item.id).toSorted()).toEqual([
      'annotation_1',
      'sibling_annotation',
    ]);
    expect(article?.annotations.find((item) => item.id === 'annotation_1')?.comments).toEqual([
      expect.objectContaining({ id: 'comment_1', content: 'updated local memory' }),
    ]);
    expect(readReadingMemoryEntries({ articleId: 'article_1', executor: memory })).toEqual(
      expect.arrayContaining([expect.objectContaining({ id: 'comment_memory_comment_1' })]),
    );
  });

  it('rejects a reply submitted after its parent was deleted', () => {
    const { database, memory } = repositoryDatabase();
    const parent = comment();
    const target = annotation({ comments: [parent] });
    const thread = { articleId: 'article_1', annotationId: target.id };
    upsertAnnotationRows(database, { articleId: thread.articleId, annotation: target }, memory);
    deleteCommentRowsWithMemoryLifecycle(memory, { ...thread, commentId: parent.id });

    const reply = comment({ id: 'late-reply', replyTo: parent.id });
    expect(() => upsertCommentRows(database, { ...thread, comment: reply }, memory)).toThrow(
      'COMMENT_PARENT_NOT_FOUND',
    );
    expect(
      database.select().from(schema.comments).where(eq(schema.comments.id, reply.id)).get(),
    ).toBeUndefined();
  });

  it('upserts one comment without replacing sibling comments', () => {
    const { database, memory } = repositoryDatabase();
    upsertAnnotationRows(
      database,
      {
        articleId: 'article_1',
        annotation: {
          ...annotation({ id: 'annotation_1' }),
          comments: [
            comment({ id: 'comment_1', content: 'keep this comment' }),
            comment({ id: 'comment_2', content: 'old comment' }),
          ],
        },
      },
      memory,
    );

    const patch = upsertCommentRows(
      database,
      {
        articleId: 'article_1',
        annotationId: 'annotation_1',
        comment: comment({ id: 'comment_2', content: 'updated comment memory' }),
        updatedAt: '2026-06-04T03:00:00.000Z',
      },
      memory,
    );

    const comments = readArticleRows(database, 'article_1')?.annotations.find(
      (item) => item.id === 'annotation_1',
    )?.comments;
    expect(patch?.article).not.toHaveProperty('annotations');
    expect(patch?.article).toMatchObject({
      counts: {
        annotationCount: 2,
        thoughtCount: 3,
        discussionCommentCount: 3,
      },
      updatedAt: '2026-06-04T03:00:00.000Z',
    });
    expect(comments).toEqual([
      expect.objectContaining({ id: 'comment_1', content: 'keep this comment' }),
      expect.objectContaining({ id: 'comment_2', content: 'updated comment memory' }),
    ]);
    expect(readReadingMemoryEntries({ articleId: 'article_1', executor: memory })).toEqual(
      expect.arrayContaining([expect.objectContaining({ id: 'comment_memory_comment_2' })]),
    );
  });

  it('keeps newer discussion replies searchable when a highlight changes color', () => {
    const { database, memory } = repositoryDatabase();
    const target = annotation({ comments: [] });
    upsertAnnotationRows(database, { articleId: 'article_1', annotation: target }, memory);
    upsertCommentRows(
      database,
      {
        articleId: 'article_1',
        annotationId: target.id,
        comment: comment({ content: 'newer reply' }),
      },
      memory,
    );
    runReadingMemoryEvidenceProjectionBatch(memory);
    saveAnnotationColorRows(
      database,
      {
        articleId: 'article_1',
        annotationId: target.id,
        color: '#6fa48f',
        updatedAt: '2026-06-04T04:00:00.000Z',
      },
      memory,
    );
    runReadingMemoryEvidenceProjectionBatch(memory);
    expect(
      readArticleRows(database, 'article_1')?.annotations.find((item) => item.id === target.id),
    ).toMatchObject({
      color: '#6fa48f',
      comments: [expect.objectContaining({ content: 'newer reply' })],
    });
    const { evidence } = searchReadingEvidence({
      executor: memory,
      scope: { kind: 'library' },
      query: 'newer reply',
    });
    expect(evidence).toMatchObject([{ content: 'newer reply' }]);
  });

  it('updates only distillation fields without replacing concurrent comments', () => {
    const { database, memory } = repositoryDatabase();
    const target = annotation({
      id: 'annotation_1',
      comments: [comment({ id: 'comment_1', content: 'existing comment' })],
    });
    upsertAnnotationRows(database, { articleId: 'article_1', annotation: target }, memory);
    upsertCommentRows(
      database,
      {
        articleId: 'article_1',
        annotationId: target.id,
        comment: comment({ id: 'comment_2', content: 'concurrent comment' }),
      },
      memory,
    );
    const sourceVersionBeforeDistillation = projectionJobFor(memory, target.id)?.sourceVersion;

    const patch = saveAnnotationDistillationRows(
      database,
      {
        articleId: 'article_1',
        annotationId: target.id,
        expectedDistillationUpdatedAt: null,
        distillation: {
          status: 'published',
          content: '沉淀内容',
          updatedAt: '2026-06-04T04:00:00.000Z',
          reviewSessions: [
            {
              id: 'review_session_1',
              agentId: 'agent_1',
              agentUsername: 'reviewer',
              messages: [
                {
                  id: 'review_message_1',
                  author: {
                    kind: 'agent',
                    agentId: 'agent_1',
                    username: 'reviewer',
                    nickname: '审阅助手',
                    avatar: 'reviewer-avatar',
                  },
                  content: '沉淀还需要补足证据。',
                  createdAt: '2026-06-04T04:00:00.000Z',
                },
                {
                  id: 'review_message_2',
                  author: { kind: 'user', username: 'reader' },
                  content: '请补充原文依据。',
                  createdAt: '2026-06-04T04:01:00.000Z',
                },
              ],
              createdAt: '2026-06-04T04:00:00.000Z',
              updatedAt: '2026-06-04T04:00:00.000Z',
            },
          ],
        },
        updatedAt: '2026-06-04T04:00:00.000Z',
      },
      memory,
    );

    const saved = readArticleRows(database, 'article_1')?.annotations.find(
      (item) => item.id === target.id,
    );
    const row = database
      .select()
      .from(schema.annotations)
      .where(eq(schema.annotations.id, target.id))
      .get();
    const reviewSessions = storedReviewSessions(row?.distillationReviewSessions);
    expect(patch?.article.updatedAt).toBe('2026-06-04T04:00:00.000Z');
    expect(saved?.distillation).toMatchObject({ status: 'published', content: '沉淀内容' });
    expect(saved?.distillation?.reviewSessions?.[0]?.messages[0]?.author).toEqual({
      kind: 'agent',
      agentId: 'agent_1',
      username: 'reviewer',
      nickname: '审阅助手',
      avatar: 'reviewer-avatar',
    });
    expect(saved?.distillation?.reviewSessions?.[0]?.messages[1]?.author).toEqual({
      kind: 'user',
      username: 'reader',
    });
    expect(reviewSessions).toMatchObject([
      {
        messages: [
          {
            author: 'ai',
            agentId: 'agent_1',
            agentUsername: 'reviewer',
            agentNickname: '审阅助手',
            agentAvatar: 'reviewer-avatar',
          },
          { author: 'user' },
        ],
      },
    ]);
    expect(reviewSessions[0]?.messages[0]).not.toHaveProperty('kind');
    expect(reviewSessions[0]?.messages[1]).not.toHaveProperty('kind');
    expect(saved?.comments.map((item) => item.id)).toEqual(['comment_1', 'comment_2']);
    expect(projectionJobFor(memory, target.id)?.sourceVersion).not.toBe(
      sourceVersionBeforeDistillation,
    );
  });

  it('rejects a distillation write based on a stale version', () => {
    const { database, memory } = repositoryDatabase();
    const target = annotation({ id: 'annotation_1' });
    upsertAnnotationRows(database, { articleId: 'article_1', annotation: target }, memory);

    saveAnnotationDistillationRows(
      database,
      {
        articleId: 'article_1',
        annotationId: target.id,
        distillation: {
          status: 'unpublished',
          content: 'newer content',
          updatedAt: '2026-06-04T04:00:00.000Z',
        },
        expectedDistillationUpdatedAt: null,
        updatedAt: '2026-06-04T04:00:00.000Z',
      },
      memory,
    );
    const projectionJobBeforeConflict = projectionJobFor(memory, target.id);

    expect(() =>
      saveAnnotationDistillationRows(
        database,
        {
          articleId: 'article_1',
          annotationId: target.id,
          distillation: {
            status: 'published',
            content: 'stale content',
            updatedAt: '2026-06-04T05:00:00.000Z',
          },
          expectedDistillationUpdatedAt: null,
          updatedAt: '2026-06-04T05:00:00.000Z',
        },
        memory,
      ),
    ).toThrow('ANNOTATION_DISTILLATION_CONFLICT');
    expect(
      readArticleRows(database, 'article_1')?.annotations.find((item) => item.id === target.id)
        ?.distillation,
    ).toMatchObject({ status: 'unpublished', content: 'newer content' });
    expect(projectionJobFor(memory, target.id)).toEqual(projectionJobBeforeConflict);
  });

  it('does not move child rows across articles when ids are mismatched', () => {
    const { database, memory } = repositoryDatabase();
    upsertAnnotationRows(
      database,
      {
        articleId: 'article_1',
        annotation: annotation({
          id: 'annotation_1',
          comments: [comment({ id: 'comment_1', content: 'article one comment' })],
        }),
      },
      memory,
    );

    const annotationPatch = upsertAnnotationRows(
      database,
      {
        articleId: 'article_2',
        annotation: annotation({ id: 'annotation_1', comments: [] }),
      },
      memory,
    );
    const commentPatch = upsertCommentRows(
      database,
      {
        articleId: 'article_2',
        annotationId: 'annotation_1',
        comment: comment({ id: 'comment_2', content: 'wrong article comment' }),
      },
      memory,
    );

    expect(annotationPatch).toBeNull();
    expect(commentPatch).toBeNull();
    expect(
      readArticleRows(database, 'article_1')?.annotations.find((item) => item.id === 'annotation_1')
        ?.comments,
    ).toEqual([expect.objectContaining({ id: 'comment_1', content: 'article one comment' })]);
  });

  it('edits an existing user comment in place, bumps revision, syncs reading memory, and rejects cross-annotation overwrites', () => {
    const { database, memory } = repositoryDatabase();
    upsertAnnotationRows(
      database,
      {
        articleId: 'article_1',
        annotation: annotation({
          id: 'annotation_1',
          comments: [comment({ id: 'comment_1', content: 'initial user thought' })],
        }),
      },
      memory,
    );
    const initialRevision = storedCommentRevision(database, 'comment_1');

    const patch = upsertCommentRows(
      database,
      {
        articleId: 'article_1',
        annotationId: 'annotation_1',
        comment: comment({ id: 'comment_1', content: 'edited user thought' }),
        updatedAt: '2026-06-04T06:00:00.000Z',
      },
      memory,
    );

    expect(patch?.article.updatedAt).toBe('2026-06-04T06:00:00.000Z');
    expect(storedCommentRevision(database, 'comment_1')).not.toBe(initialRevision);
    expect(
      readArticleRows(database, 'article_1')?.annotations.find((item) => item.id === 'annotation_1')
        ?.comments,
    ).toEqual([expect.objectContaining({ id: 'comment_1', content: 'edited user thought' })]);
    const memoryEntry = readReadingMemoryEntries({ articleId: 'article_1', executor: memory }).find(
      (entry) => entry.id === 'comment_memory_comment_1',
    );
    expect(memoryEntry?.sourceAnnotationId).toBe('annotation_1');
    expect(JSON.stringify(memoryEntry?.payload)).toContain('edited user thought');

    expect(() =>
      upsertCommentRows(
        database,
        {
          articleId: 'article_1',
          annotationId: 'sibling_annotation',
          comment: comment({ id: 'comment_1', content: 'hijacked comment' }),
        },
        memory,
      ),
    ).toThrow('INVALID_ARGS');
  });

  it('persists a single annotation custom color without restoring the author color snapshot', () => {
    const { database, memory } = repositoryDatabase();
    upsertAnnotationRows(
      database,
      {
        articleId: 'article_1',
        annotation: annotation({
          id: 'annotation_1',
          color: '#f4c95d',
          author: { kind: 'user', username: 'reader', annotationColor: '#f4c95d' },
        }),
      },
      memory,
    );

    upsertAnnotationRows(
      database,
      {
        articleId: 'article_1',
        annotation: annotation({
          id: 'annotation_1',
          color: '#6fa48f',
          author: { kind: 'user', username: 'reader', annotationColor: undefined },
          updatedAt: '2026-06-04T07:00:00.000Z',
        }),
        updatedAt: '2026-06-04T07:00:00.000Z',
      },
      memory,
    );

    const stored = readArticleRows(database, 'article_1')?.annotations.find(
      (item) => item.id === 'annotation_1',
    );
    expect(stored?.color).toBe('#6fa48f');
    expect(stored?.author.annotationColor).toBeUndefined();
  });
});

type ArticleRow = typeof schema.articles.$inferSelect;
type UserProfileRow = typeof schema.userProfiles.$inferSelect;

function storedCommentRevision(database: StoreDatabase, id: string) {
  const row = database.select().from(schema.comments).where(eq(schema.comments.id, id)).get();
  if (!row) throw new Error('missing stored comment');
  return row.assetRevision;
}

function reviewRow(id: string, assetType: 'comment' | 'distillation', assetId: string) {
  return {
    id,
    articleId: 'article_1',
    annotationId: 'annotation_1',
    assetType,
    assetId,
    assetVersion: 'version-1',
    judgmentSnapshot: 'original',
    judgmentDigest: 'digest',
    decision: 'still_agree' as const,
    answer: '',
    createdAt: '2026-08-30T00:00:00.000Z',
  };
}

function repositoryDatabase(): {
  database: StoreDatabase;
  memory: ReadingMemorySqliteExecutor;
} {
  const sqlite = new SQLiteDatabase(':memory:');
  openDatabases.push(sqlite);
  sqlite.pragma('foreign_keys = ON');
  for (const migration of migrations) sqlite.exec(migration.sql);

  const database: StoreDatabase = drizzle(sqlite, { schema });
  database
    .insert(schema.articles)
    .values([articleRow('article_1'), articleRow('article_2')])
    .run();
  database.insert(schema.userProfiles).values(userProfileRow()).run();

  const memory = readingMemoryExecutor(sqlite);
  upsertAnnotationRows(
    database,
    {
      articleId: 'article_1',
      annotation: annotation({
        id: 'sibling_annotation',
        comments: [comment({ id: 'sibling_comment', content: 'sibling comment memory' })],
      }),
    },
    memory,
  );
  return { database, memory };
}

function readingMemoryExecutor(database: SQLiteDatabase.Database): ReadingMemorySqliteExecutor {
  return {
    exec: (sql) => database.exec(sql),
    prepare: (sql) => {
      const statement = database.prepare(sql);
      return {
        run: (...values) => statement.run(...values),
        get: (...values) => statement.get(...values),
        all: (...values) => statement.all(...values),
      };
    },
  };
}

function projectionJobFor(executor: ReadingMemorySqliteExecutor, annotationId: string) {
  return readReadingMemoryProjectionJobs(executor, 100).find(
    (job) => job.targetId === annotationId,
  );
}

function articleRow(id: string): ArticleRow {
  return {
    id,
    url: `https://example.com/${id}`,
    canonicalUrl: `https://example.com/${id}`,
    sourceType: 'web',
    title: 'Article',
    byline: null,
    excerpt: null,
    siteName: null,
    siteIconUrl: null,
    themeColor: null,
    contentHash: 'hash',
    ebookMetadata: null,
    pdfMetadata: null,
    textMetadata: null,
    readingProgress: null,
    readerChatState: null,
    createdAt: '2026-06-04T00:00:00.000Z',
    updatedAt: '2026-06-04T00:00:00.000Z',
  };
}

function userProfileRow(): UserProfileRow {
  return {
    id: 'user-test',
    nickname: 'Kevin',
    username: 'kevin',
    avatar: 'user-avatar',
    annotationColor: '#f59e0b',
    updatedAt: '2026-06-04T00:00:00.000Z',
  };
}

function annotation(overrides: Partial<Annotation> = {}): Annotation {
  return {
    id: 'annotation_1',
    anchor: {
      start: 10,
      end: 14,
      exact: '目标句子',
      prefix: '前文',
      suffix: '后文',
    },
    author: { kind: 'user', username: 'reader' },
    color: '#f4c95d',
    comments: [],
    createdAt: '2026-06-04T00:00:00.000Z',
    updatedAt: '2026-06-04T00:00:00.000Z',
    ...overrides,
  };
}

function comment(overrides: Partial<Comment> = {}): Comment {
  return {
    id: 'comment_1',
    author: { kind: 'user', username: 'reader' },
    content: 'comment memory',
    createdAt: '2026-06-04T00:10:00.000Z',
    ...overrides,
  };
}

type StoredReviewMessage = {
  author: 'ai' | 'user';
  kind?: unknown;
};

type StoredReviewSession = {
  messages: StoredReviewMessage[];
};

function storedReviewSessions(value: unknown): StoredReviewSession[] {
  if (!Array.isArray(value)) throw new Error('Expected stored review sessions');
  return value.map((session) => {
    if (!isRecord(session) || !Array.isArray(session.messages)) {
      throw new Error('Expected stored review session messages');
    }
    if (!session.messages.every(isStoredReviewMessage)) {
      throw new Error('Expected stored review message authors');
    }
    return { messages: session.messages };
  });
}

function isStoredReviewMessage(value: unknown): value is StoredReviewMessage {
  return isRecord(value) && (value.author === 'ai' || value.author === 'user');
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
