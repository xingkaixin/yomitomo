import { recordField, stringField } from '@yomitomo/shared';

export type DatabaseMigration = {
  id: string;
  sql: string;
  apply?: (database: DataMigrationDatabase) => void;
  minReaderLevel?: number;
};

export const migrations: DatabaseMigration[] = [
  {
    id: '0001_initial',
    sql: `
CREATE TABLE IF NOT EXISTS user_profiles (
  id TEXT PRIMARY KEY NOT NULL,
  nickname TEXT NOT NULL,
  username TEXT NOT NULL,
  avatar TEXT NOT NULL,
  annotation_color TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS providers (
  id TEXT PRIMARY KEY NOT NULL,
  name TEXT NOT NULL,
  type TEXT NOT NULL,
  base_url TEXT NOT NULL,
  api_key TEXT NOT NULL,
  model_name TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS agents (
  id TEXT PRIMARY KEY NOT NULL,
  provider_id TEXT NOT NULL REFERENCES providers(id) ON DELETE cascade,
  nickname TEXT NOT NULL,
  username TEXT NOT NULL,
  avatar TEXT NOT NULL,
  annotation_color TEXT NOT NULL,
  soul TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS articles (
  id TEXT PRIMARY KEY NOT NULL,
  url TEXT NOT NULL,
  canonical_url TEXT NOT NULL,
  title TEXT NOT NULL,
  byline TEXT,
  excerpt TEXT,
  content_hash TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS annotations (
  id TEXT PRIMARY KEY NOT NULL,
  article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE cascade,
  anchor TEXT NOT NULL,
  author TEXT NOT NULL,
  color TEXT NOT NULL,
  agent_id TEXT,
  agent_username TEXT,
  agent_nickname TEXT,
  agent_avatar TEXT,
  agent_annotation_color TEXT,
  user_id TEXT,
  user_username TEXT,
  user_nickname TEXT,
  user_avatar TEXT,
  user_annotation_color TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS comments (
  id TEXT PRIMARY KEY NOT NULL,
  annotation_id TEXT NOT NULL REFERENCES annotations(id) ON DELETE cascade,
  author TEXT NOT NULL,
  content TEXT NOT NULL,
  created_at TEXT NOT NULL,
  reply_to TEXT,
  agent_id TEXT,
  agent_username TEXT,
  agent_nickname TEXT,
  agent_avatar TEXT,
  agent_annotation_color TEXT,
  user_id TEXT,
  user_username TEXT,
  user_nickname TEXT,
  user_avatar TEXT,
  user_annotation_color TEXT,
  pending INTEGER
);

CREATE INDEX IF NOT EXISTS articles_updated_at_idx ON articles(updated_at);
CREATE INDEX IF NOT EXISTS articles_canonical_url_idx ON articles(canonical_url);
CREATE INDEX IF NOT EXISTS annotations_article_id_idx ON annotations(article_id);
CREATE INDEX IF NOT EXISTS annotations_updated_at_idx ON annotations(updated_at);
CREATE INDEX IF NOT EXISTS comments_annotation_id_idx ON comments(annotation_id);
CREATE INDEX IF NOT EXISTS comments_created_at_idx ON comments(created_at);
`,
  },
  {
    id: '0002_annotation_type_density',
    sql: `
ALTER TABLE agents ADD COLUMN annotation_density TEXT NOT NULL DEFAULT 'medium';
ALTER TABLE annotations ADD COLUMN annotation_type TEXT;
`,
  },
  {
    id: '0003_agent_temperature',
    sql: `
ALTER TABLE agents ADD COLUMN temperature REAL NOT NULL DEFAULT 0.5;
`,
  },
  {
    id: '0004_article_content_html',
    sql: `
ALTER TABLE articles ADD COLUMN content_html TEXT;
`,
  },
  {
    id: '0005_settings_reading_card',
    sql: `
CREATE TABLE IF NOT EXISTS app_settings (
  id TEXT PRIMARY KEY NOT NULL,
  default_provider_id TEXT,
  updated_at TEXT NOT NULL
);

INSERT OR IGNORE INTO app_settings (id, default_provider_id, updated_at)
VALUES ('default', NULL, datetime('now'));

ALTER TABLE articles ADD COLUMN reading_card_id TEXT;
ALTER TABLE articles ADD COLUMN reading_card_markdown TEXT;
ALTER TABLE articles ADD COLUMN reading_card_sections TEXT;
ALTER TABLE articles ADD COLUMN reading_card_provider_id TEXT;
ALTER TABLE articles ADD COLUMN reading_card_provider_name TEXT;
ALTER TABLE articles ADD COLUMN reading_card_model_name TEXT;
ALTER TABLE articles ADD COLUMN reading_card_created_at TEXT;
ALTER TABLE articles ADD COLUMN reading_card_updated_at TEXT;
`,
  },
  {
    id: '0006_agent_kind',
    sql: `
ALTER TABLE agents ADD COLUMN kind TEXT NOT NULL DEFAULT 'annotation';
`,
  },
  {
    id: '0007_reading_card_review',
    sql: `
ALTER TABLE articles ADD COLUMN reading_card_review_id TEXT;
ALTER TABLE articles ADD COLUMN reading_card_review_results TEXT;
ALTER TABLE articles ADD COLUMN reading_card_review_created_at TEXT;
ALTER TABLE articles ADD COLUMN reading_card_review_updated_at TEXT;
`,
  },
  {
    id: '0008_reading_deliberation',
    sql: `
ALTER TABLE articles ADD COLUMN reading_deliberation_id TEXT;
ALTER TABLE articles ADD COLUMN reading_deliberation_markdown TEXT;
ALTER TABLE articles ADD COLUMN reading_deliberation_sections TEXT;
ALTER TABLE articles ADD COLUMN reading_deliberation_provider_id TEXT;
ALTER TABLE articles ADD COLUMN reading_deliberation_provider_name TEXT;
ALTER TABLE articles ADD COLUMN reading_deliberation_model_name TEXT;
ALTER TABLE articles ADD COLUMN reading_deliberation_created_at TEXT;
ALTER TABLE articles ADD COLUMN reading_deliberation_updated_at TEXT;
`,
  },
  {
    id: '0009_provider_presets_reasoning',
    sql: `
ALTER TABLE providers ADD COLUMN preset_id TEXT;
ALTER TABLE providers ADD COLUMN logo TEXT;
ALTER TABLE providers ADD COLUMN reasoning_effort TEXT;
UPDATE providers SET type = 'openai-chat' WHERE type = 'openai';
`,
  },
  {
    id: '0010_provider_model_names',
    sql: `
ALTER TABLE providers ADD COLUMN model_names TEXT;
`,
  },
  {
    id: '0011_provider_model_input_mode',
    sql: `
ALTER TABLE providers ADD COLUMN model_input_mode TEXT NOT NULL DEFAULT 'list';
`,
  },
  {
    id: '0012_reading_intent',
    sql: `
ALTER TABLE annotations ADD COLUMN reading_intent TEXT;
ALTER TABLE comments ADD COLUMN reading_intent TEXT;
`,
  },
  {
    id: '0013_question_status',
    sql: `
ALTER TABLE annotations ADD COLUMN question_status TEXT;
ALTER TABLE comments ADD COLUMN question_status TEXT;
`,
  },
  {
    id: '0014_article_cover_metadata',
    sql: `
ALTER TABLE articles ADD COLUMN site_name TEXT;
ALTER TABLE articles ADD COLUMN site_icon_url TEXT;
ALTER TABLE articles ADD COLUMN lead_image_url TEXT;
ALTER TABLE articles ADD COLUMN theme_color TEXT;
`,
  },
  {
    id: '0015_save_article_images',
    sql: `
ALTER TABLE app_settings ADD COLUMN save_article_images INTEGER NOT NULL DEFAULT 0;
`,
  },
  {
    id: '0016_agent_presets_enabled',
    sql: `
ALTER TABLE agents ADD COLUMN preset_id TEXT;
ALTER TABLE agents ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1;
`,
  },
  {
    id: '0017_task_provider_routes',
    sql: `
ALTER TABLE app_settings ADD COLUMN reading_assistant_provider_id TEXT;
ALTER TABLE app_settings ADD COLUMN review_assistant_provider_id TEXT;
ALTER TABLE app_settings ADD COLUMN reading_note_provider_id TEXT;

UPDATE app_settings
SET
  reading_assistant_provider_id = default_provider_id,
  review_assistant_provider_id = default_provider_id,
  reading_note_provider_id = default_provider_id
WHERE default_provider_id IS NOT NULL;
`,
  },
  {
    id: '0018_onboarding_completed_at',
    sql: `
ALTER TABLE app_settings ADD COLUMN onboarding_completed_at TEXT;
`,
  },
  {
    id: '0019_message_send_shortcut',
    sql: `
ALTER TABLE app_settings ADD COLUMN message_send_shortcut TEXT NOT NULL DEFAULT 'enter';
`,
  },
  {
    id: '0020_focus_co_reading_plan',
    sql: `
ALTER TABLE articles ADD COLUMN focus_co_reading_plan TEXT;
`,
  },
  {
    id: '0021_selection_action_shortcuts',
    sql: `
ALTER TABLE app_settings ADD COLUMN selection_action_shortcuts TEXT;
UPDATE app_settings
SET selection_action_shortcuts = '{"copy":"C","annotate":"A"}'
WHERE selection_action_shortcuts IS NULL;
`,
  },
  {
    id: '0022_article_ebook_source',
    sql: `
ALTER TABLE articles ADD COLUMN source_type TEXT NOT NULL DEFAULT 'web';
ALTER TABLE articles ADD COLUMN ebook_metadata TEXT;
ALTER TABLE articles ADD COLUMN ebook_chapters TEXT;
`,
  },
  {
    id: '0023_article_reading_progress',
    sql: `
ALTER TABLE articles ADD COLUMN reading_progress TEXT;
`,
  },
  {
    id: '0024_article_ebook_index',
    sql: `
ALTER TABLE articles ADD COLUMN ebook_index TEXT;
`,
  },
  {
    id: '0025_annotation_generation_fields',
    sql: `
ALTER TABLE annotations ADD COLUMN move_type TEXT;
ALTER TABLE annotations ADD COLUMN why_here TEXT;
ALTER TABLE annotations ADD COLUMN evidence_used TEXT;
ALTER TABLE annotations ADD COLUMN confidence TEXT;
ALTER TABLE annotations ADD COLUMN should_show INTEGER;
`,
  },
  {
    id: '0026_provider_api_key_ref',
    minReaderLevel: 2,
    sql: `
ALTER TABLE providers ADD COLUMN api_key_ref TEXT;
`,
  },
  {
    // Historical dev migration kept so local databases that applied it remain readable.
    id: '0027_reading_receipt_state',
    sql: `
ALTER TABLE articles ADD COLUMN reading_receipt_state TEXT;
`,
  },
  {
    id: '0027_remove_reading_outputs',
    minReaderLevel: 2,
    sql: `
ALTER TABLE app_settings DROP COLUMN reading_note_provider_id;

ALTER TABLE articles DROP COLUMN reading_card_id;
ALTER TABLE articles DROP COLUMN reading_card_markdown;
ALTER TABLE articles DROP COLUMN reading_card_sections;
ALTER TABLE articles DROP COLUMN reading_card_provider_id;
ALTER TABLE articles DROP COLUMN reading_card_provider_name;
ALTER TABLE articles DROP COLUMN reading_card_model_name;
ALTER TABLE articles DROP COLUMN reading_card_created_at;
ALTER TABLE articles DROP COLUMN reading_card_updated_at;
ALTER TABLE articles DROP COLUMN reading_card_review_id;
ALTER TABLE articles DROP COLUMN reading_card_review_results;
ALTER TABLE articles DROP COLUMN reading_card_review_created_at;
ALTER TABLE articles DROP COLUMN reading_card_review_updated_at;
ALTER TABLE articles DROP COLUMN reading_deliberation_id;
ALTER TABLE articles DROP COLUMN reading_deliberation_markdown;
ALTER TABLE articles DROP COLUMN reading_deliberation_sections;
ALTER TABLE articles DROP COLUMN reading_deliberation_provider_id;
ALTER TABLE articles DROP COLUMN reading_deliberation_provider_name;
ALTER TABLE articles DROP COLUMN reading_deliberation_model_name;
ALTER TABLE articles DROP COLUMN reading_deliberation_created_at;
ALTER TABLE articles DROP COLUMN reading_deliberation_updated_at;
`,
  },
  {
    id: '0028_remove_question_status',
    minReaderLevel: 2,
    sql: `
ALTER TABLE annotations DROP COLUMN question_status;
ALTER TABLE comments DROP COLUMN question_status;
`,
  },
  {
    id: '0029_comment_review_label',
    sql: `
ALTER TABLE comments ADD COLUMN review_label TEXT;
`,
  },
  {
    id: '0030_log_retention_days',
    sql: `
ALTER TABLE app_settings ADD COLUMN log_retention_days INTEGER;
`,
  },
  {
    id: '0031_article_summary_cover_index',
    sql: `
CREATE INDEX IF NOT EXISTS articles_summary_cover_idx
ON articles(
  updated_at,
  id,
  url,
  canonical_url,
  source_type,
  title,
  byline,
  excerpt,
  site_name,
  theme_color,
  content_hash,
  ebook_metadata,
  reading_progress,
  created_at
);
`,
  },
  {
    id: '0032_article_pdf_metadata',
    sql: `
ALTER TABLE articles ADD COLUMN pdf_metadata TEXT;

DROP INDEX IF EXISTS articles_summary_cover_idx;
CREATE INDEX IF NOT EXISTS articles_summary_cover_idx
ON articles(
  updated_at,
  id,
  url,
  canonical_url,
  source_type,
  title,
  byline,
  excerpt,
  site_name,
  theme_color,
  content_hash,
  ebook_metadata,
  pdf_metadata,
  reading_progress,
  created_at
);
`,
  },
  {
    id: '0033_weread_sync',
    sql: `
CREATE TABLE IF NOT EXISTS weread_accounts (
  id TEXT PRIMARY KEY NOT NULL,
  api_key_ref TEXT,
  open_method TEXT NOT NULL DEFAULT 'deeplink',
  skill_version TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'idle',
  message TEXT,
  last_sync_at TEXT,
  last_test_at TEXT,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS weread_books (
  book_id TEXT PRIMARY KEY NOT NULL,
  title TEXT NOT NULL,
  author TEXT,
  cover TEXT,
  intro TEXT,
  review_count INTEGER NOT NULL DEFAULT 0,
  note_count INTEGER NOT NULL DEFAULT 0,
  bookmark_count INTEGER NOT NULL DEFAULT 0,
  reading_progress INTEGER NOT NULL DEFAULT 0,
  marked_status INTEGER,
  sort INTEGER,
  current_chapter_uid INTEGER,
  current_chapter_offset INTEGER,
  record_reading_time INTEGER,
  last_read_at INTEGER,
  synced_at TEXT,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS weread_chapters (
  book_id TEXT NOT NULL,
  chapter_uid INTEGER NOT NULL,
  chapter_idx INTEGER NOT NULL DEFAULT 0,
  title TEXT NOT NULL,
  level INTEGER NOT NULL DEFAULT 1,
  word_count INTEGER
);

CREATE TABLE IF NOT EXISTS weread_highlights (
  bookmark_id TEXT PRIMARY KEY NOT NULL,
  book_id TEXT NOT NULL,
  chapter_uid INTEGER NOT NULL,
  chapter_idx INTEGER,
  range TEXT,
  mark_text TEXT NOT NULL,
  color_style INTEGER,
  create_time INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS weread_thoughts (
  review_id TEXT PRIMARY KEY NOT NULL,
  book_id TEXT NOT NULL,
  user_vid INTEGER,
  author TEXT,
  chapter_uid INTEGER,
  chapter_idx INTEGER,
  chapter_name TEXT,
  range TEXT,
  abstract TEXT,
  content TEXT NOT NULL,
  create_time INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS weread_books_updated_at_idx ON weread_books(updated_at);
CREATE INDEX IF NOT EXISTS weread_books_sort_idx ON weread_books(sort);
CREATE INDEX IF NOT EXISTS weread_chapters_book_idx ON weread_chapters(book_id, chapter_idx);
CREATE INDEX IF NOT EXISTS weread_chapters_uid_idx ON weread_chapters(book_id, chapter_uid);
CREATE INDEX IF NOT EXISTS weread_highlights_book_idx ON weread_highlights(book_id, chapter_uid);
CREATE INDEX IF NOT EXISTS weread_thoughts_book_idx ON weread_thoughts(book_id, chapter_uid);
`,
  },
  {
    id: '0034_weread_reading_stats',
    sql: `
ALTER TABLE weread_books ADD COLUMN reading_time INTEGER;

CREATE TABLE IF NOT EXISTS weread_reading_stats (
  id TEXT PRIMARY KEY NOT NULL,
  mode TEXT NOT NULL,
  period_start INTEGER NOT NULL,
  source_base_time INTEGER,
  payload TEXT NOT NULL,
  fetched_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS weread_reading_stats_period_idx
ON weread_reading_stats(mode, period_start);

CREATE INDEX IF NOT EXISTS weread_reading_stats_fetched_at_idx
ON weread_reading_stats(fetched_at);
`,
  },
  {
    id: '0035_reading_memory_tape',
    sql: `
CREATE TABLE IF NOT EXISTS reading_memory_entries (
  id TEXT PRIMARY KEY NOT NULL,
  article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  kind TEXT NOT NULL,
  scope TEXT NOT NULL,
  visibility TEXT NOT NULL DEFAULT 'default',
  payload_version INTEGER NOT NULL DEFAULT 1,
  chapter_id TEXT,
  segment_id TEXT,
  paragraph_id TEXT,
  text_start INTEGER,
  text_end INTEGER,
  agent_id TEXT,
  reader_id TEXT,
  source_type TEXT NOT NULL,
  source_id TEXT,
  source_annotation_id TEXT,
  source_comment_id TEXT,
  source_task_id TEXT,
  source_entry_ids TEXT NOT NULL DEFAULT '[]',
  supersedes_entry_id TEXT REFERENCES reading_memory_entries(id) ON DELETE SET NULL,
  anchor TEXT,
  payload TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  deleted_at TEXT,
  deletion_reason TEXT
);

CREATE INDEX IF NOT EXISTS reading_memory_article_idx
ON reading_memory_entries(article_id, created_at);

CREATE INDEX IF NOT EXISTS reading_memory_location_idx
ON reading_memory_entries(article_id, chapter_id, segment_id, text_start);

CREATE INDEX IF NOT EXISTS reading_memory_source_idx
ON reading_memory_entries(article_id, source_type, source_id);

CREATE INDEX IF NOT EXISTS reading_memory_annotation_source_idx
ON reading_memory_entries(article_id, source_annotation_id);

CREATE INDEX IF NOT EXISTS reading_memory_comment_source_idx
ON reading_memory_entries(article_id, source_comment_id);

CREATE INDEX IF NOT EXISTS reading_memory_active_kind_idx
ON reading_memory_entries(article_id, kind, scope, visibility, deleted_at);

CREATE VIRTUAL TABLE IF NOT EXISTS reading_memory_entry_fts
USING fts5(
  entry_id UNINDEXED,
  article_id UNINDEXED,
  kind UNINDEXED,
  scope UNINDEXED,
  search_text,
  tokenize = 'unicode61'
);

CREATE TABLE IF NOT EXISTS reading_memory_projections (
  id TEXT PRIMARY KEY NOT NULL,
  article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  view_type TEXT NOT NULL,
  view_key TEXT NOT NULL,
  payload TEXT NOT NULL,
  source_entry_ids TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS reading_memory_projection_article_idx
ON reading_memory_projections(article_id);

CREATE UNIQUE INDEX IF NOT EXISTS reading_memory_projection_key_idx
ON reading_memory_projections(article_id, view_type, view_key);
`,
  },
  {
    id: '0036_reading_memory_agent_lookup',
    sql: `
CREATE INDEX IF NOT EXISTS reading_memory_agent_lookup_idx
ON reading_memory_entries(article_id, agent_id, visibility, deleted_at, created_at);
`,
  },
  {
    id: '0037_developer_mode_setting',
    sql: `
ALTER TABLE app_settings ADD COLUMN developer_mode_enabled INTEGER NOT NULL DEFAULT 0;
`,
  },
  {
    id: '0038_assistant_execution_runtime',
    sql: `
ALTER TABLE app_settings ADD COLUMN assistant_execution_mode TEXT NOT NULL DEFAULT 'fast_response';

CREATE TABLE IF NOT EXISTS assistant_execution_runs (
  id TEXT PRIMARY KEY NOT NULL,
  created_at TEXT NOT NULL,
  agent_id TEXT NOT NULL,
  agent_username TEXT,
  agent_nickname TEXT,
  task_type TEXT NOT NULL,
  requested_mode TEXT NOT NULL,
  effective_mode TEXT NOT NULL,
  provider_id TEXT NOT NULL,
  provider_name TEXT NOT NULL,
  model_name TEXT NOT NULL,
  status TEXT NOT NULL,
  fallback_reason TEXT,
  input_tokens INTEGER,
  output_tokens INTEGER,
  reasoning_tokens INTEGER,
  cached_input_tokens INTEGER,
  cache_write_tokens INTEGER,
  total_tokens INTEGER,
  estimated_cost_micros INTEGER,
  currency TEXT,
  duration_ms INTEGER,
  step_count INTEGER NOT NULL DEFAULT 0,
  trace_json TEXT
);

CREATE INDEX IF NOT EXISTS assistant_execution_runs_agent_idx
ON assistant_execution_runs(agent_id, created_at);

CREATE INDEX IF NOT EXISTS assistant_execution_runs_provider_model_idx
ON assistant_execution_runs(provider_id, model_name, created_at);
`,
  },
  {
    id: '0039_model_price_records',
    sql: `
CREATE TABLE IF NOT EXISTS model_price_records (
  id TEXT PRIMARY KEY NOT NULL,
  provider_id TEXT NOT NULL,
  model_id TEXT NOT NULL,
  input_cost_per_million REAL,
  output_cost_per_million REAL,
  cache_read_cost_per_million REAL,
  cache_write_cost_per_million REAL,
  currency TEXT NOT NULL DEFAULT 'USD',
  source TEXT NOT NULL,
  fetched_at TEXT,
  updated_at TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS model_price_records_provider_model_idx
ON model_price_records(provider_id, model_id);

CREATE INDEX IF NOT EXISTS model_price_records_updated_at_idx
ON model_price_records(updated_at);
`,
  },
  {
    id: '0040_theme_setting',
    sql: `
ALTER TABLE app_settings ADD COLUMN theme_id TEXT;
`,
  },
  {
    id: '0041_library_page_size_setting',
    sql: `
ALTER TABLE app_settings ADD COLUMN library_page_size INTEGER;
`,
  },
  {
    id: '0042_annotation_memory_backfill_marker',
    sql: `
ALTER TABLE app_settings ADD COLUMN annotation_memory_backfill_version TEXT;
`,
  },
  {
    id: '0043_annotation_distillation',
    sql: `
ALTER TABLE annotations ADD COLUMN distillation_status TEXT;
ALTER TABLE annotations ADD COLUMN distillation_content TEXT;
ALTER TABLE annotations ADD COLUMN distillation_published_at TEXT;
ALTER TABLE annotations ADD COLUMN distillation_updated_at TEXT;
ALTER TABLE annotations ADD COLUMN distillation_review_sessions TEXT;
`,
  },
  {
    id: '0044_comment_assistant_progress',
    sql: `
ALTER TABLE comments ADD COLUMN assistant_progress TEXT;
`,
  },
  {
    id: '0045_library_content_sources',
    sql: `
ALTER TABLE app_settings ADD COLUMN library_content_sources TEXT;
`,
  },
  {
    id: '0046_last_seen_version',
    sql: `
ALTER TABLE app_settings ADD COLUMN last_seen_version TEXT;
`,
  },
  {
    id: '0047_assistant_execution_created_at_idx',
    sql: `
CREATE INDEX IF NOT EXISTS assistant_execution_runs_created_at_idx
ON assistant_execution_runs(created_at);
`,
  },
  {
    id: '0048_article_reader_chat_state',
    sql: `
ALTER TABLE articles ADD COLUMN reader_chat_state TEXT;
`,
  },
  {
    id: '0049_ui_language_setting',
    sql: `
ALTER TABLE app_settings ADD COLUMN ui_language TEXT NOT NULL DEFAULT 'zh-CN';
`,
  },
  {
    id: '0050_sound_effect_settings',
    sql: `
ALTER TABLE app_settings ADD COLUMN sound_effects_enabled INTEGER NOT NULL DEFAULT 1;
ALTER TABLE app_settings ADD COLUMN sound_effects_volume REAL NOT NULL DEFAULT 0.7;
`,
  },
  {
    id: '0051_article_translations',
    sql: `
ALTER TABLE app_settings ADD COLUMN bilingual_translation_provider_id TEXT;
ALTER TABLE app_settings ADD COLUMN bilingual_translation_target_language TEXT;

CREATE TABLE IF NOT EXISTS article_translations (
  id TEXT PRIMARY KEY NOT NULL,
  article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  source_content_hash TEXT NOT NULL,
  target_language TEXT NOT NULL,
  prompt_version INTEGER NOT NULL,
  provider_id TEXT,
  provider_name TEXT,
  model_name TEXT,
  status TEXT NOT NULL,
  error TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS article_translations_article_idx
ON article_translations(article_id, updated_at);

CREATE UNIQUE INDEX IF NOT EXISTS article_translations_current_idx
ON article_translations(article_id, source_content_hash, target_language, prompt_version);

CREATE TABLE IF NOT EXISTS article_translation_segments (
  id TEXT PRIMARY KEY NOT NULL,
  translation_id TEXT NOT NULL REFERENCES article_translations(id) ON DELETE CASCADE,
  source_block_id TEXT NOT NULL,
  source_text_hash TEXT NOT NULL,
  source_text TEXT NOT NULL,
  translated_text TEXT,
  status TEXT NOT NULL,
  error TEXT,
  order_index INTEGER NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS article_translation_segments_translation_idx
ON article_translation_segments(translation_id, order_index);

CREATE UNIQUE INDEX IF NOT EXISTS article_translation_segments_block_idx
ON article_translation_segments(translation_id, source_block_id);
`,
  },
  {
    id: '0052_app_lock_settings',
    sql: `
ALTER TABLE app_settings ADD COLUMN app_lock_enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE app_settings ADD COLUMN app_lock_locked INTEGER NOT NULL DEFAULT 0;
ALTER TABLE app_settings ADD COLUMN app_lock_lock_on_startup INTEGER NOT NULL DEFAULT 0;
ALTER TABLE app_settings ADD COLUMN app_lock_shortcut TEXT;
`,
  },
  {
    id: '0053_local_network_article_import_setting',
    sql: `
ALTER TABLE app_settings ADD COLUMN allow_local_network_article_import INTEGER NOT NULL DEFAULT 0;
`,
  },
  {
    id: '0054_library_collections_pins',
    sql: `
CREATE TABLE IF NOT EXISTS collections (
  id TEXT PRIMARY KEY NOT NULL,
  name TEXT NOT NULL,
  desc TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS collection_members (
  collection_id TEXT NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
  member_kind TEXT NOT NULL,
  member_id TEXT NOT NULL,
  added_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS library_pins (
  target_kind TEXT NOT NULL,
  target_id TEXT NOT NULL,
  pinned_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS collections_updated_at_idx
ON collections(updated_at);

CREATE UNIQUE INDEX IF NOT EXISTS collection_members_unique_idx
ON collection_members(collection_id, member_kind, member_id);

CREATE INDEX IF NOT EXISTS collection_members_collection_idx
ON collection_members(collection_id, added_at);

CREATE INDEX IF NOT EXISTS collection_members_member_idx
ON collection_members(member_kind, member_id);

CREATE UNIQUE INDEX IF NOT EXISTS library_pins_unique_idx
ON library_pins(target_kind, target_id);

CREATE INDEX IF NOT EXISTS library_pins_pinned_at_idx
ON library_pins(pinned_at);
`,
  },
  {
    id: '0055_weread_sync_mode',
    sql: `
ALTER TABLE weread_accounts ADD COLUMN sync_mode TEXT NOT NULL DEFAULT 'manual';
`,
  },
  {
    id: '0056_telemetry_settings',
    sql: `
ALTER TABLE app_settings ADD COLUMN telemetry_enabled INTEGER NOT NULL DEFAULT 1;

CREATE TABLE IF NOT EXISTS telemetry_state (
  id TEXT PRIMARY KEY NOT NULL,
  install_id TEXT NOT NULL,
  last_heartbeat_day TEXT,
  updated_at TEXT NOT NULL
);
`,
  },
  {
    id: '0057_ebook_content_html_cleanup',
    sql: `
UPDATE articles SET content_html = NULL WHERE source_type = 'ebook';
`,
  },
  {
    id: '0058_annotation_avatar_cleanup',
    sql: `
UPDATE annotations SET agent_avatar = NULL, user_avatar = NULL;
UPDATE comments SET agent_avatar = NULL, user_avatar = NULL;
`,
  },
  {
    id: '0059_database_maintenance_state',
    sql: `
CREATE TABLE IF NOT EXISTS database_maintenance_state (
  id TEXT PRIMARY KEY NOT NULL,
  last_vacuum_at TEXT,
  updated_at TEXT NOT NULL
);
`,
  },
  {
    id: '0060_article_text_metadata',
    sql: `
ALTER TABLE articles ADD COLUMN text_metadata TEXT;
`,
  },
  {
    id: '0061_secret_deletion_tasks',
    sql: `
CREATE TABLE IF NOT EXISTS secret_deletion_tasks (
  secret_ref TEXT PRIMARY KEY NOT NULL,
  created_at TEXT NOT NULL
);
`,
  },
  {
    id: '0062_library_catalog_index',
    sql: `
CREATE INDEX IF NOT EXISTS articles_library_catalog_idx
ON articles(source_type, created_at DESC, title, id);
`,
  },
  {
    id: '0063_library_catalog_search',
    sql: `
CREATE VIRTUAL TABLE IF NOT EXISTS library_catalog_fts USING fts5(
  kind UNINDEXED,
  id UNINDEXED,
  search_text,
  tokenize='trigram'
);

CREATE TRIGGER IF NOT EXISTS library_catalog_articles_insert
AFTER INSERT ON articles BEGIN
  INSERT INTO library_catalog_fts (kind, id, search_text)
  VALUES (
    'article',
    new.id,
    coalesce(new.title, '') || ' ' ||
    coalesce(new.byline, '') || ' ' ||
    coalesce(new.site_name, '') || ' ' ||
    coalesce(new.excerpt, '') || ' ' ||
    coalesce(new.url, '') || ' ' ||
    coalesce(new.canonical_url, '') || ' ' ||
    coalesce(new.ebook_metadata, '') || ' ' ||
    coalesce(new.pdf_metadata, '') || ' ' ||
    coalesce(new.text_metadata, '')
  );
END;

CREATE TRIGGER IF NOT EXISTS library_catalog_articles_update
AFTER UPDATE OF
  title,
  byline,
  site_name,
  excerpt,
  url,
  canonical_url,
  ebook_metadata,
  pdf_metadata,
  text_metadata
ON articles BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'article' AND id = old.id;
  INSERT INTO library_catalog_fts (kind, id, search_text)
  VALUES (
    'article',
    new.id,
    coalesce(new.title, '') || ' ' ||
    coalesce(new.byline, '') || ' ' ||
    coalesce(new.site_name, '') || ' ' ||
    coalesce(new.excerpt, '') || ' ' ||
    coalesce(new.url, '') || ' ' ||
    coalesce(new.canonical_url, '') || ' ' ||
    coalesce(new.ebook_metadata, '') || ' ' ||
    coalesce(new.pdf_metadata, '') || ' ' ||
    coalesce(new.text_metadata, '')
  );
END;

CREATE TRIGGER IF NOT EXISTS library_catalog_articles_delete
AFTER DELETE ON articles BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'article' AND id = old.id;
END;

CREATE TRIGGER IF NOT EXISTS library_catalog_weread_insert
AFTER INSERT ON weread_books BEGIN
  INSERT INTO library_catalog_fts (kind, id, search_text)
  VALUES (
    'weread',
    new.book_id,
    coalesce(new.title, '') || ' ' || coalesce(new.author, '') || ' ' || coalesce(new.intro, '')
  );
END;

CREATE TRIGGER IF NOT EXISTS library_catalog_weread_update
AFTER UPDATE OF title, author, intro ON weread_books BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'weread' AND id = old.book_id;
  INSERT INTO library_catalog_fts (kind, id, search_text)
  VALUES (
    'weread',
    new.book_id,
    coalesce(new.title, '') || ' ' || coalesce(new.author, '') || ' ' || coalesce(new.intro, '')
  );
END;

CREATE TRIGGER IF NOT EXISTS library_catalog_weread_delete
AFTER DELETE ON weread_books BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'weread' AND id = old.book_id;
END;

CREATE TRIGGER IF NOT EXISTS library_catalog_collections_insert
AFTER INSERT ON collections BEGIN
  INSERT INTO library_catalog_fts (kind, id, search_text)
  VALUES ('collection', new.id, coalesce(new.name, '') || ' ' || coalesce(new.desc, ''));
END;

CREATE TRIGGER IF NOT EXISTS library_catalog_collections_update
AFTER UPDATE OF name, desc ON collections BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'collection' AND id = old.id;
  INSERT INTO library_catalog_fts (kind, id, search_text)
  VALUES ('collection', new.id, coalesce(new.name, '') || ' ' || coalesce(new.desc, ''));
END;

CREATE TRIGGER IF NOT EXISTS library_catalog_collections_delete
AFTER DELETE ON collections BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'collection' AND id = old.id;
END;

INSERT INTO library_catalog_fts (kind, id, search_text)
SELECT
  'article',
  id,
  coalesce(title, '') || ' ' ||
  coalesce(byline, '') || ' ' ||
  coalesce(site_name, '') || ' ' ||
  coalesce(excerpt, '') || ' ' ||
  coalesce(url, '') || ' ' ||
  coalesce(canonical_url, '') || ' ' ||
  coalesce(ebook_metadata, '') || ' ' ||
  coalesce(pdf_metadata, '') || ' ' ||
  coalesce(text_metadata, '')
FROM articles;

INSERT INTO library_catalog_fts (kind, id, search_text)
SELECT
  'weread',
  book_id,
  coalesce(title, '') || ' ' || coalesce(author, '') || ' ' || coalesce(intro, '')
FROM weread_books;

INSERT INTO library_catalog_fts (kind, id, search_text)
SELECT 'collection', id, coalesce(name, '') || ' ' || coalesce(desc, '')
FROM collections;
`,
  },
  {
    id: '0064_distillation_library_search',
    sql: `
CREATE INDEX IF NOT EXISTS annotations_distillation_library_idx
ON annotations(distillation_status, distillation_updated_at DESC, id);

CREATE VIRTUAL TABLE IF NOT EXISTS distillation_library_fts USING fts5(
  annotation_id UNINDEXED,
  article_id UNINDEXED,
  search_text,
  tokenize='trigram'
);

CREATE TRIGGER IF NOT EXISTS distillation_library_insert
AFTER INSERT ON annotations
WHEN new.distillation_status = 'published'
  AND trim(coalesce(new.distillation_content, '')) <> ''
BEGIN
  INSERT INTO distillation_library_fts (annotation_id, article_id, search_text)
  VALUES (new.id, new.article_id, new.distillation_content);
END;

CREATE TRIGGER IF NOT EXISTS distillation_library_update
AFTER UPDATE OF article_id, distillation_status, distillation_content ON annotations
BEGIN
  DELETE FROM distillation_library_fts WHERE annotation_id = old.id;
  INSERT INTO distillation_library_fts (annotation_id, article_id, search_text)
  SELECT new.id, new.article_id, new.distillation_content
  WHERE new.distillation_status = 'published'
    AND trim(coalesce(new.distillation_content, '')) <> '';
END;

CREATE TRIGGER IF NOT EXISTS distillation_library_delete
AFTER DELETE ON annotations BEGIN
  DELETE FROM distillation_library_fts WHERE annotation_id = old.id;
END;

INSERT INTO distillation_library_fts (annotation_id, article_id, search_text)
SELECT id, article_id, distillation_content
FROM annotations
WHERE distillation_status = 'published'
  AND trim(coalesce(distillation_content, '')) <> '';
`,
  },
  {
    id: '0065_ebook_translation_scope',
    sql: `
ALTER TABLE article_translations
ADD COLUMN source_id TEXT NOT NULL DEFAULT 'article';

DROP INDEX IF EXISTS article_translations_current_idx;

CREATE UNIQUE INDEX article_translations_current_idx
ON article_translations(
  article_id,
  source_id,
  source_content_hash,
  target_language,
  prompt_version
);
`,
  },
  {
    id: '0066_article_source_cleanup_tasks',
    sql: `
CREATE TABLE IF NOT EXISTS article_source_cleanup_tasks (
  article_id TEXT PRIMARY KEY NOT NULL,
  source_type TEXT NOT NULL,
  created_at TEXT NOT NULL
);
`,
  },
  {
    id: '0067_reading_memory_projection_jobs',
    sql: `
CREATE TABLE IF NOT EXISTS reading_memory_projection_jobs (
  target_type TEXT NOT NULL
    CONSTRAINT reading_memory_projection_jobs_target_type_check
    CHECK (target_type = 'annotation_thread'),
  target_id TEXT NOT NULL,
  article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  source_version TEXT NOT NULL,
  operation TEXT NOT NULL
    CONSTRAINT reading_memory_projection_jobs_operation_check
    CHECK (operation IN ('upsert', 'delete')),
  queued_at TEXT NOT NULL,
  CONSTRAINT reading_memory_projection_jobs_pk PRIMARY KEY (target_type, target_id)
);

CREATE INDEX IF NOT EXISTS reading_memory_projection_jobs_queue_idx
ON reading_memory_projection_jobs(queued_at, target_type, target_id);
`,
  },
  {
    id: '0068_reading_memory_evidence',
    sql: `
ALTER TABLE reading_memory_projection_jobs
ADD COLUMN attempt_count INTEGER NOT NULL DEFAULT 0
  CONSTRAINT reading_memory_projection_jobs_attempt_count_check
  CHECK (attempt_count BETWEEN 0 AND 2147483647);

ALTER TABLE reading_memory_projection_jobs
ADD COLUMN available_at TEXT NOT NULL DEFAULT '';

ALTER TABLE reading_memory_projection_jobs
ADD COLUMN last_error_at TEXT;

UPDATE reading_memory_projection_jobs
SET available_at = queued_at
WHERE available_at = '';

CREATE INDEX IF NOT EXISTS reading_memory_projection_jobs_available_idx
ON reading_memory_projection_jobs(
  available_at,
  queued_at,
  target_type,
  target_id
);

CREATE TABLE IF NOT EXISTS reading_memory_evidence_receipts (
  target_type TEXT NOT NULL
    CONSTRAINT reading_memory_evidence_receipts_target_type_check
    CHECK (target_type = 'annotation_thread'),
  target_id TEXT NOT NULL,
  article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  source_version TEXT NOT NULL,
  projector_version TEXT NOT NULL,
  projected_at TEXT NOT NULL,
  CONSTRAINT reading_memory_evidence_receipts_pk PRIMARY KEY (target_type, target_id)
);

CREATE INDEX IF NOT EXISTS reading_memory_evidence_receipts_article_idx
ON reading_memory_evidence_receipts(article_id, projector_version, target_id);

CREATE TABLE IF NOT EXISTS reading_memory_evidence_entries (
  id TEXT PRIMARY KEY NOT NULL,
  article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  target_type TEXT NOT NULL
    CONSTRAINT reading_memory_evidence_entries_target_type_check
    CHECK (target_type = 'annotation_thread'),
  target_id TEXT NOT NULL,
  asset_type TEXT NOT NULL
    CONSTRAINT reading_memory_evidence_entries_asset_type_check
    CHECK (asset_type IN ('annotation', 'comment', 'distillation')),
  source_comment_id TEXT,
  source_version TEXT NOT NULL,
  projector_version TEXT NOT NULL,
  is_judgment INTEGER NOT NULL
    CONSTRAINT reading_memory_evidence_entries_is_judgment_check
    CHECK (is_judgment IN (0, 1)),
  is_user_authored INTEGER NOT NULL
    CONSTRAINT reading_memory_evidence_entries_is_user_authored_check
    CHECK (is_user_authored IN (0, 1)),
  search_text TEXT NOT NULL,
  source_created_at TEXT NOT NULL,
  source_updated_at TEXT NOT NULL,
  CONSTRAINT reading_memory_evidence_entries_receipt_fk
    FOREIGN KEY (target_type, target_id)
    REFERENCES reading_memory_evidence_receipts(target_type, target_id)
    ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS reading_memory_evidence_entries_target_idx
ON reading_memory_evidence_entries(target_type, target_id);

CREATE INDEX IF NOT EXISTS reading_memory_evidence_entries_article_idx
ON reading_memory_evidence_entries(
  article_id,
  projector_version,
  asset_type,
  source_updated_at DESC,
  id
);

CREATE VIRTUAL TABLE IF NOT EXISTS reading_memory_evidence_fts USING fts5(
  entry_id UNINDEXED,
  article_id UNINDEXED,
  asset_type UNINDEXED,
  search_text,
  tokenize='trigram'
);

CREATE TRIGGER IF NOT EXISTS reading_memory_evidence_entries_insert
AFTER INSERT ON reading_memory_evidence_entries BEGIN
  INSERT INTO reading_memory_evidence_fts (entry_id, article_id, asset_type, search_text)
  VALUES (new.id, new.article_id, new.asset_type, new.search_text);
END;

CREATE TRIGGER IF NOT EXISTS reading_memory_evidence_entries_update
AFTER UPDATE OF id, article_id, asset_type, search_text ON reading_memory_evidence_entries BEGIN
  DELETE FROM reading_memory_evidence_fts WHERE entry_id = old.id;
  INSERT INTO reading_memory_evidence_fts (entry_id, article_id, asset_type, search_text)
  VALUES (new.id, new.article_id, new.asset_type, new.search_text);
END;

CREATE TRIGGER IF NOT EXISTS reading_memory_evidence_entries_delete
AFTER DELETE ON reading_memory_evidence_entries BEGIN
  DELETE FROM reading_memory_evidence_fts WHERE entry_id = old.id;
END;
`,
  },
  {
    id: '0069_reading_memory_vectors',
    sql: `
CREATE TABLE IF NOT EXISTS reading_memory_evidence_vectors (
  evidence_id TEXT NOT NULL REFERENCES reading_memory_evidence_entries(id) ON DELETE CASCADE,
  model_version TEXT NOT NULL,
  source_version TEXT NOT NULL,
  projector_version TEXT NOT NULL,
  dimension INTEGER NOT NULL
    CONSTRAINT reading_memory_evidence_vectors_dimension_check
    CHECK (typeof(dimension) = 'integer' AND dimension BETWEEN 1 AND 2147483647),
  vector BLOB NOT NULL
    CONSTRAINT reading_memory_evidence_vectors_shape_check
    CHECK (typeof(vector) = 'blob' AND length(vector) = dimension * 4),
  CONSTRAINT reading_memory_evidence_vectors_pk PRIMARY KEY (evidence_id, model_version)
);

CREATE INDEX IF NOT EXISTS reading_memory_evidence_vectors_model_idx
ON reading_memory_evidence_vectors(model_version, evidence_id);

CREATE TABLE IF NOT EXISTS reading_memory_semantic_state (
  id INTEGER PRIMARY KEY NOT NULL
    CONSTRAINT reading_memory_semantic_state_singleton_check CHECK (id = 1),
  active_model_version TEXT NOT NULL
);
`,
  },
  {
    id: '0070_reading_memory_remote_consent',
    sql: `
ALTER TABLE app_settings ADD COLUMN reading_memory_remote_consent INTEGER NOT NULL DEFAULT 0;
`,
  },
  {
    id: '0071_reading_memory_reviews',
    minReaderLevel: 3,
    sql: `
ALTER TABLE comments ADD COLUMN asset_revision TEXT NOT NULL DEFAULT 'initial';
ALTER TABLE annotations ADD COLUMN distillation_revision TEXT NOT NULL DEFAULT 'initial';

UPDATE comments SET asset_revision = lower(hex(randomblob(16)));
UPDATE annotations SET distillation_revision = lower(hex(randomblob(16)));

CREATE TABLE reading_memory_reviews (
  id TEXT PRIMARY KEY NOT NULL,
  article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  annotation_id TEXT NOT NULL,
  asset_type TEXT NOT NULL
    CONSTRAINT reading_memory_reviews_asset_type_check CHECK (asset_type IN ('comment', 'distillation')),
  asset_id TEXT NOT NULL,
  asset_version TEXT NOT NULL,
  judgment_snapshot TEXT NOT NULL,
  judgment_digest TEXT NOT NULL,
  previous_review_id TEXT REFERENCES reading_memory_reviews(id) ON DELETE CASCADE,
  decision TEXT NOT NULL
    CONSTRAINT reading_memory_reviews_decision_check CHECK (decision IN ('still_agree', 'changed', 'need_evidence')),
  answer TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  CONSTRAINT reading_memory_reviews_self_reference_check CHECK (previous_review_id IS NULL OR previous_review_id <> id),
  CONSTRAINT reading_memory_reviews_distillation_identity_check CHECK (asset_type <> 'distillation' OR asset_id = annotation_id)
);

CREATE UNIQUE INDEX reading_memory_reviews_root_idx
ON reading_memory_reviews(asset_type, asset_id, asset_version)
WHERE previous_review_id IS NULL;

CREATE UNIQUE INDEX reading_memory_reviews_successor_idx
ON reading_memory_reviews(previous_review_id)
WHERE previous_review_id IS NOT NULL;

CREATE INDEX reading_memory_reviews_asset_idx
ON reading_memory_reviews(asset_type, asset_id, asset_version, created_at, id);

CREATE INDEX reading_memory_reviews_history_idx
ON reading_memory_reviews(asset_type, asset_id, created_at, id);

CREATE INDEX reading_memory_reviews_annotation_idx
ON reading_memory_reviews(article_id, annotation_id);

CREATE TRIGGER reading_memory_reviews_validate_parent
BEFORE INSERT ON reading_memory_reviews
WHEN new.previous_review_id IS NOT NULL BEGIN
  SELECT RAISE(ABORT, 'READING_MEMORY_REVIEW_PARENT_INVALID')
  WHERE NOT EXISTS (
    SELECT 1 FROM reading_memory_reviews AS parent
    WHERE parent.id = new.previous_review_id
      AND parent.article_id = new.article_id
      AND parent.annotation_id = new.annotation_id
      AND parent.asset_type = new.asset_type
      AND parent.asset_id = new.asset_id
      AND parent.asset_version = new.asset_version
      AND parent.created_at <= new.created_at
  );
END;

CREATE TRIGGER reading_memory_reviews_immutable
BEFORE UPDATE ON reading_memory_reviews BEGIN
  SELECT RAISE(ABORT, 'READING_MEMORY_REVIEW_IMMUTABLE');
END;
`,
  },
  {
    id: '0072_article_bodies',
    minReaderLevel: 4,
    sql: `
CREATE TABLE article_bodies (
  article_id TEXT PRIMARY KEY NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  lead_image_url TEXT,
  content_html TEXT,
  ebook_chapters TEXT,
  ebook_index TEXT,
  focus_co_reading_plan TEXT
);

INSERT INTO article_bodies (
  article_id,
  lead_image_url,
  content_html,
  ebook_chapters,
  ebook_index,
  focus_co_reading_plan
)
SELECT id, lead_image_url, content_html, ebook_chapters, ebook_index, focus_co_reading_plan
FROM articles;

ALTER TABLE articles DROP COLUMN lead_image_url;
ALTER TABLE articles DROP COLUMN reading_receipt_state;
ALTER TABLE articles DROP COLUMN content_html;
ALTER TABLE articles DROP COLUMN ebook_chapters;
ALTER TABLE articles DROP COLUMN ebook_index;
ALTER TABLE articles DROP COLUMN focus_co_reading_plan;
`,
  },
  {
    id: '0073_remove_local_network_article_import_setting',
    minReaderLevel: 4,
    sql: `
ALTER TABLE app_settings DROP COLUMN allow_local_network_article_import;
`,
  },
  {
    id: '0074_strip_legacy_ebook_chapter_images',
    sql: '',
    apply: stripLegacyEbookChapterImages,
  },
  // 0017 copied the default provider into every task route, so those tasks ignored later changes
  // to the default. A deliberate override with the same value can't be told apart from that copy.
  {
    id: '0075_inherit_default_provider_routes',
    sql: `
UPDATE app_settings
SET reading_assistant_provider_id = NULL
WHERE reading_assistant_provider_id = default_provider_id;

UPDATE app_settings
SET review_assistant_provider_id = NULL
WHERE review_assistant_provider_id = default_provider_id;

UPDATE app_settings
SET bilingual_translation_provider_id = NULL
WHERE bilingual_translation_provider_id = default_provider_id;
`,
  },
  // articles_summary_cover_idx no longer covers articleSummaryColumns (missing text_metadata),
  // article_bodies already moved large blobs off the table, and its leading updated_at column
  // amplified every reading-progress write.
  {
    id: '0076_drop_articles_summary_cover_idx',
    sql: `
DROP INDEX IF EXISTS articles_summary_cover_idx;
`,
  },
  {
    id: '0077_chatgpt_oauth_accounts',
    sql: `
CREATE TABLE IF NOT EXISTS chatgpt_oauth_accounts (
  id TEXT PRIMARY KEY NOT NULL,
  host_id TEXT NOT NULL,
  client_id TEXT,
  credential_ref TEXT,
  account_email TEXT,
  account_name TEXT,
  account_subject TEXT,
  status TEXT NOT NULL DEFAULT 'disconnected',
  updated_at TEXT NOT NULL
);
`,
  },
  {
    id: '0078_chatgpt_oauth_model_capabilities',
    sql: `
ALTER TABLE chatgpt_oauth_accounts ADD COLUMN model_capabilities_json TEXT;
`,
  },
  {
    id: '0079_quick_search_fts',
    sql: `
CREATE VIRTUAL TABLE IF NOT EXISTS quick_search_fts USING fts5(
  bucket UNINDEXED,
  item_id UNINDEXED,
  search_text,
  tokenize='trigram'
);

CREATE TRIGGER IF NOT EXISTS quick_search_articles_insert
AFTER INSERT ON articles BEGIN
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES (
    'article',
    new.id,
    (case when new.source_type = 'ebook'
      then coalesce(nullif(json_extract(new.ebook_metadata, '$.displayTitle'), ''), new.title)
      else new.title end) || coalesce(' · ' || new.byline, '')
  );
END;

CREATE TRIGGER IF NOT EXISTS quick_search_articles_update
AFTER UPDATE OF source_type, title, byline, ebook_metadata ON articles BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'article' AND item_id = old.id;
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES (
    'article',
    new.id,
    (case when new.source_type = 'ebook'
      then coalesce(nullif(json_extract(new.ebook_metadata, '$.displayTitle'), ''), new.title)
      else new.title end) || coalesce(' · ' || new.byline, '')
  );
END;

CREATE TRIGGER IF NOT EXISTS quick_search_articles_delete
AFTER DELETE ON articles BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'article' AND item_id = old.id;
END;

CREATE TRIGGER IF NOT EXISTS quick_search_collections_insert
AFTER INSERT ON collections BEGIN
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES ('collection', new.id, new.name);
END;

CREATE TRIGGER IF NOT EXISTS quick_search_collections_update
AFTER UPDATE OF name ON collections BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'collection' AND item_id = old.id;
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES ('collection', new.id, new.name);
END;

CREATE TRIGGER IF NOT EXISTS quick_search_collections_delete
AFTER DELETE ON collections BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'collection' AND item_id = old.id;
END;

CREATE TRIGGER IF NOT EXISTS quick_search_weread_books_insert
AFTER INSERT ON weread_books BEGIN
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES ('weread_book', new.book_id, new.title || coalesce(' · ' || new.author, ''));
END;

CREATE TRIGGER IF NOT EXISTS quick_search_weread_books_update
AFTER UPDATE OF title, author ON weread_books BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'weread_book' AND item_id = old.book_id;
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES ('weread_book', new.book_id, new.title || coalesce(' · ' || new.author, ''));
END;

CREATE TRIGGER IF NOT EXISTS quick_search_weread_books_delete
AFTER DELETE ON weread_books BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'weread_book' AND item_id = old.book_id;
END;

CREATE TRIGGER IF NOT EXISTS quick_search_highlights_insert
AFTER INSERT ON annotations
WHEN new.author = 'user'
  AND coalesce(json_extract(new.anchor, '$.exact'), '') <> ''
BEGIN
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES ('highlight', new.id, json_extract(new.anchor, '$.exact'));
END;

CREATE TRIGGER IF NOT EXISTS quick_search_highlights_update
AFTER UPDATE OF author, anchor ON annotations BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'highlight' AND item_id = old.id;
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  SELECT 'highlight', new.id, json_extract(new.anchor, '$.exact')
  WHERE new.author = 'user'
    AND coalesce(json_extract(new.anchor, '$.exact'), '') <> '';
END;

CREATE TRIGGER IF NOT EXISTS quick_search_distillations_insert
AFTER INSERT ON annotations
WHEN new.distillation_status = 'published'
  AND coalesce(new.distillation_content, '') <> ''
BEGIN
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES ('distillation', new.id, new.distillation_content);
END;

CREATE TRIGGER IF NOT EXISTS quick_search_distillations_update
AFTER UPDATE OF distillation_status, distillation_content ON annotations BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'distillation' AND item_id = old.id;
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  SELECT 'distillation', new.id, new.distillation_content
  WHERE new.distillation_status = 'published'
    AND coalesce(new.distillation_content, '') <> '';
END;

CREATE TRIGGER IF NOT EXISTS quick_search_annotations_delete
AFTER DELETE ON annotations BEGIN
  DELETE FROM quick_search_fts
  WHERE bucket IN ('highlight', 'distillation') AND item_id = old.id;
END;

CREATE TRIGGER IF NOT EXISTS quick_search_thoughts_insert
AFTER INSERT ON comments
WHEN new.author = 'user'
  AND new.reply_to IS NULL
  AND coalesce(new.pending, 0) = 0
BEGIN
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES ('thought', new.id, new.content);
END;

CREATE TRIGGER IF NOT EXISTS quick_search_thoughts_update
AFTER UPDATE OF author, reply_to, pending, content ON comments BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'thought' AND item_id = old.id;
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  SELECT 'thought', new.id, new.content
  WHERE new.author = 'user'
    AND new.reply_to IS NULL
    AND coalesce(new.pending, 0) = 0;
END;

CREATE TRIGGER IF NOT EXISTS quick_search_thoughts_delete
AFTER DELETE ON comments BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'thought' AND item_id = old.id;
END;

CREATE TRIGGER IF NOT EXISTS quick_search_weread_highlights_insert
AFTER INSERT ON weread_highlights BEGIN
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES ('weread_highlight', new.bookmark_id, new.mark_text);
END;

CREATE TRIGGER IF NOT EXISTS quick_search_weread_highlights_update
AFTER UPDATE OF mark_text ON weread_highlights BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'weread_highlight' AND item_id = old.bookmark_id;
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES ('weread_highlight', new.bookmark_id, new.mark_text);
END;

CREATE TRIGGER IF NOT EXISTS quick_search_weread_highlights_delete
AFTER DELETE ON weread_highlights BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'weread_highlight' AND item_id = old.bookmark_id;
END;

CREATE TRIGGER IF NOT EXISTS quick_search_weread_thoughts_insert
AFTER INSERT ON weread_thoughts BEGIN
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES ('weread_thought', new.review_id, new.content);
END;

CREATE TRIGGER IF NOT EXISTS quick_search_weread_thoughts_update
AFTER UPDATE OF content ON weread_thoughts BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'weread_thought' AND item_id = old.review_id;
  INSERT INTO quick_search_fts (bucket, item_id, search_text)
  VALUES ('weread_thought', new.review_id, new.content);
END;

CREATE TRIGGER IF NOT EXISTS quick_search_weread_thoughts_delete
AFTER DELETE ON weread_thoughts BEGIN
  DELETE FROM quick_search_fts WHERE bucket = 'weread_thought' AND item_id = old.review_id;
END;

INSERT INTO quick_search_fts (bucket, item_id, search_text)
SELECT
  'article',
  id,
  (case when source_type = 'ebook'
    then coalesce(nullif(json_extract(ebook_metadata, '$.displayTitle'), ''), title)
    else title end) || coalesce(' · ' || byline, '')
FROM articles;

INSERT INTO quick_search_fts (bucket, item_id, search_text)
SELECT 'collection', id, name
FROM collections;

INSERT INTO quick_search_fts (bucket, item_id, search_text)
SELECT 'weread_book', book_id, title || coalesce(' · ' || author, '')
FROM weread_books;

INSERT INTO quick_search_fts (bucket, item_id, search_text)
SELECT 'highlight', id, json_extract(anchor, '$.exact')
FROM annotations
WHERE author = 'user'
  AND coalesce(json_extract(anchor, '$.exact'), '') <> '';

INSERT INTO quick_search_fts (bucket, item_id, search_text)
SELECT 'thought', id, content
FROM comments
WHERE author = 'user'
  AND reply_to IS NULL
  AND coalesce(pending, 0) = 0;

INSERT INTO quick_search_fts (bucket, item_id, search_text)
SELECT 'distillation', id, distillation_content
FROM annotations
WHERE distillation_status = 'published'
  AND coalesce(distillation_content, '') <> '';

INSERT INTO quick_search_fts (bucket, item_id, search_text)
SELECT 'weread_highlight', bookmark_id, mark_text
FROM weread_highlights;

INSERT INTO quick_search_fts (bucket, item_id, search_text)
SELECT 'weread_thought', review_id, content
FROM weread_thoughts;
`,
  },
];

