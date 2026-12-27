package host

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(dir, store.DBFileName), dir, false)
	if err != nil {
		t.Fatalf("open test store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestTelemetryHeartbeatAndDeduplication(t *testing.T) {
	st := openTestStore(t)

	var mu sync.Mutex
	var heartbeats []telemetryHeartbeatPayload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/heartbeat" {
			http.NotFound(w, r)
			return
		}
		var payload telemetryHeartbeatPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		heartbeats = append(heartbeats, payload)
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	baseCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	day := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	client := &telemetryClient{
		store:                 st,
		httpClient:            srv.Client(),
		heartbeatEndpoint:     srv.URL + "/v1/heartbeat",
		readingMemoryEndpoint: srv.URL + "/v1/reading-memory-counts",
		appVersion:            "0.20.0",
		platform:              "darwin",
		arch:                  "arm64",
		osRelease:             func() string { return "24.3.0" },
		timezone:              func() string { return "Asia/Shanghai" },
		now:                   func() time.Time { return day },
		randomID:              func() string { return "11111111-2222-3333-4444-555555555555" },
		requestTimeout:        2 * time.Second,
		counts:                map[string]int{},
		baseCtx:               baseCtx,
		stopLoop:              cancel,
	}

	status, err := client.runHeartbeat(context.Background())
	if err != nil || status != "sent" {
		t.Fatalf("first heartbeat = (%q, %v), want (sent, nil)", status, err)
	}
	status, err = client.runHeartbeat(context.Background())
	if err != nil || status != "already-sent" {
		t.Fatalf("same-day heartbeat = (%q, %v), want (already-sent, nil)", status, err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(heartbeats) != 1 {
		t.Fatalf("expected 1 heartbeat request, got %d", len(heartbeats))
	}
	got := heartbeats[0]
	if got.InstallID != "11111111-2222-3333-4444-555555555555" ||
		got.Platform != "darwin" ||
		got.OSVersion != "24.3.0" ||
		got.OSVersionMajor != "24" ||
		got.Arch != "arm64" ||
		got.ClientDay != "2026-12-27" ||
		got.Timezone != "Asia/Shanghai" {
		t.Fatalf("unexpected heartbeat payload: %+v", got)
	}
}

func TestTelemetryRespectsOptOutAndFlushesReadingMemoryCounts(t *testing.T) {
	st := openTestStore(t)

	var mu sync.Mutex
	var countBatches []readingMemoryUsagePayload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/reading-memory-counts":
			var payload readingMemoryUsagePayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			mu.Lock()
			countBatches = append(countBatches, payload)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()

	baseCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := &telemetryClient{
		store:                 st,
		httpClient:            srv.Client(),
		heartbeatEndpoint:     srv.URL + "/v1/heartbeat",
		readingMemoryEndpoint: srv.URL + "/v1/reading-memory-counts",
		appVersion:            "0.20.0",
		platform:              "win32",
		arch:                  "x64",
		osRelease:             func() string { return "10.0.22631" },
		timezone:              func() string { return "" },
		now:                   time.Now,
		randomID:              store.RandomUUID,
		requestTimeout:        2 * time.Second,
		counts:                map[string]int{},
		baseCtx:               baseCtx,
		stopLoop:              cancel,
	}

	client.RecordReadingMemoryUsage("feature_opened")
	client.RecordReadingMemoryUsage("feature_opened")
	client.RecordReadingMemoryUsage("unknown_key_ignored")
	client.flushReadingMemoryCounts()

	mu.Lock()
	if len(countBatches) != 1 || countBatches[0].Counts["feature_opened"] != 2 || len(countBatches[0].Counts) != 1 {
		mu.Unlock()
		t.Fatalf("unexpected count batches: %+v", countBatches)
	}
	mu.Unlock()

	client.RecordReadingMemoryUsage("source_jump")
	if _, err := st.SaveSettings(context.Background(), map[string]any{"telemetryEnabled": false}); err != nil {
		t.Fatalf("disable telemetry setting: %v", err)
	}
	status, err := client.runHeartbeat(context.Background())
	if err != nil || status != "disabled" {
		t.Fatalf("disabled heartbeat = (%q, %v), want (disabled, nil)", status, err)
	}
	client.flushReadingMemoryCounts()

	mu.Lock()
	defer mu.Unlock()
	if len(countBatches) != 1 {
		t.Fatalf("expected no additional count batches after opt-out, got %d", len(countBatches))
	}
}

func TestTelemetrySuppressedInAutomation(t *testing.T) {
	st := openTestStore(t)
	t.Setenv("YOMITOMO_DISABLE_TELEMETRY", "1")
	if c := newTelemetryClient(st); c != nil {
		t.Fatalf("expected nil telemetry client when YOMITOMO_DISABLE_TELEMETRY=1")
	}
}
