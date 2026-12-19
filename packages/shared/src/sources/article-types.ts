import type { AgentAnnotationDensity } from '../agents/agent-types';
import type { PdfTextAnchor, TextAnchor } from '../anchor-types';
import type { Annotation, AssistantRuntimeProgressSummary } from '../annotation-types';
import type { EbookRecord, EbookSummaryRecord } from './ebook-types';
import type { PdfRecord } from './pdf-types';
import type { ReadingMemory } from '../reading-memory/reading-memory-types';

export const ARTICLE_SOURCE_TYPES = ['web', 'ebook', 'pdf', 'text'] as const;

export type ArticleSourceType = (typeof ARTICLE_SOURCE_TYPES)[number];

export function normalizeArticleSourceType(value: unknown): ArticleSourceType {
  return ARTICLE_SOURCE_TYPES.find((sourceType) => sourceType === value) ?? 'web';
}

export type TextSourceFormat = 'plain' | 'markdown';

export type TextSourceMetadata = {
  format: TextSourceFormat;
};

type ArticleReadingProgressBase = {
  updatedAt: string;
};

export type ArticleReadingProgress =
  | (ArticleReadingProgressBase & {
      kind: 'scroll';
      progress: number;
    })
  | (ArticleReadingProgressBase & {
      kind: 'page';
      pageIndex: number;
      pageCount: number;
    })
  | (ArticleReadingProgressBase & {
      kind: 'chapter';
      chapterIndex: number;
      chapterProgress: number;
      bookProgress: number;
    });

export type ArticleReadingProgressPatch = {
  articleId: string;
  readingProgress: ArticleReadingProgress;
  updatedAt: string;
};

export type ReaderQuestionContext = {
  sourceType: ArticleSourceType;
  quote: string;
  title?: string;
  locationLabel?: string;
  anchor?: TextAnchor | PdfTextAnchor;
  nearbyText?: string;
};

export type ReaderChatMessage = {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  assistantId?: string;
  assistantProgress?: AssistantRuntimeProgressSummary;
  context?: ReaderQuestionContext;
  createdAt: string;
};

export type ReaderChatSession = {
  id: string;
  articleId: string;
  title?: string;
  createdAt: string;
  updatedAt: string;
  messages: ReaderChatMessage[];
};

export type ReaderChatState = {
  articleId: string;
  activeSessionId: string;
  selectedAssistantId?: string;
  sessions: ReaderChatSession[];
  createdAt: string;
  updatedAt: string;
};

export type ArticleReaderChatStatePatch = {
  type: 'article-reader-chat-state';
  articleId: string;
  readerChatState?: ReaderChatState;
  updatedAt: string;
};

export type ArticleUpsertPatch = {
  type: 'article-upsert';
  article: ArticleSummaryRecord;
};

export type ArticleDeletePatch = {
  articleId: string;
};

export type ArticleStorePatch =
  | ArticleUpsertPatch
  | (ArticleReadingProgressPatch & { type: 'article-reading-progress' })
  | ArticleReaderChatStatePatch
  | (ArticleDeletePatch & { type: 'article-delete' });

export type ArticleTranslationStatus = 'idle' | 'translating' | 'ready' | 'failed';

export type ArticleTranslationSegment = {
  id: string;
  translationId: string;
  sourceBlockId: string;
  sourceTextHash: string;
  sourceText: string;
  translatedText?: string;
  status: ArticleTranslationStatus;
  error?: string;
  order: number;
  createdAt: string;
  updatedAt: string;
};

export type ArticleTranslation = {
  id: string;
  articleId: string;
  sourceId: string;
  sourceContentHash: string;
  targetLanguage: string;
  promptVersion: number;
  providerId?: string;
  providerName?: string;
  modelName?: string;
  status: ArticleTranslationStatus;
  error?: string;
  segments: ArticleTranslationSegment[];
  createdAt: string;
  updatedAt: string;
};

export type ArticleTranslationUpdateEvent =
  | {
      type: 'snapshot';
      translation: ArticleTranslation;
    }
  | {
      type: 'segment';
      translationId: string;
      articleId: string;
      sourceId: string;
      targetLanguage: string;
      status: ArticleTranslationStatus;
      updatedAt: string;
      segment: ArticleTranslationSegment;
    };

