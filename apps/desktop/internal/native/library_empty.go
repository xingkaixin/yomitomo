package native

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (a *App) libraryEmpty(q catalogQuery, result *store.LibraryCatalogListResult, configured bool, height func() float32) {
	t := a.theme
	title := func(text string) {
		ui.Text(text).Style(s.MarginTop(12), s.Font(t.Serif), s.FontSize(22), s.FontWeight(s.Semibold), s.LineHeight(1.5), s.TextAlign(s.Center))
	}
	setup := q.Collection == "" && q.Types == "weread" && !configured
	noMatch := result.UnfilteredCount > 0 || q.Collection != "" && (q.Query != "" || q.Types != "" || q.Status != "all")
	ui.Column().Style(s.MinHeight(height), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Padding(36, 28)).Children(func() {
		if setup || noMatch {
			key, icon := "library.empty.noMatch", "search"
			if setup {
				key, icon = "library.weReadSetup", "weread"
			}
			ui.Box().Style(s.TextColor(t.Link.Color)).Children(func() { a.icon(icon, 26) })
			title(a.t(key + "Title"))
			ui.Text(a.t(key+"Description")).Style(s.MaxWidth(360), s.MarginTop(6), s.FontSize(13), s.LineHeight(1.6), s.TextColor(t.Muted.Color), s.TextAlign(s.Center))
			return
		}
		detail := func(key string) {
			ui.Text(a.t(key)).Style(s.MaxWidth(440), s.Margin(10, 0, 24, 0), s.FontSize(13), s.LineHeight(1.7), s.TextAlign(s.Center), s.TextColor(t.Muted.Color))
		}
		if q.Collection == "" {
			ui.Row().Style(s.Gap(12), s.MarginBottom(22), s.Opacity(.5)).Children(func() {
				for _, angle := range []float32{-6, 3, -3, 6} {
					ui.Box().Style(s.Width(46), s.Height(62), s.Radius(3), s.Background(t.Desk.Alpha(.4)), s.Rotate(angle)).Draw(func(p *ui.Painter, r ui.Rect) { p.StrokeDashed(r, t.Stroke.Color, 3, 1.5) })
				}
			})
			title(a.t("library.empty.libraryTitle"))
			detail("library.empty.libraryDescription")
		} else {
			for _, col := range a.data.Peek().Collections {
				if col.ID != q.Collection {
					continue
				}
				a.collectionCover(nil, true)
				title(a.t("library.collection.emptyTitle", "name", col.Name))
				break
			}
			if result.ItemCounts != (store.LibraryCatalogItemCounts{}) {
				detail("library.collection.emptyDescription")
				a.quickAdd(q.Collection)
				return
			}
			detail("library.collection.emptyNoLibraryDescription")
		}
		ui.Column().Style(s.Gap(12), s.Width(492), s.MaxWidth(s.Fill)).Children(func() {
			for _, sources := range [][]string{{"web", "ebook"}, {"pdf", "weread"}} {
				ui.Row().Style(s.Gap(12), s.Align(s.Stretch)).Children(func() {
					for _, source := range sources {
						label := a.t("library.empty.entry." + source + "Title")
						hint := "library.empty.entry." + source + "Hint"
						if source == "weread" && configured {
							hint += "Ready"
						}
						ui.ButtonBase().Label(label).Disabled(func() bool { return source == "weread" && a.weReadSyncing.Get() }).Style(
							s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(13, 14), s.BorderWidth(1), s.BorderColor(t.Stroke.Color), s.Radius(12),
							s.Background(t.Panel.Color), s.Shadow(s.BoxShadow{Y: 2, Blur: 4, Color: t.Shadow.Alpha(.05)}, s.BoxShadow{Y: 8, Blur: 22, Spread: -6, Color: t.Shadow.Alpha(.1)}),
							s.Gap(12), s.Justify(s.Start), s.FocusVisible(s.BorderColor(t.Link.Color)), s.Hover(s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Color: t.Shadow.Alpha(.14)}))).OnClick(func() {
							if source != "weread" {
								a.Command("import-" + source)
							} else if configured {
								a.Command("sync-weread")
							} else {
								a.section.Set("dataSources")
								a.route.Set("settings")
							}
						}).Children(func() {
							ui.Box().Style(s.Width(38), s.Height(38), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(8), s.Background(t.Link.Alpha(.08)), s.TextColor(t.Link.Color)).Children(func() { a.icon(source, 18) })
							ui.Column().Style(s.Gap(2), s.MinWidth(0), s.Grow(1)).Children(func() {
								ui.Text(label).Style(s.FontWeight(s.Medium), s.FontSize(14), s.LineHeight(1.5))
								ui.Text(a.t(hint)).Style(s.TextColor(t.Muted.Color), s.FontSize(12), s.LineHeight(1.5))
							})
						})
					}
				})
			}
		})
	})
}

func (a *App) quickAdd(collection string) {
	ui.ButtonBase().Label(a.t("library.collection.pickFromLibrary")).Style(a.primary(), s.Radius(20), s.Height(40), s.PaddingX(9), s.FontSize(13), s.Gap(8)).OnClick(func() { a.dialog.Set("picker") }).Children(func() {
		a.icon("collection", 15)
		ui.Text(a.t("library.collection.pickFromLibrary"))
	})
	suggestions := ui.NewAsync(func() string { return collection }, func(ctx context.Context, col string) (store.LibraryCatalogListResult, error) {
		out, err := a.opts.Invoke(ctx, "library-catalog:list", store.LibraryCatalogListInput{Scope: store.LibraryCatalogScope{Kind: "picker", CollectionID: col}, PageSize: 4})
		result, _ := out.(store.LibraryCatalogListResult)
		return result, err
	})
	ui.Dynamic(func() {
		result := suggestions.Get()
		if len(result.Entities) == 0 {
			return
		}
		t := a.theme
		ui.Text(a.t("library.collection.quickAdd")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.LineHeight(1.5), s.TextColor(t.Muted.Color), s.Margin(30, 0, 10))
		ui.Row().Style(s.Gap(10), s.MaxWidth(734), s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
			for _, e := range result.Entities {
				ui.Row().Style(s.Width(176), s.MinWidth(0), s.Height(60), s.Align(s.Center), s.Gap(10), s.Padding(8, 8, 8, 10), s.Background(t.Panel.Color), s.BorderColor(t.Stroke.Color), s.BorderWidth(1), s.Radius(12), s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Shadow.Alpha(.08)})).Children(func() {
					a.smallCover(e, 30, 42)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(e.Title()).Style(s.MaxLines(1), s.FontWeight(s.Medium), s.FontSize(13), s.LineHeight(1.5))
						ui.Text(a.t("library.sources."+e.CatalogType())).Style(s.MaxLines(1), s.TextColor(t.Muted.Color), s.FontSize(12), s.LineHeight(1.5))
					})
					a.iconButton("add", a.t("library.collection.addMembers")+"："+e.Title(), func() { a.addToCollection(collection, e) }).Style(s.Width(28), s.Height(28), s.BorderColor(t.Stroke.Color), s.BorderWidth(1), s.Radius(14), s.TextColor(t.Link.Color))
				})
			}
		})
	})
}

func (a *App) addToCollection(id string, e store.LibraryCatalogEntity) {
	if a.save("library-collection:add-members", map[string]any{"collectionId": id, "members": []store.ContentRef{ref(e)}}) {
		a.sound("library.collection_drop")
		a.close()
	}
}
