package host

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/assistant"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/llm"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/memory"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/secrets"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/weread"
)

var AppVersion = cmp.Or(mygo.App.Version(), "0.19.1")

type IPCError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Detail  map[string]any `json:"detail,omitempty"`
}

func (e *IPCError) Error() string { return e.Message }

type InvokeEnvelope struct {
	OK    bool      `json:"ok"`
	Value any       `json:"value"`
	Error *IPCError `json:"error,omitempty"`
}

var (
	evAppMenuCommand      = mygo.NewEvent[any]("app-menu:command")
	evStoreUpdated        = mygo.NewEvent[any]("store:updated")
	evArticlePatched      = mygo.NewEvent[any]("article:patched")
	evArticleTranslation  = mygo.NewEvent[any]("article-translation:updated")
	evCollectionPatched   = mygo.NewEvent[any]("collection:patched")
	evLibraryPinPatched   = mygo.NewEvent[any]("library-pin:patched")
	evWeReadStateUpdated  = mygo.NewEvent[any]("weread:state-updated")
	evUpdatesStatus       = mygo.NewEvent[any]("updates:status")
	evAssistantRun        = mygo.NewEvent[any]("assistant:run")
	evAssistantReveal     = mygo.NewEvent[any]("assistant:reveal-passage")
	evAnnWindowState      = mygo.NewEvent[any]("annotation-discussion:window-state")
	evAnnTransition       = mygo.NewEvent[any]("annotation-discussion:transition")
	evAnnFindRelated      = mygo.NewEvent[any]("annotation-discussion:find-related")
	evAnnThoughtDraft     = mygo.NewEvent[any]("annotation-discussion:thought-draft-available")
	evAnnDistillCommitted = mygo.NewEvent[any]("annotation-distillation:committed")
	evAnnWindowClosing    = mygo.NewEvent[any]("annotation-window:closing")
	evIPCStream           = mygo.NewEvent[any]("ipc:stream")
)

type annotationWindowEntry struct {
	key             string
	route           string
	articleID       string
	annotationID    string
	window          *mygo.Window
	windowID        int
	pendingDraft    *string
	minimized       bool
	lastSnapshot    *discussionSnapshot
	cleanupMinimize func()
}

type Host struct {
	nativeCommand      func(string)
	nativeUpdate       func(any)
	nativeBack         func(*mygo.Page)
	store              *store.Store
	profile            store.Profile
	vault              *secrets.Vault
	llm                *llm.Client
	chatgpt            *llm.ChatGptOAuthManager
	assistant          *assistant.Runtime
	memory             *memory.Engine
	weread             *weread.ReaderManager
	telemetry          *telemetryClient
	pricing            *modelPriceSyncer
	bgServicesOnce     sync.Once
	closeOnce          sync.Once
	logPath            string
	logMu              sync.Mutex
	weReadSync         sync.Mutex
	weReadSettings     sync.Mutex
	stopWeReadAutoSync context.CancelFunc

	maintenance            sync.RWMutex
	appLockMu              sync.Mutex
	appLockLoaded          atomic.Bool
	appLockBlocked         atomic.Bool
	electronStorageMu      sync.Mutex
	electronStorageLoaded  bool
	electronStorageDir     string
	electronStorage        map[string]string
	translations           sync.Map
	mu                     sync.Mutex
	nativeRun              func(assistant.RunEvent)
	nativeTranslation      func(articleID, sourceID string)
	mainWin                *mygo.Window
	mainView               *mygo.WebView
	mainViewSig            *ui.Signal[ui.NativeWebView]
	annWindows             map[string]*annotationWindowEntry
	nativeMinimize         map[*mygo.Window]func()
	nextAnnWinID           int
	discTransitions        map[int]*activeDiscussionTransition
	nextTransitionID       int
	importCancels          map[string]context.CancelFunc
	streamCancels          map[string]*activeStream
	extractorPages         map[*mygo.Page]struct{}
	updateMu               sync.Mutex
	updateState            appUpdateState
	stopUpdateChecks       context.CancelFunc
	pendingUpdate          *mygo.Update
	lockFailures           int
	lockUntilUnix          int64
	registeredLockShortcut string
}

