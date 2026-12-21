import { sql } from 'drizzle-orm';
import {
  blob,
  check,
  foreignKey,
  index,
  integer,
  primaryKey,
  real,
  sqliteTable,
  text,
  uniqueIndex,
  type AnySQLiteColumn,
} from 'drizzle-orm/sqlite-core';

export const userProfiles = sqliteTable('user_profiles', {
  id: text('id').primaryKey(),
  nickname: text('nickname').notNull(),
  username: text('username').notNull(),
  avatar: text('avatar').notNull(),
  annotationColor: text('annotation_color').notNull(),
  updatedAt: text('updated_at').notNull(),
});

// assistant_execution_mode stays in SQLite so released readers at level 4 can still open the
// database; drop it with the next reader-level bump.
export const appSettings = sqliteTable('app_settings', {
  id: text('id').primaryKey(),
  uiLanguage: text('ui_language').notNull().default('zh-CN'),
  themeId: text('theme_id'),
  soundEffectsEnabled: integer('sound_effects_enabled', { mode: 'boolean' })
    .notNull()
    .default(true),
  soundEffectsVolume: real('sound_effects_volume').notNull().default(0.7),
  appLockEnabled: integer('app_lock_enabled', { mode: 'boolean' }).notNull().default(false),
  appLockLocked: integer('app_lock_locked', { mode: 'boolean' }).notNull().default(false),
  appLockLockOnStartup: integer('app_lock_lock_on_startup', { mode: 'boolean' })
    .notNull()
    .default(false),
  appLockShortcut: text('app_lock_shortcut'),
  libraryPageSize: integer('library_page_size'),
  libraryContentSources: text('library_content_sources', { mode: 'json' }),
  defaultProviderId: text('default_provider_id'),
  readingAssistantProviderId: text('reading_assistant_provider_id'),
  reviewAssistantProviderId: text('review_assistant_provider_id'),
  bilingualTranslationProviderId: text('bilingual_translation_provider_id'),
  bilingualTranslationTargetLanguage: text('bilingual_translation_target_language'),
  bilingualTranslationStyle: text('bilingual_translation_style'),
  bilingualTranslationAiContextAware: integer('bilingual_translation_ai_context_aware', {
    mode: 'boolean',
  }),
  messageSendShortcut: text('message_send_shortcut').notNull().default('enter'),
  selectionActionShortcuts: text('selection_action_shortcuts', { mode: 'json' }),
  saveArticleImages: integer('save_article_images', { mode: 'boolean' }).notNull().default(false),
  readingMemoryRemoteConsent: integer('reading_memory_remote_consent', { mode: 'boolean' })
    .notNull()
    .default(false),
  telemetryEnabled: integer('telemetry_enabled', { mode: 'boolean' }).notNull().default(true),
  developerModeEnabled: integer('developer_mode_enabled', { mode: 'boolean' })
    .notNull()
    .default(false),
  logRetentionDays: integer('log_retention_days'),
  annotationMemoryBackfillVersion: text('annotation_memory_backfill_version'),
  onboardingCompletedAt: text('onboarding_completed_at'),
  lastSeenVersion: text('last_seen_version'),
  updatedAt: text('updated_at').notNull(),
});

export const telemetryState = sqliteTable('telemetry_state', {
  id: text('id').primaryKey(),
  installId: text('install_id').notNull(),
  lastHeartbeatDay: text('last_heartbeat_day'),
  updatedAt: text('updated_at').notNull(),
});

export const databaseMaintenanceState = sqliteTable('database_maintenance_state', {
  id: text('id').primaryKey(),
  lastVacuumAt: text('last_vacuum_at'),
  updatedAt: text('updated_at').notNull(),
});

