import { and, count, eq, gte, isNotNull, or, sql } from 'drizzle-orm';
import type {
  ArticleStatsRecord,
  ReadingActivityDay,
  ReadingStatsPeriod,
  ReadingStatsSnapshot,
} from '@yomitomo/shared';
import * as schema from '../db/schema';
import type { StoreDatabase, StoreReadProfileEntry } from '../store/store-db';
import { measureStoreRead } from '../store/store-read-profile';
import { rowToArticleSummary } from '../store/store-normalizers';
import {
  aiDistillationReviewMessageDates,
  readArticleActivityDates,
  readArticleSummaryCounts,
} from './article-summary-counts';
import { readArticleSummaryRowsForStore } from './article-summary-queries';

const DEFAULT_ACTIVITY_DAYS = 70;
const DAY_MS = 24 * 60 * 60 * 1000;

export function readArticleStatsSummaryRows(
  database: StoreDatabase,
  profile?: StoreReadProfileEntry[],
): ArticleStatsRecord[] {
  const rows = readArticleSummaryRowsForStore(database, profile);
  const articleCounts = measureStoreRead(profile, 'read_article_stats_summary_counts', () =>
    readArticleSummaryCounts(database, profile),
  );
  const activityDates = readArticleActivityDates(database, profile);
  return rows.map((row) =>
    Object.assign(rowToArticleSummary(row, articleCounts.get(row.id)), {
      activityDates: activityDates.get(row.id) || {
        annotations: [],
        thoughts: [],
        discussionComments: [],
        aiComments: [],
        distillations: [],
      },
    }),
  );
}

