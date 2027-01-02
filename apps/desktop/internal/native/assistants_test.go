package native

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func makeSampleCoverPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(40 + x*180/max(1, w-1)),
				G: uint8(70 + y*140/max(1, h-1)),
				B: uint8(190 - x*120/max(1, w-1)),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestHalftoneRippleCornerWaveAndReversal(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 120, 90))
	for y := range 90 {
		for x := range 120 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 2), G: uint8(y * 2), B: 120, A: 255})
		}
	}
	grid := sampleHalftoneGrid(img, 240, 180, false, s.Hex("#221e1a"), s.Hex("#f3f0e9"), 0, nil)
	if grid == nil || grid.cols < 12 || grid.rows < 9 {
		t.Fatalf("unexpected halftone grid: %+v", grid)
	}

	t0 := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	scheduleHalftoneRipple(grid, t0)

	// Cells near the toggle corner (bottom-right) must lead cells in the far top-left corner.
	topLeft := grid.start[0]
	bottomRight := grid.start[(grid.rows-1)*grid.cols+(grid.cols-1)]
	if !bottomRight.Before(topLeft) {
		t.Fatalf("expected bottom-right cell (%v) to start before top-left cell (%v)", bottomRight.Sub(t0), topLeft.Sub(t0))
	}

	// Stepping to 220ms should have progressed near the toggle corner while keeping top-left untouched.
	now := t0
	for range 14 {
		now = now.Add(16 * time.Millisecond)
		if !stepHalftoneGrid(grid, 1, now, 16*time.Millisecond) {
			t.Fatal("expected ripple to still be moving at 224ms")
		}
	}
	if grid.p[(grid.rows-1)*grid.cols+(grid.cols-1)] <= grid.p[0] {
		t.Fatalf("expected corner wave progress to lead top-left: corner=%v topLeft=%v",
			grid.p[(grid.rows-1)*grid.cols+(grid.cols-1)], grid.p[0])
	}

	// Mid-flight reversal immediately drives all cells back to 0 without stalling.
	for i := range grid.start {
		grid.start[i] = now
	}
	settled := false
	for range 40 {
		now = now.Add(20 * time.Millisecond)
		if !stepHalftoneGrid(grid, 0, now, 20*time.Millisecond) {
			settled = true
			break
		}
	}
	if !settled {
		t.Fatal("expected mid-flight reversal to settle back to 0")
	}
	for i, pv := range grid.p {
		if pv != 0 {
			t.Fatalf("expected cell %d to settle at 0, got %v", i, pv)
		}
	}
}

