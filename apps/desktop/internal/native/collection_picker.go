package native

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const pickerPageSize = 30

var pickerCursorSVG = ui.MustParseSVG([]byte(`<svg viewBox="0 0 18 22"><path fill="#fff" stroke="#1c1a17" stroke-linejoin="round" stroke-width="1.4" d="M2 2v15.5l4.1-3.9 2.6 6.1 2.7-1.2-2.6-6h5.8z"/></svg>`))

type pickerQuery struct {
	Query     string
	TypeScope string
	Page      int
}

type pickerCatalogState struct {
	Result store.LibraryCatalogListResult
	Loaded bool
	Err    error
}

type pickerCoverCache struct {
	sources    map[string]string
	loaded     map[string]bool
	dataImages map[string]ui.ImageSource
	imgLoaded  map[string]bool
}

func (c *pickerCoverCache) entityKey(e store.LibraryCatalogEntity) string {
	if e.Weread != nil {
		return "weread:" + e.Weread.BookID
	}
	if e.Article != nil {
		return "article:" + e.Article.ID
	}
	return ""
}

func (c *pickerCoverCache) resolveSource(a *App, e store.LibraryCatalogEntity) string {
	if e.Weread != nil {
		return e.Weread.Cover
	}
	if e.Article == nil {
		return ""
	}
	key := "article:" + e.Article.ID
	if c.loaded[key] {
		return c.sources[key]
	}
	c.loaded[key] = true
	var src string
	switch e.Article.SourceType {
	case "pdf":
		src = a.articleCoverSource("pdf", e.Article.ID)
	case "ebook":
		src = e.Article.LeadImageURL
		if src == "" {
			src = a.articleCoverSource("ebook", e.Article.ID)
		}
	case "web":
		src = e.Article.SiteIconURL
	}
	c.sources[key] = src
	return src
}

func (c *pickerCoverCache) coverImage(a *App, e store.LibraryCatalogEntity) ui.ImageSource {
	src := strings.TrimSpace(c.resolveSource(a, e))
	if src == "" {
		return nil
	}
	if strings.HasPrefix(src, "data:image/") {
		key := c.entityKey(e)
		if key != "" {
			if c.imgLoaded[key] {
				return c.dataImages[key]
			}
			img := a.coverImage(src)
			c.imgLoaded[key] = true
			c.dataImages[key] = img
			return img
		}
	}
	return a.coverImage(src)
}

func (a *App) collectionNameByID(id string) string {
	for _, col := range a.data.Peek().Collections {
		if col.ID == id {
			return col.Name
		}
	}
	if a.target.Collection != nil && a.target.Collection.ID == id {
		return a.target.Collection.Name
	}
	return ""
}

