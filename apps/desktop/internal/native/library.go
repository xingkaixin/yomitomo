package native

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/memory"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type catalogQuery struct {
	Collection, Query, Types, Sort, Status string
	Page, PageSize                         int
}

type catalogPage struct {
	query  catalogQuery
	result *store.LibraryCatalogListResult
}

func (a *App) changeCatalog(change func(*catalogQuery)) {
	q := a.catalog.Peek()
	q.Page = 1
	change(&q)
	if q != a.catalog.Peek() {
		a.shelvesScroll.ScrollTo(0, 0)
	}
	a.catalog.Set(q)
	a.selection.Set(nil)
}

func (a *App) collection(id string) {
	a.query.Set("")
	a.changeCatalog(func(q *catalogQuery) { q.Collection = id; q.Query = ""; q.Types = ""; q.Status = "all" })
}

func (a *App) library() {
	t := a.theme
	out, _ := a.invoke("weread:get-settings")
	weRead, _ := out.(store.WeReadSettings)
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.dialog.Peek() == "" && !a.search.Peek() {
			a.selection.Set(nil)
		}
	})
	hasItems := ui.NewSignal(false)
	selectable := ui.NewSignal(false)
	showWeRead := ui.NewSignal(weRead.Configured)
	a.libraryHeader(hasItems, selectable, showWeRead, weRead.Configured)
	catalog := ui.NewAsync(a.catalog.Get, func(ctx context.Context, q catalogQuery) (*catalogPage, error) {
		req := store.LibraryCatalogListInput{Page: q.Page, PageSize: q.PageSize, Sort: q.Sort, Query: q.Query, Status: q.Status, Types: strings.Fields(q.Types)}
		if q.Collection != "" {
			req.Scope = store.LibraryCatalogScope{Kind: "collection", CollectionID: q.Collection}
		}
		out, err := a.opts.Invoke(ctx, "library-catalog:list", req)
		result, _ := out.(store.LibraryCatalogListResult)
		if err == nil {
			a.warmDataCovers(ctx, result.Entities)
		}
		return &catalogPage{query: q, result: &result}, err
	})
	a.catalogResults = catalog
	ui.OnCleanup(func() { a.catalogResults = nil })
	ui.Errored(func(_ error, reset func()) { ui.Button(a.t("quickSearch.error")).Style(a.flat()).OnClick(reset) }, func() {
		ui.Watch(catalog.Get, func(page, _ *catalogPage) {
			if page == nil || page.result == nil {
				return
			}
			result := page.result
			hasItems.Set(result.TotalCount > 0)
			selectable.Set(slices.ContainsFunc(result.Entities, func(e store.LibraryCatalogEntity) bool { return e.Collection == nil }))
			showWeRead.Set(weRead.Configured || result.ItemCounts.Weread > 0)
			if result.Page > 1 && len(result.Entities) == 0 {
				a.changeCatalog(func(q *catalogQuery) { q.Page = max(1, (result.TotalCount+q.PageSize-1)/q.PageSize) })
			}
		})
		ui.Dynamic(func() {
			page := catalog.Get()
			if page == nil || page.result == nil {
				return
			}
			q, result := page.query, page.result
			view := ui.ScrollView().TrackScroll(a.shelvesScroll).Style(s.Grow(1), s.MinHeight(0), s.PaddingX(34), s.PaddingBottom(func() float32 {
				if len(a.selection.Get()) > 0 {
					return 96
				}
				return 24
			}))
			view.Children(func() {
				if result.TotalCount > 0 {
					ui.Box().Style(s.Height(4))
				}
				if q.Collection == "" && q.Query == "" && q.Page == 1 && q.Types == "" && q.Status == "all" && result.TotalCount > 0 {
					a.recent()
				}
				if len(result.Entities) == 0 {
					a.libraryEmpty(q, result, weRead.Configured, func() float32 { return view.Size().Get().Height - 24 })
				} else {
					a.shelves(result.Entities)
				}
			})
			if result.TotalCount == 0 {
				return
			}
			ui.Row().Style(s.Height(52), s.NoShrink(true), s.Align(s.Center), s.Gap(8), s.PaddingX(34), s.FontSize(12), s.TextColor(t.Muted.Color)).Children(func() {
				if q.Collection != "" {
					for _, col := range a.data.Peek().Collections {
						if col.ID == q.Collection {
							ui.Text(col.Name).Style(s.FontWeight(s.Medium), s.MaxWidth(144), s.MaxLines(1))
							break
						}
					}
					a.icon("collection", 13)
					ui.Text(strconv.Itoa(result.UnfilteredCount))
				} else {
					key := "library.total." + q.Types
					if a.words[key] == "" {
						key = "library.total.all"
					}
					ui.Text(a.t(key, "count", result.TotalCount))
				}
				ui.Spacer()
				pages := (result.TotalCount + result.PageSize - 1) / result.PageSize
				if pages > 1 {
					step := func(delta int) { a.changeCatalog(func(q *catalogQuery) { q.Page = result.Page + delta }) }
					a.iconButton("back", a.t("library.pagination.previous"), func() { step(-1) }).Disabled(result.Page <= 1)
					start := min(max(1, result.Page-2), max(1, pages-4))
					for n := start; n <= min(pages, start+4); n++ {
						ui.Button(strconv.Itoa(n)).Style(a.tab(func() bool { return result.Page == n }), s.Width(30), s.Height(30), s.Padding(0), s.FontSize(12)).OnClick(func() { step(n - result.Page) })
					}
					a.iconButton("reply", a.t("library.pagination.next"), func() { step(1) }).Disabled(result.Page >= pages)
				}
				ui.Spacer()
				a.choice(a.t("library.pagination.pageSize"), 132, []string{"12", "24", "48", "96"}, func() string { return strconv.Itoa(q.PageSize) }, func(n string) string { return a.t("library.pagination.pageSizeOption", "count", n) }, func(n string) {
					value, _ := strconv.Atoi(n)
					if a.setting("libraryPageSize", value) {
						a.changeCatalog(func(q *catalogQuery) { q.PageSize = value })
					}
				})
			})
			ui.Dynamic(func() {
				if len(a.selection.Get()) > 0 {
					a.bulkBar(result.Entities)
				}
			})

		})
	})
}

