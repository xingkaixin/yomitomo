package host

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/weread"
)

func (h *Host) saveWeReadSettings(ctx context.Context, args []json.RawMessage) (any, error) {
	input, err := decodeArg[struct {
		APIKey       string `json:"apiKey"`
		RemoveAPIKey bool   `json:"removeApiKey"`
		OpenMethod   string `json:"openMethod"`
		SyncMode     string `json:"syncMode"`
	}](args, 0)
	if err != nil {
		return nil, err
	}
	h.weReadSettings.Lock()
	defer h.weReadSettings.Unlock()
	cur, oldRef, err := h.store.ReadWeReadSettings(ctx)
	if err != nil {
		return nil, err
	}
	switch input.OpenMethod {
	case "web", "in-app", "deeplink":
		cur.OpenMethod = input.OpenMethod
	}
	switch input.SyncMode {
	case "auto", "manual":
		cur.SyncMode = input.SyncMode
	}
	ref := oldRef
	if value := strings.TrimSpace(input.APIKey); value != "" {
		ref = "weread:default:apiKey:version:" + store.RandomUUID()
		if err := h.vault.Set(ref, value); err != nil {
			return nil, err
		}
	} else if input.RemoveAPIKey {
		ref = ""
	}
	if ref == "" {
		cur.Status, cur.Message = "idle", ""
	}
	if err := h.store.SaveWeReadAccount(ctx, ref, cur.OpenMethod, cur.SyncMode, cur.Status, cur.Message, cur.LastSyncAt, cur.LastTestAt); err != nil {
		if ref != "" && ref != oldRef {
			_ = h.vault.Delete(ref)
		}
		return nil, err
	}
	if oldRef != "" && oldRef != ref {
		_ = h.vault.Delete(oldRef)
	}
	state, err := h.store.ReadWeReadState(ctx)
	if err != nil {
		return nil, err
	}
	h.scheduleWeRead(state.Settings)
	h.broadcastAll(evWeReadStateUpdated, state)
	return state, nil
}

func (h *Host) testWeRead(ctx context.Context, apiKey string) (any, error) {
	if apiKey == "" {
		_, ref, err := h.store.ReadWeReadSettings(ctx)
		if err != nil {
			return nil, err
		}
		apiKey, _, err = h.vault.Get(ref)
		if err != nil {
			return nil, err
		}
	}
	if apiKey == "" {
		return map[string]any{"ok": false, "message": "WEREAD_API_KEY_REQUIRED"}, nil
	}
	ok := weread.TestConnection(ctx, apiKey) == nil
	status, message := "connected", "OK"
	if !ok {
		status, message = "error", "WEREAD_CONNECTION_FAILED"
	}
	h.weReadSettings.Lock()
	defer h.weReadSettings.Unlock()
	cur, ref, err := h.store.ReadWeReadSettings(ctx)
	if err != nil {
		return nil, err
	}
	if err := h.store.SaveWeReadAccount(ctx, ref, cur.OpenMethod, cur.SyncMode, status, message, cur.LastSyncAt, store.NowISO()); err != nil {
		return nil, err
	}
	return map[string]any{"ok": ok, "message": message}, nil
}

func (h *Host) configureWeReadAutoSync() {
	h.weReadSettings.Lock()
	defer h.weReadSettings.Unlock()
	cfg, _, _ := h.store.ReadWeReadSettings(context.Background())
	h.scheduleWeRead(cfg)
}

func (h *Host) scheduleWeRead(cfg store.WeReadSettings) {
	if h.stopWeReadAutoSync != nil {
		h.stopWeReadAutoSync()
		h.stopWeReadAutoSync = nil
	}
	if !cfg.Configured || cfg.SyncMode != "auto" || h.store.ReadOnly() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.stopWeReadAutoSync = cancel
	go func() {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				h.maintenance.RLock()
				_, err := h.syncWeRead(ctx, true)
				h.maintenance.RUnlock()
				if err != nil && ctx.Err() == nil {
					h.logLine("weread.auto_sync.failed", "")
				}
				timer.Reset(30 * time.Minute)
			}
		}
	}()
}

func (h *Host) syncWeRead(ctx context.Context, automatic bool) (any, error) {
	h.weReadSync.Lock()
	defer h.weReadSync.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfg, ref, err := h.store.ReadWeReadSettings(ctx)
	if err != nil {
		return nil, err
	}
	if automatic && (!cfg.Configured || cfg.SyncMode != "auto") {
		return nil, nil
	}
	apiKey, _, err := h.vault.Get(ref)
	if err != nil {
		return nil, err
	}
	if apiKey == "" {
		return nil, errors.New("WEREAD_API_KEY_REQUIRED")
	}
	books, err := weread.FetchNotebooks(ctx, apiKey)
	if err != nil {
		return nil, err
	}
	details, err := weread.SyncAllDetails(ctx, apiKey, books)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(books))
	for _, b := range books {
		ids = append(ids, b.BookID)
	}
	state, err := h.store.SaveWeReadLibrarySnapshot(ctx, details, ids, ref)
	if err != nil {
		return nil, err
	}
	h.broadcastAll(evWeReadStateUpdated, state)
	return state, nil
}

func (h *Host) syncWeReadBook(ctx context.Context, bookID string) (any, error) {
	h.weReadSync.Lock()
	defer h.weReadSync.Unlock()
	_, ref, err := h.store.ReadWeReadSettings(ctx)
	if err != nil {
		return nil, err
	}
	apiKey, _, err := h.vault.Get(ref)
	if err != nil {
		return nil, err
	}
	if apiKey == "" {
		return nil, errors.New("WEREAD_API_KEY_REQUIRED")
	}
	detail, err := weread.FetchBookDetail(ctx, apiKey, bookID)
	if err != nil {
		return nil, err
	}
	saved, err := h.store.SaveWeReadBookDetail(ctx, *detail, ref)
	if err != nil {
		return nil, err
	}
	if state, err := h.store.ReadWeReadState(ctx); err == nil {
		h.broadcastAll(evWeReadStateUpdated, state)
	}
	return saved, nil
}