export const assistantExecutionRuns = sqliteTable(
  'assistant_execution_runs',
  {
    id: text('id').primaryKey(),
    createdAt: text('created_at').notNull(),
    agentId: text('agent_id').notNull(),
    agentUsername: text('agent_username'),
    agentNickname: text('agent_nickname'),
    taskType: text('task_type').notNull(),
    requestedMode: text('requested_mode').notNull(),
    effectiveMode: text('effective_mode').notNull(),
    providerId: text('provider_id').notNull(),
    providerName: text('provider_name').notNull(),
    modelName: text('model_name').notNull(),
    status: text('status').notNull(),
    fallbackReason: text('fallback_reason'),
    inputTokens: integer('input_tokens'),
    outputTokens: integer('output_tokens'),
    reasoningTokens: integer('reasoning_tokens'),
    cachedInputTokens: integer('cached_input_tokens'),
    cacheWriteTokens: integer('cache_write_tokens'),
    totalTokens: integer('total_tokens'),
    estimatedCostMicros: integer('estimated_cost_micros'),
    currency: text('currency'),
    durationMs: integer('duration_ms'),
    stepCount: integer('step_count').notNull().default(0),
    traceJson: text('trace_json', { mode: 'json' }),
  },
  (table) => [
    index('assistant_execution_runs_created_at_idx').on(table.createdAt),
    index('assistant_execution_runs_agent_idx').on(table.agentId, table.createdAt),
    index('assistant_execution_runs_provider_model_idx').on(
      table.providerId,
      table.modelName,
      table.createdAt,
    ),
  ],
);

export const modelPriceRecords = sqliteTable(
  'model_price_records',
  {
    id: text('id').primaryKey(),
    providerId: text('provider_id').notNull(),
    modelId: text('model_id').notNull(),
    inputCostPerMillion: real('input_cost_per_million'),
    outputCostPerMillion: real('output_cost_per_million'),
    cacheReadCostPerMillion: real('cache_read_cost_per_million'),
    cacheWriteCostPerMillion: real('cache_write_cost_per_million'),
    currency: text('currency').notNull().default('USD'),
    source: text('source').notNull(),
    fetchedAt: text('fetched_at'),
    updatedAt: text('updated_at').notNull(),
  },
  (table) => [
    uniqueIndex('model_price_records_provider_model_idx').on(table.providerId, table.modelId),
    index('model_price_records_updated_at_idx').on(table.updatedAt),
  ],
);

export const providers = sqliteTable('providers', {
  id: text('id').primaryKey(),
  name: text('name').notNull(),
  type: text('type').notNull(),
  presetId: text('preset_id'),
  logo: text('logo'),
  baseUrl: text('base_url').notNull(),
  apiKey: text('api_key').notNull(),
  apiKeyRef: text('api_key_ref'),
  modelName: text('model_name').notNull(),
  modelNames: text('model_names', { mode: 'json' }),
  modelInputMode: text('model_input_mode'),
  reasoningEffort: text('reasoning_effort'),
  createdAt: text('created_at').notNull(),
  updatedAt: text('updated_at').notNull(),
});

export const secretDeletionTasks = sqliteTable('secret_deletion_tasks', {
  secretRef: text('secret_ref').primaryKey(),
  createdAt: text('created_at').notNull(),
});

export const articleSourceCleanupTasks = sqliteTable('article_source_cleanup_tasks', {
  articleId: text('article_id').primaryKey(),
  sourceType: text('source_type').notNull(),
  createdAt: text('created_at').notNull(),
});

export const agents = sqliteTable('agents', {
  id: text('id').primaryKey(),
  kind: text('kind').notNull(),
  presetId: text('preset_id'),
  enabled: integer('enabled', { mode: 'boolean' }).notNull().default(true),
  providerId: text('provider_id')
    .notNull()
    .references(() => providers.id, { onDelete: 'cascade' }),
  nickname: text('nickname').notNull(),
  username: text('username').notNull(),
  avatar: text('avatar').notNull(),
  annotationColor: text('annotation_color').notNull(),
  annotationDensity: text('annotation_density').notNull(),
  temperature: real('temperature').notNull(),
  soul: text('soul').notNull(),
  createdAt: text('created_at').notNull(),
  updatedAt: text('updated_at').notNull(),
});

export const articles = sqliteTable(
  'articles',
  {
    id: text('id').primaryKey(),
    url: text('url').notNull(),
    canonicalUrl: text('canonical_url').notNull(),
    sourceType: text('source_type').notNull().default('web'),
    title: text('title').notNull(),
    byline: text('byline'),
    excerpt: text('excerpt'),
    siteName: text('site_name'),
    siteIconUrl: text('site_icon_url'),
    themeColor: text('theme_color'),
    contentHash: text('content_hash').notNull(),
    ebookMetadata: text('ebook_metadata', { mode: 'json' }),
    pdfMetadata: text('pdf_metadata', { mode: 'json' }),
    textMetadata: text('text_metadata', { mode: 'json' }),
    readingProgress: text('reading_progress', { mode: 'json' }),
    readerChatState: text('reader_chat_state', { mode: 'json' }),
    createdAt: text('created_at').notNull(),
    updatedAt: text('updated_at').notNull(),
  },
  (table) => [
    index('articles_updated_at_idx').on(table.updatedAt),
    index('articles_canonical_url_idx').on(table.canonicalUrl),
    index('articles_library_catalog_idx').on(
      table.sourceType,
      table.createdAt,
      table.title,
      table.id,
    ),
  ],
);