func (a *App) collectionPicker(id string, panel ui.Element) func() bool {
	t := a.theme
	colName := a.collectionNameByID(id)
	panel.Style(
		s.Width(900), s.MaxWidth(s.Percent(94)),
		s.Height(720), s.MaxHeight(s.Percent(82)),
		s.Padding(20), s.Gap(14), s.Radius(16),
		s.BorderWidth(1), s.BorderColor(t.Stroke.Color), s.Overflow(s.Clip),
	).Draw(gradient(t.Card.Top.Color, t.Card.Bottom.Color, 16))

	out, _ := a.invoke("weread:get-settings")
	weRead, _ := out.(store.WeReadSettings)

	query := ui.NewSignal("")
	typeScope := ui.NewSignal("all")
	page := ui.NewSignal(1)
	selected := ui.NewSignalFunc([]store.LibraryCatalogEntity(nil), nil)
	guideDismissed := ui.NewSignal(false)
	submitErr := ui.NewSignal("")
	submitting := ui.NewSignal(false)
	showWeRead := ui.NewSignal(weRead.Configured)
	catalogState := ui.NewSignalFunc(pickerCatalogState{}, nil)
	covers := &pickerCoverCache{
		sources:    map[string]string{},
		loaded:     map[string]bool{},
		dataImages: map[string]ui.ImageSource{},
		imgLoaded:  map[string]bool{},
	}

	debouncedQuery := a.debouncedSignal(query, searchDebounceDelay)
	req := ui.NewMemo(func() pickerQuery {
		return pickerQuery{Query: debouncedQuery.Get(), TypeScope: typeScope.Get(), Page: page.Get()}
	})
	ui.Watch(debouncedQuery.Get, func(next, prev string) {
		if next != prev && page.Peek() != 1 {
			page.Set(1)
		}
	})
	ui.Watch(typeScope.Get, func(next, prev string) {
		if next != prev && page.Peek() != 1 {
			page.Set(1)
		}
	})

	catalog := ui.NewAsync(req.Get, func(ctx context.Context, q pickerQuery) (*pickerCatalogState, error) {
		input := store.LibraryCatalogListInput{
			Scope:    store.LibraryCatalogScope{Kind: "picker", CollectionID: id},
			Query:    q.Query,
			Page:     q.Page,
			PageSize: pickerPageSize,
		}
		if q.TypeScope != "all" {
			input.Types = []string{q.TypeScope}
		}
		res, err := a.opts.Invoke(ctx, "library-catalog:list", input)
		if err != nil {
			prev := catalogState.Peek()
			return &pickerCatalogState{Result: prev.Result, Loaded: prev.Loaded, Err: err}, nil
		}
		list, _ := res.(store.LibraryCatalogListResult)
		a.warmDataCovers(ctx, list.Entities)
		return &pickerCatalogState{Result: list, Loaded: true}, nil
	})
	ui.Watch(catalog.Get, func(next, _ *pickerCatalogState) {
		if next == nil {
			return
		}
		catalogState.Set(*next)
		if next.Loaded && next.Result.ItemCounts.Weread > 0 {
			showWeRead.Set(true)
		}
	})

	addItem := func(e store.LibraryCatalogEntity) {
		key := ref(e)
		items := selected.Peek()
		for _, existing := range items {
			if ref(existing) == key {
				return
			}
		}
		guideDismissed.Set(true)
		submitErr.Set("")
		selected.Set(append(slices.Clone(items), e))
	}
	removeItem := func(e store.LibraryCatalogEntity) {
		key := ref(e)
		items := selected.Peek()
		next := make([]store.LibraryCatalogEntity, 0, len(items))
		for _, existing := range items {
			if ref(existing) != key {
				next = append(next, existing)
			}
		}
		selected.Set(next)
	}

	confirm := func() {
		items := selected.Peek()
		if submitting.Peek() || len(items) == 0 {
			return
		}
		submitting.Set(true)
		submitErr.Set("")
		refs := make([]store.ContentRef, len(items))
		for i, item := range items {
			refs[i] = ref(item)
		}
		_, err := a.invoke("library-collection:add-members", map[string]any{
			"collectionId": id,
			"members":      refs,
		})
		if err != nil {
			submitting.Set(false)
			msg := err.Error()
			if msg == "" {
				msg = a.t("library.collection.saveFailed")
			}
			submitErr.Set(msg)
			return
		}
		a.sound("library.collection_drop")
		a.notify(noticeSuccess, a.t("library.collection.membersAddedToast", "count", len(refs)))
		submitting.Set(false)
		a.close()
		a.refresh()
	}

	// Header
	ui.Column().Style(s.NoShrink(true)).Children(func() {
		ui.Text(a.t("library.collection.pickerTitle")).Style(s.FontSize(18), s.FontWeight(s.Semibold), s.LineHeight(1.2), s.TextColor(t.Ink.Color))
		ui.Text(a.t("library.collection.pickerDescription", "name", colName)).Style(s.MarginTop(6), s.FontSize(13), s.LineHeight(1.45), s.TextColor(t.Muted.Color))
	})

	// Toolbar: collapsible animated guide + search/type combo
	ui.Column().Style(s.NoShrink(true)).Children(func() {
		a.pickerGuide(guideDismissed)
		a.pickerSearchBar(query, typeScope, showWeRead)
	})

	// Body: two-column layout (list 1.5fr | pending selection 0.8fr), stacking on narrow dialogs
	body := ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
	stacked := ui.NewMemo(func() bool {
		w := body.Size().Get().Width
		return w > 0 && w < 660
	})
	body.Children(func() {
		ui.Dynamic(func() {
			if stacked.Get() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(14), s.MinHeight(0)).Children(func() {
					a.pickerListPane(catalogState, selected, page, covers, addItem, true)
					a.pickerSelectionPane(selected, covers, addItem, removeItem, true)
				})
			} else {
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(14), s.Align(s.Stretch), s.MinHeight(0)).Children(func() {
					a.pickerListPane(catalogState, selected, page, covers, addItem, false)
					a.pickerSelectionPane(selected, covers, addItem, removeItem, false)
				})
			}
		})
	})

	// Error feedback line
	ui.Show(func() bool {
		return submitErr.Get() != "" || (catalogState.Get().Err != nil && catalogState.Get().Loaded)
	}, func() {
		ui.Text(func() string {
			if msg := submitErr.Get(); msg != "" {
				return msg
			}
			return a.t("library.catalog.loadFailedStale")
		}).Style(s.NoShrink(true), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(t.Danger.Color))
	})

	// Footer
	ui.Row().Style(s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(10)).Children(func() {
		ui.Button(a.t("common.cancel")).Style(a.raised(), s.Height(36), s.PaddingX(16), s.Radius(10), s.FontSize(13), s.FontWeight(s.Medium)).
			Disabled(submitting.Get).OnClick(a.close)
		ui.Button(func() string {
			return a.t("library.collection.addSelected", "count", len(selected.Get()))
		}).Style(
			a.primary(), s.Height(36), s.PaddingX(16), s.Radius(10), s.FontSize(13), s.FontWeight(s.Medium),
			s.Disabled(s.Background(t.PrimaryAction.DisabledBackground.Color), s.TextColor(t.PrimaryAction.DisabledForeground.Color), s.BorderColor(t.Faint.Color)),
		).Disabled(func() bool { return submitting.Get() || len(selected.Get()) == 0 }).OnClick(confirm)
	})

	return submitting.Peek
}

