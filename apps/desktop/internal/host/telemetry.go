package host

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	defaultTelemetryHeartbeatEndpoint     = "https://telemetry.yomitomo.app/v1/heartbeat"
	defaultTelemetryReadingMemoryEndpoint = "https://telemetry.yomitomo.app/v1/reading-memory-counts"
	telemetryStartupDelay                 = 30 * time.Second
	telemetryCheckInterval                = time.Hour
	telemetryRequestTimeout               = 2 * time.Second
	maxReadingMemoryUsageCount            = (1 << 16) - 1
)

var telemetryAutomationSuppressionEnvVars = []string{
	"YOMITOMO_ELECTRON_SMOKE",
	"YOMITOMO_E2E",
	"YOMITOMO_DISABLE_TELEMETRY",
}

var allowedReadingMemoryUsageKeys = map[string]struct{}{
	"feature_opened":         {},
	"query_completed":        {},
	"source_jump":            {},
	"review_still_agree":     {},
	"review_changed":         {},
	"review_need_evidence":   {},
	"fallback_keyword":       {},
	"fallback_partial_index": {},
	"fallback_no_provider":   {},
	"fallback_call_failure":  {},
}

type telemetryHeartbeatPayload struct {
	InstallID      string `json:"installId"`
	AppVersion     string `json:"appVersion"`
	Platform       string `json:"platform"`
	OSVersion      string `json:"osVersion"`
	OSVersionMajor string `json:"osVersionMajor"`
	Arch           string `json:"arch"`
	ClientDay      string `json:"clientDay"`
	Timezone       string `json:"timezone,omitempty"`
}

type readingMemoryUsagePayload struct {
	Counts map[string]int `json:"counts"`
}

type telemetryClient struct {
	store                 *store.Store
	httpClient            *http.Client
	heartbeatEndpoint     string
	readingMemoryEndpoint string
	appVersion            string
	platform              string
	arch                  string
	osRelease             func() string
	timezone              func() string
	now                   func() time.Time
	randomID              func() string
	requestTimeout        time.Duration

	mu              sync.Mutex
	disposed        bool
	heartbeatActive bool
	counts          map[string]int
	flushCancel     context.CancelFunc
	stopLoop        context.CancelFunc
	baseCtx         context.Context
}

func telemetrySuppressedByEnv(getenv func(string) string) string {
	for _, name := range telemetryAutomationSuppressionEnvVars {
		if getenv(name) == "1" {
			return name
		}
	}
	return ""
}

func newTelemetryClient(st *store.Store) *telemetryClient {
	if st == nil || st.ReadOnly() {
		return nil
	}
	if envVar := telemetrySuppressedByEnv(os.Getenv); envVar != "" {
		log.Printf("[Telemetry] disabled for automation (%s=1)", envVar)
		return nil
	}
	baseCtx, cancel := context.WithCancel(context.Background())
	return &telemetryClient{
		store:                 st,
		httpClient:            &http.Client{},
		heartbeatEndpoint:     defaultTelemetryHeartbeatEndpoint,
		readingMemoryEndpoint: defaultTelemetryReadingMemoryEndpoint,
		appVersion:            AppVersion,
		platform:              telemetryPlatform(runtime.GOOS),
		arch:                  telemetryArch(runtime.GOARCH),
		osRelease:             hostOSRelease,
		timezone:              hostTimezoneIANA,
		now:                   time.Now,
		randomID:              store.RandomUUID,
		requestTimeout:        telemetryRequestTimeout,
		counts:                map[string]int{},
		baseCtx:               baseCtx,
		stopLoop:              cancel,
	}
}

func (c *telemetryClient) Start() {
	if c == nil {
		return
	}
	go func() {
		timer := time.NewTimer(telemetryStartupDelay)
		defer timer.Stop()
		for {
			select {
			case <-c.baseCtx.Done():
				return
			case <-timer.C:
				c.Check("startup")
				ticker := time.NewTicker(telemetryCheckInterval)
				defer ticker.Stop()
				for {
					select {
					case <-c.baseCtx.Done():
						return
					case <-ticker.C:
						c.Check("interval")
					}
				}
			}
		}
	}()
}

func (c *telemetryClient) Dispose() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.disposed = true
	clear(c.counts)
	flushCancel := c.flushCancel
	c.flushCancel = nil
	stopLoop := c.stopLoop
	c.mu.Unlock()
	if flushCancel != nil {
		flushCancel()
	}
	if stopLoop != nil {
		stopLoop()
	}
}

