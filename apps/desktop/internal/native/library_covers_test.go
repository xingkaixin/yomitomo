package native

import (
	"bytes"
	"context"
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func TestRemoteWeReadCoverLoadsAndCachesOnShelfAndPicker(t *testing.T) {
	coverPNG := makeSampleCoverPNG(t, 120, 180)
	var fetches atomic.Int32
	gate := make(chan struct{})

	resources := pickerTestResources()
	resources.Books.Shell.Color = s.Hex("#111111")
	resources.Light.Panel.Color = s.Hex("#ffffff")
	resources.Light.Desk.Color = s.Hex("#f5f3ef")
	resources.Light.Ink.Color = s.Hex("#1c1a17")
	resources.Light.Muted.Color = s.Hex("#6e6961")
	resources.Light.Progress.Color = s.Hex("#1c1a17")
	resources.Light.ShelfTop.Color = s.Hex("#e7dfd2")
	resources.Light.ShelfBottom.Color = s.Hex("#d8cdb9")
	resources.Light.Crate.Inner.Color = s.Hex("#5a4430")
	resources.Light.Crate.Top.Color = s.Hex("#d4b88f")
	resources.Light.Crate.Bottom.Color = s.Hex("#bb9a70")
	resources.Light.Crate.Edge.Color = s.Hex("#9c7c55")

	settings := store.DefaultSettings()
	settings.UILanguage = "zh-CN"
	settings.ThemeID = "light"
	now := "2026-04-01T00:00:00Z"
	settings.OnboardingCompletedAt = &now

	coverURL := "https://cdn.weread.qq.com/weread/cover/demo-book.png"
	weReadBook := store.WeReadBookRecord{
		BookID: "wr-1",
		Title:  "李诞工作手册",
		Author: "李诞",
		Cover:  coverURL,
	}
	col := store.Collection{ID: "col-wr", Name: "有趣的书"}
	entities := []store.LibraryCatalogEntity{
		{
			Kind: "item", Source: "weread", SortTime: "2026-04-12T10:00:00Z",
			Weread: &weReadBook,
		},
		{
			Kind: "col", Collection: &col, SortTime: "2026-04-11T10:00:00Z",
			CoverMembers: []store.LibraryCatalogEntity{{Kind: "item", Source: "weread", Weread: &weReadBook}},
		},
	}

	app := New(Options{
		ReadOnly:  true,
		Resources: resources,
		Store: store.DesktopStore{
			Settings:    settings,
			Collections: []store.Collection{col},
		},
		FetchImage: func(_ context.Context, rawURL string) ([]byte, string) {
			if rawURL == coverURL {
				fetches.Add(1)
				<-gate
				return coverPNG, "image/png"
			}
			return nil, ""
		},
		Invoke: func(_ context.Context, channel string, input ...any) (any, error) {
			switch channel {
			case "library-catalog:list":
				return store.LibraryCatalogListResult{
					Entities:   entities,
					ItemCounts: store.LibraryCatalogItemCounts{Weread: 1},
					Page:       1,
					PageSize:   12,
					TotalCount: len(entities),
				}, nil
			case "weread:get-settings":
				return store.WeReadSettings{Configured: true}, nil
			default:
				return map[string]any{}, nil
			}
		},
	})

	w := ui.NewTester(app.Show, 1080, 720)
	waitPickerText(t, w, "李诞工作手册")
	before := w.Image()

	// Both the shelf book and the collection crate member share one deduplicated fetch.
	close(gate)
	deadline := time.Now().Add(2 * time.Second)
	var after []byte
	for time.Now().Before(deadline) {
		w.Frame()
		cur := w.Image().Pix
		if !bytes.Equal(before.Pix, cur) {
			after = cur
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if after == nil {
		t.Fatal("expected shelf and crate covers to repaint after remote WeRead cover loaded")
	}
	if got := fetches.Load(); got != 1 {
		t.Fatalf("expected 1 deduplicated fetch for shared WeRead cover URL, got %d", got)
	}
}