func (a *App) pickerSearchBar(query, typeScope *ui.Signal[string], showWeRead *ui.Signal[bool]) {
	t := a.theme
	ui.Row().Style(
		s.Width(s.Fill), s.Height(40), s.NoShrink(true),
		s.Radius(12), s.BorderWidth(1), s.BorderColor(t.Stroke.Color),
		s.Align(s.Center), s.Overflow(s.Clip),
	).Draw(a.fieldSurface(12)).Children(func() {
		ui.Box().Style(s.MarginLeft(14), s.TextColor(t.Muted.Color), s.NoShrink(true)).Children(func() {
			a.icon("search", 16)
		})
		field := ui.TextInputBase(query).Placeholder(a.t("library.collection.pickerSearchPlaceholder"))
		field.Label(a.t("library.collection.pickerSearchLabel")).Style(
			s.Grow(1), s.MinWidth(0), s.Height(38), s.PaddingX(10),
			s.TextColor(t.Ink.Color), s.CaretColor(t.Ink.Color), s.FontSize(14),
		).Focus()
		ui.Show(func() bool { return query.Get() != "" }, func() {
			a.iconButton("close", a.t("library.clearSearch"), func() {
				query.Set("")
				field.Focus()
			}).Style(s.Width(24), s.Height(24), s.MarginRight(4))
		})
		ui.Box().Style(s.Width(1), s.Height(22), s.Background(t.Faint.Color), s.NoShrink(true))

		typeLabel := func(v string) string {
			if v == "all" {
				return a.t("library.typeFilter.all")
			}
			return a.t("library.sources." + v)
		}
		open := ui.NewSignal(false)
		trigger := ui.Button("").Label(a.t("library.typeFilter.label")).Style(
			a.flat(), s.Width(108), s.Height(38), s.NoShrink(true),
			s.Radius(0), s.PaddingX(12), s.Gap(4), s.FontSize(13), s.FontWeight(s.Medium),
			s.TextColor(t.Foreground.Color), s.Justify(s.SpaceBetween),
		).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			ui.Text(func() string { return typeLabel(typeScope.Get()) }).Style(s.MaxLines(1), s.MinWidth(0))
			ui.Box().Style(s.TextColor(t.Muted.Color), s.NoShrink(true)).Children(func() { a.icon("down", 14) })
		})
		ui.Popover(trigger, open, func(pop ui.Element) {
			pop.Style(a.panel(), s.MinWidth(136))
			options := []string{"all"}
			for _, src := range []string{"web", "ebook", "pdf", "text", "weread"} {
				if !a.sourceEnabled(src) || (src == "weread" && !showWeRead.Peek()) {
					continue
				}
				options = append(options, src)
			}
			for _, opt := range options {
				ui.Button("").Label(typeLabel(opt)).Style(
					a.tab(func() bool { return typeScope.Get() == opt }),
					s.Justify(s.SpaceBetween), s.Gap(12), s.FontSize(13),
				).OnClick(func() {
					open.Set(false)
					typeScope.Set(opt)
				}).Children(func() {
					ui.Text(typeLabel(opt)).Style(s.MaxLines(1))
					ui.Show(func() bool { return typeScope.Get() == opt }, func() { a.icon("tick", 14) })
				})
			}
		}, ui.Placement{Align: s.End, Offset: 4})
	})
}

func (a *App) pickerListPane(
	catalogState *ui.Signal[pickerCatalogState],
	selected *ui.Signal[[]store.LibraryCatalogEntity],
	page *ui.Signal[int],
	covers *pickerCoverCache,
	addItem func(store.LibraryCatalogEntity),
	stacked bool,
) {
	t := a.theme
	paneStyle := s.Of(s.Grow(15), s.Basis(0), s.MinWidth(0), s.MinHeight(0))
	if stacked {
		paneStyle = s.Of(s.Grow(1), s.MinHeight(180), s.Width(s.Fill))
	}
	ui.Box().Style(
		paneStyle, s.Radius(12), s.BorderWidth(1), s.BorderColor(t.Faint.Color), s.Overflow(s.Clip),
	).Draw(func(p *ui.Painter, b ui.Rect) {
		p.FillGradient(b, ui.LinearGradient{From: t.Well.Color, To: t.WellBottom.Color, Angle: 180}, 12)
		p.InsetShadow(b, 12, 0, 1, 3, 0, t.Shadow.Alpha(.08))
	}).Children(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10)).Children(func() {
			ui.Dynamic(func() {
				st := catalogState.Get()
				chosen := selected.Get()
				chosenSet := make(map[store.ContentRef]bool, len(chosen))
				for _, item := range chosen {
					chosenSet[ref(item)] = true
				}
				var visible []store.LibraryCatalogEntity
				for _, e := range st.Result.Entities {
					if e.Collection != nil || chosenSet[ref(e)] {
						continue
					}
					visible = append(visible, e)
				}

				ui.Column().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
					if len(visible) == 0 {
						msg := a.t("library.collection.pickerNoItems")
						if !st.Loaded && st.Err == nil {
							msg = a.t("library.catalog.loading")
						} else if st.Err != nil && !st.Loaded {
							msg = a.t("library.catalog.loadFailed")
						}
						ui.Text(msg).Style(s.Padding(12, 6), s.FontSize(13), s.TextColor(t.Muted.Color))
					} else {
						for _, item := range visible {
							a.pickerListItem(item, covers, addItem)
						}
					}

					pageCount := max(1, (st.Result.TotalCount+pickerPageSize-1)/pickerPageSize)
					curPage := page.Get()
					if pageCount > 1 {
						ui.Row().Label(a.t("library.pagination.label")).Style(
							s.Align(s.Center), s.Justify(s.Center), s.Gap(4), s.PaddingTop(6), s.NoShrink(true),
						).Children(func() {
							a.iconButton("back", a.t("library.pagination.previous"), func() {
								if curPage > 1 {
									page.Set(curPage - 1)
								}
							}).Disabled(curPage <= 1).Style(s.Width(34), s.Height(34), s.Radius(8), s.Disabled(s.Opacity(.45)))
							ui.Textf("%d / %d", curPage, pageCount).Style(
								s.MinWidth(56), s.TextAlign(s.Center), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(t.Muted.Color),
							)
							a.iconButton("reply", a.t("library.pagination.next"), func() {
								if curPage < pageCount {
									page.Set(curPage + 1)
								}
							}).Disabled(curPage >= pageCount).Style(s.Width(34), s.Height(34), s.Radius(8), s.Disabled(s.Opacity(.45)))
						})
					}
				})
			})
		})
	})
}