func (c *telemetryClient) RecordReadingMemoryUsage(key string) {
	if c == nil {
		return
	}
	if _, ok := allowedReadingMemoryUsageKeys[key]; !ok {
		return
	}
	if !c.canCollect() {
		c.clearPendingCounts()
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.disposed {
		return
	}
	next := c.counts[key] + 1
	if next > maxReadingMemoryUsageCount {
		next = maxReadingMemoryUsageCount
	}
	c.counts[key] = next
}

func (c *telemetryClient) Check(reason string) {
	if c == nil {
		return
	}
	go c.flushReadingMemoryCounts()

	c.mu.Lock()
	if c.disposed || c.heartbeatActive {
		c.mu.Unlock()
		return
	}
	c.heartbeatActive = true
	c.mu.Unlock()

	go func() {
		defer func() {
			c.mu.Lock()
			c.heartbeatActive = false
			c.mu.Unlock()
		}()
		status, err := c.runHeartbeat(c.baseCtx)
		if err != nil {
			if c.baseCtx.Err() == nil {
				log.Printf("[Telemetry] heartbeat failed (%s): %v", reason, err)
			}
			return
		}
		if status == "sent" {
			log.Printf("[Telemetry] heartbeat sent (%s)", reason)
		}
	}()
}

func (c *telemetryClient) canCollect() bool {
	c.mu.Lock()
	disposed := c.disposed
	ctx := c.baseCtx
	c.mu.Unlock()
	if disposed || ctx.Err() != nil {
		return false
	}
	enabled, err := c.store.ReadTelemetryEnabled(ctx)
	return err == nil && enabled
}

func (c *telemetryClient) clearPendingCounts() {
	c.mu.Lock()
	clear(c.counts)
	cancel := c.flushCancel
	c.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (c *telemetryClient) flushReadingMemoryCounts() {
	if !c.canCollect() {
		c.clearPendingCounts()
		return
	}
	c.mu.Lock()
	if c.disposed || c.flushCancel != nil || len(c.counts) == 0 {
		c.mu.Unlock()
		return
	}
	snapshot := make(map[string]int, len(c.counts))
	for k, v := range c.counts {
		if v > 0 {
			snapshot[k] = v
		}
	}
	clear(c.counts)
	if len(snapshot) == 0 {
		c.mu.Unlock()
		return
	}
	reqCtx, cancel := context.WithTimeout(c.baseCtx, c.requestTimeout)
	c.flushCancel = cancel
	c.mu.Unlock()

	defer func() {
		cancel()
		c.mu.Lock()
		c.flushCancel = nil
		c.mu.Unlock()
	}()

	body, err := json.Marshal(readingMemoryUsagePayload{Counts: snapshot})
	if err != nil {
		return
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.readingMemoryEndpoint, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
}

func (c *telemetryClient) runHeartbeat(ctx context.Context) (string, error) {
	enabled, err := c.store.ReadTelemetryEnabled(ctx)
	if err != nil {
		return "error", err
	}
	if !enabled {
		c.clearPendingCounts()
		return "disabled", nil
	}
	if c.platform == "" {
		return "unsupported-platform", nil
	}

	now := c.now()
	today := now.Format("2006-01-02")
	state, err := c.store.ReadTelemetryState(ctx)
	if err != nil {
		return "error", err
	}
	if state.LastHeartbeatDay == today {
		return "already-sent", nil
	}
	installID := state.InstallID
	if installID == "" {
		installID = c.randomID()
		state.InstallID = installID
		if err := c.store.UpsertTelemetryState(ctx, state); err != nil {
			return "error", err
		}
	}

	payload := buildTelemetryHeartbeatPayload(installID, c.appVersion, c.platform, c.osRelease(), c.arch, today, c.timezone())
	body, err := json.Marshal(payload)
	if err != nil {
		return "error", err
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.heartbeatEndpoint, bytes.NewReader(body))
	if err != nil {
		return "error", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "failed", err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Printf("[Telemetry] heartbeat rejected (status=%d)", resp.StatusCode)
		return "failed", nil
	}
	state.LastHeartbeatDay = today
	if err := c.store.UpsertTelemetryState(ctx, state); err != nil {
		return "error", err
	}
	return "sent", nil
}

func buildTelemetryHeartbeatPayload(installID, appVersion, platform, osVersion, arch, clientDay, timezone string) telemetryHeartbeatPayload {
	if strings.TrimSpace(appVersion) == "" {
		appVersion = "unknown"
	}
	if strings.TrimSpace(osVersion) == "" {
		osVersion = "unknown"
	}
	if strings.TrimSpace(arch) == "" {
		arch = "unknown"
	}
	major, _, _ := strings.Cut(osVersion, ".")
	if major == "" {
		major = osVersion
	}
	tz := strings.TrimSpace(timezone)
	if len(tz) > 80 {
		tz = ""
	}
	return telemetryHeartbeatPayload{
		InstallID:      installID,
		AppVersion:     appVersion,
		Platform:       platform,
		OSVersion:      osVersion,
		OSVersionMajor: major,
		Arch:           arch,
		ClientDay:      clientDay,
		Timezone:       tz,
	}
}

func telemetryPlatform(goos string) string {
	switch goos {
	case "darwin":
		return "darwin"
	case "windows":
		return "win32"
	case "linux":
		return "linux"
	default:
		return ""
	}
}

func telemetryArch(goarch string) string {
	switch goarch {
	case "amd64":
		return "x64"
	case "386":
		return "ia32"
	default:
		return goarch
	}
}
