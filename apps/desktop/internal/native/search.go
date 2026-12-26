package native

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (a *App) quickSearch() {
	t := a.theme
	window := ui.Current().Size()
	ui.DialogBase(a.search, func(back, panel ui.Element) {
		back.Style(s.Background(t.Scrim.Color), s.Align(s.Center), s.Justify(s.Start), s.PaddingTop(func() float32 { return window.Get().Height * .16 }))
		panel.Style(a.panel(), s.Width(620), s.Padding(0), s.Radius(16), s.MaxHeight(s.Percent(72)))
		query, index := ui.NewSignal(""), ui.NewSignal(0)
		type matches struct {
			query string
			rows  []store.QuickSearchResult
		}
		result := ui.NewAsync(query.Get, func(ctx context.Context, q string) (matches, error) {
			if strings.TrimSpace(q) == "" {
				return matches{query: q}, nil
			}
			out, err := a.opts.Invoke(ctx, "library:quick-search", q)
			rows, _ := out.([]store.QuickSearchResult)
			return matches{q, rows}, err
		})
		ui.Watch(query.Get, func(_, _ string) { index.Set(0) })
		open := func(r store.QuickSearchResult) {
			a.search.Set(false)
			switch r.Source {
			case "collection":
				a.current.Set(nil)
				a.route.Set("library")
				a.collection(r.SourceID)
			case "weread":
				a.openWeRead(r.SourceID, r.Kind, r.ItemID)
			default:
				id := ""
				if r.AnnotationID != nil {
					id = *r.AnnotationID
				}
				a.open(r.SourceID, id)
			}
		}
		scroll := ui.NewScrollState()
		ui.Row().Style(s.Height(56), s.Align(s.Center), s.PaddingX(18), s.Gap(12), s.TextColor(t.Muted.Color), s.NoShrink(true)).Children(func() {
			a.icon("search", 19)
			field := ui.TextInputBase(query).Placeholder(a.t("quickSearch.placeholder"))
			field.Label(a.t("quickSearch.title")).Style(s.Grow(1), s.MinWidth(0), s.Height(46), s.FontSize(15), s.CaretColor(t.Ink.Color), s.TextColor(t.Ink.Color))
			field.Focus()
			field.OnTextKey(func(k ui.TextKey) bool {
				if field.Composing() {
					return false
				}
				if k.Key == ui.KeyEscape {
					a.search.Set(false)
					return true
				}
				hits := result.Peek()
				n := len(hits.rows)
				if hits.query != query.Peek() || n == 0 {
					return false
				}
				i := min(n-1, index.Peek())
				switch k.Key {
				case ui.KeyEnter:
					open(hits.rows[i])
					return true
				case ui.KeyDown:
					i = (i + 1) % n
				case ui.KeyUp:
					i = (i + n - 1) % n
				default:
					return false
				}
				index.Set(i)
				scroll.ScrollTo(0, max(0, float32(i-3)*59))
				return true
			})
			a.keycap("Esc")
		})
		ui.Errored(func(_ error, _ func()) { a.hint(a.t("quickSearch.error")) }, func() {
			ui.Dynamic(func() {
				if query.Get() == "" {
					return
				}
				hits := result.Get()
				if hits.query != query.Get() {
					return
				}
				ui.ScrollView().Style(s.MinHeight(0), s.MaxHeight(405), s.Padding(8), s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Faint.Color)).TrackScroll(scroll).Children(func() {
					if len(hits.rows) == 0 {
						a.hint(a.t("quickSearch.empty"))
					}
					for i, r := range hits.rows {
						ui.Button("").Label(r.Title+" "+r.Excerpt).Style(a.flat(), s.Height(59), s.NoShrink(true), s.Justify(s.Start), s.TextColor(t.Ink.Color), s.Background(func() s.Color {
							if i == index.Get() {
								return t.Well.Color
							}
							return s.Transparent
						})).OnHover(func(on bool) {
							if on {
								index.Set(i)
							}
						}).OnClick(func() { open(r) }).Children(func() {
							ui.Column().Style(s.Grow(1), s.Gap(5), s.MinWidth(0)).Children(func() {
								ui.Text(r.Excerpt).Style(s.MaxLines(1))
								source := a.t("library.sources." + r.Source)
								if r.Kind != "title" {
									source = a.t("quickSearch."+r.Kind) + " · " + r.Title
								}
								ui.Text(source).Style(s.MaxLines(1), s.FontSize(12), s.TextColor(t.Muted.Color))
							})
							a.icon("reply", 14)
						})
					}
				})
			})
		})
	})
}
