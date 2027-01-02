package store

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStoreFullContractRoundTrip(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, DBFileName)
	st, err := Open(ctx, dbPath, tmpDir, false)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	// Shell store defaults
	shell, err := st.ReadShellStore(ctx)
	if err != nil {
		t.Fatalf("ReadShellStore: %v", err)
	}
	if shell.Settings.UILanguage != "zh-CN" || len(shell.Settings.LibraryContentSources) != 5 {
		t.Fatalf("unexpected default settings: %+v", shell.Settings)
	}

	// Upsert article + annotation + comment
	now := NowISO()
	art := ArticleRecord{
		ID:           "art_test_1",
		URL:          "https://example.com/a",
		CanonicalURL: "https://example.com/a",
		SourceType:   "web",
		Title:        "Local First Architecture",
		Byline:       "Test Author",
		Excerpt:      "SQLite stores every annotation locally.",
		ContentHTML:  "<p>SQLite stores every annotation locally.</p>",
		ContentHash:  "hash1",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if _, err := st.UpsertArticle(ctx, art); err != nil {
		t.Fatalf("UpsertArticle: %v", err)
	}

	ann := AnnotationRecord{
		ID:     "ann_1",
		Anchor: json.RawMessage(`{"exact":"SQLite stores every annotation locally.","prefix":"","suffix":"","start":0,"end":39}`),
		Author: AnnotationAuthorRef{Kind: "user", Username: "reader", Nickname: "Kevin"},
		Color:  "#f59e0b",
		Distillation: &AnnotationDistillation{
			Status:      "published",
			Content:     "本地 SQLite 是唯一事实来源",
			PublishedAt: now,
			UpdatedAt:   now,
			ReviewSessions: json.RawMessage(`[{"id":"s","agentId":"reviewer","messages":[
				{"id":"ask","author":{"kind":"user","username":"reader"},"content":"可行吗？"},
				{"id":"reply","author":{"kind":"agent","agentId":"reviewer","username":"editor"},"content":"可行。","createdAt":"2026-12-20T16:00:00Z"}
			]}]`),
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if _, err := st.SaveAnnotation(ctx, art.ID, ann); err != nil {
		t.Fatalf("SaveAnnotation: %v", err)
	}
	if _, err := st.SaveComment(ctx, art.ID, ann.ID, CommentRecord{
		ID:        "cmt_1",
		Author:    AnnotationAuthorRef{Kind: "user", Username: "reader"},
		Content:   "非常有道理",
		CreatedAt: now,
	}); err != nil {
		t.Fatalf("SaveComment: %v", err)
	}

	full, err := st.GetArticle(ctx, art.ID)
	if err != nil || full == nil {
		t.Fatalf("GetArticle: %v", err)
	}
	if len(full.Annotations) != 1 || len(full.Annotations[0].Comments) != 1 {
		t.Fatalf("expected 1 annotation with 1 comment, got %+v", full.Annotations)
	}
	if full.Annotations[0].Distillation == nil || full.Annotations[0].Distillation.Status != "published" {
		t.Fatalf("expected published distillation")
	}
	var review []struct{ Messages []CommentRecord }
	if err := json.Unmarshal(full.Annotations[0].Distillation.ReviewSessions, &review); err != nil || len(review) != 1 || len(review[0].Messages) != 2 || review[0].Messages[0].Author.Kind != "user" || review[0].Messages[1].Author.AgentID != "reviewer" {
		t.Fatalf("review authors lost on reopen: %+v, %v", review, err)
	}

	// Catalog, collections, pins, distillations, stats
	col, _, err := st.CreateCollection(ctx, "架构笔记", "桌面架构", []ContentRef{{Kind: "article", ID: art.ID}})
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	if _, err := st.SetPin(ctx, "collection", col.ID, true); err != nil {
		t.Fatalf("SetPin: %v", err)
	}

	cat, err := st.ListLibraryCatalog(ctx, LibraryCatalogListInput{
		Scope: LibraryCatalogScope{Kind: "library"},
	})
	if err != nil {
		t.Fatalf("ListLibraryCatalog: %v", err)
	}
	if cat.ItemCounts.Web != 1 || len(cat.Entities) != 1 || cat.Entities[0].Kind != "col" || !cat.Entities[0].Pinned {
		t.Fatalf("unexpected catalog result: %+v", cat)
	}

	dists, err := st.ListDistillations(ctx, DistillationLibraryInput{Query: "SQLite"})
	if err != nil || dists.TotalCount != 1 {
		t.Fatalf("ListDistillations: err=%v total=%d", err, dists.TotalCount)
	}

	stats, err := st.ReadStatsSnapshot(ctx)
	if err != nil || stats.Stats.Total.Articles != 1 || stats.Stats.Total.Annotations != 1 || stats.Stats.Total.Thoughts != 1 || stats.Stats.Total.AIComments != 1 {
		t.Fatalf("ReadStatsSnapshot: err=%v stats=%+v", err, stats.Stats)
	}
}

func TestReadElectronLibrary(t *testing.T) {
	dir := os.Getenv("YOMITOMO_ELECTRON_TEST_DIR")
	if dir == "" {
		t.Skip("set YOMITOMO_ELECTRON_TEST_DIR to a test library exported by Electron")
	}
	srcDB := filepath.Join(dir, DBFileName)
	tmpDir := t.TempDir()
	dstDB := filepath.Join(tmpDir, DBFileName)
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if _, err := os.Stat(srcDB + suffix); err == nil {
			if err := copyFile(srcDB+suffix, dstDB+suffix); err != nil {
				t.Fatalf("copy %s: %v", suffix, err)
			}
		}
	}

	ctx := context.Background()
	st, err := Open(ctx, dstDB, tmpDir, true)
	if err != nil {
		t.Fatalf("Open Electron DB copy: %v", err)
	}
	defer st.Close()

	if _, err := st.ReadShellStore(ctx); err != nil {
		t.Fatalf("ReadShellStore: %v", err)
	}
	cat, err := st.ListLibraryCatalog(ctx, LibraryCatalogListInput{
		Scope:    LibraryCatalogScope{Kind: "library"},
		Page:     1,
		PageSize: 12,
	})
	if err != nil {
		t.Fatalf("ListLibraryCatalog: %v", err)
	}
	if _, err := st.ReadWeReadState(ctx); err != nil {
		t.Fatalf("ReadWeReadState: %v", err)
	}
	if _, err := st.ReadStatsSnapshot(ctx); err != nil {
		t.Fatalf("ReadStatsSnapshot: %v", err)
	}

	for _, e := range cat.Entities {
		if e.Article != nil {
			full, err := st.GetArticle(ctx, e.Article.ID)
			if err != nil || full == nil {
				t.Fatalf("GetArticle: %v", err)
			}
			if _, err := json.Marshal(full); err != nil {
				t.Fatalf("json.Marshal(full): %v", err)
			}
			if toks := strings.Fields(full.Title); len(toks) > 0 {
				q := strings.Trim(toks[0], ":：,.!?()[]{}\"'")
				if q != "" {
					if _, err := st.QuickSearch(ctx, q, 10); err != nil {
						t.Fatalf("QuickSearch: %v", err)
					}
				}
			}
			break
		}
	}
}

func TestWeReadStatsAndSanitizeAssistantProgress(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	st, err := Open(ctx, filepath.Join(tmpDir, DBFileName), tmpDir, false)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	// 1. WeRead reading stats must accept both non-nil and nil *int64 source_base_time.
	baseSec := int64(1735200000)
	if _, err := st.SaveWeReadReadingStats(ctx, "weekly", 1734912000, &baseSec, json.RawMessage(`{"totalReadingTime":120}`)); err != nil {
		t.Fatalf("SaveWeReadReadingStats (non-nil *int64): %v", err)
	}
	if _, err := st.SaveWeReadReadingStats(ctx, "overall", 0, nil, json.RawMessage(`{"totalReadingTime":999}`)); err != nil {
		t.Fatalf("SaveWeReadReadingStats (nil *int64): %v", err)
	}

	// 2. Execution run recording round-trip.
	if err := st.InsertAssistantExecutionRun(ctx, AssistantExecutionInsert{
		ID:            "run_int64_test",
		CreatedAt:     NowISO(),
		AgentID:       "agent_reading_partner",
		TaskType:      "annotation",
		RequestedMode: "chat",
		EffectiveMode: "chat",
		ProviderID:    "prov_1",
		ProviderName:  "Test",
		ModelName:     "gpt-test",
		Status:        "success",
		DurationMs:    420,
	}); err != nil {
		t.Fatalf("InsertAssistantExecutionRun: %v", err)
	}

	// 3. Corrupted {"steps":null} in reader_chat_state is stripped on sanitize.
	dirty := json.RawMessage(`{"sessions":[{"id":"s1","messages":[{"id":"m1","role":"assistant","content":"hi","assistantProgress":{"steps":null}},{"id":"m2","role":"assistant","content":"ok","assistantProgress":{"steps":[{"id":"1","label":"read_article","status":"done"}]}}]}]}`)
	cleaned := string(sanitizeReaderChatState(dirty))
	if strings.Contains(cleaned, `"steps":null`) {
		t.Fatalf("sanitizeReaderChatState kept null steps: %s", cleaned)
	}
	if !strings.Contains(cleaned, `"read_article"`) {
		t.Fatalf("sanitizeReaderChatState dropped valid steps: %s", cleaned)
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}

func TestStatsUseLocalMondayAndSeparateThoughtsFromReplies(t *testing.T) {
	ctx := t.Context()
	st, err := Open(ctx, filepath.Join(t.TempDir(), DBFileName), "", false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	db, err := st.DB()
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO articles (id,url,canonical_url,title,content_hash,created_at,updated_at)
  VALUES ('book','test','test','Book','a','2026-08-15T08:00:00Z','2026-12-20T16:10:00Z')`,
		`INSERT INTO annotations (id,article_id,anchor,author,color,created_at,updated_at,distillation_review_sessions)
  VALUES ('note','book','{}','user','yellow','2026-12-20T15:30:00Z','2026-12-20T15:30:00Z','[{"messages":[{"author":"ai","createdAt":"2026-12-20T16:01:00Z"}]}]')`,
		`INSERT INTO comments (id,annotation_id,author,content,created_at,reply_to) VALUES
  ('thought','note','user','first','2026-12-20T15:30:00Z',NULL),
  ('answer','note','ai','second','2026-12-20T16:30:00Z','thought')`,
	} {
		if _, err := db.Execute(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	monday := time.Date(2026, 12, 21, 8, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	snap, err := st.statsAt(ctx, monday)
	if err != nil {
		t.Fatal(err)
	}
	week := ReadingStatsPeriod{Articles: 1, Comments: 1, AIComments: 2}
	if snap.Stats.Week != week || snap.Stats.Today != week || snap.Stats.Total.Thoughts != 1 || snap.Stats.Total.Comments != 1 || snap.ActivityStartDate != "2026-08-15" {
		t.Fatalf("incorrect local stats: %+v", snap.Stats)
	}
	if len(snap.ActivityDays) != 70 || snap.ActivityDays[68].Level != 2 || snap.ActivityDays[69].Level != 4 || snap.ActivityDays[69].Score != 2 {
		t.Fatalf("unexpected heatmap: %+v", snap.ActivityDays)
	}
}

// A late save from another window used to drop entire conversations, and
// clearing a conversation used to bring back just the assistant replies.
func TestReaderChatKeepsOtherSessionsOnSaveAndClear(t *testing.T) {
	ctx := t.Context()
	st, err := Open(ctx, ":memory:", t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const id = "chat-article"
	now := NowISO()
	article := ArticleRecord{ID: id, SourceType: "text", Title: "Reading", URL: "text://test", ContentHTML: "<p>text</p>", ContentHash: "test", CreatedAt: now, UpdatedAt: now}
	if _, err := st.UpsertArticle(ctx, article); err != nil {
		t.Fatal(err)
	}
	save := func(state ReaderChatState) ReaderChatState {
		t.Helper()
		raw, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = st.MergeReaderChatState(ctx, id, raw); err != nil {
			t.Fatal(err)
		}
		saved, err := st.GetArticle(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		var result ReaderChatState
		if err = json.Unmarshal(saved.ReaderChatState, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	a := ReaderChatSession{ID: "a", ArticleID: id, CreatedAt: "2026-09-01", UpdatedAt: "2026-09-02", Messages: []ReaderChatMessage{
		{ID: "q", Role: "user", Content: "Why?", CreatedAt: "2026-09-01"}, {ID: "r", Role: "assistant", Content: "Because", CreatedAt: "2026-09-02"},
	}}
	b := ReaderChatSession{ID: "b", ArticleID: id, CreatedAt: "2026-09-03", UpdatedAt: "2026-09-03", Messages: []ReaderChatMessage{{ID: "b1", Role: "user", Content: "How?", CreatedAt: "2026-09-03"}}}
	save(ReaderChatState{ArticleID: id, ActiveSessionID: b.ID, Sessions: []ReaderChatSession{a, b}, SelectedAssistantID: "chosen", CreatedAt: a.CreatedAt, UpdatedAt: b.UpdatedAt})
	a.Messages = a.Messages[:1]
	late := save(ReaderChatState{ArticleID: id, ActiveSessionID: a.ID, Sessions: []ReaderChatSession{a}, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt})
	if late.ActiveSessionID != "b" || late.SelectedAssistantID != "chosen" || len(late.Sessions) != 2 || len(late.Sessions[0].Messages) != 2 {
		t.Fatalf("late save lost current chat: %+v", late)
	}
	late.ActiveSessionID = "a"
	late.Sessions[0].Messages = []ReaderChatMessage{}
	late.Sessions[0].UpdatedAt = "2026-09-04"
	late.UpdatedAt = late.Sessions[0].UpdatedAt
	got := save(late)
	if len(got.Sessions[0].Messages) != 0 || len(got.Sessions[1].Messages) != 1 {
		t.Fatalf("clear changed the wrong messages: %+v", got)
	}
}

func TestEbookSearchKeepsTheTitleTheReaderChose(t *testing.T) {
	ctx := t.Context()
	st, err := Open(ctx, ":memory:", t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := NowISO()
	book := ArticleRecord{
		ID: "book", URL: "ebook:book", SourceType: "ebook", Title: "白桥故事 3（力荐）【第2版】",
		Ebook:       &EbookFull{Metadata: json.RawMessage(`{"fileName":"book.epub"}`), Chapters: json.RawMessage(`[]`)},
		ContentHash: "book", CreatedAt: now, UpdatedAt: now,
	}
	if _, err := st.UpsertArticle(ctx, book); err != nil {
		t.Fatal(err)
	}
	find := func(title string) {
		t.Helper()
		result, err := st.ListLibraryCatalog(ctx, LibraryCatalogListInput{Query: title})
		if err != nil || len(result.Entities) != 1 || result.Entities[0].Title() != title {
			t.Fatalf("could not find %q by its displayed title: %+v, %v", title, result.Entities, err)
		}
	}
	find("白桥故事3【第2版】")
	custom := "白桥故事（朋友推荐）"
	if _, err := st.UpdateArticleMetadata(ctx, book.ID, &custom, nil); err != nil {
		t.Fatal(err)
	}
	find(custom)
}

func TestWeReadCatalogUsesLastReadAndDoesNotCountHighlightsTwice(t *testing.T) {
	ctx, dir := context.Background(), t.TempDir()
	st, err := Open(ctx, filepath.Join(dir, DBFileName), dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	first, last := int64(1700000000000), int64(1710000000)
	if err := st.UpsertWeReadBooks(ctx, []WeReadBookRecord{
		{BookID: "a", Title: "Later sync", LastReadAt: &first, UpdatedAt: "2026-03-01T00:00:00.000Z", NoteCount: 5, BookmarkCount: 4},
		{BookID: "b", Title: "More notes", LastReadAt: &last, UpdatedAt: "2026-01-01T00:00:00.000Z", NoteCount: 6, BookmarkCount: 1},
	}); err != nil {
		t.Fatal(err)
	}
	for _, order := range []string{"recent", "annotations"} {
		list, err := st.ListLibraryCatalog(ctx, LibraryCatalogListInput{Sort: order})
		if err != nil {
			t.Fatal(err)
		}
		if len(list.Entities) != 2 || list.Entities[0].Title() != "More notes" || list.Entities[1].Annotations() != 5 {
			t.Errorf("unexpected order or note count when sorting by %s: %+v", order, list.Entities)
		}
	}
}

func TestPragmasReopenSchemaCacheAndConcurrentBackup(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, DBFileName)
	st, err := Open(ctx, dbPath, dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	assertPragmas := func(stage string) {
		t.Helper()
		db, err := st.DB()
		if err != nil {
			t.Fatalf("%s DB(): %v", stage, err)
		}
		check := func(pragma, want string) {
			rows, err := db.Query(ctx, "PRAGMA "+pragma)
			if err != nil || len(rows.Values) == 0 {
				t.Fatalf("%s PRAGMA %s failed: %v", stage, pragma, err)
			}
			got := strings.ToLower(asString(rows.Values[0][0]))
			if got != want {
				t.Fatalf("%s PRAGMA %s = %q, want %q", stage, pragma, got, want)
			}
		}
		check("journal_mode", "wal")
		check("synchronous", "1")
		check("cache_size", "-32000")
		check("temp_store", "2")
	}

	assertPragmas("Open")
	if !st.ObjectExists(ctx, "articles") || st.ObjectExists(ctx, "nonexistent_table_xyz") {
		t.Fatal("unexpected ObjectExists result before Reopen")
	}
	if err := st.Reopen(ctx); err != nil {
		t.Fatalf("Reopen: %v", err)
	}
	assertPragmas("Reopen")
	if !st.ObjectExists(ctx, "articles") || !st.ObjectExists(ctx, "library_catalog_fts") {
		t.Fatal("ObjectExists failed after Reopen")
	}

	now := NowISO()
	if _, err := st.UpsertArticle(ctx, ArticleRecord{
		ID: "bak_art", URL: "https://example.com/bak", CanonicalURL: "https://example.com/bak",
		SourceType: "web", Title: "Backup WAL Test", ContentHTML: "<p>hello</p>", ContentHash: "h_bak",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	readErrs := make(chan error, 1)
	go func() {
		for {
			select {
			case <-done:
				return
			default:
				rec, err := st.GetArticleSummary(ctx, "bak_art")
				if err != nil || rec == nil || rec.Title != "Backup WAL Test" {
					select {
					case readErrs <- err:
					default:
					}
					return
				}
			}
		}
	}()
	backupPath := filepath.Join(t.TempDir(), "snap.sqlite")
	err = st.BackupDatabase(ctx, backupPath)
	close(done)
	if err != nil {
		t.Fatalf("BackupDatabase: %v", err)
	}
	select {
	case rErr := <-readErrs:
		t.Fatalf("concurrent reader failed during BackupDatabase: %v", rErr)
	default:
	}

	if err := PrepareBackup(ctx, backupPath, false); err != nil {
		t.Fatalf("PrepareBackup valid: %v", err)
	}
	ro, err := Open(ctx, backupPath, dir, true)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	got, err := ro.GetArticleSummary(ctx, "bak_art")
	_ = ro.Close()
	if err != nil || got == nil || got.Title != "Backup WAL Test" {
		t.Fatalf("backup missed WAL commit: %+v, %v", got, err)
	}

	badPath := filepath.Join(t.TempDir(), "not-sqlite.sqlite")
	if err := os.WriteFile(badPath, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PrepareBackup(ctx, badPath, false); err == nil {
		t.Fatal("PrepareBackup accepted invalid sqlite file")
	}

	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if st.ObjectExists(ctx, "articles") {
		t.Fatal("ObjectExists should return false after Close")
	}
}

func TestMigration0084FTSRowidMapsAndUpgradeRepair(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, DBFileName)

	st, err := Open(ctx, dbPath, dir, false)
	if err != nil {
		t.Fatal(err)
	}
	db, err := st.DB()
	if err != nil {
		t.Fatal(err)
	}
	now := NowISO()
	for _, art := range []ArticleRecord{
		{ID: "a1", URL: "https://example.com/1", CanonicalURL: "https://example.com/1", SourceType: "web", Title: "Alpha Engine", ContentHash: "h1", CreatedAt: now, UpdatedAt: now},
		{ID: "a2", URL: "https://example.com/2", CanonicalURL: "https://example.com/2", SourceType: "web", Title: "Beta Engine", ContentHash: "h2", CreatedAt: now, UpdatedAt: now},
	} {
		if _, err := st.UpsertArticle(ctx, art); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.UpsertWeReadBooks(ctx, []WeReadBookRecord{{BookID: "wr1", Title: "Gamma Book", Author: "Auth", UpdatedAt: now}}); err != nil {
		t.Fatal(err)
	}
	col, _, err := st.CreateCollection(ctx, "Delta Shelf", "Notes", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveAnnotation(ctx, "a1", AnnotationRecord{
		ID: "ann_pub_1", Anchor: json.RawMessage(`{"exact":"quote one"}`), Author: AnnotationAuthorRef{Kind: "user"}, Color: "#f59e0b",
		Distillation: &AnnotationDistillation{Status: "published", Content: "Published One Insight", PublishedAt: now, UpdatedAt: now},
		CreatedAt:    now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveAnnotation(ctx, "a1", AnnotationRecord{
		ID: "ann_pub_2", Anchor: json.RawMessage(`{"exact":"quote two"}`), Author: AnnotationAuthorRef{Kind: "user"}, Color: "#f59e0b",
		Distillation: &AnnotationDistillation{Status: "published", Content: "Published Two Insight", PublishedAt: now, UpdatedAt: now},
		CreatedAt:    now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveAnnotation(ctx, "a1", AnnotationRecord{
		ID: "ann_plain", Anchor: json.RawMessage(`{"exact":"plain note"}`), Author: AnnotationAuthorRef{Kind: "user"}, Color: "#f59e0b",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	for _, stmt := range []string{
		`DELETE FROM __yomitomo_migrations WHERE id = '0084_fts_rowid_maps_and_hot_indexes'`,
		`DROP TRIGGER IF EXISTS distillation_library_fts_rows_delete`,
		`DROP TRIGGER IF EXISTS distillation_library_insert`,
		`DROP TRIGGER IF EXISTS distillation_library_update_remove`,
		`DROP TRIGGER IF EXISTS distillation_library_update_upsert`,
		`DROP TABLE IF EXISTS distillation_library_fts_rows`,
		`DROP TRIGGER IF EXISTS library_catalog_fts_rows_delete`,
		`DROP TRIGGER IF EXISTS library_catalog_articles_insert`,
		`DROP TRIGGER IF EXISTS library_catalog_articles_update`,
		`DROP TRIGGER IF EXISTS library_catalog_articles_delete`,
		`DROP TRIGGER IF EXISTS library_catalog_weread_insert`,
		`DROP TRIGGER IF EXISTS library_catalog_weread_update`,
		`DROP TRIGGER IF EXISTS library_catalog_weread_delete`,
		`DROP TRIGGER IF EXISTS library_catalog_collections_insert`,
		`DROP TRIGGER IF EXISTS library_catalog_collections_update`,
		`DROP TRIGGER IF EXISTS library_catalog_collections_delete`,
		`DROP TABLE IF EXISTS library_catalog_fts_rows`,
		`DELETE FROM library_catalog_fts WHERE kind = 'article' AND id = 'a2'`,
		`DELETE FROM library_catalog_fts WHERE kind = 'weread' AND id = 'wr1'`,
		`INSERT INTO library_catalog_fts (kind, id, search_text) VALUES ('article', 'ghost_art', 'OrphanGhostArticle')`,
		`INSERT INTO library_catalog_fts (kind, id, search_text) VALUES ('collection', 'ghost_col', 'OrphanGhostCol')`,
		`INSERT INTO library_catalog_fts (kind, id, search_text) VALUES ('article', 'a1', 'Alpha Engine')`,
		`DELETE FROM distillation_library_fts WHERE annotation_id = 'ann_pub_2'`,
		`INSERT INTO distillation_library_fts (annotation_id, article_id, search_text) VALUES ('ghost_ann', 'a1', 'OrphanGhostDistill')`,
		`INSERT INTO distillation_library_fts (annotation_id, article_id, search_text) VALUES ('ann_pub_1', 'a1', 'Published One Insight')`,
	} {
		if _, err := db.Execute(ctx, stmt); err != nil {
			t.Fatalf("prep pre-0084 (%s): %v", stmt, err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	st, err = Open(ctx, dbPath, dir, false)
	if err != nil {
		t.Fatalf("Open upgrade 0084: %v", err)
	}
	defer st.Close()
	db, _ = st.DB()

	countFTS := func(table, where string, args ...any) int64 {
		t.Helper()
		rows, err := db.Query(ctx, "SELECT count(*) FROM "+table+" "+where, args...)
		if err != nil {
			t.Fatalf("count %s %s: %v", table, where, err)
		}
		return asInt64(rows.Values[0][0])
	}

	if got := countFTS("library_catalog_fts", ""); got != 4 {
		t.Fatalf("expected 4 library_catalog_fts rows (2 articles + 1 weread + 1 col), got %d", got)
	}
	if got := countFTS("library_catalog_fts_rows", ""); got != 4 {
		t.Fatalf("expected 4 library_catalog_fts_rows, got %d", got)
	}
	if got := countFTS("library_catalog_fts", `WHERE library_catalog_fts MATCH '"OrphanGhostArticle"'`); got != 0 {
		t.Fatalf("orphan article remained in FTS: %d", got)
	}
	if got := countFTS("library_catalog_fts", `WHERE library_catalog_fts MATCH '"Beta Engine"'`); got != 1 {
		t.Fatalf("missing article not backfilled into FTS: %d", got)
	}
	if got := countFTS("library_catalog_fts", `WHERE library_catalog_fts MATCH '"Gamma Book"'`); got != 1 {
		t.Fatalf("missing weread book not backfilled into FTS: %d", got)
	}
	if got := countFTS("distillation_library_fts", ""); got != 2 {
		t.Fatalf("expected 2 distillation_library_fts rows, got %d", got)
	}
	if got := countFTS("distillation_library_fts", `WHERE distillation_library_fts MATCH '"Published Two Insight"'`); got != 1 {
		t.Fatalf("missing distillation not backfilled into FTS: %d", got)
	}
	if got := countFTS("distillation_library_fts", `WHERE distillation_library_fts MATCH '"OrphanGhostDistill"'`); got != 0 {
		t.Fatalf("orphan distillation remained in FTS: %d", got)
	}

	if _, err := st.SaveAnnotationDistillation(ctx, "a1", "ann_pub_1", &AnnotationDistillation{Status: "draft", Content: "Draft Only"}, false, nil); err != nil {
		t.Fatal(err)
	}
	if got := countFTS("distillation_library_fts", ""); got != 1 {
		t.Fatalf("unpublishing distillation should remove FTS row, got %d", got)
	}
	if _, err := st.SaveAnnotationDistillation(ctx, "a1", "ann_pub_1", &AnnotationDistillation{Status: "published", Content: "Republished Unique Phrase"}, false, nil); err != nil {
		t.Fatal(err)
	}
	if got := countFTS("distillation_library_fts", `WHERE distillation_library_fts MATCH '"Republished Unique"'`); got != 1 {
		t.Fatalf("republished distillation missing from FTS, got %d", got)
	}

	if _, err := st.InsertReadingReview(ctx, "rev_1", "a1", "ann_pub_1", "distillation", "ann_pub_1", "v1", "snap", "still_agree", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertReadingReview(ctx, "rev_2", "a1", "ann_pub_2", "distillation", "ann_pub_2", "v1", "snap", "still_agree", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DeleteAnnotation(ctx, "a1", "ann_pub_1"); err != nil {
		t.Fatal(err)
	}
	if got := countFTS("reading_memory_reviews", `WHERE id = 'rev_1'`); got != 0 {
		t.Fatalf("DeleteAnnotation leaked reading_memory_reviews row")
	}
	if got := countFTS("reading_memory_reviews", `WHERE id = 'rev_2'`); got != 1 {
		t.Fatalf("DeleteAnnotation deleted unrelated review")
	}
	if got := countFTS("distillation_library_fts", ""); got != 1 {
		t.Fatalf("DeleteAnnotation should leave 1 distillation FTS row, got %d", got)
	}

	newTitle := "Renamed Quantum Title"
	if _, err := st.UpdateArticleMetadata(ctx, "a1", &newTitle, nil); err != nil {
		t.Fatal(err)
	}
	if got := countFTS("library_catalog_fts", `WHERE library_catalog_fts MATCH '"Renamed Quantum"'`); got != 1 {
		t.Fatalf("article rename not reflected in FTS: %d", got)
	}
	if _, err := st.RenameCollection(ctx, col.ID, "Renamed Shelf", nil); err != nil {
		t.Fatal(err)
	}
	if got := countFTS("library_catalog_fts", `WHERE library_catalog_fts MATCH '"Renamed Shelf"'`); got != 1 {
		t.Fatalf("collection rename not reflected in FTS: %d", got)
	}
	if err := st.DeleteArticle(ctx, "a1"); err != nil {
		t.Fatal(err)
	}
	if got := countFTS("distillation_library_fts", ""); got != 0 {
		t.Fatalf("DeleteArticle cascade left %d distillation FTS rows", got)
	}
	if got := countFTS("library_catalog_fts", `WHERE kind = 'article' AND id = 'a1'`); got != 0 {
		t.Fatalf("DeleteArticle left article in library_catalog_fts")
	}
}

func TestPointLookupsAndReaderChatWithoutBody(t *testing.T) {
	ctx := t.Context()
	st, err := Open(ctx, ":memory:", t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	if _, err := st.UpsertArticle(ctx, ArticleRecord{
		ID: "early", URL: "https://example.com/raw", CanonicalURL: "https://example.com/canon",
		SourceType: "web", Title: "Early", ContentHash: "h_early",
		CreatedAt: "2026-01-01T00:00:00.000Z", UpdatedAt: "2026-01-01T00:00:00.000Z",
		ReadingProgress: json.RawMessage(`{"kind":"scroll","progress":0.4,"updatedAt":"2026-05-01T00:00:00.000Z"}`),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertArticle(ctx, ArticleRecord{
		ID: "late", URL: "https://example.com/canon", CanonicalURL: "https://example.com/other",
		SourceType: "web", Title: "Late", ContentHash: "h_late",
		CreatedAt: "2026-02-01T00:00:00.000Z", UpdatedAt: "2026-02-01T00:00:00.000Z",
		ReadingProgress: json.RawMessage(`{"kind":"scroll","progress":0.6,"updatedAt":"2026-06-01T00:00:00.000Z"}`),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertArticle(ctx, ArticleRecord{
		ID: "done", URL: "https://example.com/done", CanonicalURL: "https://example.com/done",
		SourceType: "web", Title: "Done", ContentHash: "h_done",
		CreatedAt: "2026-03-01T00:00:00.000Z", UpdatedAt: "2026-03-01T00:00:00.000Z",
		ReadingProgress: json.RawMessage(`{"kind":"scroll","progress":0.995,"updatedAt":"2026-07-01T00:00:00.000Z"}`),
	}); err != nil {
		t.Fatal(err)
	}

	found, err := st.FindArticleByURLOrCanonical(ctx, "https://example.com/canon")
	if err != nil || found == nil || found.ID != "early" {
		t.Fatalf("FindArticleByURLOrCanonical(canon) = %+v, %v", found, err)
	}
	foundByURL, err := st.FindArticleByURLOrCanonical(ctx, "https://example.com/raw")
	if err != nil || foundByURL == nil || foundByURL.ID != "early" {
		t.Fatalf("FindArticleByURLOrCanonical(raw) = %+v, %v", foundByURL, err)
	}
	foundHash, err := st.FindArticleByContentHash(ctx, "web", "h_late")
	if err != nil || foundHash == nil || foundHash.ID != "late" {
		t.Fatalf("FindArticleByContentHash = %+v, %v", foundHash, err)
	}
	recent, err := st.ReadRecentReading(ctx)
	if err != nil || recent == nil || recent.ID != "late" {
		t.Fatalf("ReadRecentReading = %+v, want late (%v)", recent, err)
	}

	now := NowISO()
	if err := st.UpsertWeReadBooks(ctx, []WeReadBookRecord{
		{BookID: "b1", Title: "First", UpdatedAt: now},
		{BookID: "b2", Title: "Second", UpdatedAt: now},
	}); err != nil {
		t.Fatal(err)
	}
	d, err := st.GetWeReadBookDetail(ctx, "b2")
	if err != nil || d == nil || d.Book.Title != "Second" {
		t.Fatalf("GetWeReadBookDetail(b2) = %+v, %v", d, err)
	}
	missing, err := st.GetWeReadBookDetail(ctx, "missing")
	if err != nil || missing != nil {
		t.Fatalf("GetWeReadBookDetail(missing) = %+v, %v", missing, err)
	}

	selRaw, _, err := st.SelectReaderChatAssistant(ctx, "early", "agent_a", "sess_init")
	if err != nil {
		t.Fatal(err)
	}
	var chat map[string]any
	if err := json.Unmarshal(selRaw, &chat); err != nil || chat["selectedAssistantId"] != "agent_a" || chat["activeSessionId"] != "sess_init" {
		t.Fatalf("unexpected SelectReaderChatAssistant state: %s", selRaw)
	}
	selRaw, _, err = st.SelectReaderChatAssistant(ctx, "early", "", "")
	if err != nil {
		t.Fatal(err)
	}
	chat = nil
	if err := json.Unmarshal(selRaw, &chat); err != nil {
		t.Fatal(err)
	}
	if _, exists := chat["selectedAssistantId"]; exists {
		t.Fatalf("clearing selectedAssistantId left key in state: %s", selRaw)
	}
}

func TestCatalogSearchDistillationsAndStatsParity(t *testing.T) {
	ctx := t.Context()
	st, err := Open(ctx, ":memory:", t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	t1 := "2026-12-10T10:00:00.000Z"
	t2 := "2026-12-20T16:10:00.000Z" // Dec 21 in UTC+8, Dec 20 in UTC-5
	for _, a := range []ArticleRecord{
		{
			ID: "web1", URL: "https://example.com/1", CanonicalURL: "https://example.com/1",
			SourceType: "web", Title: "Zeta Article", Byline: "Alice", LeadImageURL: "data:image/png;base64,AAA",
			ContentHash: "hw1", ReadingProgress: json.RawMessage(`{"kind":"scroll","progress":0.5,"updatedAt":"2026-12-20T16:10:00.000Z"}`),
			CreatedAt: t1, UpdatedAt: t2,
		},
		{
			ID: "eb1", URL: "ebook:eb1", CanonicalURL: "ebook:eb1",
			SourceType: "ebook", Title: "Alpha 故事（豆瓣力荐）", Byline: "Bob", LeadImageURL: "data:image/png;base64,BBB",
			Ebook:       &EbookFull{Metadata: json.RawMessage(`{"fileName":"alpha - Bob.epub"}`), Chapters: json.RawMessage(`[]`)},
			ContentHash: "he1", ReadingProgress: json.RawMessage(`{"kind":"chapter","bookProgress":1.0,"updatedAt":"2026-12-15T10:00:00.000Z"}`),
			CreatedAt: t1, UpdatedAt: t1,
		},
	} {
		if _, err := st.UpsertArticle(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.SaveAnnotation(ctx, "web1", AnnotationRecord{
		ID: "ann1", Anchor: json.RawMessage(`{"exact":"核心架构洞察 HighlightKey"}`),
		Author: AnnotationAuthorRef{Kind: "user"}, Color: "#f59e0b",
		Distillation: &AnnotationDistillation{
			Status: "published", Content: "沉淀观点 DistillKey", PublishedAt: t2, UpdatedAt: t2,
			ReviewSessions: json.RawMessage(`[{"id":"rs1","messages":[{"author":{"kind":"user"},"content":"q","createdAt":"2026-12-20T15:00:00Z"},{"author":{"kind":"agent","agentId":"a1"},"content":"a","createdAt":"2026-12-20T16:05:00Z"}]}]`),
		},
		CreatedAt: t2, UpdatedAt: t2,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveComment(ctx, "web1", "ann1", CommentRecord{
		ID: "c_prim", Author: AnnotationAuthorRef{Kind: "user"}, Content: "Primary ThoughtKey", CreatedAt: t2,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveComment(ctx, "web1", "ann1", CommentRecord{
		ID: "c_reply", Author: AnnotationAuthorRef{Kind: "agent", AgentID: "a1"}, Content: "AI Reply", CreatedAt: "2026-12-20T16:20:00.000Z", ReplyTo: "c_prim",
	}); err != nil {
		t.Fatal(err)
	}
	if db, err := st.DB(); err == nil {
		if _, err := db.Execute(ctx, `UPDATE articles SET updated_at = ? WHERE id = 'web1'`, t2); err != nil {
			t.Fatal(err)
		}
	}
	col, _, err := st.CreateCollection(ctx, "My Shelf", "Desc", []ContentRef{{Kind: "article", ID: "eb1"}})
	if err != nil {
		t.Fatal(err)
	}

	cat, err := st.ListLibraryCatalog(ctx, LibraryCatalogListInput{Scope: LibraryCatalogScope{Kind: "library"}, Page: 1, PageSize: 12})
	if err != nil {
		t.Fatal(err)
	}
	if cat.ItemCounts.Web != 1 || cat.ItemCounts.Ebook != 1 || cat.TotalCount != 2 {
		t.Fatalf("unexpected default catalog counts: %+v", cat)
	}
	var gotCol, gotWeb bool
	for _, e := range cat.Entities {
		if e.Kind == "col" && e.Collection.ID == col.ID {
			gotCol = true
			if len(e.CoverMembers) != 1 || e.CoverMembers[0].Article == nil || e.CoverMembers[0].Article.LeadImageURL != "data:image/png;base64,BBB" {
				t.Fatalf("collection CoverMembers missing hydrated cover: %+v", e.CoverMembers)
			}
		}
		if e.Article != nil && e.Article.ID == "web1" {
			gotWeb = true
			if e.Article.LeadImageURL != "data:image/png;base64,AAA" || e.Article.Counts.AnnotationCount != 1 || e.Article.Counts.AICommentCount != 2 {
				t.Fatalf("article missing hydrated cover/counts: %+v", e.Article)
			}
		}
	}
	if !gotCol || !gotWeb {
		t.Fatalf("expected both col and web1 in default browse: %+v", cat.Entities)
	}

	byTitle, err := st.ListLibraryCatalog(ctx, LibraryCatalogListInput{Scope: LibraryCatalogScope{Kind: "library"}, Sort: "title", Status: "all", Types: []string{"web", "ebook"}})
	if err != nil || len(byTitle.Entities) != 2 || byTitle.Entities[0].Article.ID != "eb1" {
		t.Fatalf("sort=title mismatch: %+v, %v", byTitle.Entities, err)
	}
	completed, err := st.ListLibraryCatalog(ctx, LibraryCatalogListInput{Scope: LibraryCatalogScope{Kind: "library"}, Status: "completed"})
	if err != nil || completed.TotalCount != 1 || completed.Entities[0].Article.ID != "eb1" {
		t.Fatalf("status=completed mismatch: %+v, %v", completed, err)
	}
	annotated, err := st.ListLibraryCatalog(ctx, LibraryCatalogListInput{Scope: LibraryCatalogScope{Kind: "library"}, Status: "annotated"})
	if err != nil || annotated.TotalCount != 1 || annotated.Entities[0].Article.ID != "web1" {
		t.Fatalf("status=annotated mismatch: %+v, %v", annotated, err)
	}

	for _, tc := range []struct {
		q        string
		wantKind string
	}{
		{"HighlightKey", "highlight"},
		{"ThoughtKey", "thought"},
		{"DistillKey", "distillation"},
		{"沉淀", "distillation"},
		{"Zeta Article · Alice", "title"},
	} {
		hits, err := st.QuickSearch(ctx, tc.q, 20)
		if err != nil {
			t.Fatalf("QuickSearch(%q): %v", tc.q, err)
		}
		found := false
		for _, h := range hits {
			if h.Kind == tc.wantKind {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("QuickSearch(%q) missing kind %q in %+v", tc.q, tc.wantKind, hits)
		}
	}

	if db, err := st.DB(); err == nil {
		for _, stmt := range []string{
			`INSERT INTO reading_memory_evidence_receipts (target_type, target_id, article_id, source_version, projector_version, projected_at) VALUES ('annotation_thread', 'ann1', 'web1', 'sv1', 'pv1', '2026-12-20T16:30:00.000Z')`,
			`INSERT INTO reading_memory_evidence_entries (id, article_id, target_type, target_id, asset_type, source_version, projector_version, is_judgment, is_user_authored, search_text, source_created_at, source_updated_at) VALUES ('reading_evidence_annotation:ann1', 'web1', 'annotation_thread', 'ann1', 'annotation', 'sv1', 'pv1', 0, 1, '核心架构洞察 HighlightKey', '2026-12-20T16:10:00.000Z', '2026-12-20T16:10:00.000Z')`,
			`INSERT INTO reading_memory_evidence_entries (id, article_id, target_type, target_id, asset_type, source_comment_id, source_version, projector_version, is_judgment, is_user_authored, search_text, source_created_at, source_updated_at) VALUES ('reading_evidence_comment:c_prim', 'web1', 'annotation_thread', 'ann1', 'comment', 'c_prim', 'sv1', 'pv1', 1, 1, 'Primary ThoughtKey', '2026-12-20T16:10:00.000Z', '2026-12-20T16:10:00.000Z')`,
		} {
			if _, err := db.Execute(ctx, stmt); err != nil {
				t.Fatal(err)
			}
		}
	}
	if hits, err := st.QuickSearch(ctx, "HighlightKey", 20); err != nil || len(hits) != 1 || hits[0].Kind != "highlight" {
		t.Fatalf("QuickSearch(FTS highlight) = %+v, %v", hits, err)
	}
	if hits, err := st.QuickSearch(ctx, "ThoughtKey", 20); err != nil || len(hits) != 1 || hits[0].Kind != "thought" {
		t.Fatalf("QuickSearch(FTS thought) = %+v, %v", hits, err)
	}

	dAll, err := st.ListDistillations(ctx, DistillationLibraryInput{Page: 1, PageSize: 12})
	if err != nil || dAll.TotalCount != 1 || dAll.UnfilteredCount != 1 {
		t.Fatalf("ListDistillations(all): %+v, %v", dAll, err)
	}
	dFTS, err := st.ListDistillations(ctx, DistillationLibraryInput{Query: "DistillKey", Page: 1, PageSize: 12})
	if err != nil || dFTS.TotalCount != 1 || dFTS.UnfilteredCount != 1 {
		t.Fatalf("ListDistillations(FTS): %+v, %v", dFTS, err)
	}
	dShort, err := st.ListDistillations(ctx, DistillationLibraryInput{Query: "沉淀", Page: 1, PageSize: 12})
	if err != nil || dShort.TotalCount != 1 {
		t.Fatalf("ListDistillations(2-rune): %+v, %v", dShort, err)
	}
	dNone, err := st.ListDistillations(ctx, DistillationLibraryInput{Query: "NoSuchMatch", Page: 1, PageSize: 12})
	if err != nil || dNone.TotalCount != 0 || dNone.UnfilteredCount != 1 || len(dNone.Items) != 0 {
		t.Fatalf("ListDistillations(none): %+v, %v", dNone, err)
	}

	summaries, err := st.ReadStatsSummaries(ctx)
	if err != nil || len(summaries) != 2 {
		t.Fatalf("ReadStatsSummaries: len=%d err=%v", len(summaries), err)
	}
	for _, sm := range summaries {
		if sm.ID == "web1" {
			if sm.Counts.AnnotationCount != 1 || sm.Counts.ThoughtCount != 1 || sm.Counts.DiscussionCommentCount != 1 || sm.Counts.AICommentCount != 2 || sm.Counts.DistillationCount != 1 {
				t.Fatalf("unexpected ReadStatsSummaries counts for web1: %+v", sm.Counts)
			}
		}
	}

	utc8 := time.Date(2026, 12, 21, 8, 0, 0, 0, time.FixedZone("UTC+8", 8*3600))
	snap8, err := st.statsAt(ctx, utc8)
	if err != nil {
		t.Fatal(err)
	}
	if snap8.Stats.Today.Articles != 1 || snap8.Stats.Today.Annotations != 1 || snap8.Stats.Today.Thoughts != 1 || snap8.Stats.Today.Comments != 1 || snap8.Stats.Today.AIComments != 2 || snap8.Stats.Today.Distillations != 1 {
		t.Fatalf("unexpected UTC+8 today stats: %+v", snap8.Stats.Today)
	}
	ist := time.Date(2026, 12, 21, 1, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	snapIST, err := st.statsAt(ctx, ist)
	if err != nil {
		t.Fatal(err)
	}
	// 2026-12-20T16:10Z is 2026-12-20 21:40 IST (yesterday in IST, not today Dec 21).
	if snapIST.Stats.Today.Articles != 0 || snapIST.Stats.Total.Articles != 2 || snapIST.Stats.Total.AIComments != 2 {
		t.Fatalf("unexpected IST stats: %+v", snapIST.Stats)
	}
	if nyLoc, loadErr := time.LoadLocation("America/New_York"); loadErr == nil {
		nyNow := time.Date(2026, 12, 21, 10, 0, 0, 0, nyLoc) // 70-day window crosses Nov 1 DST fallback
		snapNY, err := st.statsAt(ctx, nyNow)
		if err != nil {
			t.Fatal(err)
		}
		if snapNY.Stats.Total.Articles != 2 || snapNY.Stats.Today.Articles != 0 || snapNY.ActivityStartDate != "2026-12-10" {
			t.Fatalf("unexpected America/New_York stats: %+v", snapNY)
		}
	}
}