func New(st *store.Store, profile store.Profile) *Host {
	logDir := filepath.Join(st.UserDataDir(), "logs")
	_ = os.MkdirAll(logDir, 0o755)
	vault := secrets.NewVault(profile.KeychainService)
	llmClient := llm.NewClient()
	h := &Host{
		store:           st,
		profile:         profile,
		vault:           vault,
		llm:             llmClient,
		chatgpt:         llm.NewChatGptOAuthManager(st, vault),
		weread:          weread.NewReaderManager(),
		telemetry:       newTelemetryClient(st),
		pricing:         newModelPriceSyncer(st),
		logPath:         filepath.Join(logDir, "desktop.log"),
		mainViewSig:     ui.NewSignal[ui.NativeWebView](nil),
		annWindows:      map[string]*annotationWindowEntry{},
		nativeMinimize:  map[*mygo.Window]func(){},
		nextAnnWinID:    100,
		discTransitions: map[int]*activeDiscussionTransition{},
		importCancels:   map[string]context.CancelFunc{},
		streamCancels:   map[string]*activeStream{},
		extractorPages:  map[*mygo.Page]struct{}{},
		updateState:     appUpdateState{Status: "unsupported", CurrentVersion: AppVersion},
	}
	if mygo.Updater.Enabled() {
		h.updateState.Status = "idle"
	}
	h.memory = memory.NewEngine(st, llmClient, h.resolveProviderCredentials)
	h.assistant = assistant.NewRuntime(
		st,
		llmClient,
		h.resolveProviderCredentials,
		func(ev assistant.RunEvent) {
			h.mu.Lock()
			run := h.nativeRun
			h.mu.Unlock()
			if run != nil {
				run(ev)
			}
			h.broadcastAll(evAssistantRun, ev)
		},
		func(patch map[string]any) { h.broadcastAll(evArticlePatched, patch) },
	)
	if cfg, err := st.ReadSettings(context.Background()); err == nil {
		h.syncAppLockCache(cfg)
	}
	return h
}

func (h *Host) ApplyStartupSettings(ctx context.Context) {
	cfg, err := h.store.ReadSettings(ctx)
	if err != nil {
		return
	}
	h.syncAppLockCache(cfg)
	if cfg.AppLockEnabled && cfg.AppLockLockOnStartup && !cfg.AppLockLocked && h.hasAppLockPin() {
		_, _ = h.saveSettings(ctx, map[string]any{"appLockLocked": true})
	}
	h.syncAppLockGlobalShortcut(ctx)
	if !h.store.ReadOnly() {
		if err := h.pruneLog(cfg.LogRetentionDays); err != nil {
			log.Printf("apply log retention: %v", err)
		}
	}
}

func (h *Host) Close() {
	h.closeOnce.Do(func() {
		if h.stopUpdateChecks != nil {
			h.stopUpdateChecks()
		}
		if h.telemetry != nil {
			h.telemetry.Dispose()
		}
		if h.pricing != nil {
			h.pricing.Close()
		}
		h.weReadSettings.Lock()
		if h.stopWeReadAutoSync != nil {
			h.stopWeReadAutoSync()
		}
		h.weReadSettings.Unlock()
		if h.memory != nil {
			h.memory.Close()
		}
	})
}

func (h *Host) startBackgroundServices() {
	h.bgServicesOnce.Do(func() {
		h.startUpdateChecks()
		if h.telemetry != nil {
			h.telemetry.Start()
		}
		if h.pricing != nil {
			h.pricing.Start()
		}
	})
}

func (h *Host) CheckTelemetryFocus() {
	if h.telemetry != nil {
		h.telemetry.Check("focus")
	}
}

func (h *Host) HasMainWindow() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.mainWin != nil
}

