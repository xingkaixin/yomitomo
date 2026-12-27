package native

import (
	"os"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (a *App) libraryDropTarget() {
	t := a.theme
	dragging := ui.NewSignal(false)
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Blur(func() float32 {
		if dragging.Get() {
			return 10
		}
		return 0
	})).OnFileDrop(a.dropFiles).OnFileDragOver(dragging.Set).Children(a.library)
	ui.Show(dragging, func() {
		ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Insets(14), s.Background(t.SurfaceTop.Alpha(.68)), s.Radius(18), s.Align(s.Center), s.Justify(s.Center)).Draw(func(p *ui.Painter, b ui.Rect) { p.StrokeDashed(b, t.SelectedBorder.Color, 18, 2) }).Children(func() {
			ui.Column().Style(a.panel(), s.Align(s.Center), s.Gap(8), s.Radius(16), s.Padding(24, 32)).Children(func() {
				ui.Box().Style(s.Width(52), s.Height(52), s.Align(s.Center), s.Justify(s.Center), s.Radius(14), s.Background(t.BrandSurface.Color), s.TextColor(t.Link.Color)).Children(func() { a.icon("upload", 24) })
				ui.Text(a.t("library.import.dropOverlayTitle")).Style(s.FontSize(15), s.FontWeight(s.Semibold))
				ui.Text(a.t("library.import.dropOverlayFormats")).Style(s.FontSize(12), s.TextColor(t.MutedForeground.Color))
			})
		})
	})
}

func (a *App) dropFiles(paths []string) {
	if a.dropping {
		return
	}
	groups := map[string][]string{}
	for _, path := range paths {
		kind := fileType(path)
		groups[kind] = append(groups[kind], path)
	}
	skipped := len(groups[""])
	supported := len(paths) - skipped
	if supported == 0 {
		a.notice.Set(a.t("library.import.dropUnsupported"))
		return
	}
	a.dropping = true
	a.notice.Set(a.t("library.import.dropImporting", "count", supported))
	ctx := ui.Current()
	go func() {
		added, duplicates := 0, 0
		for _, kind := range []string{"ebook", "pdf"} {
			for _, path := range groups[kind] {
				article, duplicate, _ := a.importBook(kind, path)
				if duplicate {
					duplicates++
				} else if article != nil {
					added++
				}
			}
		}
		var items []map[string]any
		for _, path := range acceptedTexts(groups["text"], true) {
			if item := prepareTextFile(path); item.OK {
				items = append(items, textPayload(item, item.SuggestedTitle, item.SuggestedAuthor))
			}
		}
		if len(items) > 0 {
			if _, err := a.invoke("text:import-commit", map[string]any{"items": items}); err == nil {
				added += len(items)
			}
		}
		ctx.Post(func() {
			a.dropping = false
			failed := supported - added - duplicates
			word := func(key string, n int) string { return a.t("library.import."+key, "count", n) }
			if added == 0 {
				if duplicates > 0 && failed == 0 {
					a.notice.Set(word("dropAllDuplicate", duplicates))
				} else {
					a.notice.Set(word("dropFailed", failed))
				}
				return
			}
			summary := []string{word("dropSuccess", added)}
			for _, r := range []struct {
				n   int
				key string
			}{{duplicates, "dropDuplicateCount"}, {failed, "dropFailedCount"}, {skipped, "dropSkippedCount"}} {
				if r.n > 0 {
					summary = append(summary, word(r.key, r.n))
				}
			}
			if a.dialog.Peek() == "" {
				a.refresh()
			}
			a.notice.Set(strings.Join(summary, " · "))
			a.importSound(added)
		})
	}()
}

func (a *App) importBook(kind, path string) (*store.ArticleRecord, bool, string) {
	limit := int64(80 << 20)
	if kind == "pdf" {
		limit = 120 << 20
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || fileType(path) != kind {
		return nil, false, "invalidFile"
	}
	if info.Size() > limit {
		return nil, false, "oversize"
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false, "errorFallback"
	}
	result, err := a.invoke(kind+":import-file", map[string]any{"fileName": filepath.Base(path), "data": raw})
	if err != nil {
		return nil, false, "errorFallback"
	}
	out := result.(map[string]any)
	return out["article"].(*store.ArticleRecord), out["status"] == "duplicate", ""
}
