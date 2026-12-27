package native

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (a *App) quickSearch() {
	t := a.theme
	window := ui.Current().Size()
	ui.DialogBase(a.search, func(back, panel ui.Element) {
		back.Style(s.Background(t.Scrim.Color), s.Align(s.Center), s.Justify(s.Start), s.PaddingTop(func() float32 { return window.Get().Height * .16 }))
		panel.Style(a.panel(), s.Width(620), s.Padding(0), s.Radius(14), s.MaxHeight(func() float32 { return window.Get().Height * .68 }),
			s.FontSize(12), s.LineHeight(1.5), s.TextColor(t.MutedForeground.Color), s.BorderColor(t.Stroke.Color)).Draw(gradient(t.Card.Top.Color, t.Card.Bottom.Color, 14))
		text, index := ui.NewSignal(""), ui.NewSignal(0)
		query := ui.NewMemo(func() string { return strings.TrimSpace(text.Get()) })
		result := ui.NewAsync(query.Get, func(ctx context.Context, q string) ([]store.QuickSearchResult, error) {
			if q == "" {
				return nil, nil
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(180 * time.Millisecond):
			}
			out, err := a.opts.Invoke(ctx, "library:quick-search", q)
			rows, _ := out.([]store.QuickSearchResult)
			return rows, err
		})
		ui.Watch(query.Get, func(_, _ string) { index.Set(0) })
		closeSearch := func() { a.search.Set(false) }
		open := func(r store.QuickSearchResult) {
			closeSearch()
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
		keycap := func(key string) ui.Element {
			return ui.Text(key).Style(s.FontSize(11), s.LineHeight(18.0/11), s.Height(20), s.MinWidth(23), s.TextAlign(s.Center),
				s.BorderWidth(1), s.BorderColor(t.Stroke.Color), s.Background(t.Ink.Alpha(.04)), s.PaddingX(5), s.Radius(4))
		}
		const inset = 6
		var rows []ui.Element
		var list ui.Element
		var scroll *ui.ScrollState
		ui.Row().Style(s.Height(56), s.Align(s.Center), s.PaddingX(18), s.Gap(12), s.NoShrink(true)).Children(func() {
			a.icon("search", 20)
			field := ui.TextInputBase(text).MaxLength(500).Placeholder(a.t("quickSearch.placeholder"))
			field.Label(a.t("quickSearch.title")).Style(s.Grow(1), s.MinWidth(0), s.Height(24), s.FontSize(15), s.LineHeight(1.6), s.CaretColor(t.Foreground.Color), s.TextColor(t.Foreground.Color))
			field.Focus()
			field.OnTextKey(func(k ui.TextKey) bool {
				if field.Composing() {
					return false
				}
				if k.Key == ui.KeyEscape {
					closeSearch()
					return true
				}
				n := len(rows)
				if n == 0 {
					return false
				}
				i := index.Peek()
				switch k.Key {
				case ui.KeyEnter:
					open(result.Peek()[i])
					return true
				case ui.KeyDown:
					i = (i + 1) % n
				case ui.KeyUp:
					i = (i + n - 1) % n
				default:
					return false
				}
				index.Set(i)
				row := rows[i].Bounds()
				top := row.Y - rows[0].Bounds().Y
				height := list.Bounds().H - 2*inset - 1
				scroll.ScrollTo(0, max(top+row.H-height, min(scroll.Y(), top)))
				return true
			})
			ui.ButtonBase().Label(a.t("discussion.close")).OnClick(closeSearch).Children(func() { keycap("Esc") })
		})
		status := func(key string) {
			ui.Text(a.t("quickSearch."+key)).Style(s.Height(66), s.Padding(24), s.TextAlign(s.Center))
		}
		ui.Errored(func(_ error, _ func()) { status("error") }, func() {
			ui.Dynamic(func() {
				q := query.Get()
				if q == "" {
					return
				}
				var hits []store.QuickSearchResult
				if ui.IsPending(func() { hits = result.Get() }) {
					status("searching")
					return
				}
				if len(hits) == 0 {
					status("empty")
					return
				}
				rows = make([]ui.Element, len(hits))
				ui.OnCleanup(func() { rows = nil })
				border := s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Faint.Color))
				scroll = ui.NewScrollState()
				list = ui.ScrollView().TrackScroll(scroll).Style(border, s.MinHeight(0), s.Padding(inset)).Children(func() {
					for i, r := range hits {
						rows[i] = ui.ButtonBase().Label(r.Title+" "+r.Excerpt).Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.NoShrink(true), s.Cursor(s.CursorPointer),
							s.Radius(8), s.Padding(9, 11), s.BorderWidth(1),
							s.Background(func() s.Color {
								if i == index.Get() {
									return t.Selected.Color
								}
								return s.Transparent
							}), s.BorderColor(func() s.Color {
								if i == index.Get() {
									return t.SelectedBorder.Color
								}
								return s.Transparent
							})).OnPointerMove(func(_, _ float32) { index.Set(i) }).OnClick(func() { open(r) }).Children(func() {
							a.quickResult(r, q)
						})
					}
				})
				ui.Row().Style(border, s.NoShrink(true), s.Height(41), s.PaddingX(18), s.Gap(6), s.Align(s.Center)).Children(func() {
					keycap("↑")
					keycap("↓")
					ui.Text(a.t("quickSearch.select"))
					keycap("↵").Style(s.MarginLeft(12))
					ui.Text(a.t("quickSearch.open"))
				})
			})
		})
	})
}

func (a *App) quickResult(r store.QuickSearchResult, query string) {
	t := a.theme
	ui.RichText(func() {
		before, _, found := strings.Cut(strings.ToLower(r.Excerpt), strings.ToLower(query))
		if !found {
			ui.Text(r.Excerpt)
			return
		}
		runes := []rune(r.Excerpt)
		start := len([]rune(before))
		end := start + len([]rune(query))
		ui.Text(string(runes[:start]))
		ui.Text(string(runes[start:end])).Style(s.TextColor(t.Link.Color), s.FontWeight(s.Semibold))
		ui.Text(string(runes[end:]))
	}).Style(s.FontSize(14), s.LineHeight(1.5), s.TextColor(t.Foreground.Color), s.MaxLines(2))
	ui.Row().Style(s.MarginTop(4), s.Align(s.Center), s.Gap(10), s.Height(18)).Children(func() {
		if r.Kind != "title" {
			ui.Text(a.t("quickSearch."+r.Kind)).Style(s.FontWeight(s.Medium), s.TextColor(t.Foreground.Color), s.NoShrink(true))
		}
		ui.Text(a.t("library.sources." + r.Source)).Style(s.NoShrink(true))
		title := ""
		if r.Kind != "title" {
			title = r.Title
		}
		ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
		date := r.OccurredAt
		if d, err := time.Parse(time.RFC3339Nano, date); err == nil {
			layout := "2006/01/02"
			if a.data.Peek().Settings.UILanguage == "en" {
				layout = "01/02/2006"
			}
			date = d.Local().Format(layout)
		}
		ui.Text(date).Style(s.NoShrink(true))
	})
}