func (h *Host) FocusMainWindow() bool {
	h.mu.Lock()
	win := h.mainWin
	h.mu.Unlock()
	if win == nil {
		return false
	}
	if win.IsMinimized() {
		win.Restore()
	}
	win.Show()
	win.Focus()
	return true
}

func (h *Host) IPC() *DesktopIPC { return &DesktopIPC{host: h} }

func (h *Host) MainWebView() *mygo.WebView {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.mainView
}

func (h *Host) AttachMainWindow(win *mygo.Window) error {
	return h.attachMainWindow(win, "/")
}

func (h *Host) setMainWindow(win *mygo.Window) {
	h.mu.Lock()
	changed := h.mainWin != win
	h.mainWin = win
	h.mu.Unlock()
	h.weread.AttachWindow(win)
	if changed && win != nil {
		win.OnClosed(func() {
			h.mu.Lock()
			if h.mainWin == win {
				h.mainWin = nil
				h.mainView = nil
				h.nativeCommand = nil
				h.nativeBack = nil
			}
			h.mu.Unlock()
			h.mainViewSig.Set(nil)
			h.weread.Close()
		})
	}
}

func (h *Host) attachMainWindow(win *mygo.Window, location string) error {
	h.setMainWindow(win)
	mv, err := win.NewWebView(mygo.WebViewOptions{
		URL:             location,
		BackgroundColor: "light-dark(#f6f2ea, #1a1816)",
	})
	if err != nil {
		return fmt.Errorf("create main renderer webview: %w", err)
	}
	mv.Page().OnConsoleMessage(func(m mygo.ConsoleMessage) {
		log.Printf("[Renderer/%s] %s (%s:%d)", m.Level, m.Text, m.URL, m.Line)
		if m.Stack != "" {
			log.Printf("[Renderer/stack] %s", m.Stack)
		}
	})
	mv.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
		if strings.HasPrefix(e.URL, "mygo://") || strings.HasPrefix(e.URL, "http://localhost") || strings.HasPrefix(e.URL, "http://127.0.0.1") {
			return
		}
		e.PreventDefault()
		if strings.HasPrefix(e.URL, "https://") || strings.HasPrefix(e.URL, "http://") {
			_ = mygo.Shell.OpenExternal(e.URL)
		}
	})
	h.mu.Lock()
	h.nativeCommand = nil
	h.mainView = mv
	h.mu.Unlock()
	h.mainViewSig.Set(mv)
	mv.Focus()
	if location == "/" {
		h.startBackgroundServices()
		h.configureWeReadAutoSync()
	}
	return nil
}

// MainWindowView renders the full-bleed React renderer WebView as the base layer
// and overlays the embedded WeRead WebView at the exact bounds React reports.
func (h *Host) MainWindowView() {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			if mv := h.mainViewSig.Get(); mv != nil {
				ui.WebView(mv).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0))
			}
		})
		ui.Dynamic(func() {
			wv := h.weread.ViewSignal().Get()
			b := h.weread.BoundsSignal().Get()
			if wv == nil || b == nil || b.Width <= 0 || b.Height <= 0 {
				return
			}
			radius := float32(0)
			if b.Compact {
				radius = 10
			}
			ui.WebView(wv).Style(
				s.Position(s.Absolute),
				s.Left(b.X),
				s.Top(b.Y),
				s.Width(b.Width),
				s.Height(b.Height),
				s.Radius(radius),
			)
		})
	})
}

func (h *Host) WindowOptions() mygo.WindowOptions {
	opts := mygo.WindowOptions{
		Title:     "Yomitomo",
		Width:     1180,
		Height:    820,
		MinWidth:  980,
		MinHeight: 700,
		Hidden:    true,
		StateKey:  "yomitomo-main",
		Content:   ui.View(h.MainWindowView),
	}
	switch runtime.GOOS {
	case "darwin":
		opts.TitleBarStyle = mygo.TitleBarHiddenInset
		// Align the 12px traffic lights (center y=18px) with .app-sidebar-toggle (top: 4px, height: 28px).
		opts.TrafficLightPosition = &mygo.Point{X: 12, Y: 12}
	case "windows":
		opts.TitleBarStyle = mygo.TitleBarHidden
		opts.TitleBarHeight = 36
	default:
		opts.Frameless = true
	}
	return opts
}