// Content and inline cover images live apart so progress and metadata updates do not rewrite
// megabytes per save.
export const articleBodies = sqliteTable('article_bodies', {
  articleId: text('article_id')
    .primaryKey()
    .references(() => articles.id, { onDelete: 'cascade' }),
  leadImageUrl: text('lead_image_url'),
  contentHtml: text('content_html'),
  ebookChapters: text('ebook_chapters', { mode: 'json' }),
  ebookIndex: text('ebook_index', { mode: 'json' }),
  focusCoReadingPlan: text('focus_co_reading_plan', { mode: 'json' }),
});

export const annotations = sqliteTable(
  'annotations',
  {
    id: text('id').primaryKey(),
    articleId: text('article_id')
      .notNull()
      .references(() => articles.id, { onDelete: 'cascade' }),
    anchor: text('anchor', { mode: 'json' }).notNull(),
    author: text('author').notNull(),
    annotationType: text('annotation_type'),
    readingIntent: text('reading_intent'),
    moveType: text('move_type'),
    whyHere: text('why_here'),
    evidenceUsed: text('evidence_used', { mode: 'json' }),
    confidence: text('confidence'),
    shouldShow: integer('should_show', { mode: 'boolean' }),
    color: text('color').notNull(),
    agentId: text('agent_id'),
    agentUsername: text('agent_username'),
    agentNickname: text('agent_nickname'),
    agentAvatar: text('agent_avatar'),
    agentAnnotationColor: text('agent_annotation_color'),
    userId: text('user_id'),
    userUsername: text('user_username'),
    userNickname: text('user_nickname'),
    userAvatar: text('user_avatar'),
    userAnnotationColor: text('user_annotation_color'),
    distillationStatus: text('distillation_status'),
    distillationContent: text('distillation_content'),
    distillationPublishedAt: text('distillation_published_at'),
    distillationUpdatedAt: text('distillation_updated_at'),
    distillationRevision: text('distillation_revision').notNull().default('initial'),
    distillationReviewSessions: text('distillation_review_sessions', { mode: 'json' }),
    createdAt: text('created_at').notNull(),
    updatedAt: text('updated_at').notNull(),
  },
  (table) => [
    index('annotations_article_id_idx').on(table.articleId),
    index('annotations_distillation_library_idx').on(
      table.distillationStatus,
      table.distillationUpdatedAt,
      table.id,
    ),
    index('annotations_updated_at_idx').on(table.updatedAt),
  ],
);

export const comments = sqliteTable(
  'comments',
  {
    id: text('id').primaryKey(),
    annotationId: text('annotation_id')
      .notNull()
      .references(() => annotations.id, { onDelete: 'cascade' }),
    author: text('author').notNull(),
    content: text('content').notNull(),
    assetRevision: text('asset_revision').notNull().default('initial'),
    createdAt: text('created_at').notNull(),
    replyTo: text('reply_to'),
    agentId: text('agent_id'),
    agentUsername: text('agent_username'),
    agentNickname: text('agent_nickname'),
    agentAvatar: text('agent_avatar'),
    agentAnnotationColor: text('agent_annotation_color'),
    readingIntent: text('reading_intent'),
    reviewLabel: text('review_label'),
    assistantProgress: text('assistant_progress', { mode: 'json' }),
    userId: text('user_id'),
    userUsername: text('user_username'),
    userNickname: text('user_nickname'),
    userAvatar: text('user_avatar'),
    userAnnotationColor: text('user_annotation_color'),
    pending: integer('pending', { mode: 'boolean' }),
  },
  (table) => [
    index('comments_annotation_id_idx').on(table.annotationId),
    index('comments_created_at_idx').on(table.createdAt),
  ],
);

