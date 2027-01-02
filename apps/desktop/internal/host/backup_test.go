package host

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func TestBackupRestoresRecentNotesAndProtectsLocalFiles(t *testing.T) {
	h := newTestHost(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := h.store.UpsertArticle(ctx, store.ArticleRecord{ID: "book", SourceType: "web", Title: "A", URL: "https://test.invalid/"})
	must(err)
	db, err := h.store.DB()
	must(err)
	_, err = db.Execute(ctx, "UPDATE app_settings SET app_lock_enabled=1, app_lock_locked=1")
	must(err)
	_, err = db.Execute(ctx, "INSERT INTO weread_accounts(id,skill_version,api_key_ref,updated_at) VALUES ('default','1','test-only-ref','2025')")
	must(err)
	_, err = db.Query(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	must(err)
	for _, id := range []string{"first", "second"} {
		_, err := h.store.SaveAnnotation(ctx, "book", store.AnnotationRecord{ID: id, Anchor: json.RawMessage(`{"exact":"笔记"}`), Author: store.AnnotationAuthorRef{Kind: "user"}, Color: "#f4c95d"})
		must(err)
	}
	pdf, err := h.store.WritePDFFile("book", []byte("saved"))
	must(err)
	dir := t.TempDir()
	snapshot := filepath.Join(dir, "book.sqlite")
	must(h.store.BackupDatabase(ctx, snapshot))
	full, err := h.writeFullBackup(ctx, dir)
	must(err)
	for _, file := range []string{snapshot, filepath.Join(full, store.DBFileName)} {
		st, err := store.Open(ctx, file, dir, true)
		must(err)
		article, err := st.GetArticle(ctx, "book")
		must(err)
		if article == nil || len(article.Annotations) != 2 {
			t.Fatalf("%s lost recent notes", file)
		}
		conn, err := st.DB()
		must(err)
		result, err := conn.Query(ctx, "SELECT app_lock_enabled,api_key_ref FROM app_settings,weread_accounts")
		must(err)
		row := result.Values[0]
		if file == snapshot && (row[0] != int64(1) || row[1] != "test-only-ref") {
			t.Fatalf("local backup lost settings %v", row)
		}
		if file != snapshot && (row[0] != int64(0) || row[1] != nil) {
			t.Fatalf("portable backup leaked settings %v", row)
		}
		must(st.Close())
	}
	must(os.WriteFile(pdf, []byte("current"), 0600))
	backupPDF := filepath.Join(full, "pdf", "book.pdf")
	must(os.WriteFile(backupPDF, []byte("corrupt"), 0600))
	_, err = h.store.UpsertArticle(ctx, store.ArticleRecord{ID: "later", SourceType: "web", Title: "Later", URL: "https://test.invalid/later", CanonicalURL: "https://test.invalid/later"})
	must(err)
	if _, err := h.restoreBackup(ctx, full, true); err == nil || err.Error() != "DATA_MANAGEMENT_BACKUP_CHECKSUM_FAILED" {
		t.Fatalf("corrupt backup accepted: %v", err)
	}
	data, err := os.ReadFile(pdf)
	must(err)
	later, err := h.store.GetArticle(ctx, "later")
	must(err)
	if string(data) != "current" || later == nil {
		t.Fatal("failed restore changed current files or database")
	}
	must(os.WriteFile(backupPDF, []byte("saved"), 0600))
	result, err := h.restoreBackup(ctx, full, true)
	must(err)
	data, err = os.ReadFile(pdf)
	must(err)
	later, err = h.store.GetArticle(ctx, "later")
	must(err)
	if string(data) != "saved" || later != nil {
		t.Fatal("full restore did not replace files and database")
	}
	_, err = h.restoreBackup(ctx, result["backupPath"].(string), true)
	must(err)
	data, err = os.ReadFile(pdf)
	must(err)
	later, err = h.store.GetArticle(ctx, "later")
	must(err)
	if string(data) != "current" || later == nil {
		t.Fatal("restore safety backup was incomplete")
	}
	_, err = h.restoreBackup(ctx, snapshot, false)
	must(err)
	data, err = os.ReadFile(pdf)
	must(err)
	later, err = h.store.GetArticle(ctx, "later")
	must(err)
	if string(data) != "current" || later != nil {
		t.Fatal("database-only restore should leave source files untouched")
	}
}

func TestBackupKeepsIPCsAvailableDuringAssetCopyAndReturnsShellStore(t *testing.T) {
	h := newTestHost(t)
	ctx := t.Context()

	for i := range 20 {
		id := fmt.Sprintf("art_%02d", i)
		if _, err := h.store.UpsertArticle(ctx, store.ArticleRecord{
			ID: id, SourceType: "web", Title: "Title " + id,
			URL: "https://test.invalid/" + id, CanonicalURL: "https://test.invalid/" + id,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// Seed enough asset data (~48 MB across 12 files) that asset copy spans multiple IPC polls.
	payload := make([]byte, 4<<20)
	for i := range 12 {
		payload[0] = byte(i)
		if _, err := h.store.WritePDFFile(fmt.Sprintf("asset_%02d", i), payload); err != nil {
			t.Fatal(err)
		}
	}

	var stop atomic.Bool
	var okCalls atomic.Int64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ipc := h.IPC()
		for !stop.Load() {
			if env := ipc.Invoke(ctx, "app:pdfium-wasm-url", nil); env.OK {
				okCalls.Add(1)
			}
			time.Sleep(time.Millisecond)
		}
	}()

	backupDir, err := h.writeFullBackup(ctx, t.TempDir())
	stop.Store(true)
	wg.Wait()
	if err != nil {
		t.Fatalf("writeFullBackup: %v", err)
	}
	if okCalls.Load() == 0 {
		t.Fatal("expected concurrent read-only IPC calls to succeed while writeFullBackup copies assets")
	}

	// Restore returns a shell store (articles=[]) while restored articles remain queryable.
	res, err := h.restoreBackup(ctx, backupDir, true)
	if err != nil {
		t.Fatalf("restoreBackup: %v", err)
	}
	st, ok := res["store"].(store.DesktopStore)
	if !ok {
		t.Fatalf("unexpected store type: %T", res["store"])
	}
	if len(st.Articles) != 0 {
		t.Fatalf("expected shell store with 0 articles on restore, got %d", len(st.Articles))
	}
	art, err := h.store.GetArticle(ctx, "art_00")
	if err != nil || art == nil {
		t.Fatalf("restored article missing from DB: art=%v err=%v", art, err)
	}
}
