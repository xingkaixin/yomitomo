package store

// The IDs and statements match the released Electron migration history. Keep them append-only.
var migrations = []struct {
	id         string
	statements []string
}{
	{"0001_initial", []string{
		`CREATE TABLE IF NOT EXISTS user_profiles (
  id TEXT PRIMARY KEY NOT NULL,
  nickname TEXT NOT NULL,
  username TEXT NOT NULL,
  avatar TEXT NOT NULL,
  annotation_color TEXT NOT NULL,
  updated_at TEXT NOT NULL
);`,
		`CREATE TABLE IF NOT EXISTS providers (
  id TEXT PRIMARY KEY NOT NULL,
  name TEXT NOT NULL,
  type TEXT NOT NULL,
  base_url TEXT NOT NULL,
  api_key TEXT NOT NULL,
  model_name TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);`,
		`CREATE TABLE IF NOT EXISTS agents (
  id TEXT PRIMARY KEY NOT NULL,
  provider_id TEXT NOT NULL REFERENCES providers(id) ON DELETE cascade,
  nickname TEXT NOT NULL,
  username TEXT NOT NULL,
  avatar TEXT NOT NULL,
  annotation_color TEXT NOT NULL,
  soul TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);`,
		`CREATE TABLE IF NOT EXISTS articles (
  id TEXT PRIMARY KEY NOT NULL,
  url TEXT NOT NULL,
  canonical_url TEXT NOT NULL,
  title TEXT NOT NULL,
  byline TEXT,
  excerpt TEXT,
  content_hash TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);`,
		`CREATE TABLE IF NOT EXISTS annotations (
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
);`,
		`CREATE TABLE IF NOT EXISTS comments (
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
);`,
		`CREATE INDEX IF NOT EXISTS articles_updated_at_idx ON articles(updated_at);`,
		`CREATE INDEX IF NOT EXISTS articles_canonical_url_idx ON articles(canonical_url);`,
		`CREATE INDEX IF NOT EXISTS annotations_article_id_idx ON annotations(article_id);`,
		`CREATE INDEX IF NOT EXISTS annotations_updated_at_idx ON annotations(updated_at);`,
		`CREATE INDEX IF NOT EXISTS comments_annotation_id_idx ON comments(annotation_id);`,
		`CREATE INDEX IF NOT EXISTS comments_created_at_idx ON comments(created_at);`,
	}},
	{"0002_annotation_type_density", []string{
		`ALTER TABLE agents ADD COLUMN annotation_density TEXT NOT NULL DEFAULT 'medium';`,
		`ALTER TABLE annotations ADD COLUMN annotation_type TEXT;`,
	}},
	{"0003_agent_temperature", []string{
		`ALTER TABLE agents ADD COLUMN temperature REAL NOT NULL DEFAULT 0.5;`,
	}},
	{"0004_article_content_html", []string{
		`ALTER TABLE articles ADD COLUMN content_html TEXT;`,
	}},
	{"0005_settings_reading_card", []string{
		`CREATE TABLE IF NOT EXISTS app_settings (
  id TEXT PRIMARY KEY NOT NULL,
  default_provider_id TEXT,
  updated_at TEXT NOT NULL
);`,
		`INSERT OR IGNORE INTO app_settings (id, default_provider_id, updated_at)
VALUES ('default', NULL, datetime('now'));`,
		`ALTER TABLE articles ADD COLUMN reading_card_id TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_card_markdown TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_card_sections TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_card_provider_id TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_card_provider_name TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_card_model_name TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_card_created_at TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_card_updated_at TEXT;`,
	}},
	{"0006_agent_kind", []string{
		`ALTER TABLE agents ADD COLUMN kind TEXT NOT NULL DEFAULT 'annotation';`,
	}},
	{"0007_reading_card_review", []string{
		`ALTER TABLE articles ADD COLUMN reading_card_review_id TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_card_review_results TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_card_review_created_at TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_card_review_updated_at TEXT;`,
	}},
	{"0008_reading_deliberation", []string{
		`ALTER TABLE articles ADD COLUMN reading_deliberation_id TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_deliberation_markdown TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_deliberation_sections TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_deliberation_provider_id TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_deliberation_provider_name TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_deliberation_model_name TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_deliberation_created_at TEXT;`,
		`ALTER TABLE articles ADD COLUMN reading_deliberation_updated_at TEXT;`,
	}},
	{"0009_provider_presets_reasoning", []string{
		`ALTER TABLE providers ADD COLUMN preset_id TEXT;`,
		`ALTER TABLE providers ADD COLUMN logo TEXT;`,
		`ALTER TABLE providers ADD COLUMN reasoning_effort TEXT;`,
		`UPDATE providers SET type = 'openai-chat' WHERE type = 'openai';`,
	}},
	{"0010_provider_model_names", []string{
		`ALTER TABLE providers ADD COLUMN model_names TEXT;`,
	}},
	{"0011_provider_model_input_mode", []string{
		`ALTER TABLE providers ADD COLUMN model_input_mode TEXT NOT NULL DEFAULT 'list';`,
	}},
	{"0012_reading_intent", []string{
		`ALTER TABLE annotations ADD COLUMN reading_intent TEXT;`,
		`ALTER TABLE comments ADD COLUMN reading_intent TEXT;`,
	}},
	{"0013_question_status", []string{
		`ALTER TABLE annotations ADD COLUMN question_status TEXT;`,
		`ALTER TABLE comments ADD COLUMN question_status TEXT;`,
	}},
	{"0014_article_cover_metadata", []string{
		`ALTER TABLE articles ADD COLUMN site_name TEXT;`,
		`ALTER TABLE articles ADD COLUMN site_icon_url TEXT;`,
		`ALTER TABLE articles ADD COLUMN lead_image_url TEXT;`,
		`ALTER TABLE articles ADD COLUMN theme_color TEXT;`,
	}},
	{"0015_save_article_images", []string{
		`ALTER TABLE app_settings ADD COLUMN save_article_images INTEGER NOT NULL DEFAULT 0;`,
	}},
	{"0016_agent_presets_enabled", []string{
		`ALTER TABLE agents ADD COLUMN preset_id TEXT;`,
		`ALTER TABLE agents ADD COLUMN enabled INTEGER NOT NULL DEFAULT 1;`,
	}},
	{"0017_task_provider_routes", []string{
		`ALTER TABLE app_settings ADD COLUMN reading_assistant_provider_id TEXT;`,
		`ALTER TABLE app_settings ADD COLUMN review_assistant_provider_id TEXT;`,
		`ALTER TABLE app_settings ADD COLUMN reading_note_provider_id TEXT;`,
		`UPDATE app_settings
SET
  reading_assistant_provider_id = default_provider_id,
  review_assistant_provider_id = default_provider_id,
  reading_note_provider_id = default_provider_id
WHERE default_provider_id IS NOT NULL;`,
	}},
	{"0018_onboarding_completed_at", []string{
		`ALTER TABLE app_settings ADD COLUMN onboarding_completed_at TEXT;`,
	}},
	{"0019_message_send_shortcut", []string{
		`ALTER TABLE app_settings ADD COLUMN message_send_shortcut TEXT NOT NULL DEFAULT 'enter';`,
	}},
	{"0020_focus_co_reading_plan", []string{
		`ALTER TABLE articles ADD COLUMN focus_co_reading_plan TEXT;`,
	}},
	{"0021_selection_action_shortcuts", []string{
		`ALTER TABLE app_settings ADD COLUMN selection_action_shortcuts TEXT;`,
		`UPDATE app_settings
SET selection_action_shortcuts = '{"copy":"C","annotate":"A"}'
WHERE selection_action_shortcuts IS NULL;`,
	}},
	{"0022_article_ebook_source", []string{
		`ALTER TABLE articles ADD COLUMN source_type TEXT NOT NULL DEFAULT 'web';`,
		`ALTER TABLE articles ADD COLUMN ebook_metadata TEXT;`,
		`ALTER TABLE articles ADD COLUMN ebook_chapters TEXT;`,
	}},
	{"0023_article_reading_progress", []string{
		`ALTER TABLE articles ADD COLUMN reading_progress TEXT;`,
	}},
	{"0024_article_ebook_index", []string{
		`ALTER TABLE articles ADD COLUMN ebook_index TEXT;`,
	}},
	{"0025_annotation_generation_fields", []string{
		`ALTER TABLE annotations ADD COLUMN move_type TEXT;`,
		`ALTER TABLE annotations ADD COLUMN why_here TEXT;`,
		`ALTER TABLE annotations ADD COLUMN evidence_used TEXT;`,
		`ALTER TABLE annotations ADD COLUMN confidence TEXT;`,
		`ALTER TABLE annotations ADD COLUMN should_show INTEGER;`,
	}},
	{"0026_provider_api_key_ref", []string{
		`ALTER TABLE providers ADD COLUMN api_key_ref TEXT;`,
	}},
	{"0027_reading_receipt_state", []string{
		`ALTER TABLE articles ADD COLUMN reading_receipt_state TEXT;`,
	}},
	{"0027_remove_reading_outputs", []string{
		`ALTER TABLE app_settings DROP COLUMN reading_note_provider_id;`,
		`ALTER TABLE articles DROP COLUMN reading_card_id;`,
		`ALTER TABLE articles DROP COLUMN reading_card_markdown;`,
		`ALTER TABLE articles DROP COLUMN reading_card_sections;`,
		`ALTER TABLE articles DROP COLUMN reading_card_provider_id;`,
		`ALTER TABLE articles DROP COLUMN reading_card_provider_name;`,
		`ALTER TABLE articles DROP COLUMN reading_card_model_name;`,
		`ALTER TABLE articles DROP COLUMN reading_card_created_at;`,
		`ALTER TABLE articles DROP COLUMN reading_card_updated_at;`,
		`ALTER TABLE articles DROP COLUMN reading_card_review_id;`,
		`ALTER TABLE articles DROP COLUMN reading_card_review_results;`,
		`ALTER TABLE articles DROP COLUMN reading_card_review_created_at;`,
		`ALTER TABLE articles DROP COLUMN reading_card_review_updated_at;`,
		`ALTER TABLE articles DROP COLUMN reading_deliberation_id;`,
		`ALTER TABLE articles DROP COLUMN reading_deliberation_markdown;`,
		`ALTER TABLE articles DROP COLUMN reading_deliberation_sections;`,
		`ALTER TABLE articles DROP COLUMN reading_deliberation_provider_id;`,
		`ALTER TABLE articles DROP COLUMN reading_deliberation_provider_name;`,
		`ALTER TABLE articles DROP COLUMN reading_deliberation_model_name;`,
		`ALTER TABLE articles DROP COLUMN reading_deliberation_created_at;`,
		`ALTER TABLE articles DROP COLUMN reading_deliberation_updated_at;`,
	}},
	{"0028_remove_question_status", []string{
		`ALTER TABLE annotations DROP COLUMN question_status;`,
		`ALTER TABLE comments DROP COLUMN question_status;`,
	}},
	{"0029_comment_review_label", []string{
		`ALTER TABLE comments ADD COLUMN review_label TEXT;`,
	}},
	{"0030_log_retention_days", []string{
		`ALTER TABLE app_settings ADD COLUMN log_retention_days INTEGER;`,
	}},
	{"0031_article_summary_cover_index", []string{
		`CREATE INDEX IF NOT EXISTS articles_summary_cover_idx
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
);`,
	}},
	{"0032_article_pdf_metadata", []string{
		`ALTER TABLE articles ADD COLUMN pdf_metadata TEXT;`,
		`DROP INDEX IF EXISTS articles_summary_cover_idx;`,
		`CREATE INDEX IF NOT EXISTS articles_summary_cover_idx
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
);`,
	}},
	{"0033_weread_sync", []string{
		`CREATE TABLE IF NOT EXISTS weread_accounts (
  id TEXT PRIMARY KEY NOT NULL,
  api_key_ref TEXT,
  open_method TEXT NOT NULL DEFAULT 'deeplink',
  skill_version TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'idle',
  message TEXT,
  last_sync_at TEXT,
  last_test_at TEXT,
  updated_at TEXT NOT NULL
);`,
		`CREATE TABLE IF NOT EXISTS weread_books (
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
);`,
		`CREATE TABLE IF NOT EXISTS weread_chapters (
  book_id TEXT NOT NULL,
  chapter_uid INTEGER NOT NULL,
  chapter_idx INTEGER NOT NULL DEFAULT 0,
  title TEXT NOT NULL,
  level INTEGER NOT NULL DEFAULT 1,
  word_count INTEGER
);`,
		`CREATE TABLE IF NOT EXISTS weread_highlights (
  bookmark_id TEXT PRIMARY KEY NOT NULL,
  book_id TEXT NOT NULL,
  chapter_uid INTEGER NOT NULL,
  chapter_idx INTEGER,
  range TEXT,
  mark_text TEXT NOT NULL,
  color_style INTEGER,
  create_time INTEGER NOT NULL DEFAULT 0
);`,
		`CREATE TABLE IF NOT EXISTS weread_thoughts (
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
);`,
		`CREATE INDEX IF NOT EXISTS weread_books_updated_at_idx ON weread_books(updated_at);`,
		`CREATE INDEX IF NOT EXISTS weread_books_sort_idx ON weread_books(sort);`,
		`CREATE INDEX IF NOT EXISTS weread_chapters_book_idx ON weread_chapters(book_id, chapter_idx);`,
		`CREATE INDEX IF NOT EXISTS weread_chapters_uid_idx ON weread_chapters(book_id, chapter_uid);`,
		`CREATE INDEX IF NOT EXISTS weread_highlights_book_idx ON weread_highlights(book_id, chapter_uid);`,
		`CREATE INDEX IF NOT EXISTS weread_thoughts_book_idx ON weread_thoughts(book_id, chapter_uid);`,
	}},
	{"0034_weread_reading_stats", []string{
		`ALTER TABLE weread_books ADD COLUMN reading_time INTEGER;`,
		`CREATE TABLE IF NOT EXISTS weread_reading_stats (
  id TEXT PRIMARY KEY NOT NULL,
  mode TEXT NOT NULL,
  period_start INTEGER NOT NULL,
  source_base_time INTEGER,
  payload TEXT NOT NULL,
  fetched_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);`,
		`CREATE INDEX IF NOT EXISTS weread_reading_stats_period_idx
ON weread_reading_stats(mode, period_start);`,
		`CREATE INDEX IF NOT EXISTS weread_reading_stats_fetched_at_idx
ON weread_reading_stats(fetched_at);`,
	}},
	{"0035_reading_memory_tape", []string{
		`CREATE TABLE IF NOT EXISTS reading_memory_entries (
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
);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_article_idx
ON reading_memory_entries(article_id, created_at);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_location_idx
ON reading_memory_entries(article_id, chapter_id, segment_id, text_start);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_source_idx
ON reading_memory_entries(article_id, source_type, source_id);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_annotation_source_idx
ON reading_memory_entries(article_id, source_annotation_id);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_comment_source_idx
ON reading_memory_entries(article_id, source_comment_id);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_active_kind_idx
ON reading_memory_entries(article_id, kind, scope, visibility, deleted_at);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS reading_memory_entry_fts
USING fts5(
  entry_id UNINDEXED,
  article_id UNINDEXED,
  kind UNINDEXED,
  scope UNINDEXED,
  search_text,
  tokenize = 'unicode61'
);`,
		`CREATE TABLE IF NOT EXISTS reading_memory_projections (
  id TEXT PRIMARY KEY NOT NULL,
  article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  view_type TEXT NOT NULL,
  view_key TEXT NOT NULL,
  payload TEXT NOT NULL,
  source_entry_ids TEXT NOT NULL,
  updated_at TEXT NOT NULL
);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_projection_article_idx
ON reading_memory_projections(article_id);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS reading_memory_projection_key_idx
ON reading_memory_projections(article_id, view_type, view_key);`,
	}},
	{"0036_reading_memory_agent_lookup", []string{
		`CREATE INDEX IF NOT EXISTS reading_memory_agent_lookup_idx
ON reading_memory_entries(article_id, agent_id, visibility, deleted_at, created_at);`,
	}},
	{"0037_developer_mode_setting", []string{
		`ALTER TABLE app_settings ADD COLUMN developer_mode_enabled INTEGER NOT NULL DEFAULT 0;`,
	}},
	{"0038_assistant_execution_runtime", []string{
		`ALTER TABLE app_settings ADD COLUMN assistant_execution_mode TEXT NOT NULL DEFAULT 'fast_response';`,
		`CREATE TABLE IF NOT EXISTS assistant_execution_runs (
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
);`,
		`CREATE INDEX IF NOT EXISTS assistant_execution_runs_agent_idx
ON assistant_execution_runs(agent_id, created_at);`,
		`CREATE INDEX IF NOT EXISTS assistant_execution_runs_provider_model_idx
ON assistant_execution_runs(provider_id, model_name, created_at);`,
	}},
	{"0039_model_price_records", []string{
		`CREATE TABLE IF NOT EXISTS model_price_records (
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
);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS model_price_records_provider_model_idx
ON model_price_records(provider_id, model_id);`,
		`CREATE INDEX IF NOT EXISTS model_price_records_updated_at_idx
ON model_price_records(updated_at);`,
	}},
	{"0040_theme_setting", []string{
		`ALTER TABLE app_settings ADD COLUMN theme_id TEXT;`,
	}},
	{"0041_library_page_size_setting", []string{
		`ALTER TABLE app_settings ADD COLUMN library_page_size INTEGER;`,
	}},
	{"0042_annotation_memory_backfill_marker", []string{
		`ALTER TABLE app_settings ADD COLUMN annotation_memory_backfill_version TEXT;`,
	}},
	{"0043_annotation_distillation", []string{
		`ALTER TABLE annotations ADD COLUMN distillation_status TEXT;`,
		`ALTER TABLE annotations ADD COLUMN distillation_content TEXT;`,
		`ALTER TABLE annotations ADD COLUMN distillation_published_at TEXT;`,
		`ALTER TABLE annotations ADD COLUMN distillation_updated_at TEXT;`,
		`ALTER TABLE annotations ADD COLUMN distillation_review_sessions TEXT;`,
	}},
	{"0044_comment_assistant_progress", []string{
		`ALTER TABLE comments ADD COLUMN assistant_progress TEXT;`,
	}},
	{"0045_library_content_sources", []string{
		`ALTER TABLE app_settings ADD COLUMN library_content_sources TEXT;`,
	}},
	{"0046_last_seen_version", []string{
		`ALTER TABLE app_settings ADD COLUMN last_seen_version TEXT;`,
	}},
	{"0047_assistant_execution_created_at_idx", []string{
		`CREATE INDEX IF NOT EXISTS assistant_execution_runs_created_at_idx
ON assistant_execution_runs(created_at);`,
	}},
	{"0048_article_reader_chat_state", []string{
		`ALTER TABLE articles ADD COLUMN reader_chat_state TEXT;`,
	}},
	{"0049_ui_language_setting", []string{
		`ALTER TABLE app_settings ADD COLUMN ui_language TEXT NOT NULL DEFAULT 'zh-CN';`,
	}},
	{"0050_sound_effect_settings", []string{
		`ALTER TABLE app_settings ADD COLUMN sound_effects_enabled INTEGER NOT NULL DEFAULT 1;`,
		`ALTER TABLE app_settings ADD COLUMN sound_effects_volume REAL NOT NULL DEFAULT 0.7;`,
	}},
	{"0051_article_translations", []string{
		`ALTER TABLE app_settings ADD COLUMN bilingual_translation_provider_id TEXT;`,
		`ALTER TABLE app_settings ADD COLUMN bilingual_translation_target_language TEXT;`,
		`CREATE TABLE IF NOT EXISTS article_translations (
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
);`,
		`CREATE INDEX IF NOT EXISTS article_translations_article_idx
ON article_translations(article_id, updated_at);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS article_translations_current_idx
ON article_translations(article_id, source_content_hash, target_language, prompt_version);`,
		`CREATE TABLE IF NOT EXISTS article_translation_segments (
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
);`,
		`CREATE INDEX IF NOT EXISTS article_translation_segments_translation_idx
ON article_translation_segments(translation_id, order_index);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS article_translation_segments_block_idx
ON article_translation_segments(translation_id, source_block_id);`,
	}},
	{"0052_app_lock_settings", []string{
		`ALTER TABLE app_settings ADD COLUMN app_lock_enabled INTEGER NOT NULL DEFAULT 0;`,
		`ALTER TABLE app_settings ADD COLUMN app_lock_locked INTEGER NOT NULL DEFAULT 0;`,
		`ALTER TABLE app_settings ADD COLUMN app_lock_lock_on_startup INTEGER NOT NULL DEFAULT 0;`,
		`ALTER TABLE app_settings ADD COLUMN app_lock_shortcut TEXT;`,
	}},
	{"0053_local_network_article_import_setting", []string{
		`ALTER TABLE app_settings ADD COLUMN allow_local_network_article_import INTEGER NOT NULL DEFAULT 0;`,
	}},
	{"0054_library_collections_pins", []string{
		`CREATE TABLE IF NOT EXISTS collections (
  id TEXT PRIMARY KEY NOT NULL,
  name TEXT NOT NULL,
  desc TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);`,
		`CREATE TABLE IF NOT EXISTS collection_members (
  collection_id TEXT NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
  member_kind TEXT NOT NULL,
  member_id TEXT NOT NULL,
  added_at TEXT NOT NULL
);`,
		`CREATE TABLE IF NOT EXISTS library_pins (
  target_kind TEXT NOT NULL,
  target_id TEXT NOT NULL,
  pinned_at TEXT NOT NULL
);`,
		`CREATE INDEX IF NOT EXISTS collections_updated_at_idx
ON collections(updated_at);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS collection_members_unique_idx
ON collection_members(collection_id, member_kind, member_id);`,
		`CREATE INDEX IF NOT EXISTS collection_members_collection_idx
ON collection_members(collection_id, added_at);`,
		`CREATE INDEX IF NOT EXISTS collection_members_member_idx
ON collection_members(member_kind, member_id);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS library_pins_unique_idx
ON library_pins(target_kind, target_id);`,
		`CREATE INDEX IF NOT EXISTS library_pins_pinned_at_idx
ON library_pins(pinned_at);`,
	}},
	{"0055_weread_sync_mode", []string{
		`ALTER TABLE weread_accounts ADD COLUMN sync_mode TEXT NOT NULL DEFAULT 'manual';`,
	}},
	{"0056_telemetry_settings", []string{
		`ALTER TABLE app_settings ADD COLUMN telemetry_enabled INTEGER NOT NULL DEFAULT 1;`,
		`CREATE TABLE IF NOT EXISTS telemetry_state (
  id TEXT PRIMARY KEY NOT NULL,
  install_id TEXT NOT NULL,
  last_heartbeat_day TEXT,
  updated_at TEXT NOT NULL
);`,
	}},
	{"0057_ebook_content_html_cleanup", []string{
		`UPDATE articles SET content_html = NULL WHERE source_type = 'ebook';`,
	}},
	{"0058_annotation_avatar_cleanup", []string{
		`UPDATE annotations SET agent_avatar = NULL, user_avatar = NULL;`,
		`UPDATE comments SET agent_avatar = NULL, user_avatar = NULL;`,
	}},
	{"0059_database_maintenance_state", []string{
		`CREATE TABLE IF NOT EXISTS database_maintenance_state (
  id TEXT PRIMARY KEY NOT NULL,
  last_vacuum_at TEXT,
  updated_at TEXT NOT NULL
);`,
	}},
	{"0060_article_text_metadata", []string{
		`ALTER TABLE articles ADD COLUMN text_metadata TEXT;`,
	}},
	{"0061_secret_deletion_tasks", []string{
		`CREATE TABLE IF NOT EXISTS secret_deletion_tasks (
  secret_ref TEXT PRIMARY KEY NOT NULL,
  created_at TEXT NOT NULL
);`,
	}},
	{"0062_library_catalog_index", []string{
		`CREATE INDEX IF NOT EXISTS articles_library_catalog_idx
ON articles(source_type, created_at DESC, title, id);`,
	}},
	{"0063_library_catalog_search", []string{
		`CREATE VIRTUAL TABLE IF NOT EXISTS library_catalog_fts USING fts5(
  kind UNINDEXED,
  id UNINDEXED,
  search_text,
  tokenize='trigram'
);`,
		`CREATE TRIGGER IF NOT EXISTS library_catalog_articles_insert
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
END;`,
		`CREATE TRIGGER IF NOT EXISTS library_catalog_articles_update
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
END;`,
		`CREATE TRIGGER IF NOT EXISTS library_catalog_articles_delete
AFTER DELETE ON articles BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'article' AND id = old.id;
END;`,
		`CREATE TRIGGER IF NOT EXISTS library_catalog_weread_insert
AFTER INSERT ON weread_books BEGIN
  INSERT INTO library_catalog_fts (kind, id, search_text)
  VALUES (
    'weread',
    new.book_id,
    coalesce(new.title, '') || ' ' || coalesce(new.author, '') || ' ' || coalesce(new.intro, '')
  );
END;`,
		`CREATE TRIGGER IF NOT EXISTS library_catalog_weread_update
AFTER UPDATE OF title, author, intro ON weread_books BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'weread' AND id = old.book_id;
  INSERT INTO library_catalog_fts (kind, id, search_text)
  VALUES (
    'weread',
    new.book_id,
    coalesce(new.title, '') || ' ' || coalesce(new.author, '') || ' ' || coalesce(new.intro, '')
  );
END;`,
		`CREATE TRIGGER IF NOT EXISTS library_catalog_weread_delete
AFTER DELETE ON weread_books BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'weread' AND id = old.book_id;
END;`,
		`CREATE TRIGGER IF NOT EXISTS library_catalog_collections_insert
AFTER INSERT ON collections BEGIN
  INSERT INTO library_catalog_fts (kind, id, search_text)
  VALUES ('collection', new.id, coalesce(new.name, '') || ' ' || coalesce(new.desc, ''));
END;`,
		`CREATE TRIGGER IF NOT EXISTS library_catalog_collections_update
AFTER UPDATE OF name, desc ON collections BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'collection' AND id = old.id;
  INSERT INTO library_catalog_fts (kind, id, search_text)
  VALUES ('collection', new.id, coalesce(new.name, '') || ' ' || coalesce(new.desc, ''));
END;`,
		`CREATE TRIGGER IF NOT EXISTS library_catalog_collections_delete
AFTER DELETE ON collections BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'collection' AND id = old.id;
END;`,
		`INSERT INTO library_catalog_fts (kind, id, search_text)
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
FROM articles;`,
		`INSERT INTO library_catalog_fts (kind, id, search_text)
SELECT
  'weread',
  book_id,
  coalesce(title, '') || ' ' || coalesce(author, '') || ' ' || coalesce(intro, '')
FROM weread_books;`,
		`INSERT INTO library_catalog_fts (kind, id, search_text)
SELECT 'collection', id, coalesce(name, '') || ' ' || coalesce(desc, '')
FROM collections;`,
	}},
	{"0064_distillation_library_search", []string{
		`CREATE INDEX IF NOT EXISTS annotations_distillation_library_idx
ON annotations(distillation_status, distillation_updated_at DESC, id);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS distillation_library_fts USING fts5(
  annotation_id UNINDEXED,
  article_id UNINDEXED,
  search_text,
  tokenize='trigram'
);`,
		`CREATE TRIGGER IF NOT EXISTS distillation_library_insert
AFTER INSERT ON annotations
WHEN new.distillation_status = 'published'
  AND trim(coalesce(new.distillation_content, '')) <> ''
BEGIN
  INSERT INTO distillation_library_fts (annotation_id, article_id, search_text)
  VALUES (new.id, new.article_id, new.distillation_content);
END;`,
		`CREATE TRIGGER IF NOT EXISTS distillation_library_update
AFTER UPDATE OF article_id, distillation_status, distillation_content ON annotations
BEGIN
  DELETE FROM distillation_library_fts WHERE annotation_id = old.id;
  INSERT INTO distillation_library_fts (annotation_id, article_id, search_text)
  SELECT new.id, new.article_id, new.distillation_content
  WHERE new.distillation_status = 'published'
    AND trim(coalesce(new.distillation_content, '')) <> '';
END;`,
		`CREATE TRIGGER IF NOT EXISTS distillation_library_delete
AFTER DELETE ON annotations BEGIN
  DELETE FROM distillation_library_fts WHERE annotation_id = old.id;
END;`,
		`INSERT INTO distillation_library_fts (annotation_id, article_id, search_text)
SELECT id, article_id, distillation_content
FROM annotations
WHERE distillation_status = 'published'
  AND trim(coalesce(distillation_content, '')) <> '';`,
	}},
	{"0065_ebook_translation_scope", []string{
		`ALTER TABLE article_translations
ADD COLUMN source_id TEXT NOT NULL DEFAULT 'article';`,
		`DROP INDEX IF EXISTS article_translations_current_idx;`,
		`CREATE UNIQUE INDEX article_translations_current_idx
ON article_translations(
  article_id,
  source_id,
  source_content_hash,
  target_language,
  prompt_version
);`,
	}},
	{"0066_article_source_cleanup_tasks", []string{
		`CREATE TABLE IF NOT EXISTS article_source_cleanup_tasks (
  article_id TEXT PRIMARY KEY NOT NULL,
  source_type TEXT NOT NULL,
  created_at TEXT NOT NULL
);`,
	}},
	{"0067_reading_memory_projection_jobs", []string{
		`CREATE TABLE IF NOT EXISTS reading_memory_projection_jobs (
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
);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_projection_jobs_queue_idx
ON reading_memory_projection_jobs(queued_at, target_type, target_id);`,
	}},
	{"0068_reading_memory_evidence", []string{
		`ALTER TABLE reading_memory_projection_jobs
ADD COLUMN attempt_count INTEGER NOT NULL DEFAULT 0
  CONSTRAINT reading_memory_projection_jobs_attempt_count_check
  CHECK (attempt_count BETWEEN 0 AND 2147483647);`,
		`ALTER TABLE reading_memory_projection_jobs
ADD COLUMN available_at TEXT NOT NULL DEFAULT '';`,
		`ALTER TABLE reading_memory_projection_jobs
ADD COLUMN last_error_at TEXT;`,
		`UPDATE reading_memory_projection_jobs
SET available_at = queued_at
WHERE available_at = '';`,
		`CREATE INDEX IF NOT EXISTS reading_memory_projection_jobs_available_idx
ON reading_memory_projection_jobs(
  available_at,
  queued_at,
  target_type,
  target_id
);`,
		`CREATE TABLE IF NOT EXISTS reading_memory_evidence_receipts (
  target_type TEXT NOT NULL
    CONSTRAINT reading_memory_evidence_receipts_target_type_check
    CHECK (target_type = 'annotation_thread'),
  target_id TEXT NOT NULL,
  article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  source_version TEXT NOT NULL,
  projector_version TEXT NOT NULL,
  projected_at TEXT NOT NULL,
  CONSTRAINT reading_memory_evidence_receipts_pk PRIMARY KEY (target_type, target_id)
);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_evidence_receipts_article_idx
ON reading_memory_evidence_receipts(article_id, projector_version, target_id);`,
		`CREATE TABLE IF NOT EXISTS reading_memory_evidence_entries (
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
);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_evidence_entries_target_idx
ON reading_memory_evidence_entries(target_type, target_id);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_evidence_entries_article_idx
ON reading_memory_evidence_entries(
  article_id,
  projector_version,
  asset_type,
  source_updated_at DESC,
  id
);`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS reading_memory_evidence_fts USING fts5(
  entry_id UNINDEXED,
  article_id UNINDEXED,
  asset_type UNINDEXED,
  search_text,
  tokenize='trigram'
);`,
		`CREATE TRIGGER IF NOT EXISTS reading_memory_evidence_entries_insert
AFTER INSERT ON reading_memory_evidence_entries BEGIN
  INSERT INTO reading_memory_evidence_fts (entry_id, article_id, asset_type, search_text)
  VALUES (new.id, new.article_id, new.asset_type, new.search_text);
END;`,
		`CREATE TRIGGER IF NOT EXISTS reading_memory_evidence_entries_update
AFTER UPDATE OF id, article_id, asset_type, search_text ON reading_memory_evidence_entries BEGIN
  DELETE FROM reading_memory_evidence_fts WHERE entry_id = old.id;
  INSERT INTO reading_memory_evidence_fts (entry_id, article_id, asset_type, search_text)
  VALUES (new.id, new.article_id, new.asset_type, new.search_text);
END;`,
		`CREATE TRIGGER IF NOT EXISTS reading_memory_evidence_entries_delete
AFTER DELETE ON reading_memory_evidence_entries BEGIN
  DELETE FROM reading_memory_evidence_fts WHERE entry_id = old.id;
END;`,
	}},
	{"0069_reading_memory_vectors", []string{
		`CREATE TABLE IF NOT EXISTS reading_memory_evidence_vectors (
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
);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_evidence_vectors_model_idx
ON reading_memory_evidence_vectors(model_version, evidence_id);`,
		`CREATE TABLE IF NOT EXISTS reading_memory_semantic_state (
  id INTEGER PRIMARY KEY NOT NULL
    CONSTRAINT reading_memory_semantic_state_singleton_check CHECK (id = 1),
  active_model_version TEXT NOT NULL
);`,
	}},
	{"0070_reading_memory_remote_consent", []string{
		`ALTER TABLE app_settings ADD COLUMN reading_memory_remote_consent INTEGER NOT NULL DEFAULT 0;`,
	}},
	{"0071_reading_memory_reviews", []string{
		`ALTER TABLE comments ADD COLUMN asset_revision TEXT NOT NULL DEFAULT 'initial';`,
		`ALTER TABLE annotations ADD COLUMN distillation_revision TEXT NOT NULL DEFAULT 'initial';`,
		`UPDATE comments SET asset_revision = lower(hex(randomblob(16)));`,
		`UPDATE annotations SET distillation_revision = lower(hex(randomblob(16)));`,
		`CREATE TABLE reading_memory_reviews (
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
);`,
		`CREATE UNIQUE INDEX reading_memory_reviews_root_idx
ON reading_memory_reviews(asset_type, asset_id, asset_version)
WHERE previous_review_id IS NULL;`,
		`CREATE UNIQUE INDEX reading_memory_reviews_successor_idx
ON reading_memory_reviews(previous_review_id)
WHERE previous_review_id IS NOT NULL;`,
		`CREATE INDEX reading_memory_reviews_asset_idx
ON reading_memory_reviews(asset_type, asset_id, asset_version, created_at, id);`,
		`CREATE INDEX reading_memory_reviews_history_idx
ON reading_memory_reviews(asset_type, asset_id, created_at, id);`,
		`CREATE INDEX reading_memory_reviews_annotation_idx
ON reading_memory_reviews(article_id, annotation_id);`,
		`CREATE TRIGGER reading_memory_reviews_validate_parent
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
END;`,
		`CREATE TRIGGER reading_memory_reviews_immutable
BEFORE UPDATE ON reading_memory_reviews BEGIN
  SELECT RAISE(ABORT, 'READING_MEMORY_REVIEW_IMMUTABLE');
END;`,
	}},
	{"0072_article_bodies", []string{
		`CREATE TABLE article_bodies (
  article_id TEXT PRIMARY KEY NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
  lead_image_url TEXT,
  content_html TEXT,
  ebook_chapters TEXT,
  ebook_index TEXT,
  focus_co_reading_plan TEXT
);`,
		`INSERT INTO article_bodies (
  article_id,
  lead_image_url,
  content_html,
  ebook_chapters,
  ebook_index,
  focus_co_reading_plan
)
SELECT id, lead_image_url, content_html, ebook_chapters, ebook_index, focus_co_reading_plan
FROM articles;`,
		`ALTER TABLE articles DROP COLUMN lead_image_url;`,
		`ALTER TABLE articles DROP COLUMN reading_receipt_state;`,
		`ALTER TABLE articles DROP COLUMN content_html;`,
		`ALTER TABLE articles DROP COLUMN ebook_chapters;`,
		`ALTER TABLE articles DROP COLUMN ebook_index;`,
		`ALTER TABLE articles DROP COLUMN focus_co_reading_plan;`,
	}},
	{"0073_remove_local_network_article_import_setting", []string{
		`ALTER TABLE app_settings DROP COLUMN allow_local_network_article_import;`,
	}},
	{"0074_strip_legacy_ebook_chapter_images", []string{}},
	{"0075_inherit_default_provider_routes", []string{
		`UPDATE app_settings
SET reading_assistant_provider_id = NULL
WHERE reading_assistant_provider_id = default_provider_id;`,
		`UPDATE app_settings
SET review_assistant_provider_id = NULL
WHERE review_assistant_provider_id = default_provider_id;`,
		`UPDATE app_settings
SET bilingual_translation_provider_id = NULL
WHERE bilingual_translation_provider_id = default_provider_id;`,
	}},
	{"0076_drop_articles_summary_cover_idx", []string{
		`DROP INDEX IF EXISTS articles_summary_cover_idx;`,
	}},
	{"0077_chatgpt_oauth_accounts", []string{
		`CREATE TABLE IF NOT EXISTS chatgpt_oauth_accounts (
  id TEXT PRIMARY KEY NOT NULL,
  host_id TEXT NOT NULL,
  client_id TEXT,
  credential_ref TEXT,
  account_email TEXT,
  account_name TEXT,
  account_subject TEXT,
  status TEXT NOT NULL DEFAULT 'disconnected',
  updated_at TEXT NOT NULL
);`,
	}},
	{"0078_chatgpt_oauth_model_capabilities", []string{
		`ALTER TABLE chatgpt_oauth_accounts ADD COLUMN model_capabilities_json TEXT;`,
	}},
	{"0079_skip_unchanged_weread_catalog_updates", []string{
		`DROP TRIGGER IF EXISTS library_catalog_weread_update;`,
		`CREATE TRIGGER library_catalog_weread_update
AFTER UPDATE OF title, author, intro ON weread_books
WHEN old.title IS NOT new.title OR old.author IS NOT new.author OR old.intro IS NOT new.intro
BEGIN
  DELETE FROM library_catalog_fts WHERE kind = 'weread' AND id = old.book_id;
  INSERT INTO library_catalog_fts (kind, id, search_text)
  VALUES (
    'weread',
    new.book_id,
    coalesce(new.title, '') || ' ' || coalesce(new.author, '') || ' ' || coalesce(new.intro, '')
  );
END;`,
	}},
	{"0080_reading_memory_evidence_fts_rows", []string{
		`CREATE TABLE reading_memory_evidence_fts_rows (
  fts_rowid INTEGER PRIMARY KEY,
  entry_id TEXT NOT NULL UNIQUE REFERENCES reading_memory_evidence_entries(id)
    ON UPDATE CASCADE ON DELETE CASCADE
);`,
		`INSERT INTO reading_memory_evidence_fts_rows (fts_rowid, entry_id)
SELECT rowid, entry_id FROM reading_memory_evidence_fts
WHERE entry_id IN (SELECT id FROM reading_memory_evidence_entries)
ON CONFLICT(entry_id) DO NOTHING;`,
		`DELETE FROM reading_memory_evidence_fts
WHERE rowid NOT IN (SELECT fts_rowid FROM reading_memory_evidence_fts_rows);`,
		`-- Each mapped ID is unique and valid, so LIMIT 0 skips the evidence scan on healthy upgrades.
INSERT INTO reading_memory_evidence_fts (entry_id, article_id, asset_type, search_text)
SELECT id, article_id, asset_type, search_text FROM reading_memory_evidence_entries
WHERE id NOT IN (SELECT entry_id FROM reading_memory_evidence_fts_rows)
LIMIT (SELECT count(*) FROM reading_memory_evidence_entries)
    - (SELECT count(*) FROM reading_memory_evidence_fts_rows);`,
		`INSERT INTO reading_memory_evidence_fts_rows (fts_rowid, entry_id)
SELECT rowid, entry_id FROM reading_memory_evidence_fts
WHERE rowid > (SELECT coalesce(max(fts_rowid), 0) FROM reading_memory_evidence_fts_rows);`,
		`DROP TRIGGER reading_memory_evidence_entries_insert;`,
		`DROP TRIGGER reading_memory_evidence_entries_update;`,
		`DROP TRIGGER reading_memory_evidence_entries_delete;`,
		`CREATE TRIGGER reading_memory_evidence_entries_insert
AFTER INSERT ON reading_memory_evidence_entries BEGIN
  INSERT INTO reading_memory_evidence_fts_rows (entry_id) VALUES (new.id);
  INSERT INTO reading_memory_evidence_fts (rowid, entry_id, article_id, asset_type, search_text)
  VALUES (last_insert_rowid(), new.id, new.article_id, new.asset_type, new.search_text);
END;`,
		`CREATE TRIGGER reading_memory_evidence_entries_update
AFTER UPDATE OF id, article_id, asset_type, search_text ON reading_memory_evidence_entries BEGIN
  UPDATE reading_memory_evidence_fts
  SET entry_id = new.id, article_id = new.article_id,
      asset_type = new.asset_type, search_text = new.search_text
  WHERE rowid = (SELECT fts_rowid FROM reading_memory_evidence_fts_rows WHERE entry_id = new.id);
END;`,
		`CREATE TRIGGER reading_memory_evidence_fts_rows_delete
AFTER DELETE ON reading_memory_evidence_fts_rows BEGIN
  DELETE FROM reading_memory_evidence_fts WHERE rowid = old.fts_rowid;
END;`,
	}},
	{"0081_reading_memory_supersedes_idx", []string{
		`CREATE INDEX IF NOT EXISTS reading_memory_supersedes_idx
ON reading_memory_entries(supersedes_entry_id)
WHERE supersedes_entry_id IS NOT NULL;`,
	}},
	{"0082_reading_memory_entry_fts_rows", []string{
		`CREATE TABLE reading_memory_entry_fts_rows (
  entry_id TEXT NOT NULL REFERENCES reading_memory_entries(id) ON DELETE CASCADE,
  fts_rowid INTEGER NOT NULL,
  PRIMARY KEY (entry_id, fts_rowid)
) WITHOUT ROWID;`,
		`INSERT INTO reading_memory_entry_fts_rows (entry_id, fts_rowid)
SELECT entry_id, rowid FROM reading_memory_entry_fts
WHERE entry_id IN (SELECT id FROM reading_memory_entries);`,
	}},
	{"0083_distillation_review_pagination", []string{
		`CREATE INDEX IF NOT EXISTS annotations_distillation_review_idx
ON annotations(distillation_status, id)
WHERE distillation_status = 'published';`,
	}},
	{"0084_fts_rowid_maps_and_hot_indexes", []string{
		`CREATE TABLE distillation_library_fts_rows (
  fts_rowid INTEGER PRIMARY KEY,
  annotation_id TEXT NOT NULL UNIQUE REFERENCES annotations(id)
    ON UPDATE CASCADE ON DELETE CASCADE
);`,
		`INSERT INTO distillation_library_fts_rows (fts_rowid, annotation_id)
SELECT rowid, annotation_id FROM distillation_library_fts
WHERE annotation_id IN (
  SELECT id FROM annotations
  WHERE distillation_status = 'published'
    AND trim(coalesce(distillation_content, '')) <> ''
)
ON CONFLICT(annotation_id) DO NOTHING;`,
		`DELETE FROM distillation_library_fts
WHERE rowid NOT IN (SELECT fts_rowid FROM distillation_library_fts_rows);`,
		`INSERT INTO distillation_library_fts (annotation_id, article_id, search_text)
SELECT id, article_id, distillation_content FROM annotations
WHERE distillation_status = 'published'
  AND trim(coalesce(distillation_content, '')) <> ''
  AND id NOT IN (SELECT annotation_id FROM distillation_library_fts_rows)
LIMIT (SELECT count(*) FROM annotations
       WHERE distillation_status = 'published'
         AND trim(coalesce(distillation_content, '')) <> '')
    - (SELECT count(*) FROM distillation_library_fts_rows);`,
		`INSERT INTO distillation_library_fts_rows (fts_rowid, annotation_id)
SELECT rowid, annotation_id FROM distillation_library_fts
WHERE rowid > (SELECT coalesce(max(fts_rowid), 0) FROM distillation_library_fts_rows);`,
		`DROP TRIGGER IF EXISTS distillation_library_insert;`,
		`DROP TRIGGER IF EXISTS distillation_library_update;`,
		`DROP TRIGGER IF EXISTS distillation_library_delete;`,
		`CREATE TRIGGER distillation_library_fts_rows_delete
AFTER DELETE ON distillation_library_fts_rows BEGIN
  DELETE FROM distillation_library_fts WHERE rowid = old.fts_rowid;
END;`,
		`CREATE TRIGGER distillation_library_insert
AFTER INSERT ON annotations
WHEN new.distillation_status = 'published'
  AND trim(coalesce(new.distillation_content, '')) <> ''
BEGIN
  DELETE FROM distillation_library_fts_rows WHERE annotation_id = new.id;
  INSERT INTO distillation_library_fts_rows (annotation_id) VALUES (new.id);
  INSERT INTO distillation_library_fts (rowid, annotation_id, article_id, search_text)
  VALUES (last_insert_rowid(), new.id, new.article_id, new.distillation_content);
END;`,
		`CREATE TRIGGER distillation_library_update_remove
AFTER UPDATE OF id, article_id, distillation_status, distillation_content ON annotations
WHEN (old.distillation_status = 'published' AND trim(coalesce(old.distillation_content, '')) <> '')
  AND NOT (new.distillation_status = 'published' AND trim(coalesce(new.distillation_content, '')) <> '')
BEGIN
  DELETE FROM distillation_library_fts_rows WHERE annotation_id IN (old.id, new.id);
END;`,
		`CREATE TRIGGER distillation_library_update_upsert
AFTER UPDATE OF id, article_id, distillation_status, distillation_content ON annotations
WHEN (new.distillation_status = 'published' AND trim(coalesce(new.distillation_content, '')) <> '')
  AND (old.distillation_status IS NOT new.distillation_status
    OR old.distillation_content IS NOT new.distillation_content
    OR old.article_id IS NOT new.article_id
    OR old.id IS NOT new.id)
BEGIN
  DELETE FROM distillation_library_fts_rows WHERE annotation_id IN (old.id, new.id);
  INSERT INTO distillation_library_fts_rows (annotation_id) VALUES (new.id);
  INSERT INTO distillation_library_fts (rowid, annotation_id, article_id, search_text)
  VALUES (last_insert_rowid(), new.id, new.article_id, new.distillation_content);
END;`,
		`CREATE TABLE library_catalog_fts_rows (
  fts_rowid INTEGER PRIMARY KEY,
  kind TEXT NOT NULL,
  id TEXT NOT NULL,
  UNIQUE (kind, id)
);`,
		`INSERT INTO library_catalog_fts_rows (fts_rowid, kind, id)
SELECT rowid, kind, id FROM library_catalog_fts
WHERE (kind = 'article' AND id IN (SELECT id FROM articles))
   OR (kind = 'weread' AND id IN (SELECT book_id FROM weread_books))
   OR (kind = 'collection' AND id IN (SELECT id FROM collections))
ON CONFLICT(kind, id) DO NOTHING;`,
		`DELETE FROM library_catalog_fts
WHERE rowid NOT IN (SELECT fts_rowid FROM library_catalog_fts_rows);`,
		`INSERT INTO library_catalog_fts (kind, id, search_text)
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
FROM articles
WHERE id NOT IN (SELECT id FROM library_catalog_fts_rows WHERE kind = 'article')
LIMIT (SELECT count(*) FROM articles)
    - (SELECT count(*) FROM library_catalog_fts_rows WHERE kind = 'article');`,
		`INSERT INTO library_catalog_fts (kind, id, search_text)
SELECT
  'weread',
  book_id,
  coalesce(title, '') || ' ' || coalesce(author, '') || ' ' || coalesce(intro, '')
FROM weread_books
WHERE book_id NOT IN (SELECT id FROM library_catalog_fts_rows WHERE kind = 'weread')
LIMIT (SELECT count(*) FROM weread_books)
    - (SELECT count(*) FROM library_catalog_fts_rows WHERE kind = 'weread');`,
		`INSERT INTO library_catalog_fts (kind, id, search_text)
SELECT
  'collection',
  id,
  coalesce(name, '') || ' ' || coalesce(desc, '')
FROM collections
WHERE id NOT IN (SELECT id FROM library_catalog_fts_rows WHERE kind = 'collection')
LIMIT (SELECT count(*) FROM collections)
    - (SELECT count(*) FROM library_catalog_fts_rows WHERE kind = 'collection');`,
		`INSERT INTO library_catalog_fts_rows (fts_rowid, kind, id)
SELECT rowid, kind, id FROM library_catalog_fts
WHERE rowid > (SELECT coalesce(max(fts_rowid), 0) FROM library_catalog_fts_rows);`,
		`DROP TRIGGER IF EXISTS library_catalog_articles_insert;`,
		`DROP TRIGGER IF EXISTS library_catalog_articles_update;`,
		`DROP TRIGGER IF EXISTS library_catalog_articles_delete;`,
		`DROP TRIGGER IF EXISTS library_catalog_weread_insert;`,
		`DROP TRIGGER IF EXISTS library_catalog_weread_update;`,
		`DROP TRIGGER IF EXISTS library_catalog_weread_delete;`,
		`DROP TRIGGER IF EXISTS library_catalog_collections_insert;`,
		`DROP TRIGGER IF EXISTS library_catalog_collections_update;`,
		`DROP TRIGGER IF EXISTS library_catalog_collections_delete;`,
		`CREATE TRIGGER library_catalog_fts_rows_delete
AFTER DELETE ON library_catalog_fts_rows BEGIN
  DELETE FROM library_catalog_fts WHERE rowid = old.fts_rowid;
END;`,
		`CREATE TRIGGER library_catalog_articles_insert
AFTER INSERT ON articles BEGIN
  DELETE FROM library_catalog_fts_rows WHERE kind = 'article' AND id = new.id;
  INSERT INTO library_catalog_fts_rows (kind, id) VALUES ('article', new.id);
  INSERT INTO library_catalog_fts (rowid, kind, id, search_text)
  VALUES (
    last_insert_rowid(),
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
END;`,
		`CREATE TRIGGER library_catalog_articles_update
AFTER UPDATE OF
  id,
  title,
  byline,
  site_name,
  excerpt,
  url,
  canonical_url,
  ebook_metadata,
  pdf_metadata,
  text_metadata
ON articles
WHEN old.id IS NOT new.id
  OR old.title IS NOT new.title
  OR old.byline IS NOT new.byline
  OR old.site_name IS NOT new.site_name
  OR old.excerpt IS NOT new.excerpt
  OR old.url IS NOT new.url
  OR old.canonical_url IS NOT new.canonical_url
  OR old.ebook_metadata IS NOT new.ebook_metadata
  OR old.pdf_metadata IS NOT new.pdf_metadata
  OR old.text_metadata IS NOT new.text_metadata
BEGIN
  DELETE FROM library_catalog_fts_rows WHERE kind = 'article' AND id IN (old.id, new.id);
  INSERT INTO library_catalog_fts_rows (kind, id) VALUES ('article', new.id);
  INSERT INTO library_catalog_fts (rowid, kind, id, search_text)
  VALUES (
    last_insert_rowid(),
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
END;`,
		`CREATE TRIGGER library_catalog_articles_delete
AFTER DELETE ON articles BEGIN
  DELETE FROM library_catalog_fts_rows WHERE kind = 'article' AND id = old.id;
END;`,
		`CREATE TRIGGER library_catalog_weread_insert
AFTER INSERT ON weread_books BEGIN
  DELETE FROM library_catalog_fts_rows WHERE kind = 'weread' AND id = new.book_id;
  INSERT INTO library_catalog_fts_rows (kind, id) VALUES ('weread', new.book_id);
  INSERT INTO library_catalog_fts (rowid, kind, id, search_text)
  VALUES (
    last_insert_rowid(),
    'weread',
    new.book_id,
    coalesce(new.title, '') || ' ' || coalesce(new.author, '') || ' ' || coalesce(new.intro, '')
  );
END;`,
		`CREATE TRIGGER library_catalog_weread_update
AFTER UPDATE OF book_id, title, author, intro ON weread_books
WHEN old.book_id IS NOT new.book_id
  OR old.title IS NOT new.title
  OR old.author IS NOT new.author
  OR old.intro IS NOT new.intro
BEGIN
  DELETE FROM library_catalog_fts_rows WHERE kind = 'weread' AND id IN (old.book_id, new.book_id);
  INSERT INTO library_catalog_fts_rows (kind, id) VALUES ('weread', new.book_id);
  INSERT INTO library_catalog_fts (rowid, kind, id, search_text)
  VALUES (
    last_insert_rowid(),
    'weread',
    new.book_id,
    coalesce(new.title, '') || ' ' || coalesce(new.author, '') || ' ' || coalesce(new.intro, '')
  );
END;`,
		`CREATE TRIGGER library_catalog_weread_delete
AFTER DELETE ON weread_books BEGIN
  DELETE FROM library_catalog_fts_rows WHERE kind = 'weread' AND id = old.book_id;
END;`,
		`CREATE TRIGGER library_catalog_collections_insert
AFTER INSERT ON collections BEGIN
  DELETE FROM library_catalog_fts_rows WHERE kind = 'collection' AND id = new.id;
  INSERT INTO library_catalog_fts_rows (kind, id) VALUES ('collection', new.id);
  INSERT INTO library_catalog_fts (rowid, kind, id, search_text)
  VALUES (last_insert_rowid(), 'collection', new.id, coalesce(new.name, '') || ' ' || coalesce(new.desc, ''));
END;`,
		`CREATE TRIGGER library_catalog_collections_update
AFTER UPDATE OF id, name, desc ON collections
WHEN old.id IS NOT new.id
  OR old.name IS NOT new.name
  OR old.desc IS NOT new.desc
BEGIN
  DELETE FROM library_catalog_fts_rows WHERE kind = 'collection' AND id IN (old.id, new.id);
  INSERT INTO library_catalog_fts_rows (kind, id) VALUES ('collection', new.id);
  INSERT INTO library_catalog_fts (rowid, kind, id, search_text)
  VALUES (last_insert_rowid(), 'collection', new.id, coalesce(new.name, '') || ' ' || coalesce(new.desc, ''));
END;`,
		`CREATE TRIGGER library_catalog_collections_delete
AFTER DELETE ON collections BEGIN
  DELETE FROM library_catalog_fts_rows WHERE kind = 'collection' AND id = old.id;
END;`,
		`CREATE INDEX IF NOT EXISTS articles_source_url_idx
ON articles(source_type, url)
WHERE url IS NOT NULL;`,
		`CREATE INDEX IF NOT EXISTS articles_source_content_hash_idx
ON articles(source_type, content_hash)
WHERE content_hash IS NOT NULL;`,
		`CREATE INDEX IF NOT EXISTS reading_memory_projection_jobs_article_idx
ON reading_memory_projection_jobs(article_id);`,
		`CREATE INDEX IF NOT EXISTS annotations_distillation_library_sort_idx
ON annotations(distillation_status, distillation_updated_at DESC, updated_at DESC, id DESC)
WHERE distillation_status = 'published';`,
		`CREATE INDEX IF NOT EXISTS articles_recent_reading_idx
ON articles(json_extract(reading_progress, '$.updatedAt') DESC)
WHERE reading_progress IS NOT NULL AND json_valid(reading_progress);`,
		`CREATE INDEX IF NOT EXISTS reading_memory_evidence_receipts_projected_at_idx
ON reading_memory_evidence_receipts(projected_at);`,
		`CREATE INDEX IF NOT EXISTS annotations_created_at_idx
ON annotations(created_at, author, id);`,
		`CREATE INDEX IF NOT EXISTS annotations_review_sessions_idx
ON annotations(article_id)
WHERE distillation_review_sessions IS NOT NULL;`,
		`CREATE INDEX IF NOT EXISTS comments_stats_idx
ON comments(annotation_id, created_at, author, reply_to);`,
	}},
}