func (a *App) pickerListItem(e store.LibraryCatalogEntity, covers *pickerCoverCache, addItem func(store.LibraryCatalogEntity)) {
	t := a.theme
	title := e.Title()
	hovered := ui.NewSignal(false)
	dragging := ui.NewSignal(false)
	btnHovered := ui.NewSignal(false)

	row := ui.Row().Style(
		s.Width(s.Fill), s.MinHeight(82), s.NoShrink(true),
		s.Align(s.Center), s.Gap(12), s.Padding(8, 10),
		s.Radius(10), s.BorderWidth(1), s.BorderColor(t.Stroke.Color),
		s.Opacity(func() float32 {
			if dragging.Get() {
				return .36
			}
			return 1
		}),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Shadow.Alpha(.06)}),
		s.Hover(s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Shadow.Alpha(.08)}, s.BoxShadow{Y: 10, Blur: 22, Spread: -6, Color: t.Shadow.Alpha(.16)})),
	).Draw(gradient(t.Card.Top.Color, t.Card.Bottom.Color, 10)).
		OnHover(func(on bool) { hovered.Set(on) }).
		Drag(e).
		DragStartDistance(6).
		DragLook(s.Opacity(.94), s.Radius(10), s.Shadow(s.BoxShadow{Y: 12, Blur: 24, Spread: -4, Color: t.Shadow.Alpha(.24)})).
		OnDragging(func(on bool) { dragging.Set(on) })

	row.Children(func() {
		// Drag grip handle
		ui.Box().Label(a.t("library.collection.dragItem", "title", title)).Style(
			s.Width(24), s.Height(40), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
			s.TextColor(t.Muted.Alpha(.66)), s.Cursor(s.CursorGrab),
		).Children(func() {
			a.icon("drag", 15)
		})

		// Flat miniature cover (82x66 box, 58px cover height)
		ui.Box().Style(
			s.Width(82), s.Height(66), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center),
			s.Opacity(func() float32 {
				if dragging.Get() {
					return 0
				}
				return 1
			}),
		).Children(func() {
			a.pickerCover(e, covers, 76, 58)
		})

		// Title + source badge & short date
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
			ui.Text(title).Style(
				s.FontSize(13), s.FontWeight(s.Semibold), s.LineHeight(1.25),
				s.MaxLines(1), s.TextColor(t.Foreground.Color),
			)
			ui.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
				ui.Text(a.t("library.sources."+e.CatalogType()+"Short")).Style(
					s.Height(20), s.Padding(2, 7), s.Radius(6),
					s.Background(t.Ink.Alpha(.06)), s.TextColor(t.Ink.Color),
					s.FontSize(11), s.LineHeight(16.0/11), s.FontWeight(s.Medium), s.NoShrink(true),
				)
				if date := formatPickerShortDate(e.SortTime); date != "" {
					ui.Text(date).Style(
						s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(t.Muted.Color), s.NoShrink(true),
					)
				}
			})
		})

		// Circular + button
		active := func() bool { return hovered.Get() || btnHovered.Get() }
		ui.ButtonBase().Label(a.t("library.collection.addMembers")+"："+title).Style(
			s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(14),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if active() {
					return t.Contrast.Color
				}
				return t.Stroke.Color
			}),
			s.Background(func() s.Color {
				if active() {
					return t.Contrast.Color
				}
				return t.Panel.Color
			}),
			s.TextColor(func() s.Color {
				if active() {
					return t.OnContrast.Color
				}
				return t.Foreground.Color
			}),
			s.Scale(func() float32 {
				if btnHovered.Get() {
					return 1.12
				}
				if hovered.Get() {
					return 1.06
				}
				return 1
			}),
			s.Pressed(s.Scale(.96)),
			ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 160 * time.Millisecond}}),
		).OnHover(func(on bool) { btnHovered.Set(on) }).OnClick(func() { addItem(e) }).Children(func() {
			a.icon("add", 15)
		})
	})
}

func (a *App) pickerSelectionPane(
	selected *ui.Signal[[]store.LibraryCatalogEntity],
	covers *pickerCoverCache,
	addItem func(store.LibraryCatalogEntity),
	removeItem func(store.LibraryCatalogEntity),
	stacked bool,
) {
	t := a.theme
	dragOver := ui.NewSignal(false)

	paneStyle := s.Of(s.Grow(8), s.Basis(0), s.MinWidth(220), s.MinHeight(0))
	if stacked {
		paneStyle = s.Of(s.MinHeight(180), s.MaxHeight(220), s.Width(s.Fill), s.NoShrink(true))
	}

	pane := ui.Column().Style(
		paneStyle, s.Radius(12), s.BorderWidth(1),
		s.BorderColor(func() s.Color {
			if dragOver.Get() {
				return t.SelectedBorder.Color
			}
			return t.Faint.Color
		}),
		s.Overflow(s.Clip),
	).Draw(func(p *ui.Painter, b ui.Rect) {
		if dragOver.Peek() {
			p.Fill(b, t.Selected.Color, 12)
			p.Border(b, t.SelectedBorder.Color, 1, 12)
		} else {
			p.FillGradient(b, ui.LinearGradient{From: t.Well.Color, To: t.WellBottom.Color, Angle: 180}, 12)
			p.InsetShadow(b, 12, 0, 1, 3, 0, t.Shadow.Alpha(.08))
		}
	}).OnDragOver(func(_ store.LibraryCatalogEntity, over bool) {
		dragOver.Set(over)
	}).OnDrop(func(e store.LibraryCatalogEntity, _ ui.Point) {
		dragOver.Set(false)
		addItem(e)
	})
	ui.Effect(func() {
		_ = dragOver.Get()
		pane.Repaint()
	})

	pane.Children(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(10)).Children(func() {
			ui.Column().Style(s.Gap(8), s.NoShrink(true)).Children(func() {
				ui.Text(func() string {
					return a.t("library.collection.pendingMembers", "count", len(selected.Get()))
				}).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(t.Muted.Color), s.MarginBottom(4))

				ui.Dynamic(func() {
					items := selected.Get()
					if len(items) == 0 {
						ui.Column().Style(
							s.Width(s.Fill), s.MinHeight(170), s.Gap(8),
							s.Align(s.Center), s.Justify(s.Center), s.Padding(16, 8),
						).Children(func() {
							ui.Box().Style(s.TextColor(t.Muted.Alpha(.74))).Children(func() {
								a.icon("crate", 26)
							})
							ui.Text(a.t("library.collection.dropHintTitle")).Style(
								s.FontSize(13), s.FontWeight(s.Bold), s.LineHeight(1.2), s.TextColor(t.Foreground.Color), s.TextAlign(s.Center),
							)
							ui.Text(a.t("library.collection.dropHint")).Style(
								s.MaxWidth(180), s.FontSize(12), s.FontWeight(s.Medium), s.LineHeight(1.45),
								s.TextColor(t.Muted.Color), s.TextAlign(s.Center),
							)
						})
						return
					}

					ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10), s.Align(s.Start)).Children(func() {
						for _, item := range items {
							a.pickerSelectedTile(item, covers, removeItem)
						}
					})
				})
			})
		})
	})
}