type MigrationDatabase = {
  exec(sql: string): unknown;
  prepare(sql: string): { all(): unknown[] };
};

type DataMigrationDatabase = {
  prepare(sql: string): {
    all(...params: string[]): unknown[];
    get(...params: string[]): unknown;
    run(...params: string[]): unknown;
  };
};

// Early EPUB imports inlined chapter images as data URIs. The reader shows images from the source
// file, so these only slow every full article read. Quotes are JSON-escaped because the column is
// edited as raw text: a malformed row stays untouched instead of failing startup on JSON.parse.
const LEGACY_CHAPTER_IMAGE_SOURCE = /(<(?:img|image)\b[^>]*?)\s+(?:src|href)=\\"data:[^"\\]*\\"/gi;

function stripLegacyEbookChapterImages(database: DataMigrationDatabase) {
  const readChapters = database.prepare(
    'SELECT ebook_chapters FROM article_bodies WHERE article_id = ?',
  );
  const writeChapters = database.prepare(
    'UPDATE article_bodies SET ebook_chapters = ? WHERE article_id = ?',
  );
  const rows = database
    .prepare("SELECT article_id FROM article_bodies WHERE ebook_chapters LIKE '%data:image/%'")
    .all();
  for (const row of rows) {
    const articleId = stringField(recordField(row, 'article_id'));
    const chapters = stringField(recordField(readChapters.get(articleId), 'ebook_chapters'));
    writeChapters.run(chapters.replace(LEGACY_CHAPTER_IMAGE_SOURCE, '$1'), articleId);
  }
}