export const readingMemoryReviews = sqliteTable(
  'reading_memory_reviews',
  {
    id: text('id').primaryKey(),
    articleId: text('article_id')
      .notNull()
      .references(() => articles.id, { onDelete: 'cascade' }),
    annotationId: text('annotation_id').notNull(),
    assetType: text('asset_type', { enum: ['comment', 'distillation'] }).notNull(),
    assetId: text('asset_id').notNull(),
    assetVersion: text('asset_version').notNull(),
    judgmentSnapshot: text('judgment_snapshot').notNull(),
    judgmentDigest: text('judgment_digest').notNull(),
    previousReviewId: text('previous_review_id').references(
      (): AnySQLiteColumn => readingMemoryReviews.id,
      { onDelete: 'cascade' },
    ),
    decision: text('decision', { enum: ['still_agree', 'changed', 'need_evidence'] }).notNull(),
    answer: text('answer').notNull().default(''),
    createdAt: text('created_at').notNull(),
  },
  (table) => [
    uniqueIndex('reading_memory_reviews_root_idx')
      .on(table.assetType, table.assetId, table.assetVersion)
      .where(sql`${table.previousReviewId} IS NULL`),
    uniqueIndex('reading_memory_reviews_successor_idx')
      .on(table.previousReviewId)
      .where(sql`${table.previousReviewId} IS NOT NULL`),
    index('reading_memory_reviews_asset_idx').on(
      table.assetType,
      table.assetId,
      table.assetVersion,
      table.createdAt,
      table.id,
    ),
    index('reading_memory_reviews_annotation_idx').on(table.articleId, table.annotationId),
    index('reading_memory_reviews_history_idx').on(
      table.assetType,
      table.assetId,
      table.createdAt,
      table.id,
    ),
    check(
      'reading_memory_reviews_asset_type_check',
      sql`${table.assetType} IN ('comment', 'distillation')`,
    ),
    check(
      'reading_memory_reviews_decision_check',
      sql`${table.decision} IN ('still_agree', 'changed', 'need_evidence')`,
    ),
    check(
      'reading_memory_reviews_self_reference_check',
      sql`${table.previousReviewId} IS NULL OR ${table.previousReviewId} <> ${table.id}`,
    ),
    check(
      'reading_memory_reviews_distillation_identity_check',
      sql`${table.assetType} <> 'distillation' OR ${table.assetId} = ${table.annotationId}`,
    ),
  ],
);

export const readingMemoryEntries = sqliteTable(
  'reading_memory_entries',
  {
    id: text('id').primaryKey(),
    articleId: text('article_id')
      .notNull()
      .references(() => articles.id, { onDelete: 'cascade' }),
    kind: text('kind').notNull(),
    scope: text('scope').notNull(),
    visibility: text('visibility').notNull().default('default'),
    payloadVersion: integer('payload_version').notNull().default(1),
    chapterId: text('chapter_id'),
    segmentId: text('segment_id'),
    paragraphId: text('paragraph_id'),
    textStart: integer('text_start'),
    textEnd: integer('text_end'),
    agentId: text('agent_id'),
    readerId: text('reader_id'),
    sourceType: text('source_type').notNull(),
    sourceId: text('source_id'),
    sourceAnnotationId: text('source_annotation_id'),
    sourceCommentId: text('source_comment_id'),
    sourceTaskId: text('source_task_id'),
    sourceEntryIds: text('source_entry_ids', { mode: 'json' }).notNull(),
    supersedesEntryId: text('supersedes_entry_id').references(
      (): AnySQLiteColumn => readingMemoryEntries.id,
      { onDelete: 'set null' },
    ),
    anchor: text('anchor', { mode: 'json' }),
    payload: text('payload', { mode: 'json' }).notNull(),
    createdAt: text('created_at').notNull(),
    updatedAt: text('updated_at').notNull(),
    deletedAt: text('deleted_at'),
    deletionReason: text('deletion_reason'),
  },
  (table) => [
    index('reading_memory_article_idx').on(table.articleId, table.createdAt),
    index('reading_memory_location_idx').on(
      table.articleId,
      table.chapterId,
      table.segmentId,
      table.textStart,
    ),
    index('reading_memory_source_idx').on(table.articleId, table.sourceType, table.sourceId),
    index('reading_memory_annotation_source_idx').on(table.articleId, table.sourceAnnotationId),
    index('reading_memory_comment_source_idx').on(table.articleId, table.sourceCommentId),
    index('reading_memory_active_kind_idx').on(
      table.articleId,
      table.kind,
      table.scope,
      table.visibility,
      table.deletedAt,
    ),
  ],
);