func (a *App) libraryHeader(hasItems, selectable, showWeRead *ui.Signal[bool], configured bool) {
	t := a.theme
	ui.Row().DragWindow().Style(s.NoShrink(true), s.Height(84), s.Padding(18, 34, 22, 34), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Show(func() bool { return a.catalog.Get().Collection != "" }, func() {
			back := ui.ButtonBase().Label(a.t("library.collection.back")).Style(a.raised(), s.Height(38), s.MinWidth(38), s.MarginRight(6), s.Radius(19), s.Padding(0, 10), s.Gap(6)).OnClick(func() { a.collection("") })
			back.Children(func() {
				a.icon("back", 16)
				ui.Show(func() bool { return a.collapsed.Get() || a.ctx.Size().Get().Width > 1062 }, func() { ui.Text(a.t("library.title")).Style(s.FontSize(13), s.FontWeight(s.Medium), s.MarginRight(4)) })
			})
		})
		ui.Row().Style(a.field(), s.Grow(1), s.MaxWidth(460), s.MinWidth(0), s.Height(40), s.Align(s.Center), s.Gap(10), s.Padding(4, 8, 4, 4), s.TextColor(t.Muted.Color), s.MarginRight(5)).Children(func() {
			a.typeFilter(showWeRead)
			a.icon("search", 16)
			field := ui.TextInputBase(a.query).Placeholder(func() string {
				if a.catalog.Get().Collection != "" {
					return a.t("library.collection.searchPlaceholder")
				}
				return a.t("library.searchPlaceholder")
			})
			field.Label(a.t("library.searchLabel")).Style(s.Grow(1), s.MinWidth(0), s.Height(30), s.TextColor(t.Ink.Color), s.CaretColor(t.Ink.Color), s.FontSize(14))
			ui.Show(func() bool { return a.query.Get() != "" }, func() {
				a.iconButton("close", a.t("library.clearSearch"), func() { a.sound("search.clear_dissolve"); a.query.Set(""); field.Focus() }).Style(s.Width(22))
			})
		})
		a.choice(a.t("library.statusFilter.label"), 104, []string{"all", "unread", "reading", "completed", "annotated"}, func() string { return a.catalog.Get().Status }, func(v string) string { return a.t("library.statusFilter." + v) }, func(v string) { a.changeCatalog(func(q *catalogQuery) { q.Status = v }) })
		a.choice(a.t("library.sort.label"), 154, []string{"recent", "title", "progress", "annotations"}, func() string { return a.catalog.Get().Sort }, func(v string) string { return a.t("library.sort." + v) }, func(v string) { a.changeCatalog(func(q *catalogQuery) { q.Sort = v }) })
		ui.Dynamic(func() {
			if !hasItems.Get() {
				return
			}
			selecting := a.selection.Get() != nil
			label := a.t("library.bulk.select")
			if selecting {
				label = a.t("library.bulk.cancelSelect")
			}
			button := ui.Button("").Label(label).Style(a.raised(), s.MinWidth(85), s.PaddingX(10), s.FontSize(13)).Disabled(func() bool { return !selecting && !selectable.Get() })
			if selecting {
				button.Style(s.Background(t.Link.Alpha(.08)), s.BorderColor(t.Link.Alpha(.4)), s.TextColor(t.Link.Color))
			}
			button.OnClick(func() {
				if selecting {
					a.selection.Set(nil)
				} else {
					a.selection.Set(map[store.ContentRef]bool{})
				}
			}).Children(func() { a.icon("select", 16); ui.Text(label) })
		})
		open := ui.NewSignal(false)
		b := a.iconButton("add", a.t("library.import.addContent"), func() { open.Set(!open.Peek()) }).Style(a.primary(), s.Width(54), s.Height(40), s.Radius(20), s.Padding(0))
		ui.Popover(b, open, func(panel ui.Element) {
			panel.Style(a.panel(), s.MinWidth(166))
			for _, source := range []string{"web", "ebook", "pdf", "text"} {
				if !a.sourceEnabled(source) {
					continue
				}
				a.menuItem(source, a.addTitle(source), func() { open.Set(false); a.Command("import-" + source) })
			}
			if a.catalog.Peek().Collection != "" {
				a.menuItem("collection", a.t("library.collection.addExisting"), func() { open.Set(false); a.dialog.Set("picker") })
			} else {
				a.menuItem("collection", a.t("library.collection.create"), func() { open.Set(false); a.dialog.Set("create") })
			}
			if showWeRead.Peek() {
				label := a.t("library.sync")
				if a.weReadSyncing.Peek() {
					label = a.t("library.syncing")
				}
				a.menuItem("refresh", label, func() { open.Set(false); a.Command("sync-weread") }).Disabled(!configured || a.weReadSyncing.Peek())
			}
		}, ui.Placement{Align: s.End, Offset: 8})
	})
}

