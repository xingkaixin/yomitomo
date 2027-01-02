package weread

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func intPtr(v int) *int { return &v }

func newMockWeReadServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, apiName string, payload map[string]any)) (*httptest.Server, *atomic.Int64, *atomic.Int64) {
	t.Helper()
	var stateNew, stateClosed atomic.Int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		apiName, _ := payload["api_name"].(string)
		handler(w, r, apiName, payload)
	}))
	srv.Config.ConnState = func(_ net.Conn, st http.ConnState) {
		switch st {
		case http.StateNew:
			stateNew.Add(1)
		case http.StateClosed:
			stateClosed.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)
	return srv, &stateNew, &stateClosed
}

func writeBookDetailResponse(w http.ResponseWriter, apiName, bookID string, hlCount, thCount int) {
	w.Header().Set("Content-Type", "application/json")
	switch apiName {
	case "/book/info":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"bookId": bookID,
			"title":  "Title " + bookID,
			"author": "Author",
			"cover":  "https://example.com/" + bookID + ".jpg",
		})
	case "/book/chapterinfo":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"chapters": []map[string]any{{"chapterUid": 1, "chapterIdx": 1, "title": "Ch 1", "level": 1}},
		})
	case "/book/getprogress":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"book": map[string]any{"progress": 50, "chapterUid": 1, "updateTime": 1700000000},
		})
	case "/book/bookmarklist":
		updated := make([]map[string]any, 0, hlCount)
		for i := 0; i < hlCount; i++ {
			updated = append(updated, map[string]any{
				"bookmarkId": fmt.Sprintf("%s_bm_%d", bookID, i),
				"bookId":     bookID,
				"chapterUid": 1,
				"range":      fmt.Sprintf("%d-%d", i*10, i*10+5),
				"markText":   fmt.Sprintf("mark %d", i),
				"createTime": 1700000000 + i,
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"updated": updated})
	case "/review/list/mine":
		reviews := make([]map[string]any, 0, thCount)
		for i := 0; i < thCount; i++ {
			reviews = append(reviews, map[string]any{
				"review": map[string]any{
					"reviewId":   fmt.Sprintf("%s_rev_%d", bookID, i),
					"bookId":     bookID,
					"chapterUid": 1,
					"range":      fmt.Sprintf("%d-%d", i*10, i*10+5),
					"abstract":   "quote",
					"content":    fmt.Sprintf("thought %d", i),
					"createTime": 1700000000 + i,
				},
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"reviews": reviews, "hasMore": 0})
	default:
		http.Error(w, "unknown api", http.StatusNotFound)
	}
}

func TestClientConnectionPoolingReuse(t *testing.T) {
	srv, stateNew, stateClosed := newMockWeReadServer(t, func(w http.ResponseWriter, r *http.Request, apiName string, payload map[string]any) {
		bid, _ := payload["bookId"].(string)
		if bid == "" {
			bid, _ = payload["bookid"].(string)
		}
		writeBookDetailResponse(w, apiName, bid, 2, 1)
	})

	client := NewClientWithOptions(srv.URL, 5*time.Second, 10*time.Second)
	books := make([]store.WeReadBookRecord, 40)
	for i := range books {
		books[i] = store.WeReadBookRecord{
			BookID:      fmt.Sprintf("b%02d", i),
			Title:       fmt.Sprintf("Title b%02d", i),
			NoteCount:   2,
			ReviewCount: 1,
			Sort:        intPtr(1000 + i),
		}
	}

	details, err := client.SyncAllDetails(t.Context(), "secret", books)
	if err != nil {
		t.Fatalf("SyncAllDetails: %v", err)
	}
	if len(details) != 40 {
		t.Fatalf("got %d details, want 40", len(details))
	}
	if got := stateNew.Load(); got > 16 {
		t.Fatalf("expected pooled connections <= 16, got StateNew=%d StateClosed=%d", got, stateClosed.Load())
	}
	if got := stateClosed.Load(); got != 0 {
		t.Fatalf("expected 0 closed idle connections during sync, got StateClosed=%d", got)
	}
}

