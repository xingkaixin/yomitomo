package host

import (
	"context"
	"encoding/json"
	"time"

	"github.com/egoist/mygo"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type appUpdateState struct {
	Status           string         `json:"status"`
	CurrentVersion   string         `json:"currentVersion"`
	AvailableVersion string         `json:"availableVersion,omitempty"`
	CheckedAt        string         `json:"checkedAt,omitempty"`
	ReleaseDate      string         `json:"releaseDate,omitempty"`
	Trigger          string         `json:"trigger,omitempty"`
	Simulation       string         `json:"simulation,omitempty"`
	Message          string         `json:"message,omitempty"`
	Progress         map[string]any `json:"progress,omitempty"`
}

func (h *Host) startUpdateChecks() {
	if h.updateState.Status == "unsupported" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.stopUpdateChecks = cancel
	go func() {
		timer := time.NewTimer(8 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				h.checkForUpdates(ctx, "auto")
				timer.Reset(24 * time.Hour)
			}
		}
	}()
}

func (h *Host) setUpdateStateLocked(next appUpdateState) appUpdateState {
	next.CurrentVersion = AppVersion
	h.updateState = next
	h.emitMain(evUpdatesStatus, next)
	return next
}

func (h *Host) checkForUpdates(ctx context.Context, trigger string) appUpdateState {
	h.updateMu.Lock()
	switch h.updateState.Status {
	case "unsupported", "downloading", "downloaded", "checking":
		defer h.updateMu.Unlock()
		return h.updateState
	}
	h.pendingUpdate = nil
	h.setUpdateStateLocked(appUpdateState{Status: "checking", Trigger: trigger})
	h.updateMu.Unlock()

	up, err := mygo.Updater.Check(ctx)
	h.updateMu.Lock()
	defer h.updateMu.Unlock()
	next := appUpdateState{Status: "not-available", Trigger: trigger, CheckedAt: store.NowISO()}
	switch {
	case err != nil:
		next.Status, next.Message = "error", err.Error()
	case up != nil:
		h.pendingUpdate = up
		next.Status, next.AvailableVersion = "available", up.Version
		if !up.Date.IsZero() {
			next.ReleaseDate = up.Date.UTC().Format(time.RFC3339)
		}
	}
	return h.setUpdateStateLocked(next)
}

func (h *Host) dispatchUpdates(ctx context.Context, channel string, args []json.RawMessage) (any, error) {
	if channel == "updates:check" {
		return h.checkForUpdates(ctx, "manual"), nil
	}
	h.updateMu.Lock()
	defer h.updateMu.Unlock()
	state := h.updateState
	if state.Status == "checking" || state.Status == "downloading" {
		return state, nil
	}
	switch channel {
	case "updates:get-status":
		return state, nil
	case "updates:simulate-available":
		if mygo.App.IsPackaged() {
			return state, nil
		}
		trigger, _ := decodeArg[string](args, 0)
		if trigger != "auto" {
			trigger = "manual"
		}
		return h.setUpdateStateLocked(appUpdateState{Status: "available", Trigger: trigger, CheckedAt: store.NowISO(), AvailableVersion: AppVersion, Simulation: "development"}), nil
	case "updates:download":
		if state.Status == "unsupported" || state.Status == "downloaded" {
			return state, nil
		}
		if state.Simulation == "development" {
			state.Status = "downloaded"
			return h.setUpdateStateLocked(state), nil
		}
		if h.pendingUpdate == nil {
			return h.setUpdateStateLocked(appUpdateState{Status: "error", Message: "UPDATE_CHECK_REQUIRED"}), nil
		}
		state.Status, state.Message = "downloading", ""
		go h.downloadUpdate(h.pendingUpdate, state)
		return h.setUpdateStateLocked(state), nil
	case "updates:install":
		if state.Status == "unsupported" {
			return state, nil
		}
		if state.Status != "downloaded" {
			return h.setUpdateStateLocked(appUpdateState{Status: "error", Message: "UPDATE_NOT_DOWNLOADED"}), nil
		}
		if state.Simulation == "development" {
			if mv := h.MainWebView(); mv != nil {
				mv.Page().Reload()
			}
			return h.setUpdateStateLocked(appUpdateState{Status: "unsupported"}), nil
		}
		mygo.App.Relaunch()
		return state, nil
	default:
		return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "unhandled update channel: " + channel}
	}
}

func (h *Host) downloadUpdate(up *mygo.Update, state appUpdateState) {
	// MyGo verifies and stages the update here. The running version changes only on relaunch.
	start := time.Now()
	err := up.Install(context.Background(), func(done, total int64) {
		percent := 0.0
		if total > 0 {
			percent = float64(done) * 100 / float64(total)
		}
		state.Progress = map[string]any{"percent": percent, "transferred": done, "total": total, "bytesPerSecond": float64(done) / time.Since(start).Seconds()}
		h.updateMu.Lock()
		h.setUpdateStateLocked(state)
		h.updateMu.Unlock()
	})
	h.updateMu.Lock()
	defer h.updateMu.Unlock()
	state.Status, state.Progress = "downloaded", nil
	if err != nil {
		state.Status, state.Message = "download-error", err.Error()
	}
	h.setUpdateStateLocked(state)
}