export function readReadingStatsSnapshot(
  database: StoreDatabase,
  options: {
    days?: number;
    now?: Date;
    profile?: StoreReadProfileEntry[];
  } = {},
): ReadingStatsSnapshot {
  const days = options.days ?? DEFAULT_ACTIVITY_DAYS;
  const now = options.now ?? new Date();
  const profile = options.profile;

  const todayStart = startOfDay(now);
  const weekStart = startOfWeek(now);
  const activityStart = startOfDay(now);
  activityStart.setDate(activityStart.getDate() - days + 1);
  const windowStart = activityStart <= weekStart ? activityStart : weekStart;
  // Buffer by 24h so SQLite string comparison never drops non-UTC offsets or shorter ISO precision.
  const windowLowerBoundIso = new Date(windowStart.getTime() - DAY_MS).toISOString();

  const activityDays = Array.from({ length: days }, (_, index) => {
    const date = new Date(activityStart);
    date.setDate(activityStart.getDate() + index);
    return emptyActivityDay(date);
  });
  const byDate = new Map(activityDays.map((day) => [day.date, day]));

  const articleTotals = measureStoreRead(profile, 'read_stats_article_totals', () =>
    database
      .select({
        articleCount: count(),
        minCreatedAt: sql<string | null>`min(${schema.articles.createdAt})`,
        minUpdatedAt: sql<string | null>`min(${schema.articles.updatedAt})`,
      })
      .from(schema.articles)
      .get(),
  );

  const annotationTotals = measureStoreRead(profile, 'read_stats_annotation_totals', () =>
    database
      .select({
        annotationCount: count(),
        distillationCount: sql<number>`coalesce(sum(case when ${schema.annotations.distillationStatus} = ${'published'} then 1 else 0 end), 0)`,
        reviewSessionCount: sql<number>`coalesce(sum(case when ${schema.annotations.distillationReviewSessions} is not null then 1 else 0 end), 0)`,
      })
      .from(schema.annotations)
      .get(),
  );

  const commentTotals = measureStoreRead(profile, 'read_stats_comment_totals', () =>
    database
      .select({
        thoughtCount: sql<number>`coalesce(sum(case when ${schema.comments.replyTo} is null then 1 else 0 end), 0)`,
        discussionCommentCount: sql<number>`count(*) - count(distinct case when ${schema.comments.author} = ${schema.annotations.author} and ${schema.comments.createdAt} = ${schema.annotations.createdAt} then ${schema.annotations.id} end)`,
        aiCommentCount: sql<number>`coalesce(sum(case when ${schema.comments.author} = ${'ai'} then 1 else 0 end), 0)`,
      })
      .from(schema.comments)
      .innerJoin(schema.annotations, eq(schema.comments.annotationId, schema.annotations.id))
      .get(),
  );

  const today = emptyPeriod();
  const week = emptyPeriod();
  const total: ReadingStatsPeriod = {
    articles: articleTotals?.articleCount || 0,
    annotations: annotationTotals?.annotationCount || 0,
    thoughts: commentTotals?.thoughtCount || 0,
    comments: commentTotals?.discussionCommentCount || 0,
    aiComments: commentTotals?.aiCommentCount || 0,
    distillations: annotationTotals?.distillationCount || 0,
  };

  const recordMetric = (
    value: string,
    field: keyof ReadingStatsPeriod,
    countsTowardScore: boolean,
  ) => {
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return;
    if (date >= todayStart) today[field] += 1;
    if (date >= weekStart) week[field] += 1;
    if (date >= activityStart) {
      const day = byDate.get(localDateKey(date));
      if (day) {
        day[field] += 1;
        if (countsTowardScore) day.score += 1;
      }
    }
  };

  const recentArticles = measureStoreRead(profile, 'read_stats_recent_articles', () =>
    database
      .select({ updatedAt: schema.articles.updatedAt })
      .from(schema.articles)
      .where(gte(schema.articles.updatedAt, windowLowerBoundIso))
      .all(),
  );
  for (const row of recentArticles) {
    recordMetric(row.updatedAt, 'articles', true);
  }

  const distillationActivityDateSql = sql<string>`coalesce(nullif(${schema.annotations.distillationPublishedAt}, ''), nullif(${schema.annotations.distillationUpdatedAt}, ''), nullif(${schema.annotations.updatedAt}, ''), ${schema.annotations.createdAt})`;
  const recentAnnotations = measureStoreRead(profile, 'read_stats_recent_annotations', () =>
    database
      .select({
        createdAt: schema.annotations.createdAt,
        updatedAt: schema.annotations.updatedAt,
        distillationStatus: schema.annotations.distillationStatus,
        distillationPublishedAt: schema.annotations.distillationPublishedAt,
        distillationUpdatedAt: schema.annotations.distillationUpdatedAt,
      })
      .from(schema.annotations)
      .where(
        or(
          gte(schema.annotations.createdAt, windowLowerBoundIso),
          and(
            eq(schema.annotations.distillationStatus, 'published'),
            gte(distillationActivityDateSql, windowLowerBoundIso),
          ),
        ),
      )
      .all(),
  );
  for (const row of recentAnnotations) {
    recordMetric(row.createdAt, 'annotations', true);
    if (row.distillationStatus === 'published') {
      const distillationDate =
        row.distillationPublishedAt || row.distillationUpdatedAt || row.updatedAt || row.createdAt;
      recordMetric(distillationDate, 'distillations', true);
    }
  }

  const recentComments = measureStoreRead(profile, 'read_stats_recent_comments', () =>
    database
      .select({
        annotationId: schema.comments.annotationId,
        author: schema.comments.author,
        createdAt: schema.comments.createdAt,
        replyTo: schema.comments.replyTo,
        annotationAuthor: schema.annotations.author,
        annotationCreatedAt: schema.annotations.createdAt,
      })
      .from(schema.comments)
      .innerJoin(schema.annotations, eq(schema.comments.annotationId, schema.annotations.id))
      .where(gte(schema.comments.createdAt, windowLowerBoundIso))
      .all(),
  );
  const annotationsWithPrimaryComment = new Set<string>();
  for (const row of recentComments) {
    if (!row.replyTo) recordMetric(row.createdAt, 'thoughts', false);
    if (row.author === 'ai') recordMetric(row.createdAt, 'aiComments', false);
    const isPrimaryComment =
      row.author === row.annotationAuthor && row.createdAt === row.annotationCreatedAt;
    if (isPrimaryComment && !annotationsWithPrimaryComment.has(row.annotationId)) {
      annotationsWithPrimaryComment.add(row.annotationId);
      continue;
    }
    recordMetric(row.createdAt, 'comments', true);
  }

  if ((annotationTotals?.reviewSessionCount || 0) > 0) {
    const reviewSessionRows = measureStoreRead(profile, 'read_stats_review_sessions', () =>
      database
        .select({ reviewSessions: schema.annotations.distillationReviewSessions })
        .from(schema.annotations)
        .where(isNotNull(schema.annotations.distillationReviewSessions))
        .all(),
    );
    for (const row of reviewSessionRows) {
      const dates = aiDistillationReviewMessageDates(row.reviewSessions);
      total.aiComments += dates.length;
      for (const value of dates) {
        recordMetric(value, 'aiComments', false);
      }
    }
  }

  const maxScore = activityDays.reduce((max, day) => Math.max(max, day.score), 0);
  for (const day of activityDays) {
    day.level = activityLevel(day.score, maxScore);
  }

  const activityStartDate =
    earliestLocalDateKey(articleTotals?.minCreatedAt, articleTotals?.minUpdatedAt) ||
    activityDays.at(-1)?.date ||
    localDateKey(now);

  return {
    stats: { today, week, total },
    activityDays,
    activityStartDate,
  };
}

function emptyPeriod(): ReadingStatsPeriod {
  return {
    articles: 0,
    annotations: 0,
    thoughts: 0,
    comments: 0,
    aiComments: 0,
    distillations: 0,
  };
}

function emptyActivityDay(date: Date): ReadingActivityDay {
  return {
    date: localDateKey(date),
    label: `${date.getMonth() + 1}/${date.getDate()}`,
    articles: 0,
    annotations: 0,
    thoughts: 0,
    comments: 0,
    aiComments: 0,
    distillations: 0,
    score: 0,
    level: 0,
  };
}

function startOfDay(date: Date) {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate());
}

function startOfWeek(date: Date) {
  const start = startOfDay(date);
  const day = start.getDay() || 7;
  start.setDate(start.getDate() - day + 1);
  return start;
}

function earliestLocalDateKey(...values: Array<string | null | undefined>) {
  let first = '';
  for (const value of values) {
    const key = localDateKey(value);
    if (key && (!first || key < first)) first = key;
  }
  return first;
}

function localDateKey(value: string | Date | null | undefined) {
  if (!value) return '';
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${date.getFullYear()}-${month}-${day}`;
}

function activityLevel(score: number, maxScore: number) {
  if (score === 0 || maxScore === 0) return 0;
  return Math.min(4, Math.max(1, Math.ceil((score / maxScore) * 4)));
}
