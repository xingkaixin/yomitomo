package native

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func TestUpdateVersionComparisonAndHighlightSelection(t *testing.T) {
	if !shouldShowAfterUpdate("0.9.0", "0.10.0") {
		t.Fatal("expected numeric semver upgrade to trigger after-update dialog")
	}
	if shouldShowAfterUpdate("", "0.10.0") {
		t.Fatal("fresh install without lastSeenVersion must not open after-update dialog")
	}
	if shouldShowAfterUpdate("0.10.0", "0.10.0") || shouldShowAfterUpdate("0.11.0", "0.10.0") {
		t.Fatal("same version or downgrade must not open after-update dialog")
	}

	note := &releaseNote{
		Version: "0.20.0",
		Highlights: []releaseHighlight{
			{Type: "new", Title: "One"},
			{Type: "fixed", Title: "Bug"},
			{Type: "changed", Title: "Two"},
			{Type: "new", Title: "Three"},
			{Type: "new", Title: "Four"},
			{Type: "new", Title: "Five"},
		},
	}
	before := selectReleaseHighlights(note, "before-update")
	if len(before) != 4 {
		t.Fatalf("expected 4 non-fixed highlights before update, got %d", len(before))
	}
	for _, hl := range before {
		if hl.Type == "fixed" {
			t.Fatalf("fixed highlight leaked into before-update list: %+v", hl)
		}
	}
	if after := selectReleaseHighlights(note, "after-update"); len(after) != 6 {
		t.Fatalf("expected all 6 highlights after update, got %d", len(after))
	}
}

func TestNativeUpdateDialogFlowAndReadOnlyStartup(t *testing.T) {
	var push func(any)
	var savedSettings []map[string]any
	var downloaded, installed atomic.Int32
	resources := &reader.Resources{
		Words: map[string]reader.Words{
			"en": {
				"nav.library":               "Library",
				"nav.readingMemory":         "Reading memory",
				"nav.agents":                "Assistants",
				"nav.stats":                 "Stats",
				"nav.settings":              "Settings",
				"nav.profile":               "Profile",
				"nav.updateAvailable":       "Update available",
				"nav.updateDownloading":     "Downloading",
				"nav.updateReady":           "Ready to install",
				"nav.updateFailed":          "Download failed",
				"quickSearch.title":         "Quick search",
				"updateDialog.beforeBadge":  "Update available",
				"updateDialog.readyBadge":   "Ready to install",
				"updateDialog.afterBadge":   "Updated",
				"updateDialog.beforeLead":   "A new version is ready.",
				"updateDialog.readyLead":    "Restart to finish installing.",
				"updateDialog.updateNow":    "Update now",
				"updateDialog.install":      "Restart to install",
				"updateDialog.later":        "Later",
				"updateDialog.restartLater": "Restart later",
				"updateDialog.type.new":     "New",
				"about.licenses.title":      "Open source licenses",
			},
		},
		Licenses: []reader.LicensePackage{{Name: "mygo", Versions: "1.0.0", License: "MIT", Homepage: "https://example.com"}},
	}
	settings := store.DefaultSettings()
	settings.UILanguage = "en"
	lastSeen := "0.18.0"
	settings.LastSeenVersion = &lastSeen

	app := New(Options{
		ReadOnly:  true,
		Resources: resources,
		Store:     store.DesktopStore{Settings: settings},
		WatchUpdates: func(fn func(any)) func() {
			push = fn
			return func() {}
		},
		Invoke: func(_ context.Context, channel string, input ...any) (any, error) {
			switch channel {
			case "app:info":
				return map[string]any{"desktopVersion": "0.19.1"}, nil
			case "settings:save":
				if len(input) > 0 {
					if m, ok := input[0].(map[string]any); ok {
						savedSettings = append(savedSettings, m)
					}
				}
				return map[string]any{}, nil
			case "release-notes:get":
				return map[string]any{
					"version":    "0.20.0",
					"highlights": []map[string]any{{"type": "new", "title": "Native update", "description": "Works end to end"}},
				}, nil
			case "updates:download":
				downloaded.Add(1)
				return map[string]any{"status": "downloading", "availableVersion": "0.20.0", "progress": map[string]any{"percent": 40, "transferred": 4096, "total": 10240}}, nil
			case "updates:install":
				installed.Add(1)
				return map[string]any{"status": "downloaded", "availableVersion": "0.20.0"}, nil
			case "library-catalog:list":
				return store.LibraryCatalogListResult{Page: 1, PageSize: 12}, nil
			default:
				return map[string]any{}, nil
			}
		},
	})

	w := ui.NewTester(app.Show, 1180, 820)
	defer w.Close()
	w.Advance(60 * time.Millisecond)

	// ReadOnly mode skips onboarding (even with OnboardingCompletedAt == nil) and must not persist lastSeenVersion.
	if len(savedSettings) != 0 {
		t.Fatalf("read-only mode must not save settings, saved %+v", savedSettings)
	}

	waitFor := func(cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			w.Frame()
			if cond() {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("timed out waiting for async UI update")
	}

	// Auto-check update highlights the sidebar card without interrupting with a modal.
	app.dialog.Set("")
	w.Frame()
	push(map[string]any{"status": "available", "availableVersion": "0.20.0", "trigger": "auto", "checkedAt": "t1"})
	waitFor(func() bool { return app.updateState.Peek().Status == "available" })
	if app.dialog.Peek() == "update-release" {
		t.Fatal("auto update check should not interrupt with modal immediately")
	}

	// Manual check opens the before-update dialog with fetched remote release notes.
	push(map[string]any{"status": "available", "availableVersion": "0.20.0", "trigger": "manual", "checkedAt": "t2"})
	waitFor(func() bool {
		m := app.updateDialog.Peek()
		return app.dialog.Peek() == "update-release" && m != nil && !m.loading
	})
	if err := w.Click("Update now"); err != nil {
		t.Fatalf("clicking Update now failed: %v", err)
	}
	waitFor(func() bool { return downloaded.Load() == 1 && app.updateState.Peek().Status == "downloading" })

	// Downloaded status switches primary action to Restart to install.
	push(map[string]any{"status": "downloaded", "availableVersion": "0.20.0", "trigger": "manual", "checkedAt": "t2"})
	waitFor(func() bool { return app.updateState.Peek().Status == "downloaded" })
	if err := w.Click("Restart to install"); err != nil {
		t.Fatalf("clicking Restart to install failed: %v", err)
	}
	waitFor(func() bool { return installed.Load() == 1 })
}