export const readingMemoryProjections = sqliteTable(
  'reading_memory_projections',
  {
    id: text('id').primaryKey(),
    articleId: text('article_id')
      .notNull()
      .references(() => articles.id, { onDelete: 'cascade' }),
    viewType: text('view_type').notNull(),
    viewKey: text('view_key').notNull(),
    payload: text('payload', { mode: 'json' }).notNull(),
    sourceEntryIds: text('source_entry_ids', { mode: 'json' }).notNull(),
    updatedAt: text('updated_at').notNull(),
  },
  (table) => [
    index('reading_memory_projection_article_idx').on(table.articleId),
    uniqueIndex('reading_memory_projection_key_idx').on(
      table.articleId,
      table.viewType,
      table.viewKey,
    ),
  ],
);

export const readingMemoryProjectionJobs = sqliteTable(
  'reading_memory_projection_jobs',
  {
    targetType: text('target_type').$type<'annotation_thread'>().notNull(),
    targetId: text('target_id').notNull(),
    articleId: text('article_id')
      .notNull()
      .references(() => articles.id, { onDelete: 'cascade' }),
    sourceVersion: text('source_version').notNull(),
    operation: text('operation').$type<'upsert' | 'delete'>().notNull(),
    queuedAt: text('queued_at').notNull(),
    attemptCount: integer('attempt_count').notNull().default(0),
    availableAt: text('available_at').notNull().default(''),
    lastErrorAt: text('last_error_at'),
  },
  (table) => [
    primaryKey({
      name: 'reading_memory_projection_jobs_pk',
      columns: [table.targetType, table.targetId],
    }),
    check(
      'reading_memory_projection_jobs_target_type_check',
      sql`${table.targetType} = 'annotation_thread'`,
    ),
    check(
      'reading_memory_projection_jobs_operation_check',
      sql`${table.operation} IN ('upsert', 'delete')`,
    ),
    check(
      'reading_memory_projection_jobs_attempt_count_check',
      sql`${table.attemptCount} BETWEEN 0 AND 2147483647`,
    ),
    index('reading_memory_projection_jobs_queue_idx').on(
      table.queuedAt,
      table.targetType,
      table.targetId,
    ),
    index('reading_memory_projection_jobs_available_idx').on(
      table.availableAt,
      table.queuedAt,
      table.targetType,
      table.targetId,
    ),
  ],
);

export const readingMemoryEvidenceReceipts = sqliteTable(
  'reading_memory_evidence_receipts',
  {
    targetType: text('target_type').$type<'annotation_thread'>().notNull(),
    targetId: text('target_id').notNull(),
    articleId: text('article_id')
      .notNull()
      .references(() => articles.id, { onDelete: 'cascade' }),
    sourceVersion: text('source_version').notNull(),
    projectorVersion: text('projector_version').notNull(),
    projectedAt: text('projected_at').notNull(),
  },
  (table) => [
    primaryKey({
      name: 'reading_memory_evidence_receipts_pk',
      columns: [table.targetType, table.targetId],
    }),
    check(
      'reading_memory_evidence_receipts_target_type_check',
      sql`${table.targetType} = 'annotation_thread'`,
    ),
    index('reading_memory_evidence_receipts_article_idx').on(
      table.articleId,
      table.projectorVersion,
      table.targetId,
    ),
  ],
);

