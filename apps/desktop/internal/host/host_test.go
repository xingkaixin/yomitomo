package host

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/syndtr/goleveldb/leveldb"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/weread"
)

func mustRaw(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal arg: %v", err)
	}
	return b
}

func newTestHost(t *testing.T) *Host {
	t.Helper()
	ctx := context.Background()
	tmpDir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmpDir, store.DBFileName), tmpDir, false)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	h := New(st, store.Profile{
		Environment:     "development",
		KeychainService: "app.yomitomo.desktop.test",
		UserDataDir:     tmpDir,
	})
	t.Cleanup(h.Close)
	return h
}

func TestDesktopIPCEndToEndDispatch(t *testing.T) {
	ctx := t.Context()
	h := newTestHost(t)
	ipc := h.IPC()

	// 1. store:get returns ok + DesktopStore shape.
	env := ipc.Invoke(ctx, "store:get", nil)
	if !env.OK {
		t.Fatalf("store:get failed: %+v", env.Error)
	}
	resMap, ok := env.Value.(map[string]any)
	if !ok || resMap["ok"] != true {
		t.Fatalf("unexpected store:get value: %+v", env.Value)
	}

	// 2. text:import-commit creates article and returns patch.
	env = ipc.Invoke(ctx, "text:import-commit", []json.RawMessage{
		mustRaw(t, map[string]any{
			"items": []map[string]any{{
				"title":  "MyGo 架构验证",
				"author": "Kevin",
				"format": "markdown",
				"body":   "# MyGo\n\n保持 100% UI 一致性同时移除 Electron。",
			}},
		}),
	})
	if !env.OK {
		t.Fatalf("text:import-commit failed: %+v", env.Error)
	}
	commitRes := env.Value.(map[string]any)
	arts := commitRes["articles"].([]store.ArticleRecord)
	if len(arts) != 1 {
		t.Fatalf("expected 1 imported article, got %d", len(arts))
	}
	artID := arts[0].ID

	// 3. article:save-annotation + article:save-comment + article:get round-trip.
	env = ipc.Invoke(ctx, "article:save-annotation", []json.RawMessage{
		mustRaw(t, map[string]any{
			"articleId": artID,
			"annotation": map[string]any{
				"id":       "ann_ipc_1",
				"anchor":   map[string]any{"exact": "移除 Electron", "prefix": "", "suffix": "", "start": 0, "end": 11},
				"author":   map[string]any{"kind": "user", "username": "reader"},
				"color":    "#f59e0b",
				"comments": []any{},
			},
		}),
	})
	if !env.OK {
		t.Fatalf("article:save-annotation failed: %+v", env.Error)
	}

	env = ipc.Invoke(ctx, "library-catalog:list", []json.RawMessage{
		mustRaw(t, map[string]any{
			"scope": map[string]any{"kind": "library"},
			"page":  1,
		}),
	})
	if !env.OK {
		t.Fatalf("library-catalog:list failed: %+v", env.Error)
	}
	cat := env.Value.(store.LibraryCatalogListResult)
	if cat.TotalCount != 1 || cat.ItemCounts.Text != 1 {
		t.Fatalf("unexpected catalog: %+v", cat)
	}

	progress := map[string]any{"kind": "scroll", "progress": 0.55, "updatedAt": store.NowISO()}
	env = ipc.Invoke(ctx, "article:reading-progress", []json.RawMessage{
		mustRaw(t, map[string]any{"articleId": artID, "progress": progress}),
	})
	if !env.OK {
		t.Fatal(env.Error)
	}
	recent := ipc.Invoke(ctx, "library-catalog:recent-reading", nil)
	reading, _ := recent.Value.(*store.ArticleSummaryRecord)
	var saved struct {
		Progress float64 `json:"progress"`
	}
	if reading == nil || reading.ID != artID || json.Unmarshal(reading.ReadingProgress, &saved) != nil || saved.Progress != 0.55 {
		t.Fatalf("lost reading position: %+v", reading)
	}
	search := ipc.Invoke(ctx, "library:quick-search", []json.RawMessage{mustRaw(t, "移除 Electron")})
	hits, _ := search.Value.([]store.QuickSearchResult)
	if len(hits) != 1 || hits[0].SourceID != artID || hits[0].Kind != "highlight" {
		t.Fatalf("saved highlight missing from quick search: %+v", search)
	}

	// 4. Verify WeRead overlay WebView mounts cleanly over Main React WebView in MainWindowView.
	mainWV := &ui.TestWebView{}
	weReadWV := &ui.TestWebView{}
	h.mainViewSig.Set(mainWV)
	h.weread.ViewSignal().Set(weReadWV)

	tt := ui.NewTester(h.MainWindowView, 1200, 800)
	defer tt.Close()

	// Without bounds, main React WebView owns the entire window.
	if got := tt.WebViewAt(ui.Point{X: 900, Y: 400}); got != mainWV {
		t.Fatalf("expected mainWV at (900,400) when WeRead bounds=nil, got %v", got)
	}
	// Setting WeRead bounds mounts WeRead WebView at the exact reported rect.
	h.weread.SetBounds(&weread.Bounds{X: 700, Y: 80, Width: 460, Height: 680, Compact: true})
	tt.Frame()
	if got := tt.WebViewAt(ui.Point{X: 900, Y: 400}); got != weReadWV {
		t.Fatalf("expected weReadWV at (900,400) when bounds set, got %v", got)
	}
	if got := tt.WebViewAt(ui.Point{X: 200, Y: 400}); got != mainWV {
		t.Fatalf("expected mainWV at (200,400) outside WeRead bounds, got %v", got)
	}
	// Clearing bounds (when React opens a top-level modal) hides WeRead immediately.
	h.weread.SetBounds(nil)
	tt.Frame()
	if got := tt.WebViewAt(ui.Point{X: 900, Y: 400}); got != mainWV {
		t.Fatalf("expected mainWV restored at (900,400) after clearing WeRead bounds, got %v", got)
	}
}

