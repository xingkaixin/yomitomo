package reader

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (v *View) toolbar(openSearch func()) {
	t, l, icons, symbols := v.theme, v.labels, v.resources.Icons, v.resources.Symbols
	divider := func() { ui.Box().Style(s.Width(1), s.Height(17), s.MarginX(4), s.Background(t.Edge.Color)) }
	width := float32(360)
	if v.book != nil {
		width = 580
	}
	ui.Row().Style(s.Width(width), s.Height(28), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
		v.iconButton(symbols["toc"], v.words.T("readerUi.toggleToc")).Style(s.Background(func() s.Color {
			if v.toc.Get() {
				return t.Ink.Alpha(.1)
			}
			return s.Transparent
		})).OnClick(func() { v.toc.Set(!v.toc.Peek()) })
		divider()
		ui.Row().Style(s.Gap(2), s.Align(s.Center), s.TextColor(t.Muted.Color)).Children(func() {
			ui.Icon(symbols["edit"].SVG).Style(s.Width(16), s.Height(16))
			v.iconButton(icons.Previous, l.Previous).Style(s.Width(24)).Disabled(func() bool { return v.index() <= 0 }).OnClick(func() { v.navigate(v.index() - 1) })
			ui.Text(func() string { return fmt.Sprintf("%d/%d", v.index()+1, len(v.marks.Get())) }).Style(s.MinWidth(34), s.TextAlign(s.Center), s.FontSize(12))
			v.iconButton(icons.Next, l.Next).Style(s.Width(24)).Disabled(func() bool { return v.index()+1 >= len(v.marks.Get()) }).OnClick(func() { v.navigate(v.index() + 1) })
		})
		divider()
		v.iconButton(icons.Search, l.Search).OnClick(openSearch)
		divider()
		translate := "readerTranslation.article.translate"
		if v.book != nil {
			v.bookControls()
			translate = "readerTranslation.chapter.translate"
		}
		v.iconButton(symbols["translate"], v.words.T(translate)).Disabled(v.opts.Article.SourceType == "text").OnClick(func() {
			if v.translated.Peek() != nil {
				v.translated.Set(nil)
				return
			}
			v.translationOpen.Set(true)
		})
		v.slider(icons.FontSize, l.FontSize, v.fontSize, 1, 16, 28)
		v.slider(icons.Width, l.Width, v.width, 40, 600, 1080)
		v.appearance()
	})
}

func (v *View) colorChoices(label string, selected func() string, change func(string)) {
	ui.Row().Style(s.Gap(2), s.Justify(s.SpaceBetween)).Children(func() {
		for i, hex := range v.resources.Colors {
			color := s.Hex(hex)
			ui.Button("").Label(fmt.Sprintf("%s %d", label, i+1)).Style(v.buttonStyle(), s.Grow(1), s.MinWidth(28), s.Height(26), s.Padding(0), s.Radius(6),
				s.BorderWidth(1), s.BorderColor(func() s.Color {
					if strings.EqualFold(selected(), hex) {
						return v.theme.Edge.Color
					}
					return s.Transparent
				})).OnClick(func() { change(hex) }).Children(func() {
				ui.Box().Style(s.Width(20), s.Height(8)).Draw(func(p *ui.Painter, b ui.Rect) {
					drawUnderline(p, ui.Rect{X: b.X, Y: b.Y, W: b.W, H: 6}, color, true)
				})
			})
		}
	})
}

func (v *View) appearance() {
	t, l := v.theme, v.labels
	open := ui.NewSignal(false)
	b := v.iconButton(v.resources.Icons.Paper, v.words.T("readerUi.readerAppearance")).OnClick(func() { open.Set(!open.Peek()) })
	ui.Popover(b, open, func(panel ui.Element) {
		panel.Style(v.panelStyle(), s.Background(t.Paper.Color), s.Align(s.Stretch), s.Padding(12), s.Radius(8), s.Gap(11), s.Width(210), s.Font(t.UI))
		title := func(text string) { ui.Text(text).Style(s.FontSize(12), s.FontWeight(s.Semibold)) }
		title(l.Paper)
		ui.Row().Style(s.Justify(s.SpaceBetween)).Children(func() {
			for i, p := range v.resources.Papers {
				if (p.Tone == "dark") != v.opts.Dark {
					continue
				}
				ui.Button("文").Label(l.PaperNames[i]).Tooltip(l.PaperNames[i]).Style(
					s.Width(32), s.Height(32), s.Padding(0), s.Radius(8), s.Font(t.Serif), s.TextColor(p.Ink.Color), s.Background(p.Value.Color), s.BorderWidth(1),
					s.BorderColor(func() s.Color {
						if v.paperTone.Get() == p {
							return t.Ink.Color
						}
						return t.Ink.Alpha(.12)
					}),
				).OnClick(func() { v.paperTone.Set(p) })
			}
		})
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
	}, ui.Placement{Align: s.Center, Offset: 10})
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
		return Preferences{FontSize: v.fontSize.Get(), ContentWidth: v.width.Get(), BackgroundColor: fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B), DistillationColor: v.distillationColor.Get()}
	}, func(next, prev Preferences) {
		if prev == (Preferences{}) {
			return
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
			if v.book != nil {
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
