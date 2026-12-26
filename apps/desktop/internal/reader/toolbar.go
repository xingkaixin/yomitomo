package reader

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (v *View) toolButton(label string) ui.Element {
	t := v.theme
	return ui.ButtonBase().Label(label).Tooltip(label).TooltipPlacement(ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6}).
		Style(v.buttonStyle(), s.Width(30), s.Height(30), s.Padding(0), s.Radius(15), s.Cursor(s.CursorPointer), s.TextColor(t.MutedForeground.Color),
			s.Hover(s.Background(t.Foreground.Alpha(.07)), s.TextColor(t.Foreground.Color)), s.Disabled(s.Opacity(.34)), s.Pressed(s.Scale(.96)))
}

func (v *View) tool(image icon, size float32, label string) ui.Element {
	return v.toolButton(label).Children(func() { ui.Icon(image.SVG).Style(s.Width(size), s.Height(size)) })
}

func (v *View) popoverButton(image icon, size float32, name string, open *ui.Signal[bool]) ui.Element {
	return v.tool(image, size, name).Checked(open).Style(s.Checked(s.Background(v.theme.Foreground.Alpha(.07)), s.TextColor(v.theme.Foreground.Color))).OnClick(func() { open.Set(!open.Peek()) })
}

func (v *View) toolbar(openSearch func()) {
	ui.Watch(v.toc.Get, v.panelSound)
	t, l, icons, symbols := v.theme, v.labels, v.resources.Icons, v.resources.Symbols
	divider := func() {
		ui.Box().Style(s.Width(1), s.Height(18), s.MarginLeft(10), s.MarginRight(8), s.Background(t.Stroke.Color))
	}
	pdf := v.doc.pdf
	ui.Row().Label(v.words.T("readerUi.readerControls")).Style(s.Height(30), s.Align(s.Center)).Children(func() {
		v.toolButton(v.words.T("readerUi.toggleToc")).Tooltip(v.words.T("readerUi.toc")).Style(s.Background(func() s.Color {
			if v.toc.Get() {
				return t.Well.Color
			}
			return s.Transparent
		})).Disabled(pdf != nil && len(pdf.file.Bookmarks) == 0).OnClick(func() { v.toc.Set(!v.toc.Peek()) }).Children(func() {
			ui.Box().Style(s.Width(13.3), s.Height(13.3), s.Radius(3.65), s.BorderColor(t.MutedForeground.Color), s.BorderWidth(1.8), s.Padding(1.1)).Children(func() {
				ui.Box().Style(s.Width(func() float32 {
					if v.toc.Get() {
						return 5
					}
					return 2.4
				}), s.Height(7.5), s.Background(t.MutedForeground.Color), s.Radius(1.2))
			})
		})
		divider()
		nav := s.Of(s.Width(24), s.Height(28))
		ui.Row().Style(s.Gap(2), s.Padding(0, 4, 0, 1), s.Align(s.Center), s.TextColor(t.Muted.Color)).Children(func() {
			ui.Icon(symbols["edit"].SVG).Style(s.Width(16), s.Height(16))
			v.tool(icons.Previous, 17, l.Previous).Style(nav).Disabled(func() bool { return v.markIndex(-1) < 0 }).OnClick(func() { v.navigate(v.markIndex(-1)) })
			ui.Text(func() string { return fmt.Sprintf("%d/%d", v.markIndex(0)+1, len(v.marks.Get())) }).Style(s.MinWidth(34), s.TextAlign(s.Center), s.FontSize(11), s.FontWeight(s.Medium))
			v.tool(icons.Next, 17, l.Next).Style(nav).Disabled(func() bool { return v.markIndex(1) >= len(v.marks.Get()) }).OnClick(func() { v.navigate(v.markIndex(1)) })
		})
		divider()
		v.tool(icons.Search, 17, l.Search).OnClick(openSearch)
		divider()
		ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
			if v.book != nil || pdf != nil {
				ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
					if pdf != nil {
						pdf.pageControls()
					} else {
						v.bookControls()
					}
				})
			}
			v.translationButton()
			if pdf != nil {
				pdf.zoomControls()
			} else {
				v.slider(icons.FontSize, 17, l.FontSize, v.fontSize, 1, 16, 28)
				v.slider(icons.Width, 16, l.Width, v.width, 40, 600, 1080)
			}
			v.appearance()
		})
	})
}