func (a *App) sourceEnabled(source string) bool {
	for _, pref := range a.data.Peek().Settings.LibraryContentSources {
		if pref.ID == source {
			return pref.Enabled
		}
	}
	return true
}

func (a *App) addTitle(source string) string {
	return a.t("library.import." + map[string]string{"web": "article.title", "ebook": "epubEbook", "pdf": "pdfDocument", "text": "text.menuEntry"}[source])
}

func (a *App) typeFilter(showWeRead *ui.Signal[bool]) {
	t := a.theme
	open := ui.NewSignal(false)
	b := ui.Button("").Label(a.t("library.typeFilter.label")).Style(a.flat(), s.Height(30), s.MinWidth(56), s.Padding(0, 9), s.Radius(6), s.TextColor(t.Ink.Color), s.Background(t.Desk.Color), s.Gap(7)).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Text(func() string {
			types := strings.Fields(a.catalog.Get().Types)
			if len(types) == 0 {
				return a.t("library.typeFilter.allShort")
			}
			if len(types) == 1 {
				return a.t("library.sources." + types[0] + "Short")
			}
			return strconv.Itoa(len(types))
		}).Style(s.FontSize(12))
		a.icon("down", 13)
	})
	ui.Popover(b, open, func(panel ui.Element) {
		panel.Style(a.panel(), s.MinWidth(180))
		ui.Row().Style(s.Align(s.Center), s.PaddingX(8), s.FontSize(12)).Children(func() {
			ui.Text(a.t("library.typeFilter.menuTitle"))
			ui.Spacer()
			ui.Button(a.t("library.typeFilter.reset")).Style(a.flat(), s.FontSize(12)).OnClick(func() { a.changeCatalog(func(q *catalogQuery) { q.Types = "" }) })
		})
		for _, source := range []string{"collection", "web", "ebook", "pdf", "text", "weread"} {
			if !a.sourceEnabled(source) || source == "weread" && !showWeRead.Peek() || source == "collection" && a.catalog.Peek().Collection != "" {
				continue
			}
			on := func() bool { return slices.Contains(strings.Fields(a.catalog.Get().Types), source) }
			a.menuItem("", a.t("library.sources."+source), func() {
				a.changeCatalog(func(q *catalogQuery) {
					types := strings.Fields(q.Types)
					if i := slices.Index(types, source); i < 0 {
						types = append(types, source)
					} else {
						types = slices.Delete(types, i, i+1)
					}
					q.Types = strings.Join(types, " ")
				})
			}).Style(a.tab(on), s.Justify(s.Start))
		}
	})
}