func (h *Host) broadcastExceptCaller(ctx context.Context, ev *mygo.Event[any], payload any) {
	callerPage := mygo.CallerPage(ctx)
	h.mu.Lock()
	var targets []*mygo.Page
	if h.mainView != nil && h.mainView.Page() != callerPage {
		targets = append(targets, h.mainView.Page())
	}
	for _, entry := range h.annWindows {
		if entry.window != nil && entry.window.Page() != callerPage {
			targets = append(targets, entry.window.Page())
		}
	}
	h.mu.Unlock()
	for _, p := range targets {
		ev.EmitPage(p, payload)
	}
}

func (h *Host) broadcastAll(ev *mygo.Event[any], payload any) {
	h.mu.Lock()
	native := h.nativeCommand
	var targets []*mygo.Page
	if h.mainView != nil {
		targets = append(targets, h.mainView.Page())
	}
	for _, entry := range h.annWindows {
		if entry.window != nil {
			targets = append(targets, entry.window.Page())
		}
	}
	h.mu.Unlock()
	if ev == evWeReadStateUpdated && native != nil {
		native("weread-updated")
	}
	for _, p := range targets {
		ev.EmitPage(p, payload)
	}
}

func (h *Host) emitMain(ev *mygo.Event[any], payload any) {
	h.mu.Lock()
	mv := h.mainView
	native := h.nativeCommand
	nativeUpdate := h.nativeUpdate
	h.mu.Unlock()
	if ev == evUpdatesStatus && nativeUpdate != nil {
		nativeUpdate(payload)
	}
	if ev == evAppMenuCommand && native != nil {
		if command, ok := payload.(string); ok {
			native(command)
		}
		return
	}
	if mv != nil {
		if ev == evAppMenuCommand {
			mv.Focus()
		}
		ev.EmitPage(mv.Page(), payload)
	}
}

func (h *Host) pruneLog(days int) error {
	if days <= 0 {
		return nil
	}
	h.logMu.Lock()
	defer h.logMu.Unlock()
	content, err := os.ReadFile(h.logPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days)
	kept := content[:0]
	for line := range bytes.SplitAfterSeq(content, []byte("\n")) {
		stamp, _, _ := bytes.Cut(line, []byte(" "))
		if at, err := time.Parse(time.RFC3339Nano, string(stamp)); err != nil || !at.Before(cutoff) {
			kept = append(kept, line...)
		}
	}
	if len(kept) == len(content) {
		return nil
	}
	return os.WriteFile(h.logPath, kept, 0600)
}

