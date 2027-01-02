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
	"strconv"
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

type objectCache struct {
	db    *sqlite.DB
	names map[string]bool
}

type Store struct {
	mu           sync.RWMutex
	db           *sqlite.DB
	path         string
	userDataDir  string
	readOnly     bool
	agentPresets []Agent
	objectsMu    sync.RWMutex
	objects      *objectCache
}

func applyPragmas(ctx context.Context, db *sqlite.DB, readOnly bool) {
	if !readOnly {
		_, _ = db.Execute(ctx, `PRAGMA journal_mode = WAL`)
		_, _ = db.Execute(ctx, `PRAGMA synchronous = NORMAL`)
	}
	_, _ = db.Execute(ctx, `PRAGMA cache_size = -32000`)
	_, _ = db.Execute(ctx, `PRAGMA temp_store = MEMORY`)
	_, _ = db.Execute(ctx, `PRAGMA mmap_size = 268435456`)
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
	applyPragmas(ctx, db, readOnly)
	if !readOnly {
		if err := st.migrate(ctx); err != nil {
			_ = db.Close()
			return nil, err
		}
		st.invalidateObjectCache()
	}
	return st, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invalidateObjectCache()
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
	s.invalidateObjectCache()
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
	if err := s.checkCompatibilityLocked(ctx); err != nil {
		_ = db.Close()
		s.db = nil
		return err
	}
	applyPragmas(ctx, db, s.readOnly)
	return nil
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
		return err
	}
	lvlRows, err := s.db.Query(ctx, `SELECT value FROM __yomitomo_metadata WHERE key = 'database_reader_level' LIMIT 1`)
	if err != nil || len(lvlRows.Values) == 0 {
		return err
	}
	level, err := strconv.Atoi(asString(lvlRows.Values[0][0]))
	if err != nil || level < 1 {
		return fmt.Errorf("DATABASE_METADATA_INVALID")
	}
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

func (s *Store) migrate(ctx context.Context) error {
	db := s.db
	// The MyGo preview created its own complete schema without an Electron migration ledger.
	if s.objectExists(ctx, "articles") && !s.objectExists(ctx, "__yomitomo_migrations") {
		return nil
	}
	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if _, err := tx.Execute(`CREATE TABLE IF NOT EXISTS __yomitomo_migrations (id TEXT PRIMARY KEY NOT NULL, applied_at TEXT NOT NULL)`); err != nil {
			return err
		}
		if _, err := tx.Execute(`CREATE TABLE IF NOT EXISTS __yomitomo_metadata (key TEXT PRIMARY KEY NOT NULL, value TEXT NOT NULL)`); err != nil {
			return err
		}
		applied, err := tx.Query("SELECT id FROM __yomitomo_migrations")
		if err != nil {
			return err
		}
		done := make(map[string]bool, len(applied.Values))
		for _, row := range applied.Values {
			done[asString(row[0])] = true
		}
		for _, migration := range migrations {
			if done[migration.id] {
				continue
			}
			for _, query := range migration.statements {
				if _, err := tx.Execute(query); err != nil {
					return fmt.Errorf("migration %s: %w", migration.id, err)
				}
			}
			if migration.id == "0074_strip_legacy_ebook_chapter_images" {
				if err := stripLegacyEbookImages(tx); err != nil {
					return err
				}
			}
			if _, err := tx.Execute("INSERT INTO __yomitomo_migrations (id, applied_at) VALUES (?, ?)", migration.id, NowISO()); err != nil {
				return err
			}
		}
		columns, err := tx.Query("PRAGMA table_info(app_settings)")
		if err != nil {
			return err
		}
		existing := make(map[string]bool)
		for _, col := range columns.Values {
			existing[asString(col[1])] = true
		}
		for _, column := range []string{
			"bilingual_translation_provider_id TEXT", "bilingual_translation_target_language TEXT",
			"bilingual_translation_style TEXT", "bilingual_translation_ai_context_aware INTEGER",
			"app_lock_enabled INTEGER NOT NULL DEFAULT 0", "app_lock_locked INTEGER NOT NULL DEFAULT 0",
			"app_lock_lock_on_startup INTEGER NOT NULL DEFAULT 0", "app_lock_shortcut TEXT",
			"telemetry_enabled INTEGER NOT NULL DEFAULT 1",
		} {
			name, _, _ := strings.Cut(column, " ")
			if !existing[name] {
				if _, err := tx.Execute("ALTER TABLE app_settings ADD COLUMN " + column); err != nil {
					return err
				}
			}
		}
		_, err = tx.Execute(`INSERT INTO __yomitomo_metadata (key, value) VALUES ('database_reader_level', ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value WHERE value <> excluded.value`, fmt.Sprint(SupportedReaderLevel))
		return err
	})
}

func stripLegacyEbookImages(tx *sqlite.Tx) error {
	rows, err := tx.Query(`SELECT article_id FROM article_bodies WHERE ebook_chapters LIKE '%data:image/%'`)
	if err != nil {
		return err
	}
	src := regexp.MustCompile(`(?i)(<(?:img|image)\b[^>]*?)\s+(?:src|href)=\\"data:[^"\\]*\\"`)
	for _, row := range rows.Values {
		chapters, err := tx.Query("SELECT ebook_chapters FROM article_bodies WHERE article_id = ?", row[0])
		if err != nil {
			return err
		}
		clean := src.ReplaceAllString(asString(chapters.Values[0][0]), "$1")
		if _, err := tx.Execute("UPDATE article_bodies SET ebook_chapters = ? WHERE article_id = ?", clean, row[0]); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) DB() (*sqlite.DB, error) { return s.conn() }

func (s *Store) ObjectExists(ctx context.Context, name string) bool {
	return s.objectExists(ctx, name)
}

func (s *Store) invalidateObjectCache() {
	s.objectsMu.Lock()
	s.objects = nil
	s.objectsMu.Unlock()
}

func (s *Store) objectExists(ctx context.Context, name string) bool {
	db, err := s.conn()
	if err != nil {
		return false
	}
	s.objectsMu.RLock()
	cache := s.objects
	s.objectsMu.RUnlock()
	if cache != nil && cache.db == db {
		return cache.names[name]
	}
	rows, err := db.Query(ctx, `SELECT name FROM sqlite_master`)
	if err != nil {
		return false
	}
	names := make(map[string]bool, len(rows.Values))
	for _, r := range rows.Values {
		if n := asString(r[0]); n != "" {
			names[n] = true
		}
	}
	s.objectsMu.Lock()
	s.objects = &objectCache{db: db, names: names}
	s.objectsMu.Unlock()
	return names[name]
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