func (v *View) colorChoices(label string, selected func() string, change func(string)) {
	t := v.theme
	compact := ui.Current() != v.windows.reader
	gap := s.Gap(6)
	style := s.Of(s.Width(40), s.Height(28), s.Checked(s.BorderColor(t.Stroke.Color), s.Background(t.Panel.Alpha(.45))))
	if compact {
		gap = s.Gap(3)
		style = s.Of(s.Width(26), s.Height(22), s.Checked(s.BorderColor(t.SelectedBorder.Color), s.Background(t.Selected.Color)))
	}
	ui.Row().Role(ui.RoleRadioGroup).Label(label).Style(gap).Children(func() {
		for i, hex := range v.resources.Colors {
			color := s.Hex(hex)
			ui.ButtonBase().Role(ui.RoleRadio).Label(fmt.Sprintf("%s %d", label, i+1)).Checked(func() bool { return strings.EqualFold(selected(), hex) }).
				Style(v.buttonStyle(), s.Padding(0), s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Transparent), style).OnClick(func() { change(hex) }).Children(func() {
				if compact {
					ui.Box().Style(s.Width(16), s.Height(4), s.Radius(2), s.Background(color))
					return
				}
				ui.Box().Style(s.Width(28), s.Height(6)).Draw(func(p *ui.Painter, b ui.Rect) {
					drawLine(p, b, b.Y+b.H/2, b.W/120, b.H/8, color)
				})
			})
		}
	})
}

func (v *View) appearance() {
	t, l := v.theme, v.labels
	open := ui.NewSignal(false)
	ui.Watch(open.Get, v.panelSound)
	b := v.popoverButton(v.resources.Icons.Paper, 16, v.words.T("readerUi.readerAppearance"), open)
	ui.Popover(b, open, func(panel ui.Element) {
		panel.Style(v.toolbarPanel(), s.Align(s.Stretch), s.Padding(12), s.Gap(8), s.MinWidth(210))
		first := true
		title := func(text string) {
			el := ui.Text(text).Style(s.Height(18), s.LineHeight(1.5), s.TextColor(t.Foreground.Color), s.FontSize(12), s.FontWeight(s.Medium))
			if !first {
				el.Style(s.MarginTop(6))
			}
			first = false
		}
		if v.doc.pdf == nil {
			title(l.Paper)
			ui.Row().Role(ui.RoleRadioGroup).Label(l.Paper).Style(s.Gap(6)).Children(func() {
				ui.Dynamic(func() {
					tone := v.paperTone.Get().Tone
					for i, p := range v.resources.Papers {
						if p.Tone != tone {
							continue
						}
						ui.Button("文").Role(ui.RoleRadio).Label(l.PaperNames[i]).Tooltip(l.PaperNames[i]).Checked(func() bool { return v.paperTone.Get() == p }).Style(
							s.Width(32), s.Height(32), s.Padding(0), s.Radius(8), s.Font(t.Serif), s.FontSize(14), s.TextColor(p.Ink.Color), s.Background(p.Value.Color), s.BorderWidth(1),
							s.BorderColor(t.Stroke.Color), s.Hover(s.Translate(0, -1)), s.Checked(s.Shadow(s.BoxShadow{Spread: 3.5, Color: t.Ink.Color}, s.BoxShadow{Spread: 2, Color: t.Paper.Color})),
						).OnClick(func() { v.paperTone.Set(p) })
					}
				})
			})
		}
		title(v.words.T("readerUi.annotationLineColor"))
		v.colorChoices(v.words.T("readerUi.highlightColor"), v.color.Get, func(hex string) {
			user := v.opts.User
			user.AnnotationColor = hex
			if _, err := v.opts.Invoke(context.Background(), "user:save", user); err != nil {
				v.saveFailed.Set(true)
				return
			}
			v.opts.User = user
			v.color.Set(hex)
		})
		title(v.words.T("readerUi.distillationColor"))
		v.colorChoices(v.words.T("readerUi.distillationColor"), v.distillationColor.Get, func(hex string) { v.distillationColor.Set(hex) })
		if pdf := v.doc.pdf; pdf != nil {
			title(v.words.T("readerControls.pdfEyeCare"))
			pdf.eyeControls()
		}
	}, ui.Placement{Align: s.Center, Offset: 8})
}

