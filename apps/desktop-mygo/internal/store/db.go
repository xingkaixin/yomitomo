package store

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

const SupportedReaderLevel = 4

var safeIDRegexp = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

type DatabaseTooNewError struct {
	Required  int
	Supported int
}

func (e *DatabaseTooNewError) Error() string {
	return fmt.Sprintf("database requires reader level %d (supported: %d)", e.Required, e.Supported)
}

type DatabaseStats struct {
	Articles       int64
	Annotations    int64
	Comments       int64
	Collections    int64
	WeReadBooks    int64
	WeReadNotes    int64
	Providers      int64
	Agents         int64
	SQLiteVersion  string
	HasFTS5Catalog bool
	HasFTS5Memory  bool
	MinReaderLevel int64
}

type Store struct {
	mu          sync.RWMutex
	db          *sqlite.DB
	path        string
	userDataDir string
	readOnly    bool
}

func Open(ctx context.Context, path, userDataDir string, readOnly bool) (*Store, error) {
	if !readOnly && path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}
	if userDataDir == "" && path != ":memory:" {
		userDataDir = filepath.Dir(path)
	}
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{
		ReadOnly:    readOnly,
		BusyTimeout: 5 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", path, err)
	}
	st := &Store{
		db:          db,
		path:        path,
		userDataDir: userDataDir,
		readOnly:    readOnly,
	}
	if err := st.checkCompatibility(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if !readOnly {
		_, _ = db.Execute(ctx, `PRAGMA journal_mode = WAL`)
		if err := st.ensureBaseSchema(ctx); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	return st, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func (s *Store) Reopen(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		_ = s.db.Close()
		s.db = nil
	}
	db, err := sqlite.Open(ctx, s.path, sqlite.OpenOptions{
		ReadOnly:    s.readOnly,
		BusyTimeout: 5 * time.Second,
	})
	if err != nil {
		return err
	}
	s.db = db
	return s.checkCompatibilityLocked(ctx)
}

func (s *Store) Path() string        { return s.path }
func (s *Store) UserDataDir() string { return s.userDataDir }
func (s *Store) ReadOnly() bool      { return s.readOnly }

func (s *Store) conn() (*sqlite.DB, error) {
	s.mu.RLock()
	db := s.db
	s.mu.RUnlock()
	if db == nil {
		return nil, fmt.Errorf("database is closed")
	}
	return db, nil
}

func (s *Store) checkCompatibility(ctx context.Context) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.checkCompatibilityLocked(ctx)
}

func (s *Store) checkCompatibilityLocked(ctx context.Context) error {
	if s.db == nil {
		return fmt.Errorf("database is closed")
	}
	rows, err := s.db.Query(ctx, `SELECT 1 FROM sqlite_master WHERE type='table' AND name='__yomitomo_metadata' LIMIT 1`)
	if err != nil || len(rows.Values) == 0 {
		return nil
	}
	lvlRows, err := s.db.Query(ctx, `SELECT value FROM __yomitomo_metadata WHERE key = 'database_reader_level' LIMIT 1`)
	if err != nil || len(lvlRows.Values) == 0 {
		return nil
	}
	var level int
	_, _ = fmt.Sscanf(asString(lvlRows.Values[0][0]), "%d", &level)
	if level > SupportedReaderLevel {
		return &DatabaseTooNewError{Required: level, Supported: SupportedReaderLevel}
	}
	return nil
}