func TestAssistantToggleAnimatesCoverAndShowsLineCue(t *testing.T) {
	coverBytes := makeSampleCoverPNG(t, 160, 120)
	files := fstest.MapFS{
		"covers/reading-partner.png": &fstest.MapFile{Data: coverBytes},
	}
	resources := &reader.Resources{
		Files: files,
		Covers: map[string]string{
			"zh-CN/reading-partner": "covers/reading-partner.png",
		},
		Personas: map[string][]reader.Persona{
			"zh-CN": {
				{
					ID:          "reading-partner",
					Kind:        "annotation",
					Name:        "林知微",
					Role:        "页边同读者",
					Description: "安静陪读，帮你把原文和问题稳稳接起来。",
				},
			},
		},
		Words: map[string]reader.Words{
			"zh": {
				"nav.library":                       "阅读库",
				"nav.readingMemory":                 "阅读记忆",
				"nav.agents":                        "助手",
				"nav.stats":                         "统计",
				"nav.settings":                      "设置",
				"nav.profile":                       "个人资料",
				"quickSearch.title":                 "快速搜索",
				"common.saveFailed":                 "保存失败",
				"settings.agents.title":             "阅读助手",
				"settings.agents.subtitle":          "按需启用陪伴助手",
				"settings.agents.modes.annotation":  "批注助手",
				"settings.agents.modes.review":      "审阅助手",
				"settings.agents.detail.introLabel": "认识一下",
				"settings.agents.detail.open":       "了解{{name}}",
				"settings.agents.toggleJoin":        "让{{name}}加入",
				"settings.agents.toggleRest":        "让{{name}}休息",
				"settings.agents.toggleNeedsRoute":  "{{name}}需要模型",
			},
		},
	}
	resources.Light.HalftonePaper.Color = s.Hex("#f3f0e9")
	resources.Light.HalftoneInk.Color = s.Hex("#221e1a")
	resources.Light.Panel.Color = s.Hex("#ffffff")
	resources.Light.Foreground.Color = s.Hex("#1c1a17")
	resources.Light.MutedForeground.Color = s.Hex("#6e6961")
	resources.Light.Muted.Color = s.Hex("#6e6961")
	resources.Light.Ink.Color = s.Hex("#1c1a17")
	resources.Light.Contrast.Color = s.Hex("#1c1a17")
	resources.Light.OnContrast.Color = s.Hex("#ffffff")
	resources.Light.Primary.Color = s.Hex("#c45c3e")

	settings := store.DefaultSettings()
	settings.UILanguage = "zh-CN"
	settings.ThemeID = "light"
	settings.DefaultProviderID = new("prov-1")
	now := "2026-04-01T00:00:00Z"
	settings.OnboardingCompletedAt = &now

	var mu sync.Mutex
	savedStates := []bool{}
	agent := store.Agent{
		ID:              "agent-1",
		Kind:            "annotation",
		PresetID:        "reading-partner",
		Enabled:         false,
		AnnotationColor: "#c45c3e",
	}

	app := New(Options{
		ReadOnly:  true,
		Resources: resources,
		Store: store.DesktopStore{
			Settings:  settings,
			Providers: []store.LlmProvider{{ID: "prov-1", Name: "Test"}},
			Agents:    []store.Agent{agent},
		},
		Invoke: func(_ context.Context, channel string, input ...any) (any, error) {
			if channel == "agent:save" {
				next := input[0].(store.Agent)
				mu.Lock()
				savedStates = append(savedStates, next.Enabled)
				mu.Unlock()
				return map[string]any{"agents": []store.Agent{next}}, nil
			}
			return map[string]any{}, nil
		},
	})
	app.route.Set("agents")

	w := ui.NewTester(app.Show, 1080, 760)
	waitPickerText(t, w, "林知微")
	waitPickerText(t, w, "Lín Zhīwēi")

	// Wait until the async cover asset has loaded and rendered as halftone.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		w.Frame()
		app.coverMu.Lock()
		loaded := app.coverAssets["covers/reading-partner.png"] != nil
		app.coverMu.Unlock()
		if loaded {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	w.Frame()
	beforeImg := w.Image()

	// Enable the assistant: persists in place, shows enter line bubble, and animates cover.
	w.Click("让林知微加入")
	w.Frame()

	mu.Lock()
	gotSaved := append([]bool(nil), savedStates...)
	mu.Unlock()
	if len(gotSaved) != 1 || !gotSaved[0] {
		t.Fatalf("expected agent:save with enabled=true, got %v", gotSaved)
	}
	if !app.data.Peek().Agents[0].Enabled {
		t.Fatal("expected store snapshot to update agent.Enabled in place")
	}
	if _, ok := w.Find("让林知微休息"); !ok {
		t.Fatal("expected switch accessibility label to update to toggleRest without remounting")
	}
	if _, ok := w.Find("我在，陪你慢慢看。"); !ok {
		t.Fatal("expected assistant presence line bubble after enabling")
	}

	// Advance mid-animation and then past completion; cover pixels (sampled in the
	// top-left corner away from the centered speech bubble) must visibly transition.
	cardTopLeft := func(img *image.RGBA) []byte {
		r, ok := w.Find("页边同读者")
		if !ok {
			t.Fatal("role badge not found")
		}
		x0 := max(0, int(r.X)-240)
		y0 := max(0, int(r.Y)+4)
		var out []byte
		for y := y0; y < min(img.Bounds().Max.Y, y0+40); y++ {
			for x := x0; x < min(img.Bounds().Max.X, x0+40); x++ {
				off := img.PixOffset(x, y)
				out = append(out, img.Pix[off:off+4]...)
			}
		}
		return out
	}

	beforeCover := cardTopLeft(beforeImg)
	for range 14 {
		w.Advance(25 * time.Millisecond)
	}
	midImg := w.Image()
	midCover := cardTopLeft(midImg)
	for range 50 {
		w.Advance(25 * time.Millisecond)
	}
	afterImg := w.Image()
	afterCover := cardTopLeft(afterImg)

	if bytes.Equal(beforeCover, afterCover) {
		t.Fatal("expected settled cover pixels after enabling to differ from halftone")
	}
	if bytes.Equal(midCover, afterCover) {
		t.Fatal("expected mid-transition ripple frame to differ from settled full-color cover")
	}

	// Toggling back OFF must animate the cover back toward halftone.
	w.Click("让林知微休息")
	for range 55 {
		w.Advance(25 * time.Millisecond)
	}
	restoredCover := cardTopLeft(w.Image())
	if bytes.Equal(afterCover, restoredCover) {
		t.Fatal("expected cover pixels after disabling to transition back to halftone")
	}

	// Advancing past 2.6s clears the presence line bubble.
	w.Advance(3 * time.Second)
	if _, stillShown := w.Find("先走了，你继续读。"); stillShown {
		t.Fatal("expected presence line bubble to expire after 2.6s")
	}

	// Animated sidebar collapse resizes cards smoothly and re-rasterizes halftone after settling.
	beforeSlide := w.Image()
	app.collapsed.Set(true)
	for range 15 {
		w.Advance(16 * time.Millisecond)
	}
	w.Advance(halftoneResizeSettleDelay + 40*time.Millisecond)
	deadline = time.Now().Add(2 * time.Second)
	var afterSettle []byte
	for time.Now().Before(deadline) {
		w.Frame()
		cur := w.Image().Pix
		if !bytes.Equal(beforeSlide.Pix, cur) {
			afterSettle = cur
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if afterSettle == nil {
		t.Fatal("expected assistant halftone card to repaint cleanly after sidebar slide settles")
	}
}