func (v *View) rememberAppearance(ctx *ui.Context) {
	if v.opts.SavePreferences == nil {
		return
	}
	var cancel func()
	var pending Preferences
	save := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if err := v.opts.SavePreferences(pending); err != nil {
			v.saveFailed.Set(true)
		}
	}
	ui.Watch(func() Preferences {
		c := v.paperTone.Get().Value
		eye := v.opts.Preferences.PDFEyeCare
		if v.doc.pdf != nil {
			eye = v.doc.pdf.eye.Get()
		}
		return Preferences{PDFEyeCare: eye, FontSize: v.fontSize.Get(), ContentWidth: v.width.Get(), BackgroundColor: fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B), DistillationColor: v.distillationColor.Get()}
	}, func(next, prev Preferences) {
		if prev == (Preferences{}) {
			return
		}
		if v.opts.Backgrounds != nil {
			v.opts.Backgrounds[v.paperTone.Peek().Tone] = next.BackgroundColor
		}
		pending = next
		if cancel != nil {
			cancel()
		}
		cancel = ctx.After(250*time.Millisecond, save)
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			save()
		}
	})
}

func (v *View) tableOfContents() {
	t := v.theme
	ui.Show(v.toc, func() {
		ui.Box().Label(v.words.T("readerUi.closeSidebar")).Role(ui.RoleButton).Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).OnClick(func() { v.toc.Set(false); v.dismiss() })
		ui.Column().Style(v.panelStyle(), s.Position(s.Absolute), s.Left(18), s.Top(84), s.Bottom(18), s.Width(320), s.Radius(12), s.Padding(14), s.Align(s.Stretch), s.Gap(12), s.Background(t.Panel.Color)).Children(func() {
			ui.Text(v.words.T("readerUi.toc")).Style(s.TextColor(t.Muted.Color), s.FontSize(12), s.FontWeight(s.Semibold))
			if v.book != nil || v.doc.pdf != nil || len(v.doc.headings) > 0 {
				v.chapters()
			} else {
				ui.Button("").Label(v.opts.Article.Title).Style(v.buttonStyle(), s.Radius(8), s.Height(41)).OnClick(func() {
					v.scroll.ScrollTo(0, 0, ui.Smooth)
					v.toc.Set(false)
				}).Children(func() {
					ui.Text(v.opts.Article.Title).Style(s.Grow(1), s.MaxLines(1), s.MarginLeft(16), s.FontSize(13), s.TextColor(t.Ink.Color))
					ui.Text(func() string { return fmt.Sprint(len(v.marks.Get())) }).Style(s.Background(v.resources.Line.Alpha(.4)), s.FontSize(12), s.Padding(4, 8), s.Radius(12))
				})
			}
			ui.Row().Style(s.Gap(9), s.Align(s.Center), s.AlignSelf(s.Start), s.Padding(12), s.Radius(8), s.BorderWidth(1), s.BorderColor(t.Edge.Color), s.TextColor(t.Muted.Color)).Children(func() {
				ui.Text(func() string { return fmt.Sprint(len(v.marks.Get())) })
				ui.Icon(v.resources.Symbols["edit"].SVG).Style(s.Width(14), s.Height(14))
				ui.Text("·")
				ui.Text(func() string {
					n := 0
					for _, m := range v.marks.Get() {
						if d := m.record.Distillation; d != nil && d.Status == "published" {
							n++
						}
					}
					return fmt.Sprint(n)
				})
				ui.Icon(v.resources.Symbols["layers"].SVG).Style(s.Width(14), s.Height(14))
			})
		})
	})
}