type shelfPosition struct {
	Kind, UpdatedAt                    string
	ChapterIndex, PageIndex, PageCount int
	Progress, BookProgress             float64
}

func shelfProgress(e store.LibraryCatalogEntity) (shelfPosition, float64) {
	var p shelfPosition
	if e.Article == nil {
		return p, min(1, max(0, e.Progress()))
	}
	_ = json.Unmarshal(e.Article.ReadingProgress, &p)
	if p.Kind == "" && p.PageCount > 0 && e.Article.SourceType == "pdf" {
		p.Kind = "page"
	}
	ratio := p.Progress
	switch p.Kind {
	case "chapter":
		ratio = p.BookProgress
	case "page":
		// The shelf measures the distance from first to last page. Catalog sorting counts pages read.
		switch {
		case p.PageIndex == 0 && p.UpdatedAt == e.Article.CreatedAt:
			ratio = 0
		case p.PageCount <= 1:
			ratio = 1
		default:
			ratio = float64(p.PageIndex) / float64(p.PageCount-1)
		}
	}
	return p, min(1, max(0, ratio))
}

func (a *App) readingDetail(art *store.ArticleSummaryRecord) string {
	p, ratio := shelfProgress(store.LibraryCatalogEntity{Article: art})
	var parts []string
	switch p.Kind {
	case "chapter":
		parts = append(parts, a.t("ebookReader.chapterLabel", "chapter", p.ChapterIndex+1))
	case "page":
		parts = append(parts, a.t("pdfReader.pageLabel", "page", p.PageIndex+1))
	}
	if percent := min(99, int(ratio*100+.5)); percent > 0 {
		parts = append(parts, strconv.Itoa(percent)+"%")
	} else if p.Kind != "page" {
		parts = append(parts, "<1%")
	}
	return strings.Join(parts, " · ")
}

type recentBannerData struct {
	article *store.ArticleSummaryRecord
	review  *memory.ReviewQueueItem
}

