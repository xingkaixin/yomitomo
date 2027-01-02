package host

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/crypto/scrypt"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	appLockPinRef              = "app-lock:default:pin"
	appLockPinKeyLength        = 32
	appLockAttemptsBeforeBlock = 3
)

var (
	appLockPinRegexp        = regexp.MustCompile(`^\d{4}$`)
	appLockCooldownSchedule = []int64{1000, 2000, 5000, 10000, 30000, 60000}
)

// Electron-compatible scrypt PIN record stored in the OS keyring.
type appLockPinRecord struct {
	Version   int    `json:"version"`
	Salt      string `json:"salt"`
	Hash      string `json:"hash"`
	KeyLength int    `json:"keyLength"`
}

func isAppLockBypassChannel(channel string) bool {
	switch channel {
	case "app:info", "performance:timing", "appLock:getStatus", "appLock:unlock", "store:get":
		return true
	default:
		return false
	}
}

func (h *Host) syncAppLockCache(cfg store.ResolvedAppSettings) {
	h.appLockBlocked.Store(cfg.AppLockEnabled && cfg.AppLockLocked)
	h.appLockLoaded.Store(true)
}

func (h *Host) refreshAppLockCache(ctx context.Context) {
	cfg, err := h.store.ReadSettings(ctx)
	if err != nil {
		h.appLockLoaded.Store(false)
		return
	}
	h.syncAppLockCache(cfg)
}

func (h *Host) saveSettings(ctx context.Context, patch map[string]any) (store.ResolvedAppSettings, error) {
	h.appLockMu.Lock()
	defer h.appLockMu.Unlock()
	next, err := h.store.SaveSettings(ctx, patch)
	if err != nil {
		return next, err
	}
	h.syncAppLockCache(next)
	return next, nil
}

func (h *Host) isAppLocked(ctx context.Context) bool {
	if h.appLockLoaded.Load() {
		return h.appLockBlocked.Load()
	}
	cfg, err := h.store.ReadSettings(ctx)
	if err != nil {
		return false
	}
	h.syncAppLockCache(cfg)
	return cfg.AppLockEnabled && cfg.AppLockLocked
}

func (h *Host) assertAppLockUnlocked(ctx context.Context, channel string) error {
	if isAppLockBypassChannel(channel) {
		return nil
	}
	if h.isAppLocked(ctx) {
		return &IPCError{Code: "APP_LOCK_REQUIRED", Message: "APP_LOCK_REQUIRED"}
	}
	return nil
}

func (h *Host) getAppLockStatus(ctx context.Context) (map[string]any, error) {
	cfg, err := h.store.ReadSettings(ctx)
	if err != nil {
		return nil, err
	}
	h.syncAppLockCache(cfg)
	configured := h.hasAppLockPin()
	out := map[string]any{
		"configured": configured,
		"enabled":    cfg.AppLockEnabled,
		"locked":     cfg.AppLockEnabled && cfg.AppLockLocked,
	}
	if cfg.AppLockShortcut != nil && strings.TrimSpace(*cfg.AppLockShortcut) != "" {
		out["shortcut"] = *cfg.AppLockShortcut
	}
	return out, nil
}

func (h *Host) hasAppLockPin() bool {
	raw, ok, _ := h.vault.Get(appLockPinRef)
	if !ok || strings.TrimSpace(raw) == "" {
		return false
	}
	if parseAppLockPinRecord(raw) != nil {
		return true
	}
	return strings.HasPrefix(raw, "sha256:") || appLockPinRegexp.MatchString(raw)
}