func (v *View) chapters() {
	t := v.theme
	size := ui.Current().Size()
	item := func(title string, depth int, active func() bool, includes func(Anchor) bool, jump func()) {
		ui.Button("").Label(title).Style(v.buttonStyle(), s.Radius(8), s.Height(37), s.PaddingLeft(8+float32(max(0, depth-1))*12), s.NoShrink(true), s.Background(func() s.Color {
			if active() {
				return t.Ink.Alpha(.045)
			}
			return s.Transparent
		})).OnClick(func() { jump(); v.active.Set(""); v.toc.Set(false); v.dismiss() }).Children(func() {
			ui.Box().Style(s.Width(func() float32 {
				if active() {
					return 22
				}
				return 10
			}), s.Height(1), s.Background(func() s.Color {
				if active() {
					return t.Primary.Color
				}
				return t.Edge.Color
			}))
			ui.Text(title).Style(s.Grow(1), s.MaxLines(1), s.MarginLeft(6), s.FontSize(13), s.TextColor(t.Ink.Color))
			ui.Text(func() string {
				n := 0
				for _, m := range v.marks.Get() {
					if includes(m.anchor) {
						n++
					}
				}
				if n == 0 {
					return ""
				}
				return fmt.Sprint(n)
			}).Style(s.FontSize(12), s.TextColor(t.Muted.Color))
		})
	}
	ui.ScrollView().Style(s.MaxHeight(func() float32 { return size.Get().Height - 226 }), s.MinHeight(0)).Children(func() {
		if p := v.doc.pdf; p != nil {
			for i, b := range p.file.Bookmarks {
				end := len(p.file.Pages)
				for _, next := range p.file.Bookmarks[i+1:] {
					if next.Page > b.Page {
						end = next.Page
						break
					}
				}
				within := func(page int) bool { return page >= b.Page && page < end }
				item(b.Title, 0, func() bool { return within(p.current.Get()) }, func(a Anchor) bool { return within(a.PageIndex) }, func() { p.jump(b.Page, pdfTurn) })
			}
			return
		}
		if len(v.doc.headings) > 0 {
			active := ui.NewMemo(func() int {
				v.scroll.Y()
				v.paper.scope.Size().Get()
				viewport := v.viewport.Bounds()
				sample := viewport.Y + viewport.H*.2
				return max(0, sort.Search(len(v.doc.headings), func(i int) bool { return v.articleTop(v.doc.headings[i].start) > sample })-1)
			})
			for i, h := range v.doc.headings {
				end := len(v.doc.source)
				for _, next := range v.doc.headings[i+1:] {
					if i == 0 || next.depth <= h.depth {
						end = next.start
						break
					}
				}
				item(h.title, h.depth, func() bool { return active.Get() == i }, func(a Anchor) bool { return a.position() >= h.start && a.position() < end }, func() { v.scrollToSection(h.start, 18) })
			}
			return
		}
		for i, ch := range v.doc.book.Chapters {
			item(ch.Title, 0, func() bool { return v.book.page().chapter == i }, func(a Anchor) bool { return a.Start >= ch.TextStart && a.Start < ch.TextEnd }, func() {
				pages := v.book.pages.Peek()
				v.turnTo(sort.Search(len(pages), func(j int) bool { return pages[j].chapter >= i }))
			})
		}
	})
}