func TestDeleteArticleRemovesCachedTextAndHistory(t *testing.T) {
	h := newTestHost(t)
	ctx := t.Context()
	article := store.ArticleRecord{ID: "art_a", Title: "A", SourceType: "web", URL: "https://test.invalid/"}
	if _, err := h.store.UpsertArticle(ctx, article); err != nil {
		t.Fatal(err)
	}
	ipc := h.IPC()
	env := ipc.Invoke(ctx, "assistant:save-article-text", []json.RawMessage{mustRaw(t, map[string]any{
		"articleId": article.ID, "snapshot": map[string]any{"text": "private"},
	})})
	if !env.OK {
		t.Fatal(env.Error)
	}
	base := filepath.Join(h.store.UserDataDir(), "assistant-sessions", article.ID)
	for _, suffix := range []string{".sqlite", ".mygo-sessions.json"} {
		if err := os.WriteFile(base+suffix, []byte("private"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if e := ipc.Invoke(ctx, "article:delete", []json.RawMessage{mustRaw(t, article.ID)}); !e.OK {
		t.Fatal(e.Error)
	}
	if files, err := filepath.Glob(base + ".*"); err != nil || len(files) > 0 || h.assistant.TextStore().Has(article.ID) {
		t.Fatalf("article history survived deletion: %v, %v", files, err)
	}
}

func TestAppLockElectronScryptInteropAndGuard(t *testing.T) {
	// Generated by Node.js crypto.scryptSync("4826", salt, 32) matching Electron's app-lock format.
	electronVector := `{"version":1,"salt":"MDEyMzQ1Njc4OWFiY2RlZg","hash":"DnZ7CxTLlo_xOuvCl_evCxS7VFYPsdzKo2JO-T4Nl5E","keyLength":32}`
	if !verifyStoredAppLockPin("4826", electronVector) {
		t.Fatalf("failed to verify Electron scrypt PIN record")
	}
	if verifyStoredAppLockPin("0000", electronVector) {
		t.Fatalf("wrong PIN unexpectedly verified against Electron scrypt record")
	}

	ctx := context.Background()
	tmpDir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmpDir, store.DBFileName), tmpDir, false)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	h := New(st, store.Profile{
		Environment:     "development",
		KeychainService: "app.yomitomo.desktop.test.neverused",
		UserDataDir:     tmpDir,
	})
	defer h.Close()
	ipc := h.IPC()

	if _, err := st.SaveSettings(ctx, map[string]any{"appLockEnabled": true}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	if env := ipc.Invoke(ctx, "appLock:setEnabled", []json.RawMessage{mustRaw(t, map[string]bool{"enabled": false})}); env.OK || env.Error.Code != "APP_LOCK_PIN_INVALID" {
		t.Fatalf("disabled app lock without the current PIN: %+v", env)
	}

	// Lock state blocks non-bypass channels while allowing store:get and appLock:getStatus.
	if env := ipc.Invoke(ctx, "appLock:setLocked", []json.RawMessage{mustRaw(t, map[string]bool{"locked": true})}); !env.OK {
		t.Fatalf("appLock:setLocked failed: %+v", env.Error)
	}
	if env := ipc.Invoke(ctx, "library-catalog:list", []json.RawMessage{mustRaw(t, map[string]any{"scope": map[string]any{"kind": "library"}})}); env.OK || env.Error == nil || env.Error.Code != "APP_LOCK_REQUIRED" {
		t.Fatalf("expected APP_LOCK_REQUIRED while locked, got: %+v", env)
	}
	if env := ipc.Invoke(ctx, "store:get", nil); !env.OK {
		t.Fatalf("store:get should bypass app lock: %+v", env.Error)
	}
	if env := ipc.Invoke(ctx, "appLock:getStatus", nil); !env.OK {
		t.Fatalf("appLock:getStatus should bypass app lock: %+v", env.Error)
	}

	// Rate limit kicks in on 3rd consecutive wrong attempt with 1000ms cooldown.
	r1 := h.verifyAppLockPin("9999")
	r2 := h.verifyAppLockPin("9999")
	r3 := h.verifyAppLockPin("9999")
	if r1["status"] != "invalid" || r2["status"] != "invalid" || r3["status"] != "blocked" {
		t.Fatalf("unexpected rate limit sequence: %v %v %v", r1, r2, r3)
	}
	if retry, _ := r3["retryAfterMs"].(int64); retry != 1000 {
		t.Fatalf("expected 1000ms cooldown on 3rd failure, got %v", r3["retryAfterMs"])
	}

	// Verify a fresh Host initialized against an already-locked store blocks IPC immediately,
	// and restoring an unlocked backup clears the cached lock state.
	h2 := New(st, store.Profile{
		Environment:     "development",
		KeychainService: "app.yomitomo.desktop.test.neverused",
		UserDataDir:     tmpDir,
	})
	defer h2.Close()
	if env := h2.IPC().Invoke(ctx, "app:pdfium-wasm-url", nil); env.OK || env.Error == nil || env.Error.Code != "APP_LOCK_REQUIRED" {
		t.Fatalf("fresh Host did not honor persisted lock state: %+v", env)
	}
	unlockedDir := t.TempDir()
	unlockedPath := filepath.Join(unlockedDir, "unlocked.sqlite")
	unlockedStore, err := store.Open(ctx, unlockedPath, unlockedDir, false)
	if err != nil {
		t.Fatal(err)
	}
	_ = unlockedStore.Close()
	if _, err := h2.restoreBackup(ctx, unlockedPath, false); err != nil {
		t.Fatalf("restoreBackup unlocked db: %v", err)
	}
	if env := h2.IPC().Invoke(ctx, "app:pdfium-wasm-url", nil); !env.OK {
		t.Fatalf("cached lock state was not refreshed after restore: %+v", env.Error)
	}
}

func TestReleaseNotesAndReadingMemoryIPC(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmpDir, store.DBFileName), tmpDir, false)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	h := New(st, store.Profile{
		Environment:     "development",
		KeychainService: "app.yomitomo.desktop.test.neverused",
		UserDataDir:     tmpDir,
	})
	defer h.Close()
	ipc := h.IPC()

	// Local bundled release notes for current AppVersion.
	env := ipc.Invoke(ctx, "release-notes:get", []json.RawMessage{
		mustRaw(t, map[string]any{"version": AppVersion, "source": "local", "language": "zh-CN"}),
	})
	if !env.OK {
		t.Fatalf("release-notes:get failed: %+v", env.Error)
	}
	note, ok := env.Value.(*userFacingReleaseNote)
	if !ok || note == nil || note.Version != AppVersion || len(note.Highlights) == 0 {
		t.Fatalf("expected non-empty release note for %s, got %#v", AppVersion, env.Value)
	}
	if note.Highlights[0].Description == "" {
		t.Fatalf("expected release note highlight description to be decoded, got %+v", note.Highlights[0])
	}

	var status struct {
		Model struct {
			Status            string `json:"status"`
			DownloadSizeBytes int64  `json:"downloadSizeBytes"`
		} `json:"model"`
		Projection struct {
			State string `json:"state"`
		} `json:"projection"`
		Semantic struct {
			State string `json:"state"`
		} `json:"semantic"`
	}
	// Startup verifies local model files asynchronously.
	deadline := time.Now().Add(2 * time.Second)
	var raw []byte
	for {
		env = ipc.Invoke(ctx, "reading-memory:model:status", nil)
		if !env.OK {
			t.Fatalf("reading-memory:model:status failed: %+v", env.Error)
		}
		raw, _ = json.Marshal(env.Value)
		if err := json.Unmarshal(raw, &status); err != nil {
			t.Fatal(err)
		}
		if status.Model.Status != "checking" || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if status.Model.Status != "not-installed" || status.Semantic.State != "not_installed" || status.Projection.State != "available" {
		t.Fatalf("unexpected reading-memory model status: %s", string(raw))
	}

	// Nullable IPC return values must serialize as explicit JSON null (not omitted -> JS undefined),
	// otherwise discussion windows treat undefined !== null as an incoming draft string.
	env = ipc.Invoke(ctx, "annotation-discussion:consume-thought-draft", nil)
	if !env.OK {
		t.Fatalf("consume-thought-draft failed: %+v", env.Error)
	}
	envBytes, _ := json.Marshal(env)
	var decoded map[string]any
	_ = json.Unmarshal(envBytes, &decoded)
	if _, hasValue := decoded["value"]; !hasValue || decoded["value"] != nil {
		t.Fatalf("expected explicit JSON {\"ok\":true,\"value\":null}, got %s", string(envBytes))
	}
}

func TestLogRetentionRemovesOnlyExpiredEntries(t *testing.T) {
	h := newTestHost(t)
	ctx := t.Context()
	entry := func(days int) string {
		return time.Now().AddDate(0, 0, -days).UTC().Format(time.RFC3339Nano) + " [weread.auto_sync.failed] \n"
	}
	recent, earlier, expired := entry(3), entry(20), entry(95)
	const unknown = "undated detail\n"
	if err := os.WriteFile(h.logPath, []byte(expired+unknown+earlier+recent), 0600); err != nil {
		t.Fatal(err)
	}
	check := func(expected string) {
		t.Helper()
		log := h.IPC().Invoke(ctx, "log:read", nil)
		if !log.OK || log.Value != expected {
			t.Fatalf("log after pruning: %q, want %q", log.Value, expected)
		}
	}
	h.ApplyStartupSettings(ctx)
	check(unknown + earlier + recent)
	saved := h.IPC().Invoke(ctx, "settings:save", []json.RawMessage{mustRaw(t, map[string]int{"logRetentionDays": 15})})
	if !saved.OK {
		t.Fatal(saved.Error)
	}
	check(unknown + recent)
}

func TestExtractorFetchGuardsUnauthorizedAndPrivateTargets(t *testing.T) {
	h := newTestHost(t)
	ctx := t.Context()
	if _, err := h.IPC().ExtractorFetch(ctx, ExtractorFetchRequest{URL: "https://example.com"}); err == nil {
		t.Fatal("expected unauthorized caller page to be rejected")
	}
	for _, blocked := range []string{"http://127.0.0.1:8080/secret", "http://localhost/test", "file:///etc/passwd"} {
		if _, err := doExtractorFetch(ctx, ExtractorFetchRequest{URL: blocked}); err == nil {
			t.Fatalf("expected blocked URL %q to be rejected", blocked)
		}
	}
}

func TestElectronReaderStorageCachesPerHostAndRespectsAppLock(t *testing.T) {
	h := newTestHost(t)
	ctx := t.Context()
	ldbDir := filepath.Join(h.store.UserDataDir(), "Local Storage", "leveldb")
	if err := os.MkdirAll(ldbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := leveldb.OpenFile(ldbDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	prefix := []byte("_file://\x00")
	key := append(append([]byte(nil), prefix...), 1)
	key = append(key, []byte("yomitomo.desktop.pdfEyeCareMode")...)
	if err := db.Put(key, append([]byte{1}, '1'), nil); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	// Locked host must return nil without populating the cache.
	if _, err := h.saveSettings(ctx, map[string]any{"appLockEnabled": true, "appLockLocked": true}); err != nil {
		t.Fatal(err)
	}
	if got, err := h.IPC().ElectronReaderStorage(ctx); err != nil || got != nil {
		t.Fatalf("locked ElectronReaderStorage: got=%v err=%v", got, err)
	}

	// Unlocking reads LevelDB once; deleting the directory proves subsequent calls hit the cache.
	if _, err := h.saveSettings(ctx, map[string]any{"appLockLocked": false}); err != nil {
		t.Fatal(err)
	}
	got, err := h.IPC().ElectronReaderStorage(ctx)
	if err != nil || got["yomitomo.desktop.pdfEyeCareMode"] != "1" {
		t.Fatalf("unlocked ElectronReaderStorage: got=%v err=%v", got, err)
	}
	got["yomitomo.desktop.pdfEyeCareMode"] = "mutated"

	if err := os.RemoveAll(ldbDir); err != nil {
		t.Fatal(err)
	}
	got2, err := h.IPC().ElectronReaderStorage(ctx)
	if err != nil || got2["yomitomo.desktop.pdfEyeCareMode"] != "1" {
		t.Fatalf("cached ElectronReaderStorage failed or leaked caller mutation: got=%v err=%v", got2, err)
	}
}

func TestDecodeBytesFieldAndNativeBinaryImportFastPath(t *testing.T) {
	// 1. decodeBytesField handles raw JSON strings, escaped JSON strings, and __mygoBase64 wrappers.
	want := []byte("hello/world+binary=payload\x00\xff")
	b64 := `"aGVsbG8vd29ybGQrYmluYXJ5PXBheWxvYWQA/w=="`
	escaped := `"aGVsbG8vd29ybGQrYmluYXJ5PXBheWxvYWQA\/w=="`
	wrapped := `{"__mygoBase64":"aGVsbG8vd29ybGQrYmluYXJ5PXBheWxvYWQA/w=="}`
	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"rawString", b64},
		{"escapedString", escaped},
		{"mygoWrapped", wrapped},
	} {
		got, err := decodeBytesField(json.RawMessage(tc.raw))
		if err != nil || string(got) != string(want) {
			t.Fatalf("%s: got=%q err=%v, want %q", tc.name, got, err, want)
		}
	}
	for _, empty := range []string{"", `""`, `null`, `{}`} {
		if _, err := decodeBytesField(json.RawMessage(empty)); err == nil {
			t.Fatalf("expected error for %q", empty)
		}
	}

	// 2. Zero-copy native import preserves empty-payload, app-lock, and maintenance guards.
	h := newTestHost(t)
	ctx := t.Context()
	if _, err := h.invokeNative(ctx, "pdf:import-file", map[string]any{"fileName": "empty.pdf", "data": []byte{}}); err == nil {
		t.Fatal("expected error for empty PDF payload")
	}
	if _, err := h.invokeNative(ctx, "ebook:import-file", map[string]any{"fileName": "empty.epub", "data": []byte{}}); err == nil {
		t.Fatal("expected error for empty ebook payload")
	}

	if _, err := h.saveSettings(ctx, map[string]any{"appLockEnabled": true, "appLockLocked": true}); err != nil {
		t.Fatal(err)
	}
	_, err := h.invokeNative(ctx, "pdf:import-file", map[string]any{"fileName": "a.pdf", "data": []byte("not-a-pdf")})
	if ipcErr, ok := err.(*IPCError); !ok || ipcErr.Code != "APP_LOCK_REQUIRED" {
		t.Fatalf("expected APP_LOCK_REQUIRED on locked native import, got %v", err)
	}
	if _, err := h.saveSettings(ctx, map[string]any{"appLockLocked": false}); err != nil {
		t.Fatal(err)
	}

	h.maintenance.Lock()
	_, err = h.invokeNative(ctx, "pdf:import-file", map[string]any{"fileName": "a.pdf", "data": []byte("not-a-pdf")})
	h.maintenance.Unlock()
	if err == nil || err.Error() != "DATA_MANAGEMENT_DATABASE_REPLACING" {
		t.Fatalf("expected DATA_MANAGEMENT_DATABASE_REPLACING during maintenance, got %v", err)
	}
}

func TestHandleStreamReusesRequestIDWithoutPanicOrLeak(t *testing.T) {
	h := newTestHost(t)
	const ch = "agent:distillation-review:stream"

	// Repeated and reused requestIDs must neither panic nor leave dangling cancel entries.
	for range 20 {
		h.handleStream(ch, "reused_id", json.RawMessage(`{}`))
	}
	for i := range 50 {
		h.handleStream(ch, "unique_"+string(rune('a'+i%26)), json.RawMessage(`{}`))
	}
	h.mu.Lock()
	leaked := len(h.streamCancels)
	h.mu.Unlock()
	if leaked != 0 {
		t.Fatalf("expected 0 active stream cancel entries after completion, got %d", leaked)
	}
}