export function ensureAdditiveSchemaColumns(database: MigrationDatabase) {
  const existingColumns = new Set(
    database
      .prepare('PRAGMA table_info(app_settings)')
      .all()
      .map((row) => stringField(recordField(row, 'name'))),
  );
  const added: string[] = [];
  for (const column of [
    {
      name: 'bilingual_translation_provider_id',
      sql: 'ALTER TABLE app_settings ADD COLUMN bilingual_translation_provider_id TEXT',
    },
    {
      name: 'bilingual_translation_target_language',
      sql: 'ALTER TABLE app_settings ADD COLUMN bilingual_translation_target_language TEXT',
    },
    {
      name: 'bilingual_translation_style',
      sql: 'ALTER TABLE app_settings ADD COLUMN bilingual_translation_style TEXT',
    },
    {
      name: 'bilingual_translation_ai_context_aware',
      sql: 'ALTER TABLE app_settings ADD COLUMN bilingual_translation_ai_context_aware INTEGER',
    },
    {
      name: 'app_lock_enabled',
      sql: 'ALTER TABLE app_settings ADD COLUMN app_lock_enabled INTEGER NOT NULL DEFAULT 0',
    },
    {
      name: 'app_lock_locked',
      sql: 'ALTER TABLE app_settings ADD COLUMN app_lock_locked INTEGER NOT NULL DEFAULT 0',
    },
    {
      name: 'app_lock_lock_on_startup',
      sql: 'ALTER TABLE app_settings ADD COLUMN app_lock_lock_on_startup INTEGER NOT NULL DEFAULT 0',
    },
    {
      name: 'app_lock_shortcut',
      sql: 'ALTER TABLE app_settings ADD COLUMN app_lock_shortcut TEXT',
    },
    {
      name: 'telemetry_enabled',
      sql: 'ALTER TABLE app_settings ADD COLUMN telemetry_enabled INTEGER NOT NULL DEFAULT 1',
    },
  ]) {
    if (existingColumns.has(column.name)) continue;
    database.exec(column.sql);
    added.push(`app_settings.${column.name}`);
  }
  return added;
}