export type ArticleTranslationSourceBlockInput = {
  id: string;
  text: string;
};

export type ArticleTranslationRequest = {
  articleId: string;
  sourceId?: string;
  sourceBlocks?: ArticleTranslationSourceBlockInput[];
  sourceBlockIds?: string[];
  targetLanguage?: string;
  force?: boolean;
};

export type ArticleTranslationDeleteRequest = {
  articleId: string;
  sourceId?: string;
  targetLanguage?: string;
};

export type ArticleCounts = {
  annotationCount: number;
  thoughtCount: number;
  discussionCommentCount: number;
  aiCommentCount: number;
  distillationCount: number;
};

type ArticleRecordBase = {
  id: string;
  url: string;
  canonicalUrl: string;
  title: string;
  byline?: string;
  excerpt?: string;
  siteName?: string;
  siteIconUrl?: string;
  leadImageUrl?: string;
  themeColor?: string;
  contentHtml?: string;
  contentHash: string;
  readingProgress?: ArticleReadingProgress;
  annotations: Annotation[];
  focusCoReadingPlan?: FocusCoReadingPlan;
  readerChatState?: ReaderChatState;
  createdAt: string;
  updatedAt: string;
};

type ArticleSourceRecord =
  | { sourceType: 'web'; ebook?: never; pdf?: never; text?: never }
  | { sourceType: 'ebook'; ebook: EbookRecord; pdf?: never; text?: never }
  | { sourceType: 'pdf'; ebook?: never; pdf: PdfRecord; text?: never }
  | { sourceType: 'text'; ebook?: never; pdf?: never; text: TextSourceMetadata };

export type ArticleRecord = ArticleRecordBase & ArticleSourceRecord;

type ArticleSummaryRecordBase = Omit<
  ArticleRecordBase,
  'annotations' | 'contentHtml' | 'focusCoReadingPlan' | 'readerChatState'
> & {
  counts: ArticleCounts;
};

type ArticleSummarySourceRecord =
  | { sourceType: 'web'; ebook?: never; pdf?: never; text?: never }
  | { sourceType: 'ebook'; ebook: EbookSummaryRecord; pdf?: never; text?: never }
  | { sourceType: 'pdf'; ebook?: never; pdf: PdfRecord; text?: never }
  | { sourceType: 'text'; ebook?: never; pdf?: never; text: TextSourceMetadata };

export type ArticleSummaryRecord = ArticleSummaryRecordBase & ArticleSummarySourceRecord;

export type ArticleActivityDates = {
  annotations: string[];
  thoughts: string[];
  discussionComments: string[];
  aiComments: string[];
  distillations: string[];
};

export type ArticleStatsRecord = ArticleSummaryRecord & { activityDates: ArticleActivityDates };

export type ReadingStatsPeriod = {
  articles: number;
  annotations: number;
  thoughts: number;
  comments: number;
  aiComments: number;
  distillations: number;
};

export type ReadingStats = {
  today: ReadingStatsPeriod;
  week: ReadingStatsPeriod;
  total: ReadingStatsPeriod;
};

export type ReadingActivityDay = ReadingStatsPeriod & {
  date: string;
  label: string;
  score: number;
  level: number;
};

export type ReadingStatsSnapshot = {
  stats: ReadingStats;
  activityDays: ReadingActivityDay[];
  activityStartDate: string;
};

export type FocusCoReadingMessage = {
  id: string;
  content: string;
  agentId?: string;
  agentUsername?: string;
  agentNickname?: string;
  agentIds?: string[];
  agentUsernames?: string[];
  agentNicknames?: string[];
  createdAt: string;
};

export type FocusCoReadingSectionPlan = {
  sectionId: string;
  sectionTitle: string;
  sectionStart: number;
  sectionEnd: number;
  summary?: string;
  tag?: string;
  targetDensity?: AgentAnnotationDensity;
  needsFurtherPlanning?: boolean;
  agentIds: string[];
  messages: FocusCoReadingMessage[];
};

export type FocusCoReadingPlan = {
  id: string;
  articleId: string;
  selectedAgentIds: string[];
  sections: FocusCoReadingSectionPlan[];
  readingMemory?: ReadingMemory;
  createdAt: string;
  updatedAt: string;
};