func (h *Host) saveAppLockPin(pin string) error {
	if !appLockPinRegexp.MatchString(pin) {
		return &IPCError{Code: "APP_LOCK_PIN_INVALID", Message: "APP_LOCK_PIN_INVALID"}
	}
	saltBytes := make([]byte, 16)
	if _, err := rand.Read(saltBytes); err != nil {
		return err
	}
	salt := base64.RawURLEncoding.EncodeToString(saltBytes)
	dk, err := deriveAppLockScrypt(pin, salt, appLockPinKeyLength)
	if err != nil {
		return err
	}
	rec := appLockPinRecord{
		Version:   1,
		Salt:      salt,
		Hash:      base64.RawURLEncoding.EncodeToString(dk),
		KeyLength: appLockPinKeyLength,
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return h.vault.Set(appLockPinRef, string(raw))
}

func (h *Host) resetAppLockAttempts() {
	h.mu.Lock()
	h.lockFailures = 0
	h.lockUntilUnix = 0
	h.mu.Unlock()
}

func (h *Host) verifyAppLockPin(pin string) map[string]any {
	now := time.Now().UnixMilli()
	h.mu.Lock()
	if h.lockUntilUnix > now {
		retry := h.lockUntilUnix - now
		h.mu.Unlock()
		return map[string]any{"ok": false, "retryAfterMs": retry, "status": "blocked"}
	}
	h.mu.Unlock()

	if appLockPinRegexp.MatchString(pin) {
		stored, ok, _ := h.vault.Get(appLockPinRef)
		if ok && stored != "" && verifyStoredAppLockPin(pin, stored) {
			h.resetAppLockAttempts()
			return map[string]any{"ok": true, "retryAfterMs": 0, "status": "verified"}
		}
	}

	h.mu.Lock()
	h.lockFailures++
	failures := h.lockFailures
	var retry int64
	status := "invalid"
	if failures >= appLockAttemptsBeforeBlock {
		idx := failures - appLockAttemptsBeforeBlock
		if idx >= len(appLockCooldownSchedule) {
			idx = len(appLockCooldownSchedule) - 1
		}
		retry = appLockCooldownSchedule[idx]
		h.lockUntilUnix = now + retry
		status = "blocked"
	}
	h.mu.Unlock()
	return map[string]any{"ok": false, "retryAfterMs": retry, "status": status}
}

func deriveAppLockScrypt(pin, salt string, keyLength int) ([]byte, error) {
	// Node's crypto.scrypt defaults to N=16384, r=8, p=1 and treats the base64url salt string as UTF-8 bytes.
	return scrypt.Key([]byte(pin), []byte(salt), 16384, 8, 1, keyLength)
}

func parseAppLockPinRecord(raw string) *appLockPinRecord {
	var rec appLockPinRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil {
		return nil
	}
	if rec.Version != 1 || rec.Salt == "" || rec.Hash == "" || rec.KeyLength != appLockPinKeyLength {
		return nil
	}
	return &rec
}

func verifyStoredAppLockPin(pin, stored string) bool {
	if rec := parseAppLockPinRecord(stored); rec != nil {
		expected, err := base64.RawURLEncoding.DecodeString(rec.Hash)
		if err != nil {
			return false
		}
		actual, err := deriveAppLockScrypt(pin, rec.Salt, rec.KeyLength)
		if err != nil || len(actual) != len(expected) {
			return false
		}
		return subtle.ConstantTimeCompare(actual, expected) == 1
	}
	if strings.HasPrefix(stored, "sha256:") {
		return subtle.ConstantTimeCompare([]byte(legacyHashPin(pin)), []byte(stored)) == 1
	}
	return subtle.ConstantTimeCompare([]byte(pin), []byte(stored)) == 1
}

func (h *Host) syncAppLockGlobalShortcut(ctx context.Context) {
	cfg, err := h.store.ReadSettings(ctx)
	if err != nil {
		return
	}
	desired := ""
	if cfg.AppLockEnabled && cfg.AppLockShortcut != nil {
		desired = strings.TrimSpace(*cfg.AppLockShortcut)
	}

	h.mu.Lock()
	prev := h.registeredLockShortcut
	if prev == desired {
		h.mu.Unlock()
		return
	}
	h.registeredLockShortcut = ""
	h.mu.Unlock()

	if prev != "" {
		mygo.GlobalShortcut.Unregister(prev)
	}
	if desired == "" {
		return
	}
	if err := mygo.GlobalShortcut.Register(desired, func() {
		go h.triggerGlobalAppLock()
	}); err == nil {
		h.mu.Lock()
		h.registeredLockShortcut = desired
		h.mu.Unlock()
	}
}

func (h *Host) triggerGlobalAppLock() {
	h.mu.Lock()
	native := h.nativeCommand
	h.mu.Unlock()
	if native != nil {
		native("lock-app")
		return
	}
	ctx := context.Background()
	cfg, err := h.store.ReadSettings(ctx)
	if err != nil || !cfg.AppLockEnabled || cfg.AppLockLocked {
		return
	}
	h.closeAllAnnotationWindows()
	h.weread.Close()
	if _, err := h.saveSettings(ctx, map[string]any{"appLockLocked": true}); err != nil {
		return
	}
	if st, err := h.store.ReadShellStore(ctx); err == nil {
		h.broadcastAll(evStoreUpdated, st)
	}
}

func (e *IPCError) RetryAfter() time.Duration {
	ms, _ := e.Detail["retryAfterMs"].(int64)
	return time.Duration(ms) * time.Millisecond
}