export const readingMemoryEvidenceEntries = sqliteTable(
  'reading_memory_evidence_entries',
  {
    id: text('id').primaryKey(),
    articleId: text('article_id')
      .notNull()
      .references(() => articles.id, { onDelete: 'cascade' }),
    targetType: text('target_type').$type<'annotation_thread'>().notNull(),
    targetId: text('target_id').notNull(),
    assetType: text('asset_type').$type<'annotation' | 'comment' | 'distillation'>().notNull(),
    sourceCommentId: text('source_comment_id'),
    sourceVersion: text('source_version').notNull(),
    projectorVersion: text('projector_version').notNull(),
    isJudgment: integer('is_judgment', { mode: 'boolean' }).notNull(),
    isUserAuthored: integer('is_user_authored', { mode: 'boolean' }).notNull(),
    searchText: text('search_text').notNull(),
    sourceCreatedAt: text('source_created_at').notNull(),
    sourceUpdatedAt: text('source_updated_at').notNull(),
  },
  (table) => [
    check(
      'reading_memory_evidence_entries_target_type_check',
      sql`${table.targetType} = 'annotation_thread'`,
    ),
    check(
      'reading_memory_evidence_entries_asset_type_check',
      sql`${table.assetType} IN ('annotation', 'comment', 'distillation')`,
    ),
    check('reading_memory_evidence_entries_is_judgment_check', sql`${table.isJudgment} IN (0, 1)`),
    check(
      'reading_memory_evidence_entries_is_user_authored_check',
      sql`${table.isUserAuthored} IN (0, 1)`,
    ),
    foreignKey({
      name: 'reading_memory_evidence_entries_receipt_fk',
      columns: [table.targetType, table.targetId],
      foreignColumns: [
        readingMemoryEvidenceReceipts.targetType,
        readingMemoryEvidenceReceipts.targetId,
      ],
    }).onDelete('cascade'),
    index('reading_memory_evidence_entries_target_idx').on(table.targetType, table.targetId),
    index('reading_memory_evidence_entries_article_idx').on(
      table.articleId,
      table.projectorVersion,
      table.assetType,
      table.sourceUpdatedAt,
      table.id,
    ),
  ],
);

export const readingMemoryEvidenceVectors = sqliteTable(
  'reading_memory_evidence_vectors',
  {
    evidenceId: text('evidence_id')
      .notNull()
      .references(() => readingMemoryEvidenceEntries.id, { onDelete: 'cascade' }),
    modelVersion: text('model_version').notNull(),
    sourceVersion: text('source_version').notNull(),
    projectorVersion: text('projector_version').notNull(),
    dimension: integer('dimension').notNull(),
    vector: blob('vector', { mode: 'buffer' }).notNull(),
  },
  (table) => [
    primaryKey({
      name: 'reading_memory_evidence_vectors_pk',
      columns: [table.evidenceId, table.modelVersion],
    }),
    check(
      'reading_memory_evidence_vectors_dimension_check',
      sql`typeof(${table.dimension}) = 'integer' AND ${table.dimension} BETWEEN 1 AND 2147483647`,
    ),
    check(
      'reading_memory_evidence_vectors_shape_check',
      sql`typeof(${table.vector}) = 'blob' AND length(${table.vector}) = ${table.dimension} * 4`,
    ),
    index('reading_memory_evidence_vectors_model_idx').on(table.modelVersion, table.evidenceId),
  ],
);

export const readingMemorySemanticState = sqliteTable(
  'reading_memory_semantic_state',
  {
    id: integer('id').primaryKey(),
    activeModelVersion: text('active_model_version').notNull(),
  },
  (table) => [check('reading_memory_semantic_state_singleton_check', sql`${table.id} = 1`)],
);

export const articleTranslations = sqliteTable(
  'article_translations',
  {
    id: text('id').primaryKey(),
    articleId: text('article_id')
      .notNull()
      .references(() => articles.id, { onDelete: 'cascade' }),
    sourceId: text('source_id').notNull(),
    sourceContentHash: text('source_content_hash').notNull(),
    targetLanguage: text('target_language').notNull(),
    promptVersion: integer('prompt_version').notNull(),
    providerId: text('provider_id'),
    providerName: text('provider_name'),
    modelName: text('model_name'),
    status: text('status').notNull(),
    error: text('error'),
    createdAt: text('created_at').notNull(),
    updatedAt: text('updated_at').notNull(),
  },
  (table) => [
    index('article_translations_article_idx').on(table.articleId, table.updatedAt),
    uniqueIndex('article_translations_current_idx').on(
      table.articleId,
      table.sourceId,
      table.sourceContentHash,
      table.targetLanguage,
      table.promptVersion,
    ),
  ],
);

