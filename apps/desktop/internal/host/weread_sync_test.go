package host

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/weread"
)

func TestWeReadIncrementalSyncParityAndPruning(t *testing.T) {
	ctx := t.Context()

	type mockBook struct {
		id       string
		title    string
		sort     int
		hlCount  int
		thCount  int
		progress int
	}

	var mu sync.Mutex
	catalog := []mockBook{
		{id: "b1", title: "Book One", sort: 100, hlCount: 2, thCount: 1, progress: 30},
		{id: "b2", title: "Book Two", sort: 200, hlCount: 1, thCount: 0, progress: 60},
		{id: "b3", title: "Book Three", sort: 300, hlCount: 2, thCount: 1, progress: 80},
		{id: "b_empty", title: "Empty Book", sort: 50, hlCount: 0, thCount: 0, progress: 10},
	}

	var detailReqs atomic.Int32
	fetchedBooks := map[string]int{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		apiName, _ := payload["api_name"].(string)

		mu.Lock()
		snap := append([]mockBook(nil), catalog...)
		mu.Unlock()

		find := func(id string) *mockBook {
			for i := range snap {
				if snap[i].id == id {
					return &snap[i]
				}
			}
			return nil
		}

		w.Header().Set("Content-Type", "application/json")
		if apiName == "/user/notebooks" {
			books := make([]map[string]any, 0, len(snap))
			for _, b := range snap {
				books = append(books, map[string]any{
					"bookId":      b.id,
					"noteCount":   b.hlCount,
					"reviewCount": b.thCount,
					"sort":        b.sort,
					"book": map[string]any{
						"bookId": b.id,
						"title":  b.title,
						"author": "Author",
					},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"books": books, "hasMore": 0})
			return
		}

		bid, _ := payload["bookId"].(string)
		if bid == "" {
			bid, _ = payload["bookid"].(string)
		}
		detailReqs.Add(1)
		mu.Lock()
		fetchedBooks[bid]++
		mu.Unlock()

		b := find(bid)
		if b == nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		switch apiName {
		case "/book/info":
			_ = json.NewEncoder(w).Encode(map[string]any{"bookId": b.id, "title": b.title, "author": "Author"})
		case "/book/chapterinfo":
			_ = json.NewEncoder(w).Encode(map[string]any{"chapters": []map[string]any{{"chapterUid": 1, "chapterIdx": 1, "title": "Ch 1", "level": 1}}})
		case "/book/getprogress":
			_ = json.NewEncoder(w).Encode(map[string]any{"book": map[string]any{"progress": b.progress, "chapterUid": 1, "updateTime": int64(b.sort)}})
		case "/book/bookmarklist":
			updated := make([]map[string]any, 0, b.hlCount)
			for i := 0; i < b.hlCount; i++ {
				updated = append(updated, map[string]any{
					"bookmarkId": fmt.Sprintf("%s_bm_%d", b.id, i),
					"bookId":     b.id,
					"chapterUid": 1,
					"range":      fmt.Sprintf("%d-%d", i*10, i*10+4),
					"markText":   fmt.Sprintf("mark %s %d", b.id, i),
					"createTime": b.sort + i,
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"updated": updated})
		case "/review/list/mine":
			reviews := make([]map[string]any, 0, b.thCount)
			for i := 0; i < b.thCount; i++ {
				reviews = append(reviews, map[string]any{
					"review": map[string]any{
						"reviewId":   fmt.Sprintf("%s_rev_%d", b.id, i),
						"bookId":     b.id,
						"chapterUid": 1,
						"range":      fmt.Sprintf("%d-%d", i*10, i*10+4),
						"abstract":   "quote",
						"content":    fmt.Sprintf("thought %s %d", b.id, i),
						"createTime": b.sort + i,
					},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"reviews": reviews, "hasMore": 0})
		}
	}))
	defer srv.Close()

	prevClient := weread.SetDefaultClient(weread.NewClientWithOptions(srv.URL, 5*time.Second, 5*time.Second))
	t.Cleanup(func() { weread.SetDefaultClient(prevClient) })

	prevResolve := weReadResolveAPIKey
	weReadResolveAPIKey = func(_ *Host, gotRef string) (string, error) {
		if gotRef == "" {
			return "", nil
		}
		return "test-api-key", nil
	}
	t.Cleanup(func() { weReadResolveAPIKey = prevResolve })

	h := newTestHost(t)
	ref := "weread:default:apiKey:version:test"
	if err := h.store.SaveWeReadAccount(ctx, ref, "deeplink", "manual", "idle", "", "", ""); err != nil {
		t.Fatal(err)
	}

	// 1. Initial sync skips b_empty (0 notes) and fetches b1, b2, b3 (3 x 5 = 15 detail requests).
	if _, err := h.syncWeRead(ctx, false); err != nil {
		t.Fatalf("initial sync: %v", err)
	}
	if got := detailReqs.Load(); got != 15 {
		t.Fatalf("initial sync detail requests = %d, want 15", got)
	}
	books, err := h.store.ListWeReadBooks(ctx)
	if err != nil || len(books) != 3 {
		t.Fatalf("initial books = %d (%v), want 3", len(books), err)
	}

	// 2. Steady-state 0-change re-sync fires 0 detail requests and preserves stored highlights/thoughts.
	detailReqs.Store(0)
	if _, err := h.syncWeRead(ctx, false); err != nil {
		t.Fatalf("steady resync: %v", err)
	}
	if got := detailReqs.Load(); got != 0 {
		t.Fatalf("steady-state resync fired %d detail requests, want 0", got)
	}
	d1, err := h.store.GetWeReadBookDetail(ctx, "b1")
	if err != nil || d1 == nil || len(d1.Highlights) != 2 || len(d1.Thoughts) != 1 {
		t.Fatalf("steady-state resync altered b1 detail: %+v %v", d1, err)
	}

	// 3. Incremental delta: b1 unchanged, b2 updated (+1 highlight), b3 notes dropped to 0, b_deleted absent, b4 added.
	mu.Lock()
	fetchedBooks = map[string]int{}
	catalog = []mockBook{
		{id: "b1", title: "Book One", sort: 100, hlCount: 2, thCount: 1, progress: 30},    // unchanged
		{id: "b2", title: "Book Two", sort: 250, hlCount: 2, thCount: 1, progress: 75},    // updated
		{id: "b3", title: "Book Three", sort: 350, hlCount: 0, thCount: 0, progress: 80},  // notes dropped to 0 -> must prune
		{id: "b4", title: "Book Four", sort: 400, hlCount: 1, thCount: 1, progress: 20},   // new
	}
	mu.Unlock()
	detailReqs.Store(0)
	if _, err := h.syncWeRead(ctx, false); err != nil {
		t.Fatalf("delta sync: %v", err)
	}
	if got := detailReqs.Load(); got != 10 {
		t.Fatalf("delta sync detail requests = %d, want 10 (only b2 and b4)", got)
	}
	mu.Lock()
	if fetchedBooks["b1"] != 0 || fetchedBooks["b3"] != 0 || fetchedBooks["b2"] != 5 || fetchedBooks["b4"] != 5 {
		t.Fatalf("unexpected per-book fetch counts: %+v", fetchedBooks)
	}
	mu.Unlock()

	books, err = h.store.ListWeReadBooks(ctx)
	if err != nil || len(books) != 3 {
		t.Fatalf("expected 3 books (b1, b2, b4) after pruning b3, got %d (%v)", len(books), err)
	}
	if d3, err := h.store.GetWeReadBookDetail(ctx, "b3"); err != nil || d3 != nil {
		t.Fatalf("zero-note book b3 was not pruned: %+v %v", d3, err)
	}
	d2, err := h.store.GetWeReadBookDetail(ctx, "b2")
	if err != nil || d2 == nil || len(d2.Highlights) != 2 || len(d2.Thoughts) != 1 || d2.Book.ReadingProgress != 75 {
		t.Fatalf("updated book b2 not persisted: %+v %v", d2, err)
	}
	d4, err := h.store.GetWeReadBookDetail(ctx, "b4")
	if err != nil || d4 == nil || len(d4.Highlights) != 1 || len(d4.Thoughts) != 1 {
		t.Fatalf("new book b4 not persisted: %+v %v", d4, err)
	}

	// 4. Deleting b4 from notebooks removes it from SQLite without refetching b1 or b2.
	mu.Lock()
	catalog = []mockBook{
		{id: "b1", title: "Book One", sort: 100, hlCount: 2, thCount: 1, progress: 30},
		{id: "b2", title: "Book Two", sort: 250, hlCount: 2, thCount: 1, progress: 75},
	}
	mu.Unlock()
	detailReqs.Store(0)
	if _, err := h.syncWeRead(ctx, false); err != nil {
		t.Fatalf("delete sync: %v", err)
	}
	if got := detailReqs.Load(); got != 0 {
		t.Fatalf("delete-only sync fired %d detail requests, want 0", got)
	}
	if d4, err := h.store.GetWeReadBookDetail(ctx, "b4"); err != nil || d4 != nil {
		t.Fatalf("deleted book b4 survived sync: %+v %v", d4, err)
	}
}

func TestWeReadAutoSyncDoesNotHoldMaintenanceLockDuringNetworkIO(t *testing.T) {
	ctx := t.Context()
	inNetwork := make(chan struct{}, 1)
	releaseNetwork := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseNetwork) }) }
	t.Cleanup(release)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		apiName, _ := payload["api_name"].(string)
		if apiName == "/user/notebooks" {
			select {
			case inNetwork <- struct{}{}:
			default:
			}
			select {
			case <-releaseNetwork:
			case <-r.Context().Done():
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"books": []any{}, "hasMore": 0})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{})
	}))
	defer srv.Close()

	prevClient := weread.SetDefaultClient(weread.NewClientWithOptions(srv.URL, 5*time.Second, 5*time.Second))
	t.Cleanup(func() { weread.SetDefaultClient(prevClient) })

	prevDelay := weReadAutoSyncInitialDelay
	weReadAutoSyncInitialDelay = 10 * time.Millisecond
	t.Cleanup(func() { weReadAutoSyncInitialDelay = prevDelay })

	prevResolve := weReadResolveAPIKey
	weReadResolveAPIKey = func(_ *Host, gotRef string) (string, error) {
		if gotRef == "" {
			return "", nil
		}
		return "auto-key", nil
	}
	t.Cleanup(func() { weReadResolveAPIKey = prevResolve })

	h := newTestHost(t)
	ref := "weread:default:apiKey:version:auto"
	if err := h.store.SaveWeReadAccount(ctx, ref, "deeplink", "auto", "idle", "", "", ""); err != nil {
		t.Fatal(err)
	}

	h.scheduleWeRead(store.WeReadSettings{Configured: true, SyncMode: "auto"})

	select {
	case <-inNetwork:
	case <-time.After(2 * time.Second):
		t.Fatal("auto-sync never reached network fetch")
	}

	if !h.maintenance.TryLock() {
		t.Fatal("maintenance lock was held during remote WeRead network I/O")
	}
	h.maintenance.Unlock()
	release()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		cfg, _, _ := h.store.ReadWeReadSettings(ctx)
		if cfg.LastSyncAt != "" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("auto-sync did not complete persistence after network release")
}