func (a *App) pickerSelectedTile(e store.LibraryCatalogEntity, covers *pickerCoverCache, removeItem func(store.LibraryCatalogEntity)) {
	t := a.theme
	title := e.Title()
	hovered := ui.NewSignal(false)

	ui.ButtonBase().Label(a.t("library.collection.removeMember")+"："+title).Tooltip(title).Style(
		s.Width(64), s.MinHeight(72), s.Padding(4), s.Radius(6),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Y(func() float32 {
			if hovered.Get() {
				return -1
			}
			return 0
		}),
		ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 150 * time.Millisecond}}),
	).OnHover(func(on bool) { hovered.Set(on) }).OnClick(func() { removeItem(e) }).Children(func() {
		ui.Box().Style(s.Width(56), s.Height(64), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			a.pickerCover(e, covers, 56, 58)
		})
		ui.Box().IgnoreInput(true).Style(
			s.Position(s.Absolute), s.Insets(0), s.Radius(6),
			s.Align(s.Center), s.Justify(s.Center),
			s.Background(func() s.Color {
				if hovered.Get() {
					return t.Foreground.Alpha(.32)
				}
				return s.Transparent
			}),
		).Children(func() {
			ui.Box().Style(
				s.Width(26), s.Height(26), s.Radius(13),
				s.Align(s.Center), s.Justify(s.Center),
				s.Background(t.Panel.Alpha(.96)),
				s.BorderWidth(1), s.BorderColor(t.Foreground.Alpha(.35)),
				s.TextColor(t.Foreground.Color),
				s.Shadow(s.BoxShadow{Y: 6, Blur: 14, Color: t.Shadow.Alpha(.18)}),
				s.Opacity(func() float32 {
					if hovered.Get() {
						return 1
					}
					return 0
				}),
				s.Scale(func() float32 {
					if hovered.Get() {
						return 1
					}
					return .82
				}),
				ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 150 * time.Millisecond}}),
			).Children(func() {
				a.icon("close", 12)
			})
		})
	})
}

func (a *App) pickerCover(e store.LibraryCatalogEntity, covers *pickerCoverCache, maxWidth, height float32) {
	t := a.theme
	kind := e.CatalogType()
	shadow := s.Shadow(
		s.BoxShadow{Y: 1, Blur: 1, Color: t.Shadow.Alpha(.06)},
		s.BoxShadow{Y: 6, Blur: 14, Spread: -6, Color: t.Shadow.Alpha(.24)},
	)

	switch kind {
	case "ebook", "weread":
		ui.Dynamic(func() {
			ratio := float32(.72)
			bg, fg := a.resources.Books.Shell.Color, s.Hex("#ffffff")
			title := e.Title()
			img := covers.coverImage(a, e)
			if img != nil {
				if w, h := ui.ImageSize(img); w > 0 && h > 0 {
					ratio = max(.45, min(1.5, w/h))
				}
			} else if e.Article != nil {
				ratio = .75
				bg, fg = a.resources.BookColors(e.Article.ID, e.Article.CanonicalURL, title, e.Article.ContentHash)
			} else if e.Weread != nil {
				letters := []rune(title)
				title = string(letters[:min(6, len(letters))])
			}
			w := min(maxWidth, max(32, height*ratio))
			ui.Box().Style(
				s.Width(w), s.Height(height), s.NoShrink(true),
				s.Radius(4, 3, 3, 4), s.Background(bg), s.TextColor(fg),
				s.Overflow(s.Clip), shadow,
			).Children(func() {
				if img != nil {
					reader.Image(img).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				} else {
					ui.Text(title).Style(
						s.Margin(5, 4, 4, 7), s.FontSize(max(6, w*.15)),
						s.LineHeight(1.2), s.FontWeight(s.Bold), s.MaxLines(4),
					)
				}
				ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(2), s.Width(2), s.Background(t.Shadow.Alpha(.16)))
			})
		})
	case "pdf":
		w := min(maxWidth, height*.7)
		ui.Box().Style(
			s.Width(w), s.Height(height), s.NoShrink(true),
			s.Radius(4), s.Background(t.Panel.Color), s.BorderWidth(1), s.BorderColor(t.Faint.Color),
			s.Overflow(s.Clip), shadow,
		).Children(func() {
			ui.Dynamic(func() {
				if img := covers.coverImage(a, e); img != nil {
					reader.Image(img).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				} else {
					for n := range 6 {
						ui.Box().Style(s.Position(s.Absolute), s.Left(6), s.Right(6), s.Top(float32(9+6*n)), s.Height(2), s.Background(t.Muted.Alpha(.18)))
					}
				}
			})
		})
	case "text":
		w := min(maxWidth, height*.7)
		article := e.Article
		var meta struct{ Format string }
		if article != nil {
			_ = json.Unmarshal(article.Text, &meta)
		}
		tone := a.resources.Books.Text
		if meta.Format == "markdown" {
			tone = a.resources.Books.Markdown
		}
		ui.Box().Style(
			s.Width(w), s.Height(height), s.NoShrink(true),
			s.Radius(4), s.Background(t.Panel.Color), s.BorderWidth(1), s.BorderColor(t.Faint.Color),
			s.Overflow(s.Clip), shadow,
		).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Width(3), s.Height(height), s.Background(tone.Alpha(.9)))
			ui.Text(e.Title()).Style(s.Margin(6, 4, 0, 7), s.FontSize(6.5), s.LineHeight(1.2), s.FontWeight(s.Bold), s.MaxLines(3))
			for n := range 4 {
				ui.Box().Style(s.Position(s.Absolute), s.Left(7), s.Right(4), s.Top(float32(34+4*n)), s.Height(1), s.Background(t.Muted.Alpha(.22)))
			}
		})
	default: // web
		w := min(maxWidth, height*.68)
		article := e.Article
		domain := ""
		if article != nil {
			domain = sourceHost(article)
		}
		ui.Column().Style(
			s.Width(w), s.Height(height), s.NoShrink(true),
			s.Radius(4), s.Background(t.Panel.Color), s.BorderWidth(1), s.BorderColor(t.Faint.Color),
			s.Padding(5, 4), s.Overflow(s.Clip), shadow,
		).Children(func() {
			ui.Box().Style(s.Width(11), s.Height(11), s.Background(t.Desk.Color), s.Radius(3), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Dynamic(func() {
					if icon := covers.coverImage(a, e); icon != nil {
						reader.Image(icon).Fit(ui.Contain).Style(s.Width(10), s.Height(10))
					} else {
						letter, _ := utf8.DecodeRuneInString(cmp.Or(domain, e.Title(), "·"))
						ui.Text(strings.ToUpper(string(letter))).Style(s.FontSize(6.5), s.FontWeight(s.Bold))
					}
				})
			})
			ui.Text(e.Title()).Style(s.MarginTop(3), s.FontSize(6), s.LineHeight(1.22), s.FontWeight(s.Bold), s.MaxLines(4))
		})
	}
}