export const articleTranslationSegments = sqliteTable(
  'article_translation_segments',
  {
    id: text('id').primaryKey(),
    translationId: text('translation_id')
      .notNull()
      .references(() => articleTranslations.id, { onDelete: 'cascade' }),
    sourceBlockId: text('source_block_id').notNull(),
    sourceTextHash: text('source_text_hash').notNull(),
    sourceText: text('source_text').notNull(),
    translatedText: text('translated_text'),
    status: text('status').notNull(),
    error: text('error'),
    order: integer('order_index').notNull(),
    createdAt: text('created_at').notNull(),
    updatedAt: text('updated_at').notNull(),
  },
  (table) => [
    index('article_translation_segments_translation_idx').on(table.translationId, table.order),
    uniqueIndex('article_translation_segments_block_idx').on(
      table.translationId,
      table.sourceBlockId,
    ),
  ],
);

export const collections = sqliteTable(
  'collections',
  {
    id: text('id').primaryKey(),
    name: text('name').notNull(),
    desc: text('desc'),
    createdAt: text('created_at').notNull(),
    updatedAt: text('updated_at').notNull(),
  },
  (table) => [index('collections_updated_at_idx').on(table.updatedAt)],
);

export const collectionMembers = sqliteTable(
  'collection_members',
  {
    collectionId: text('collection_id')
      .notNull()
      .references(() => collections.id, { onDelete: 'cascade' }),
    memberKind: text('member_kind').notNull(),
    memberId: text('member_id').notNull(),
    addedAt: text('added_at').notNull(),
  },
  (table) => [
    uniqueIndex('collection_members_unique_idx').on(
      table.collectionId,
      table.memberKind,
      table.memberId,
    ),
    index('collection_members_collection_idx').on(table.collectionId, table.addedAt),
    index('collection_members_member_idx').on(table.memberKind, table.memberId),
  ],
);

export const libraryPins = sqliteTable(
  'library_pins',
  {
    targetKind: text('target_kind').notNull(),
    targetId: text('target_id').notNull(),
    pinnedAt: text('pinned_at').notNull(),
  },
  (table) => [
    uniqueIndex('library_pins_unique_idx').on(table.targetKind, table.targetId),
    index('library_pins_pinned_at_idx').on(table.pinnedAt),
  ],
);

export const wereadAccounts = sqliteTable('weread_accounts', {
  id: text('id').primaryKey(),
  apiKeyRef: text('api_key_ref'),
  openMethod: text('open_method').notNull().default('deeplink'),
  syncMode: text('sync_mode').notNull().default('manual'),
  skillVersion: text('skill_version').notNull(),
  status: text('status').notNull().default('idle'),
  message: text('message'),
  lastSyncAt: text('last_sync_at'),
  lastTestAt: text('last_test_at'),
  updatedAt: text('updated_at').notNull(),
});

export const wereadBooks = sqliteTable(
  'weread_books',
  {
    bookId: text('book_id').primaryKey(),
    title: text('title').notNull(),
    author: text('author'),
    cover: text('cover'),
    intro: text('intro'),
    reviewCount: integer('review_count').notNull().default(0),
    noteCount: integer('note_count').notNull().default(0),
    bookmarkCount: integer('bookmark_count').notNull().default(0),
    readingProgress: integer('reading_progress').notNull().default(0),
    markedStatus: integer('marked_status'),
    sort: integer('sort'),
    currentChapterUid: integer('current_chapter_uid'),
    currentChapterOffset: integer('current_chapter_offset'),
    readingTime: integer('reading_time'),
    recordReadingTime: integer('record_reading_time'),
    lastReadAt: integer('last_read_at'),
    syncedAt: text('synced_at'),
    updatedAt: text('updated_at').notNull(),
  },
  (table) => [
    index('weread_books_updated_at_idx').on(table.updatedAt),
    index('weread_books_sort_idx').on(table.sort),
  ],
);

export const wereadChapters = sqliteTable(
  'weread_chapters',
  {
    bookId: text('book_id').notNull(),
    chapterUid: integer('chapter_uid').notNull(),
    chapterIdx: integer('chapter_idx').notNull().default(0),
    title: text('title').notNull(),
    level: integer('level').notNull().default(1),
    wordCount: integer('word_count'),
  },
  (table) => [
    index('weread_chapters_book_idx').on(table.bookId, table.chapterIdx),
    index('weread_chapters_uid_idx').on(table.bookId, table.chapterUid),
  ],
);

