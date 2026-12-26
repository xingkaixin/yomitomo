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

func TestReadRealElectronDevDatabaseFullContract(t *testing.T) {
	profile := ResolveProfile(false)
	srcDB := filepath.Join(profile.UserDataDir, DBFileName)
	if _, err := os.Stat(srcDB); err != nil {
		t.Skipf("no local Electron dev database at %s", srcDB)
	}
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
	st, err := Open(ctx, dstDB, profile.UserDataDir, true)
	if err != nil {
		t.Fatalf("Open real Electron DB copy: %v", err)
	}
	defer st.Close()

	shell, err := st.ReadShellStore(ctx)
	if err != nil {
		t.Fatalf("ReadShellStore on real DB: %v", err)
	}
	cat, err := st.ListLibraryCatalog(ctx, LibraryCatalogListInput{
		Scope:    LibraryCatalogScope{Kind: "library"},
		Page:     1,
		PageSize: 12,
	})
	if err != nil {
		t.Fatalf("ListLibraryCatalog on real DB: %v", err)
	}
	weread, err := st.ReadWeReadState(ctx)
	if err != nil {
		t.Fatalf("ReadWeReadState on real DB: %v", err)
	}
	stats, err := st.ReadStatsSnapshot(ctx)
	if err != nil {
		t.Fatalf("ReadStatsSnapshot on real DB: %v", err)
	}

	t.Logf("Real Electron DB verified! user=%q lang=%s theme=%s providers=%d agents=%d collections=%d pins=%d catalogTotal=%d counts=%+v wereadBooks=%d statsTotal=%+v",
		shell.User.Nickname, shell.Settings.UILanguage, shell.Settings.ThemeID,
		len(shell.Providers), len(shell.Agents), len(shell.Collections), len(shell.Pins),
		cat.TotalCount, cat.ItemCounts, len(weread.Books), stats.Stats.Total)

	// Hydrate one real article and verify JSON round-trip matches frontend expectations.
	for _, e := range cat.Entities {
		if e.Article != nil {
			full, err := st.GetArticle(ctx, e.Article.ID)
			if err != nil || full == nil {
				t.Fatalf("GetArticle(%s): %v", e.Article.ID, err)
			}
			b, err := json.Marshal(full)
			if err != nil {
				t.Fatalf("json.Marshal(full): %v", err)
			}
			t.Logf("Hydrated real %s article %q (%d bytes JSON, %d annotations)",
				full.SourceType, full.Title, len(b), len(full.Annotations))
			if toks := strings.Fields(full.Title); len(toks) > 0 {
				q := strings.Trim(toks[0], ":：,.!?()[]{}\"'")
				if q != "" {
					hits, err := st.QuickSearch(ctx, q, 10)
					if err != nil {
						t.Fatalf("QuickSearch(%q): %v", q, err)
					}
					t.Logf("QuickSearch(%q) returned %d hits", q, len(hits))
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