func formatPickerShortDate(stamp string) string {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if d, err := time.Parse(layout, stamp); err == nil {
			return d.Local().Format("01/02")
		}
	}
	return ""
}

// pickerGuide draws the 8-second looping guide from collections.css demonstrating
// both click-to-add and drag-to-crate, then smoothly collapses on first selection.
func (a *App) pickerGuide(dismissed *ui.Signal[bool]) {
	t := a.theme
	openAnim := ui.NewAnimated(float32(1), ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)})
	ui.Watch(dismissed.Get, func(gone, _ bool) {
		if !gone {
			return
		}
		if a.ctx != nil && a.ctx.Preferences().ReduceMotion {
			openAnim.Jump(0)
		} else {
			openAnim.Set(0)
		}
	})

	var started time.Time
	ui.Box().AccessHidden(true).Hidden(func() bool { return openAnim.Get() <= 0.001 }).Style(
		s.Width(s.Fill),
		s.Height(func() float32 { return 136 * openAnim.Get() }),
		s.MarginBottom(func() float32 { return 14 * openAnim.Get() }),
		s.Opacity(openAnim.Get),
		s.Radius(12),
		s.BorderWidth(func() float32 {
			if openAnim.Get() <= 0.01 {
				return 0
			}
			return 1
		}),
		s.BorderColor(t.Faint.Color),
		s.Background(t.SurfaceTop.Color),
		s.Overflow(s.Clip),
	).Draw(func(p *ui.Painter, b ui.Rect) {
		if b.W <= 0 || b.H <= 0 {
			return
		}
		reduced := p.ReduceMotion()
		u := float32(4.6 / 8.0)
		if !reduced {
			now := p.Now()
			if started.IsZero() {
				started = now
			}
			elapsed := now.Sub(started) % (8 * time.Second)
			u = float32(elapsed) / float32(8*time.Second)
			if !dismissed.Peek() {
				p.AnimationFrame()
			}
		}

		stageAlpha := float32(1)
		switch {
		case u < .03:
			stageAlpha = u / .03
		case u >= .91:
			stageAlpha = 0
		case u > .85:
			stageAlpha = 1 - (u-.85)/.06
		}
		if stageAlpha <= 0.001 {
			return
		}

		scale := min(float32(1), (b.W-24)/520)
		ox := b.X + (b.W-520*scale)/2
		oy := b.Y + (b.H-124*scale)/2

		p.Transform(ui.Matrix{A: scale, D: scale, X: ox, Y: oy}, func() {
			drawPickerGuideStage(p, t, u, stageAlpha)
		})
	})
}