export const wereadHighlights = sqliteTable(
  'weread_highlights',
  {
    bookmarkId: text('bookmark_id').primaryKey(),
    bookId: text('book_id').notNull(),
    chapterUid: integer('chapter_uid').notNull(),
    chapterIdx: integer('chapter_idx'),
    range: text('range'),
    markText: text('mark_text').notNull(),
    colorStyle: integer('color_style'),
    createTime: integer('create_time').notNull().default(0),
  },
  (table) => [index('weread_highlights_book_idx').on(table.bookId, table.chapterUid)],
);

export const wereadThoughts = sqliteTable(
  'weread_thoughts',
  {
    reviewId: text('review_id').primaryKey(),
    bookId: text('book_id').notNull(),
    userVid: integer('user_vid'),
    author: text('author', { mode: 'json' }),
    chapterUid: integer('chapter_uid'),
    chapterIdx: integer('chapter_idx'),
    chapterName: text('chapter_name'),
    range: text('range'),
    abstract: text('abstract'),
    content: text('content').notNull(),
    createTime: integer('create_time').notNull().default(0),
  },
  (table) => [index('weread_thoughts_book_idx').on(table.bookId, table.chapterUid)],
);

export const wereadReadingStats = sqliteTable(
  'weread_reading_stats',
  {
    id: text('id').primaryKey(),
    mode: text('mode').notNull(),
    periodStart: integer('period_start').notNull(),
    sourceBaseTime: integer('source_base_time'),
    payload: text('payload', { mode: 'json' }).notNull(),
    fetchedAt: text('fetched_at').notNull(),
    updatedAt: text('updated_at').notNull(),
  },
  (table) => [
    index('weread_reading_stats_period_idx').on(table.mode, table.periodStart),
    index('weread_reading_stats_fetched_at_idx').on(table.fetchedAt),
  ],
);

export const chatgptOAuthAccounts = sqliteTable('chatgpt_oauth_accounts', {
  id: text('id').primaryKey(),
  hostId: text('host_id').notNull(),
  clientId: text('client_id'),
  credentialRef: text('credential_ref'),
  accountEmail: text('account_email'),
  accountName: text('account_name'),
  accountSubject: text('account_subject'),
  modelCapabilitiesJson: text('model_capabilities_json'),
  status: text('status').notNull().default('disconnected'),
  updatedAt: text('updated_at').notNull(),
});

export const feedSubscriptions = sqliteTable(
  'feed_subscriptions',
  {
    id: text('id').primaryKey(),
    feedUrl: text('feed_url').notNull(),
    siteUrl: text('site_url'),
    title: text('title').notNull(),
    folder: text('folder'),
    description: text('description'),
    iconUrl: text('icon_url'),
    etag: text('etag'),
    lastModified: text('last_modified'),
    pollIntervalMinutes: integer('poll_interval_minutes').notNull().default(30),
    enabled: integer('enabled', { mode: 'boolean' }).notNull().default(true),
    lastFetchedAt: text('last_fetched_at'),
    lastError: text('last_error'),
    createdAt: text('created_at').notNull(),
    updatedAt: text('updated_at').notNull(),
  },
  (table) => [
    uniqueIndex('feed_subscriptions_feed_url_uidx').on(table.feedUrl),
    index('feed_subscriptions_folder_idx').on(table.folder),
    index('feed_subscriptions_enabled_idx').on(table.enabled, table.updatedAt),
  ],
);

export const feedEntries = sqliteTable(
  'feed_entries',
  {
    id: text('id').primaryKey(),
    subscriptionId: text('subscription_id')
      .notNull()
      .references(() => feedSubscriptions.id, { onDelete: 'cascade' }),
    entryKey: text('entry_key').notNull(),
    url: text('url'),
    title: text('title').notNull(),
    author: text('author'),
    summary: text('summary'),
    contentHtml: text('content_html'),
    publishedAt: text('published_at'),
    status: text('status').notNull().default('unread'),
    savedArticleId: text('saved_article_id').references(() => articles.id, {
      onDelete: 'set null',
    }),
    createdAt: text('created_at').notNull(),
    updatedAt: text('updated_at').notNull(),
  },
  (table) => [
    uniqueIndex('feed_entries_sub_key_uidx').on(table.subscriptionId, table.entryKey),
    index('feed_entries_status_published_idx').on(table.status, table.publishedAt),
    index('feed_entries_sub_status_idx').on(table.subscriptionId, table.status, table.publishedAt),
    index('feed_entries_saved_article_idx').on(table.savedArticleId),
  ],
);