func (h *Host) logLine(event string, detail string) {
	h.logMu.Lock()
	defer h.logMu.Unlock()
	f, err := os.OpenFile(h.logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s [%s] %s\n", store.NowISO(), event, detail)
}

// DesktopIPC is bound to JS as window.mygo.call("DesktopIPC.Invoke", ...).
type DesktopIPC struct {
	host *Host
}

func (h *Host) callerOrMainWindow(ctx context.Context) *mygo.Window {
	if win := mygo.CallerWindow(ctx); win != nil {
		return win
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.mainWin
}

func (d *DesktopIPC) RendererReady(ctx context.Context) {
	win := d.host.callerOrMainWindow(ctx)
	if win != nil {
		win.Show()
	}
}

func (d *DesktopIPC) Invoke(ctx context.Context, channel string, args []json.RawMessage) InvokeEnvelope {
	val, err := d.host.dispatch(ctx, channel, args)
	if err != nil {
		if ipcErr, ok := err.(*IPCError); ok {
			return InvokeEnvelope{OK: false, Error: ipcErr}
		}
		log.Printf("[DesktopIPC] %s failed: %v", channel, err)
		return InvokeEnvelope{
			OK:    false,
			Error: &IPCError{Code: "IPC_HANDLER_FAILED", Message: err.Error()},
		}
	}
	return InvokeEnvelope{OK: true, Value: val}
}

func (d *DesktopIPC) StartStream(ctx context.Context, channel, requestID string, payload json.RawMessage) {
	go d.host.handleStream(channel, requestID, payload)
}

func (d *DesktopIPC) CancelStream(ctx context.Context, channel, requestID string) {
	d.host.cancelStream(channel, requestID)
}

func decodeArg[T any](args []json.RawMessage, index int) (T, error) {
	var out T
	if index >= len(args) || len(args[index]) == 0 || string(args[index]) == "null" {
		return out, nil
	}
	err := json.Unmarshal(args[index], &out)
	return out, err
}

func decodeBytesField(raw json.RawMessage) ([]byte, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("missing binary payload")
	}
	switch trimmed[0] {
	case '"':
		if len(trimmed) > 2 && trimmed[len(trimmed)-1] == '"' {
			inner := trimmed[1 : len(trimmed)-1]
			if bytes.IndexByte(inner, '\\') < 0 {
				dst := make([]byte, base64.StdEncoding.DecodedLen(len(inner)))
				n, err := base64.StdEncoding.Decode(dst, inner)
				if err != nil {
					return nil, err
				}
				return dst[:n], nil
			}
		}
		var s string
		if err := json.Unmarshal(trimmed, &s); err == nil && s != "" {
			return base64.StdEncoding.DecodeString(s)
		}
	case '{':
		var wrapped struct {
			Base64 string `json:"__mygoBase64"`
		}
		if err := json.Unmarshal(trimmed, &wrapped); err == nil && wrapped.Base64 != "" {
			return base64.StdEncoding.DecodeString(wrapped.Base64)
		}
	}
	return nil, fmt.Errorf("missing binary payload")
}

func (h *Host) dispatch(ctx context.Context, channel string, args []json.RawMessage) (any, error) {
	if channel != "data:database-restore" && channel != "data:full-restore" && channel != "data:full-backup" {
		if !h.maintenance.TryRLock() {
			return nil, fmt.Errorf("DATA_MANAGEMENT_DATABASE_REPLACING")
		}
		defer h.maintenance.RUnlock()
	}
	if err := h.assertAppLockUnlocked(ctx, channel); err != nil {
		return nil, err
	}
	switch {
	case channel == "store:get" ||
		strings.HasPrefix(channel, "app:") ||
		channel == "performance:timing" ||
		channel == "url:open" ||
		channel == "release-notes:get" ||
		channel == "settings:save" ||
		channel == "user:save" ||
		strings.HasPrefix(channel, "appLock:") ||
		strings.HasPrefix(channel, "library") ||
		strings.HasPrefix(channel, "distillation-library:") ||
		strings.HasPrefix(channel, "article:") ||
		strings.HasPrefix(channel, "ebook:") ||
		strings.HasPrefix(channel, "pdf:") ||
		strings.HasPrefix(channel, "text:"):
		return h.dispatchCore(ctx, channel, args)

	case strings.HasPrefix(channel, "provider:") ||
		strings.HasPrefix(channel, "agent:") ||
		strings.HasPrefix(channel, "agent-trace:") ||
		strings.HasPrefix(channel, "assistant-executions:") ||
		strings.HasPrefix(channel, "assistant:") ||
		strings.HasPrefix(channel, "article-translation:") ||
		strings.HasPrefix(channel, "reading-memory:"):
		return h.dispatchAI(ctx, channel, args)

	case strings.HasPrefix(channel, "annotation-discussion:") ||
		strings.HasPrefix(channel, "annotation-sedimentation:") ||
		strings.HasPrefix(channel, "weread:"):
		return h.dispatchWindowsAndWeRead(ctx, channel, args)

	case strings.HasPrefix(channel, "data:") || strings.HasPrefix(channel, "log:"):
		return h.dispatchData(ctx, channel, args)

	case strings.HasPrefix(channel, "updates:"):
		return h.dispatchUpdates(ctx, channel, args)

	default:
		return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "unhandled channel: " + channel}
	}
}