func TestSyncIncrementalSkipsEmptyAndUnchangedBooks(t *testing.T) {
	var detailReqs atomic.Int32
	srv, _, _ := newMockWeReadServer(t, func(w http.ResponseWriter, r *http.Request, apiName string, payload map[string]any) {
		detailReqs.Add(1)
		bid, _ := payload["bookId"].(string)
		if bid == "" {
			bid, _ = payload["bookid"].(string)
		}
		writeBookDetailResponse(w, apiName, bid, 3, 1)
	})

	client := NewClientWithOptions(srv.URL, 5*time.Second, 10*time.Second)
	books := []store.WeReadBookRecord{
		{BookID: "unchanged", Title: "Title unchanged", Author: "Author", NoteCount: 2, ReviewCount: 1, Sort: intPtr(100)},
		{BookID: "changed_sort", Title: "Title changed_sort", Author: "Author", NoteCount: 3, ReviewCount: 1, Sort: intPtr(201)},
		{BookID: "zero_notes", Title: "Title zero_notes", Author: "Author", NoteCount: 0, ReviewCount: 0, BookmarkCount: 0, Sort: intPtr(300)},
		{BookID: "new_book", Title: "Title new_book", Author: "Author", NoteCount: 3, ReviewCount: 1, Sort: intPtr(400)},
	}
	existing := map[string]store.WeReadBookRecord{
		"unchanged":    {BookID: "unchanged", Title: "Title unchanged", Author: "Author", NoteCount: 2, BookmarkCount: 2, ReviewCount: 1, Sort: intPtr(100)},
		"changed_sort": {BookID: "changed_sort", Title: "Title changed_sort", Author: "Author", NoteCount: 2, BookmarkCount: 2, ReviewCount: 1, Sort: intPtr(200)},
		"zero_notes":   {BookID: "zero_notes", Title: "Title zero_notes", Author: "Author", NoteCount: 1, BookmarkCount: 1, ReviewCount: 0, Sort: intPtr(299)},
	}

	res, err := client.SyncIncremental(t.Context(), "secret", books, existing)
	if err != nil {
		t.Fatalf("SyncIncremental: %v", err)
	}
	if res.SkippedEmpty != 1 || res.SkippedUnchanged != 1 {
		t.Fatalf("unexpected skip counts: %+v", res)
	}
	if got := detailReqs.Load(); got != 10 {
		t.Fatalf("expected 10 detail requests (2 changed/new books x 5), got %d", got)
	}
	if len(res.Details) != 2 {
		t.Fatalf("expected 2 fetched details, got %d", len(res.Details))
	}
	auth := map[string]bool{}
	for _, id := range res.AuthoritativeIDs {
		auth[id] = true
	}
	if !auth["unchanged"] || !auth["changed_sort"] || !auth["new_book"] || auth["zero_notes"] {
		t.Fatalf("unexpected authoritative IDs: %v", res.AuthoritativeIDs)
	}
}