func (a *App) recent() {
	t := a.theme
	banner := ui.NewAsync(nil, func(ctx context.Context, _ struct{}) (*recentBannerData, error) {
		out, _ := a.opts.Invoke(ctx, "library-catalog:recent-reading")
		art, _ := out.(*store.ArticleSummaryRecord)
		result, _ := a.opts.Invoke(ctx, "reading-memory:review:queue")
		queue, _ := result.(map[string]any)
		items, _ := queue["items"].([]memory.ReviewQueueItem)
		data := &recentBannerData{article: art}
		if len(items) > 0 {
			item := items[0]
			data.review = &item
		}
		return data, nil
	})
	ui.Dynamic(func() {
		data := banner.Get()
		if data == nil || (data.article == nil && data.review == nil) {
			return
		}
		tile := func(icon, label, detail, title string, click func()) {
			ui.Button("").Label(label+" "+detail+" "+title).Style(a.flat(), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(8, 15), s.Height(63.42), s.Gap(12), s.TextColor(t.Link.Color)).OnClick(click).Children(func() {
				a.icon(icon, 19)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					ui.Row().Style(s.Gap(8), s.FontSize(13), s.Align(s.Center)).Children(func() {
						ui.Text(label).Style(s.NoShrink(true))
						ui.Text(detail).Style(s.MaxLines(1), s.TextColor(t.Muted.Color))
					})
					ui.Text(title).Style(s.FontSize(15), s.Font(t.Serif), s.FontWeight(s.Semibold), s.TextColor(t.Ink.Color), s.MaxLines(1))
				})
				ui.Box().Style(s.TextColor(t.Muted.Color)).Children(func() { a.icon("reply", 15) })
			})
		}
		ui.Row().Style(s.Height(76.42), s.Align(s.Start), s.NoShrink(true), s.MarginBottom(20), s.Gap(20), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.Faint.Color)).Children(func() {
			if data.article != nil {
				art := data.article
				tile("reading", a.t("library.continueReading"), a.readingDetail(art), art.DisplayTitle(), func() { a.open(art.ID, "") })
			}
			if data.review != nil {
				item := *data.review
				tile("quote", a.t("readingMemory.tabs.review"), item.Source.Title, item.Quote, func() { a.open(item.Asset.ArticleID, item.Asset.AnnotationID) })
			}
		})
	})
}

func ref(e store.LibraryCatalogEntity) store.ContentRef {
	if e.Collection != nil {
		return store.ContentRef{Kind: "collection", ID: e.Collection.ID}
	}
	if e.Weread != nil {
		return store.ContentRef{Kind: "weread", ID: e.Weread.BookID}
	}
	return store.ContentRef{Kind: "article", ID: e.Article.ID}
}

func (a *App) shelves(items []store.LibraryCatalogEntity) {
	t := a.theme
	grid := ui.Column().Style(s.Width(s.Fill), s.NoShrink(true))
	cols := ui.NewMemo(func() int {
		width := grid.Size().Get().Width
		// Estimate shelf width before first layout so cards do not mount at 1 column
		// and immediately tear down and rebuild on the next frame.
		if width <= 0 && a.ctx != nil {
			width = a.ctx.Size().Peek().Width - 68
			if !a.collapsed.Peek() {
				width -= 240
			}
		}
		return max(1, int(width/176))
	})
	grid.Children(func() {
		ui.Dynamic(func() {
			n := cols.Get()
			for row := 0; row < len(items); row += n {
				ui.Row().Style(s.Height(322), s.NoShrink(true), s.Align(s.Start)).Children(func() {
					ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(164), s.Height(12), s.Shadow(s.BoxShadow{Y: 6, Blur: 6, Spread: -3, Color: t.Shadow.Alpha(.14)})).Draw(gradient(t.ShelfTop.Color, t.ShelfBottom.Color, 0))
					for _, entity := range items[row:min(row+n, len(items))] {
						a.book(entity, n)
					}
				})
			}
		})
	})
}