func drawPickerGuideStage(p *ui.Painter, t reader.Theme, u, alpha float32) {
	seg := func(a, b float32) float32 {
		if b <= a {
			return 1
		}
		return min(1, max(0, (u-a)/(b-a)))
	}
	smooth := func(v float32) float32 { return v * v * (3 - 2*v) }
	lerp := func(a, b, k float32) float32 { return a + (b-a)*k }
	al := func(c s.Color, k float32) s.Color { return c.Alpha(float32(c.A) / 255 * k * alpha) }

	drawPaper := func(r ui.Rect, isPDF bool, op float32) {
		if op <= 0.001 {
			return
		}
		p.Shadow(r, 2, 0, 1, 2, 0, s.RGBA(0, 0, 0, .2*op*alpha))
		p.Fill(r, s.RGBA(255, 255, 255, op*alpha), 2)
		p.Border(r, s.RGBA(0, 0, 0, .08*op*alpha), .5, 2)
		if isPDF {
			p.Fill(ui.Rect{X: r.X + r.W*.16, Y: r.Y + r.H*.08, W: r.W * .4, H: max(1.5, r.H*.07)}, al(t.Primary.Color, op), 1)
		} else {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H * .14}, s.RGBA(233, 229, 222, op*alpha), 1)
		}
		lineY := r.Y + r.H*.24
		for range 4 {
			if lineY+1.5 > r.Y+r.H*.74 {
				break
			}
			p.Fill(ui.Rect{X: r.X + r.W*.16, Y: lineY, W: r.W * .68, H: 1.5}, s.RGBA(214, 210, 203, op*alpha), .5)
			lineY += 4.5
		}
	}

	drawRow := func(x, y, sc, rotDeg, op float32, isPDF, showCover bool, press float32) {
		if op <= 0.001 {
			return
		}
		rad := float64(rotDeg) * math.Pi / 180
		cs, sn := float32(math.Cos(rad)), float32(math.Sin(rad))
		// Pivot around drag handle center (11, 20)
		px, py := float32(11), float32(20)
		m := ui.Matrix{
			A: cs * sc, B: sn * sc, C: -sn * sc, D: cs * sc,
			X: x + px - (cs*px-sn*py)*sc,
			Y: y + py - (sn*px+cs*py)*sc,
		}
		p.Transform(m, func() {
			r := ui.Rect{W: 236, H: 40}
			p.Shadow(r, 8, 0, 2, 6, 0, al(t.Shadow.Color, .08*op))
			p.Fill(r, al(t.Card.Top.Color, op), 8)
			p.Border(r, al(t.Stroke.Color, op), 1, 8)
			// 6 grip dots
			for dy := range 3 {
				for dx := range 2 {
					p.Fill(ui.Rect{X: 8 + float32(dx)*3, Y: 14 + float32(dy)*3.7, W: 2, H: 2}, al(t.Ink.Color, .16*op), 1)
				}
			}
			if showCover {
				drawPaper(ui.Rect{X: 22, Y: 5, W: 22, H: 28}, isPDF, op)
			}
			p.Fill(ui.Rect{X: 54, Y: 11, W: 112, H: 6}, al(t.Ink.Color, .16*op), 3)
			p.Fill(ui.Rect{X: 54, Y: 23, W: 46, H: 5}, al(t.Ink.Color, .08*op), 2.5)
			// + button
			bs := lerp(1, .84, press)
			bw := 22 * bs
			bx, by := 204+(22-bw)/2, 8+(22-bw)/2
			btnBg := t.Card.Top.Color
			if press > 0.1 {
				btnBg = t.Well.Color
			}
			p.Fill(ui.Rect{X: bx, Y: by, W: bw, H: bw}, al(btnBg, op), bw/2)
			p.Border(ui.Rect{X: bx, Y: by, W: bw, H: bw}, al(t.Stroke.Color, op), 1, bw/2)
			p.Fill(ui.Rect{X: 215 - 4.5*bs, Y: 19 - .75*bs, W: 9 * bs, H: 1.5 * bs}, al(t.Foreground.Color, op), .75)
			p.Fill(ui.Rect{X: 215 - .75*bs, Y: 19 - 4.5*bs, W: 1.5 * bs, H: 9 * bs}, al(t.Foreground.Color, op), .75)
		})
	}

	// Warm glow behind crate
	glow := float32(0)
	switch {
	case u >= .42 && u < .48:
		glow = smooth(seg(.42, .48))
	case u >= .48 && u <= .54:
		glow = 1
	case u > .54 && u < .60:
		glow = 1 - smooth(seg(.54, .60))
	}
	if glow > 0.001 {
		p.FillRadialGradient(ui.Rect{X: 372, Y: 38, W: 152, H: 70}, ui.RadialGradient{
			Radius: 35,
			Stops: []ui.GradientStop{
				{Color: al(t.Primary.Color, .24*glow), At: 0},
				{Color: t.Primary.Alpha(0), At: 1},
			},
		}, 35)
	}

	// Crate back
	p.Fill(ui.Rect{X: 396, Y: 58, W: 104, H: 52}, al(t.Crate.Inner.Color, 1), 3)
	p.Fill(ui.Rect{X: 396, Y: 58, W: 104, H: 2}, al(t.Crate.Edge.Color, 1), 1)

	// Row 1
	row1Press := float32(0)
	if u >= .125 && u < .1375 {
		row1Press = seg(.125, .1375)
	} else if u >= .1375 && u < .1625 {
		row1Press = 1 - seg(.1375, .1625)
	}
	row1Fade := smooth(seg(.1625, .2125))
	drawRow(0, 18, lerp(1, .96, row1Fade), 0, 1-row1Fade, false, u < .15, row1Press)

	// Row 2 state
	r2x, r2y, r2s, r2rot, r2op := float32(0), float32(66), float32(1), float32(0), float32(1)
	r2Lifted := u >= .365
	switch {
	case u < .19:
	case u < .24:
		r2y = 66 - 48*smooth(seg(.19, .24))
	case u < .365:
		r2y = 18
	case u < .3875:
		r2y = 18
		r2s = lerp(1, 1.02, smooth(seg(.365, .3875)))
	case u < .525:
		k := smooth(seg(.3875, .525))
		r2x = lerp(0, 373, k)
		r2y = 66 + lerp(-48, -36, k)
		r2s = lerp(1.02, .6, k)
		r2rot = lerp(0, 2, k)
	case u < .5375:
		r2x, r2y, r2s, r2rot = 373, 30, .6, 2
	case u < .5625:
		k := seg(.5375, .5625)
		r2x = 373
		r2y = 66 + lerp(-36, -30, k)
		r2s = lerp(.6, .3, k)
		r2rot = 2
		r2op = 1 - k
	default:
		r2op = 0
	}
	if !r2Lifted {
		drawRow(r2x, r2y, r2s, r2rot, r2op, true, true, 0)
	}

	// Fly 1 (web cover parabolic arc into crate)
	if u >= .15 {
		kx := smooth(seg(.15, .25))
		fx := 420 + lerp(-402, 0, kx)
		var fy, fs, frot float32
		switch {
		case u < .20:
			ky := smooth(seg(.15, .20))
			fy = 64 + lerp(-46, -64, ky)
			fs = lerp(.73, .9, ky)
			frot = lerp(0, -2, ky)
		case u < .25:
			ky := smooth(seg(.20, .25))
			fy = 64 + lerp(-64, 0, ky)
			fs = lerp(.9, 1, ky)
			frot = lerp(-2, -5, ky)
		default:
			fy, fs, frot = 64, 1, -5
		}
		rad := float64(frot) * math.Pi / 180
		cs, sn := float32(math.Cos(rad)), float32(math.Sin(rad))
		px, py := float32(15), float32(40)
		p.Transform(ui.Matrix{
			A: cs * fs, B: sn * fs, C: -sn * fs, D: cs * fs,
			X: fx + px - (cs*px-sn*py)*fs,
			Y: fy + py - (sn*px+cs*py)*fs,
		}, func() {
			drawPaper(ui.Rect{W: 30, H: 40}, false, 1)
		})
	}

	// Fly 2 (pdf cover drop into crate)
	if u >= .5375 {
		f2op := seg(.5375, .545)
		ky := smooth(seg(.545, .5875))
		fy := 64 + lerp(-34, 0, ky)
		fs := lerp(.8, 1, ky)
		frot := lerp(0, 5, ky)
		rad := float64(frot) * math.Pi / 180
		cs, sn := float32(math.Cos(rad)), float32(math.Sin(rad))
		px, py := float32(15), float32(40)
		p.Transform(ui.Matrix{
			A: cs * fs, B: sn * fs, C: -sn * fs, D: cs * fs,
			X: 446 + px - (cs*px-sn*py)*fs,
			Y: fy + py - (sn*px+cs*py)*fs,
		}, func() {
			drawPaper(ui.Rect{W: 30, H: 40}, true, f2op)
		})
	}

	// Crate front with impact bump
	bump := float32(0)
	if u >= .25 && u < .2625 {
		bump = 2 * seg(.25, .2625)
	} else if u >= .2625 && u < .2875 {
		bump = 2 * (1 - seg(.2625, .2875))
	} else if u >= .5875 && u < .60 {
		bump = 2 * seg(.5875, .60)
	} else if u >= .60 && u < .625 {
		bump = 2 * (1 - seg(.60, .625))
	}
	cf := ui.Rect{X: 392, Y: 82 + bump, W: 112, H: 34}
	p.Shadow(cf, 3, 0, 10, 14, -10, al(t.Shadow.Color, .24))
	p.FillGradient(cf, ui.LinearGradient{From: al(t.Crate.Top.Color, 1), To: al(t.Crate.Bottom.Color, 1), Angle: 180}, 3)
	p.Fill(ui.Rect{X: cf.X, Y: cf.Y + 17, W: cf.W, H: 1}, al(t.Crate.Edge.Color, .5), 0)
	p.Fill(ui.Rect{X: cf.X + 44, Y: cf.Y + 6, W: 24, H: 6}, al(t.Crate.Inner.Color, 1), 3)

	if r2Lifted {
		drawRow(r2x, r2y, r2s, r2rot, r2op, true, true, 0)
	}

	// Animated pointer cursor
	cx, cy, cop := float32(300), float32(112), float32(0)
	switch {
	case u < .0375:
		cop = 0
	case u < .125:
		k := smooth(seg(.0375, .125))
		cx, cy = lerp(300, 215, k), lerp(112, 38, k)
		cop = seg(.0375, .05)
	case u < .281:
		cx, cy, cop = 215, 38, 1
	case u < .3625:
		k := smooth(seg(.281, .3625))
		cx, cy, cop = lerp(215, 11, k), 38, 1
	case u < .3875:
		cx, cy, cop = 11, 38, 1
	case u < .525:
		k := smooth(seg(.3875, .525))
		cx, cy, cop = lerp(11, 384, k), lerp(38, 50, k), 1
	case u < .625:
		cx, cy, cop = 384, 50, 1
	case u < .675:
		k := seg(.625, .675)
		cx, cy, cop = lerp(384, 398, k), lerp(50, 78, k), 1-k
	default:
		cop = 0
	}
	if cop > 0.001 {
		cs := float32(1)
		switch {
		case u >= .125 && u < .1375:
			cs = lerp(1, .8, seg(.125, .1375))
		case u >= .1375 && u < .1625:
			cs = lerp(.8, 1, seg(.1375, .1625))
		case u >= .3625 && u < .375:
			cs = lerp(1, .82, seg(.3625, .375))
		case u >= .375 && u < .525:
			cs = .82
		case u >= .525 && u < .5375:
			cs = lerp(.82, 1, seg(.525, .5375))
		}
		p.Transform(ui.Matrix{A: cs, D: cs, X: cx - 2*cs, Y: cy - 2*cs}, func() {
			p.Image(pickerCursorSVG, ui.Rect{W: 18, H: 22}, ui.Contain)
		})
	}
}