func TestFailFastCancellationOn401AndBlackholeTimeout(t *testing.T) {
	t.Run("401 aborts queued books and preserves auth error", func(t *testing.T) {
		var reqs atomic.Int32
		srv, _, _ := newMockWeReadServer(t, func(w http.ResponseWriter, r *http.Request, apiName string, payload map[string]any) {
			reqs.Add(1)
			http.Error(w, `{"errcode":-2012,"errmsg":"unauthorized"}`, http.StatusUnauthorized)
		})
		client := NewClientWithOptions(srv.URL, 5*time.Second, 10*time.Second)
		books := make([]store.WeReadBookRecord, 40)
		for i := range books {
			books[i] = store.WeReadBookRecord{BookID: fmt.Sprintf("b%02d", i), NoteCount: 1, Sort: intPtr(i)}
		}

		_, err := client.SyncAllDetails(t.Context(), "bad-key", books)
		if err == nil || !strings.Contains(err.Error(), "WeRead HTTP 401") {
			t.Fatalf("expected HTTP 401 root error, got %v", err)
		}
		if got := reqs.Load(); got > 20 {
			t.Fatalf("expected fail-fast abort before queued books fired, got %d requests for 40 books", got)
		}
	})

	t.Run("FetchBookDetail cancels sibling endpoints on first error", func(t *testing.T) {
		siblingStarted := make(chan struct{}, 4)
		siblingCanceled := make(chan struct{}, 4)
		done := make(chan struct{})
		srv, _, _ := newMockWeReadServer(t, func(w http.ResponseWriter, r *http.Request, apiName string, payload map[string]any) {
			if apiName == "/book/info" {
				select {
				case <-siblingStarted:
				case <-done:
					return
				}
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			select {
			case siblingStarted <- struct{}{}:
			default:
			}
			select {
			case <-r.Context().Done():
				siblingCanceled <- struct{}{}
			case <-done:
			}
		})
		t.Cleanup(func() { close(done) })

		client := NewClientWithOptions(srv.URL, 5*time.Second, 5*time.Second)
		t0 := time.Now()
		_, err := client.FetchBookDetail(t.Context(), "bad-key", "b1")
		if err == nil || !strings.Contains(err.Error(), "WeRead HTTP 401") {
			t.Fatalf("expected HTTP 401, got %v", err)
		}
		if elapsed := time.Since(t0); elapsed > 500*time.Millisecond {
			t.Fatalf("FetchBookDetail did not cancel siblings fast: %v", elapsed)
		}
		select {
		case <-siblingCanceled:
		case <-time.After(500 * time.Millisecond):
			t.Fatal("expected sibling endpoints to observe context cancellation")
		}
	})

	t.Run("blackholed server hits ResponseHeaderTimeout and cancels queue", func(t *testing.T) {
		var reqs atomic.Int32
		done := make(chan struct{})
		srv, _, _ := newMockWeReadServer(t, func(w http.ResponseWriter, r *http.Request, apiName string, payload map[string]any) {
			reqs.Add(1)
			select {
			case <-r.Context().Done():
			case <-done:
			}
		})
		t.Cleanup(func() { close(done) })

		client := NewClientWithOptions(srv.URL, 80*time.Millisecond, 2*time.Second)
		books := make([]store.WeReadBookRecord, 30)
		for i := range books {
			books[i] = store.WeReadBookRecord{BookID: fmt.Sprintf("b%02d", i), NoteCount: 1, Sort: intPtr(i)}
		}

		t0 := time.Now()
		_, err := client.SyncAllDetails(t.Context(), "key", books)
		elapsed := time.Since(t0)
		if err == nil {
			t.Fatal("expected timeout error on blackholed server")
		}
		if elapsed > 600*time.Millisecond {
			t.Fatalf("blackholed sync took too long (fail-fast broken): %v", elapsed)
		}
		if got := reqs.Load(); got > 20 {
			t.Fatalf("queued books were not canceled on timeout: %d requests fired", got)
		}
	})
}

func TestSkillVersionUpgradeRetry(t *testing.T) {
	var seenVersions []string
	srv, _, _ := newMockWeReadServer(t, func(w http.ResponseWriter, r *http.Request, apiName string, payload map[string]any) {
		ver, _ := payload["skill_version"].(string)
		seenVersions = append(seenVersions, ver)
		w.Header().Set("Content-Type", "application/json")
		if len(seenVersions) == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"upgrade_info": map[string]any{"latest_version": "9.9.9"},
				"hasMore":      0,
				"books":        []any{},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"hasMore": 0,
			"books":   []map[string]any{{"bookId": "b1", "noteCount": 1, "sort": 10, "book": map[string]any{"title": "T"}}},
		})
	})

	client := NewClientWithOptions(srv.URL, 5*time.Second, 5*time.Second)
	books, err := client.FetchNotebooks(t.Context(), "key")
	if err != nil || len(books) != 1 {
		t.Fatalf("FetchNotebooks: books=%+v err=%v", books, err)
	}
	if len(seenVersions) != 2 || seenVersions[0] != DefaultSkillVer || seenVersions[1] != "9.9.9" {
		t.Fatalf("unexpected skill_version sequence: %v", seenVersions)
	}
}