func (a *App) book(e store.LibraryCatalogEntity, cols int) {
	t := a.theme
	id := ref(e)
	title := e.Title()
	kind := e.CatalogType()
	label := a.t("library.actions.openArticle", "title", title)
	if kind == "collection" {
		label = a.t("library.collection.open", "name", title)
	}
	if kind == "pdf" || kind == "ebook" {
		label = a.t("library.actions.openDocument", "title", title, "type", a.t("library.sources."+kind+"Short"))
	}
	if e.Weread != nil {
		label = a.t("library.actions.openWeRead", "title", title)
	}
	hovered := ui.NewSignal(false)
	selected := func() bool { return a.selection.Get()[id] }
	toggle := func() {
		selection := maps.Clone(a.selection.Peek())
		if selection == nil {
			selection = map[store.ContentRef]bool{}
		}
		if selection[id] {
			delete(selection, id)
		} else {
			selection[id] = true
		}
		a.selection.Set(selection)
	}
	ui.Column().Style(s.Width(s.Percent(100/float32(cols))), s.Height(304), s.Radius(12), s.Opacity(func() float32 {
		if e.Collection != nil && a.selection.Get() != nil {
			return .6
		}
		return 1
	}), s.Background(func() s.Color {
		if selected() {
			return t.Link.Alpha(.07)
		}
		return s.Transparent
	})).OnHover(func(on bool) { hovered.Set(on) }).Children(func() {
		ui.ButtonBase().Style(s.Direction(s.Vertical), s.Align(s.Stretch), s.Justify(s.Start), s.Height(s.Fill), s.PaddingX(14), s.Cursor(s.CursorPointer), s.Radius(12), s.FocusVisible(s.Background(t.Link.Alpha(.06)))).
			Disabled(func() bool { return e.Collection != nil && a.selection.Get() != nil }).Label(label).OnClick(func() {
			if a.selection.Peek() != nil {
				toggle()
				return
			}
			switch id.Kind {
			case "collection":
				a.collection(id.ID)
			case "weread":
				a.openWeRead(id.ID, "shelf", "")
			default:
				a.open(id.ID, "")
			}
		}).Children(func() {
			position, ratio := shelfProgress(e)
			ui.Column().Style(s.Height(164), s.NoShrink(true), s.Align(s.Center), s.Justify(s.End)).Children(func() { a.cover(e, hovered, position) })
			ui.Row().Style(s.Height(12), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if e.Collection == nil {
					ui.Box().Style(s.Width(64), s.Height(3), s.Background(t.Ink.Alpha(.16)), s.Radius(2)).Children(func() {
						ui.Box().Style(s.Width(float32(64*ratio)), s.Height(3), s.Radius(2), s.Background(t.Progress.Color))
					})
				}
			})
			a.shelfLabel(e, title)
			if e.Pinned {
				ui.Box().Style(s.Position(s.Absolute), s.Left(func() float32 {
					if e.Collection == nil && (a.selection.Get() != nil || hovered.Get()) {
						return 40
					}
					return 9
				}), s.Top(9), s.TextColor(t.Link.Color)).Children(func() { a.icon("pin", 14) })
			}
		})
		if e.Collection == nil {
			ui.Show(func() bool { return a.selection.Get() != nil || hovered.Get() }, func() {
				ui.Dynamic(func() {
					key, style := "library.bulk.selectItem", a.raised()
					if selected() {
						key, style = "library.bulk.deselectItem", a.primary()
					}
					ui.ButtonBase().Label(a.t(key, "title", title)).Style(style, s.Position(s.Absolute), s.Left(10), s.Top(6), s.Width(24), s.Height(24), s.Radius(7), s.Padding(0)).OnClick(toggle).Children(func() {
						if selected() {
							a.icon("tick", 13)
						}
					})
				})
			})
		}
		ui.Show(func() bool { return a.selection.Get() == nil }, func() { a.bookActions(e, hovered) })

	})
}