func (s *Store) ResolveEbookPath(articleID string) (string, error) {
	safeID := safeIDRegexp.ReplaceAllString(articleID, "")
	if safeID == "" {
		return "", fmt.Errorf("EBOOK_SOURCE_INVALID_ID")
	}
	for _, ext := range []string{"epub", "azw3", "mobi"} {
		p := filepath.Join(s.userDataDir, "ebooks", safeID+"."+ext)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", fmt.Errorf("EBOOK_SOURCE_FILE_MISSING")
}

func (s *Store) ResolvePDFPath(articleID string) (string, error) {
	safeID := safeIDRegexp.ReplaceAllString(articleID, "")
	if safeID == "" {
		return "", fmt.Errorf("PDF_SOURCE_INVALID_ID")
	}
	p := filepath.Join(s.userDataDir, "pdf", safeID+".pdf")
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("PDF_SOURCE_FILE_MISSING")
}

func (s *Store) ResolvePDFThumbnailPath(articleID string) (string, error) {
	safeID := safeIDRegexp.ReplaceAllString(articleID, "")
	if safeID == "" {
		return "", fmt.Errorf("PDF_THUMBNAIL_INVALID_ID")
	}
	p := filepath.Join(s.userDataDir, "assets", "pdf-thumbs", safeID+".jpg")
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	return "", nil
}

func (s *Store) ReadPDFThumbnailDataURL(articleID string) string {
	p, err := s.ResolvePDFThumbnailPath(articleID)
	if err != nil || p == "" {
		return ""
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data)
}

func (s *Store) WriteEbookFile(articleID, format string, data []byte) (string, error) {
	safeID := safeIDRegexp.ReplaceAllString(articleID, "")
	if safeID == "" {
		return "", fmt.Errorf("EBOOK_SOURCE_INVALID_ID")
	}
	if format == "" {
		format = "epub"
	}
	dir := filepath.Join(s.userDataDir, "ebooks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, safeID+"."+format)
	return p, os.WriteFile(p, data, 0o644)
}

func (s *Store) WritePDFFile(articleID string, data []byte) (string, error) {
	safeID := safeIDRegexp.ReplaceAllString(articleID, "")
	if safeID == "" {
		return "", fmt.Errorf("PDF_SOURCE_INVALID_ID")
	}
	dir := filepath.Join(s.userDataDir, "pdf")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, safeID+".pdf")
	return p, os.WriteFile(p, data, 0o644)
}

func (s *Store) WritePDFThumbnail(articleID string, jpegBytes []byte) (string, error) {
	if len(jpegBytes) == 0 {
		return "", nil
	}
	safeID := safeIDRegexp.ReplaceAllString(articleID, "")
	if safeID == "" {
		return "", fmt.Errorf("PDF_SOURCE_INVALID_ID")
	}
	dir := filepath.Join(s.userDataDir, "assets", "pdf-thumbs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, safeID+".jpg")
	return p, os.WriteFile(p, jpegBytes, 0o644)
}

func (s *Store) DeleteSourceAssets(articleID string) {
	safeID := safeIDRegexp.ReplaceAllString(articleID, "")
	if safeID == "" {
		return
	}
	for _, ext := range []string{"epub", "azw3", "mobi"} {
		_ = os.Remove(filepath.Join(s.userDataDir, "ebooks", safeID+"."+ext))
	}
	_ = os.Remove(filepath.Join(s.userDataDir, "pdf", safeID+".pdf"))
	_ = os.Remove(filepath.Join(s.userDataDir, "assets", "pdf-thumbs", safeID+".jpg"))
}

func (s *Store) Stats(ctx context.Context) (DatabaseStats, error) {
	db, err := s.conn()
	if err != nil {
		return DatabaseStats{}, err
	}
	var st DatabaseStats
	if rows, err := db.Query(ctx, `SELECT sqlite_version()`); err == nil && len(rows.Values) > 0 {
		st.SQLiteVersion = asString(rows.Values[0][0])
	}
	st.Articles = s.countTable(ctx, "articles")
	st.Annotations = s.countTable(ctx, "annotations")
	st.Comments = s.countTable(ctx, "comments")
	st.Collections = s.countTable(ctx, "collections")
	st.WeReadBooks = s.countTable(ctx, "weread_books")
	st.WeReadNotes = s.countTable(ctx, "weread_highlights") + s.countTable(ctx, "weread_thoughts")
	st.Providers = s.countTable(ctx, "providers")
	st.Agents = s.countTable(ctx, "agents")
	st.HasFTS5Catalog = s.objectExists(ctx, "library_catalog_fts")
	st.HasFTS5Memory = s.objectExists(ctx, "reading_memory_evidence_fts")
	if s.objectExists(ctx, "__yomitomo_metadata") {
		if rows, err := db.Query(ctx, `SELECT value FROM __yomitomo_metadata WHERE key = 'database_reader_level' LIMIT 1`); err == nil && len(rows.Values) > 0 {
			_, _ = fmt.Sscanf(asString(rows.Values[0][0]), "%d", &st.MinReaderLevel)
		}
	}
	return st, nil
}

// ensureBaseSchema creates all tables expected by Yomitomo on a brand-new database.
// Existing Electron databases already have these tables and are untouched.
func (s *Store) ensureBaseSchema(ctx context.Context) error {
	db, err := s.conn()
	if err != nil {
		return err
	}
	ddl := []string{
		`CREATE TABLE IF NOT EXISTS __yomitomo_metadata (key TEXT PRIMARY KEY NOT NULL, value TEXT NOT NULL)`,
		`INSERT OR IGNORE INTO __yomitomo_metadata (key, value) VALUES ('database_reader_level', '4')`,
		`CREATE TABLE IF NOT EXISTS user_profiles (
			id TEXT PRIMARY KEY, nickname TEXT NOT NULL, username TEXT NOT NULL,
			avatar TEXT NOT NULL, annotation_color TEXT NOT NULL, updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS app_settings (
			id TEXT PRIMARY KEY,
			ui_language TEXT NOT NULL DEFAULT 'zh-CN',
			theme_id TEXT,
			sound_effects_enabled INTEGER NOT NULL DEFAULT 1,
			sound_effects_volume REAL NOT NULL DEFAULT 0.7,
			app_lock_enabled INTEGER NOT NULL DEFAULT 0,
			app_lock_locked INTEGER NOT NULL DEFAULT 0,
			app_lock_lock_on_startup INTEGER NOT NULL DEFAULT 0,
			app_lock_shortcut TEXT,
			library_page_size INTEGER,
			library_content_sources TEXT,
			default_provider_id TEXT,
			reading_assistant_provider_id TEXT,
			review_assistant_provider_id TEXT,
			bilingual_translation_provider_id TEXT,
			bilingual_translation_target_language TEXT,
			bilingual_translation_style TEXT,
			bilingual_translation_ai_context_aware INTEGER,
			message_send_shortcut TEXT NOT NULL DEFAULT 'enter',
			selection_action_shortcuts TEXT,
			save_article_images INTEGER NOT NULL DEFAULT 0,
			reading_memory_remote_consent INTEGER NOT NULL DEFAULT 0,
			telemetry_enabled INTEGER NOT NULL DEFAULT 1,
			developer_mode_enabled INTEGER NOT NULL DEFAULT 0,
			log_retention_days INTEGER,
			annotation_memory_backfill_version TEXT,
			onboarding_completed_at TEXT,
			last_seen_version TEXT,
			updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS providers (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, type TEXT NOT NULL, preset_id TEXT, logo TEXT,
			base_url TEXT NOT NULL, api_key TEXT NOT NULL, api_key_ref TEXT, model_name TEXT NOT NULL,
			model_names TEXT, model_input_mode TEXT, reasoning_effort TEXT,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS agents (
			id TEXT PRIMARY KEY, kind TEXT NOT NULL, preset_id TEXT, enabled INTEGER NOT NULL DEFAULT 1,
			provider_id TEXT NOT NULL REFERENCES providers(id) ON DELETE CASCADE,
			nickname TEXT NOT NULL, username TEXT NOT NULL, avatar TEXT NOT NULL,
			annotation_color TEXT NOT NULL, annotation_density TEXT NOT NULL,
			temperature REAL NOT NULL, soul TEXT NOT NULL,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS articles (
			id TEXT PRIMARY KEY, url TEXT NOT NULL, canonical_url TEXT NOT NULL,
			source_type TEXT NOT NULL DEFAULT 'web', title TEXT NOT NULL,
			byline TEXT, excerpt TEXT, site_name TEXT, site_icon_url TEXT, theme_color TEXT,
			content_hash TEXT NOT NULL, ebook_metadata TEXT, pdf_metadata TEXT, text_metadata TEXT,
			reading_progress TEXT, reader_chat_state TEXT,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS articles_updated_at_idx ON articles(updated_at)`,
		`CREATE TABLE IF NOT EXISTS article_bodies (
			article_id TEXT PRIMARY KEY REFERENCES articles(id) ON DELETE CASCADE,
			lead_image_url TEXT, content_html TEXT, ebook_chapters TEXT, ebook_index TEXT, focus_co_reading_plan TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS annotations (
			id TEXT PRIMARY KEY, article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
			anchor TEXT NOT NULL, author TEXT NOT NULL, annotation_type TEXT, reading_intent TEXT,
			move_type TEXT, why_here TEXT, evidence_used TEXT, confidence TEXT, should_show INTEGER,
			color TEXT NOT NULL,
			agent_id TEXT, agent_username TEXT, agent_nickname TEXT, agent_avatar TEXT, agent_annotation_color TEXT,
			user_id TEXT, user_username TEXT, user_nickname TEXT, user_avatar TEXT, user_annotation_color TEXT,
			distillation_status TEXT, distillation_content TEXT, distillation_published_at TEXT,
			distillation_updated_at TEXT, distillation_revision TEXT NOT NULL DEFAULT 'initial',
			distillation_review_sessions TEXT,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS annotations_article_id_idx ON annotations(article_id)`,
		`CREATE TABLE IF NOT EXISTS comments (
			id TEXT PRIMARY KEY, annotation_id TEXT NOT NULL REFERENCES annotations(id) ON DELETE CASCADE,
			author TEXT NOT NULL, content TEXT NOT NULL, asset_revision TEXT NOT NULL DEFAULT 'initial',
			created_at TEXT NOT NULL, reply_to TEXT,
			agent_id TEXT, agent_username TEXT, agent_nickname TEXT, agent_avatar TEXT, agent_annotation_color TEXT,
			reading_intent TEXT, review_label TEXT, assistant_progress TEXT,
			user_id TEXT, user_username TEXT, user_nickname TEXT, user_avatar TEXT, user_annotation_color TEXT,
			pending INTEGER
		)`,
		`CREATE INDEX IF NOT EXISTS comments_annotation_id_idx ON comments(annotation_id)`,
		`CREATE TABLE IF NOT EXISTS collections (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, desc TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS collection_members (
			collection_id TEXT NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
			member_kind TEXT NOT NULL, member_id TEXT NOT NULL, added_at TEXT NOT NULL,
			UNIQUE(collection_id, member_kind, member_id)
		)`,
		`CREATE TABLE IF NOT EXISTS library_pins (
			target_kind TEXT NOT NULL, target_id TEXT NOT NULL, pinned_at TEXT NOT NULL,
			UNIQUE(target_kind, target_id)
		)`,
		`CREATE TABLE IF NOT EXISTS weread_accounts (
			id TEXT PRIMARY KEY, api_key_ref TEXT, open_method TEXT NOT NULL DEFAULT 'deeplink',
			sync_mode TEXT NOT NULL DEFAULT 'manual', skill_version TEXT NOT NULL DEFAULT '1.0.5',
			status TEXT NOT NULL DEFAULT 'idle', message TEXT, last_sync_at TEXT, last_test_at TEXT, updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS weread_books (
			book_id TEXT PRIMARY KEY, title TEXT NOT NULL, author TEXT, cover TEXT, intro TEXT,
			review_count INTEGER NOT NULL DEFAULT 0, note_count INTEGER NOT NULL DEFAULT 0,
			bookmark_count INTEGER NOT NULL DEFAULT 0, reading_progress INTEGER NOT NULL DEFAULT 0,
			marked_status INTEGER, sort INTEGER, current_chapter_uid INTEGER, current_chapter_offset INTEGER,
			reading_time INTEGER, record_reading_time INTEGER, last_read_at INTEGER, synced_at TEXT, updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS weread_chapters (
			book_id TEXT NOT NULL, chapter_uid INTEGER NOT NULL, chapter_idx INTEGER NOT NULL DEFAULT 0,
			title TEXT NOT NULL, level INTEGER NOT NULL DEFAULT 1, word_count INTEGER
		)`,
		`CREATE TABLE IF NOT EXISTS weread_highlights (
			bookmark_id TEXT PRIMARY KEY, book_id TEXT NOT NULL, chapter_uid INTEGER NOT NULL,
			chapter_idx INTEGER, range TEXT, mark_text TEXT NOT NULL, color_style INTEGER, create_time INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS weread_thoughts (
			review_id TEXT PRIMARY KEY, book_id TEXT NOT NULL, user_vid INTEGER, author TEXT,
			chapter_uid INTEGER, chapter_idx INTEGER, chapter_name TEXT, range TEXT, abstract TEXT,
			content TEXT NOT NULL, create_time INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS weread_reading_stats (
			id TEXT PRIMARY KEY, mode TEXT NOT NULL, period_start INTEGER NOT NULL,
			source_base_time INTEGER, payload TEXT NOT NULL, fetched_at TEXT NOT NULL, updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS article_translations (
			id TEXT PRIMARY KEY, article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
			source_id TEXT NOT NULL, source_content_hash TEXT NOT NULL, target_language TEXT NOT NULL,
			prompt_version INTEGER NOT NULL, provider_id TEXT, provider_name TEXT, model_name TEXT,
			status TEXT NOT NULL, error TEXT, created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
			UNIQUE(article_id, source_id, source_content_hash, target_language, prompt_version)
		)`,
		`CREATE TABLE IF NOT EXISTS article_translation_segments (
			id TEXT PRIMARY KEY, translation_id TEXT NOT NULL REFERENCES article_translations(id) ON DELETE CASCADE,
			source_block_id TEXT NOT NULL, source_text_hash TEXT NOT NULL, source_text TEXT NOT NULL,
			translated_text TEXT, status TEXT NOT NULL, error TEXT, order_index INTEGER NOT NULL,
			created_at TEXT NOT NULL, updated_at TEXT NOT NULL,
			UNIQUE(translation_id, source_block_id)
		)`,
		`CREATE TABLE IF NOT EXISTS assistant_execution_runs (
			id TEXT PRIMARY KEY, created_at TEXT NOT NULL, agent_id TEXT NOT NULL,
			agent_username TEXT, agent_nickname TEXT, task_type TEXT NOT NULL,
			requested_mode TEXT NOT NULL, effective_mode TEXT NOT NULL,
			provider_id TEXT NOT NULL, provider_name TEXT NOT NULL, model_name TEXT NOT NULL,
			status TEXT NOT NULL, fallback_reason TEXT,
			input_tokens INTEGER, output_tokens INTEGER, reasoning_tokens INTEGER,
			cached_input_tokens INTEGER, cache_write_tokens INTEGER, total_tokens INTEGER,
			estimated_cost_micros INTEGER, currency TEXT, duration_ms INTEGER,
			step_count INTEGER NOT NULL DEFAULT 0, trace_json TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS chatgpt_oauth_accounts (
			id TEXT PRIMARY KEY, host_id TEXT NOT NULL, client_id TEXT, credential_ref TEXT,
			account_email TEXT, account_name TEXT, account_subject TEXT, model_capabilities_json TEXT,
			status TEXT NOT NULL DEFAULT 'disconnected', updated_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS model_price_records (
			id TEXT PRIMARY KEY, provider_id TEXT NOT NULL, model_id TEXT NOT NULL,
			input_cost_per_million REAL, output_cost_per_million REAL,
			cache_read_cost_per_million REAL, cache_write_cost_per_million REAL,
			currency TEXT NOT NULL DEFAULT 'USD', source TEXT NOT NULL DEFAULT 'models.dev',
			fetched_at TEXT, updated_at TEXT NOT NULL,
			UNIQUE(provider_id, model_id)
		)`,
		`CREATE TABLE IF NOT EXISTS secret_deletion_tasks (
			secret_ref TEXT PRIMARY KEY, created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS reading_memory_projection_jobs (
			target_type TEXT NOT NULL, target_id TEXT NOT NULL,
			article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
			source_version TEXT NOT NULL, operation TEXT NOT NULL,
			queued_at TEXT NOT NULL, attempt_count INTEGER NOT NULL DEFAULT 0,
			available_at TEXT NOT NULL, last_error_at TEXT,
			PRIMARY KEY (target_type, target_id)
		)`,
		`CREATE TABLE IF NOT EXISTS reading_memory_evidence_receipts (
			target_type TEXT NOT NULL, target_id TEXT NOT NULL,
			article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
			source_version TEXT NOT NULL, projector_version TEXT NOT NULL, projected_at TEXT NOT NULL,
			PRIMARY KEY (target_type, target_id)
		)`,
		`CREATE TABLE IF NOT EXISTS reading_memory_evidence_entries (
			id TEXT PRIMARY KEY,
			article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
			target_type TEXT NOT NULL, target_id TEXT NOT NULL,
			asset_type TEXT NOT NULL, source_comment_id TEXT,
			source_version TEXT NOT NULL, projector_version TEXT NOT NULL,
			is_judgment INTEGER NOT NULL DEFAULT 0, is_user_authored INTEGER NOT NULL DEFAULT 0,
			search_text TEXT NOT NULL, source_created_at TEXT NOT NULL, source_updated_at TEXT NOT NULL,
			FOREIGN KEY (target_type, target_id) REFERENCES reading_memory_evidence_receipts(target_type, target_id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS reading_memory_evidence_vectors (
			evidence_id TEXT NOT NULL REFERENCES reading_memory_evidence_entries(id) ON DELETE CASCADE,
			model_version TEXT NOT NULL, source_version TEXT NOT NULL, projector_version TEXT NOT NULL,
			dimension INTEGER NOT NULL, vector BLOB NOT NULL,
			PRIMARY KEY (evidence_id, model_version)
		)`,
		`CREATE TABLE IF NOT EXISTS reading_memory_semantic_state (
			id INTEGER PRIMARY KEY CHECK (id = 1), active_model_version TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS reading_memory_reviews (
			id TEXT PRIMARY KEY, article_id TEXT NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
			annotation_id TEXT NOT NULL, asset_type TEXT NOT NULL, asset_id TEXT NOT NULL,
			asset_version TEXT NOT NULL, judgment_snapshot TEXT NOT NULL, judgment_digest TEXT NOT NULL,
			previous_review_id TEXT REFERENCES reading_memory_reviews(id) ON DELETE CASCADE,
			decision TEXT NOT NULL, answer TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL
		)`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS library_catalog_fts USING fts5(kind UNINDEXED, id UNINDEXED, search_text, tokenize='unicode61')`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS distillation_library_fts USING fts5(annotation_id UNINDEXED, article_id UNINDEXED, search_text, tokenize='unicode61')`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS reading_memory_evidence_fts USING fts5(entry_id UNINDEXED, article_id UNINDEXED, asset_type UNINDEXED, search_text, tokenize='trigram')`,
		`CREATE TABLE IF NOT EXISTS reading_memory_evidence_fts_rows (
			fts_rowid INTEGER PRIMARY KEY,
			entry_id TEXT NOT NULL UNIQUE REFERENCES reading_memory_evidence_entries(id) ON DELETE CASCADE ON UPDATE CASCADE
		)`,
	}
	for _, stmt := range ddl {
		if _, err := db.Execute(ctx, stmt); err != nil {
			return fmt.Errorf("ensureBaseSchema: %w", err)
		}
	}
	return nil
}

func (s *Store) DB() (*sqlite.DB, error) { return s.conn() }

func (s *Store) ObjectExists(ctx context.Context, name string) bool {
	return s.objectExists(ctx, name)
}

func (s *Store) objectExists(ctx context.Context, name string) bool {
	db, err := s.conn()
	if err != nil {
		return false
	}
	rows, err := db.Query(ctx, `SELECT 1 FROM sqlite_master WHERE name = ? LIMIT 1`, name)
	return err == nil && len(rows.Values) > 0
}

func (s *Store) countTable(ctx context.Context, table string) int64 {
	if !s.objectExists(ctx, table) {
		return 0
	}
	db, err := s.conn()
	if err != nil {
		return 0
	}
	rows, err := db.Query(ctx, `SELECT count(*) FROM `+table)
	if err != nil || len(rows.Values) == 0 {
		return 0
	}
	return asInt64(rows.Values[0][0])
}

func buildFTSQuery(q string) string {
	fields := strings.Fields(q)
	escaped := make([]string, 0, len(fields))
	for _, f := range fields {
		clean := strings.ReplaceAll(f, `"`, `""`)
		escaped = append(escaped, `"`+clean+`"*`)
	}
	return strings.Join(escaped, " ")
}

func RandomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func RandomID(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	if prefix == "" {
		return hex.EncodeToString(b[:])
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}

func NowISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
}

func asString(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}

func asStringPtr(v any) *string {
	s := asString(v)
	if s == "" {
		return nil
	}
	return &s
}

func asInt64(v any) int64 {
	if v == nil {
		return 0
	}
	switch x := v.(type) {
	case int64:
		return x
	case float64:
		return int64(x)
	case int:
		return int64(x)
	default:
		return 0
	}
}

func asIntPtr(v any) *int {
	if v == nil {
		return nil
	}
	i := int(asInt64(v))
	return &i
}

func asInt64Ptr(v any) *int64 {
	if v == nil {
		return nil
	}
	i := asInt64(v)
	return &i
}

func asFloat64(v any) float64 {
	if v == nil {
		return 0
	}
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	default:
		return 0
	}
}

func asBool(v any) bool {
	return asInt64(v) != 0
}

func asBoolPtr(v any) *bool {
	if v == nil {
		return nil
	}
	b := asBool(v)
	return &b
}

func asRawJSON(v any) json.RawMessage {
	str := strings.TrimSpace(asString(v))
	if str == "" || !json.Valid([]byte(str)) {
		return nil
	}
	return json.RawMessage(str)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullStringPtr(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

func nullIntPtr(i *int) any {
	if i == nil {
		return nil
	}
	return *i
}

func nullInt64Ptr(i *int64) any {
	if i == nil {
		return nil
	}
	return *i
}

func nullRawJSON(raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return string(raw)
}
