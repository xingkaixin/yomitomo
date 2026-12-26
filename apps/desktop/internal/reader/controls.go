package reader

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (v *View) buttonStyle() s.Attr {
	t := v.theme
	return s.Of(s.Radius(14), s.Padding(5, 9), s.BorderWidth(0), s.Background(s.Transparent), s.TextColor(t.Muted.Color),
		s.Hover(s.Background(t.Ink.Alpha(.06)), s.TextColor(t.Ink.Color)), s.Pressed(s.Background(t.Ink.Alpha(.1))))
}

func (v *View) panelStyle() s.Attr {
	t := v.theme
	return s.Of(s.Background(t.Panel.Color), s.TextColor(t.Ink.Color), s.Radius(20), s.Padding(4), s.Align(s.Center), s.BorderWidth(1), s.BorderColor(t.Ink.Alpha(.1)),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Color: t.Shadow.Alpha(.12)}))
}

func (v *View) iconButton(image icon, label string) ui.Element {
	return ui.Button("").Label(label).Tooltip(label).Style(v.buttonStyle(), s.Width(31), s.Height(28), s.Padding(0)).Children(func() {
		ui.Icon(image.SVG).Style(s.Width(17), s.Height(17))
	})
}

func (v *View) slider(image icon, name string, value *ui.Signal[float64], delta, lo, hi float64) {
	open := ui.NewSignal(false)
	b := v.iconButton(image, name).OnClick(func() { open.Set(!open.Peek()) })
	ui.Popover(b, open, func(panel ui.Element) {
		panel.Style(v.panelStyle(), s.Padding(6), s.Radius(8), s.Background(v.theme.Paper.Color))
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Button("−").Style(v.buttonStyle()).Disabled(func() bool { return value.Get() <= lo }).OnClick(func() { value.Set(max(lo, value.Peek()-delta)) })
			ui.StepSlider(value, lo, hi, delta).Label(name).Style(s.Width(58))
			ui.Button("+").Style(v.buttonStyle()).Disabled(func() bool { return value.Get() >= hi }).OnClick(func() { value.Set(min(hi, value.Peek()+delta)) })
			ui.Text(func() string { return fmt.Sprintf("%.0fpx", value.Get()) }).Style(s.FontSize(12))
		})
	}, ui.Placement{Align: s.Center, Offset: 10})
}

func (v *View) markIndex(direction int) int {
	marks := v.marks.Get()
	if len(marks) == 0 {
		return -1
	}
	id := v.active.Get()
	i := slices.IndexFunc(marks, func(m mark) bool { return m.record.ID == id })
	if i >= 0 || v.doc.pdf == nil {
		return max(0, i) + direction
	}
	page := v.doc.pdf.current.Get()
	i = slices.IndexFunc(marks, func(m mark) bool { return m.anchor.PageIndex >= page })
	if i < 0 {
		i = len(marks)
	}
	switch direction {
	case -1:
		return i - 1
	case 1:
		return i
	default:
		return min(i, len(marks)-1)
	}
}

func (v *View) navigate(i int) {
	m := v.marks.Peek()[i]
	v.active.Set(m.record.ID)
	v.reveal(m.anchor)
}

func (v *View) reveal(a Anchor) {
	if p := v.doc.pdf; p != nil {
		p.navigateTo(a)
		return
	}
	if v.book != nil {
		v.selection.Set(nil)
		v.book.cursor.Set(bookCursor{a.Start, -1})
		return
	}
	first, last := v.paper.bounds(a)
	if first.W == 0 && a.onTranslation() {
		v.scrollToSection(a.position(), 18)
		return
	}
	middle := (first.Y + last.Y + last.H) / 2
	viewportCenter := (v.paper.ctx.Size().Get().Height + 66) / 2
	v.scroll.ScrollTo(0, max(0, v.scroll.Y()+middle-viewportCenter), ui.Smooth)
}

func (v *View) emptyNotes() {
	t := v.theme
	window := ui.Current().Size()
	ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(func() float32 {
		if v.doc.pdf != nil {
			return (window.Get().Height - 138) / 2
		}
		return window.Get().Height / 2
	}),
		s.TranslatePercent(0, -50), s.Padding(18, 4), s.Gap(14), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(56), s.Height(56), s.Align(s.Center), s.Justify(s.Center), s.Radius(16),
			s.Background(t.Accent.Alpha(.16)), s.BorderWidth(1), s.BorderColor(t.Ink.Alpha(.04))).Children(func() {
			ui.Icon(v.resources.Icons.Highlight.SVG).Style(s.Width(28), s.Height(28), s.TextColor(t.AccentStrong.Color))
		})
		ui.Text(v.labels.EmptyTitle).Style(s.TextAlign(s.Center), s.FontSize(20), s.FontWeight(s.Semibold), s.LineHeight(1.25), s.MaxWidth(260), s.Balance(true))
		ui.Text(v.labels.EmptyDescription).Style(s.TextAlign(s.Center), s.FontSize(13), s.LineHeight(1.65), s.MaxWidth(270), s.Pretty(true), s.TextColor(t.Muted.Color))
		ui.Box().Role(ui.RoleImage).Label(v.labels.EmptyGesture).Style(s.MarginTop(8), s.Width(s.Fill), s.MaxWidth(260), s.Height(130)).Draw(func(p *ui.Painter, b ui.Rect) {
			card := func(y, h float32) {
				r := ui.Rect{X: b.X, Y: b.Y + y, W: b.W, H: h}
				p.Shadow(r, 8, 0, 8, 20, 0, t.Ink.Alpha(.06))
				p.Fill(r, t.Paper.Color, 8)
				p.Border(r, t.Ink.Alpha(.06), 1, 8)
			}
			line := func(x, y, w float32) { p.Fill(ui.Rect{X: b.X + x, Y: b.Y + y, W: w, H: 7}, t.Muted.Alpha(.12), 4) }
			width := b.W - 28
			card(0, 59)
			line(14+width*.16, 11, width*.68)
			line(14, 26, width)
			line(14, 41, width)
			p.Fill(ui.Rect{X: b.X + 14 + width*.36, Y: b.Y + 41, W: width * .44, H: 7}, t.AccentStrong.Color, 4)
			mid := b.X + b.W/2
			arrow := new(ui.Path).MoveTo(mid-6, b.Y+72).LineTo(mid, b.Y+78).LineTo(mid+6, b.Y+72)
			p.StrokePath(arrow, 2, t.Muted.Alpha(.48))
			card(86, 44)
			quote := ui.ShapeText("“", s.Of(s.Font(t.UI), s.FontSize(20), s.FontWeight(s.Semibold)), 0)
			p.Text(quote, b.X+16, b.Y+94, t.AccentStrong.Color)
			line(40, 97, width-26)
			line(40, 112, (width-26)*.72)
		})
	})
}

func (v *View) rail() {
	t := v.theme
	window := ui.Current().Size()
	limit := float32(360)
	if v.doc.pdf != nil {
		limit = 420
	}
	ui.Column().Style(s.Grow(1), s.MaxWidth(limit), s.MinWidth(220), s.Gap(32)).Children(func() {
		ui.Dynamic(func() {
			marks := v.marks.Get()
			if len(marks) == 0 {
				v.emptyNotes()
				return
			}
			p := v.paper
			if p.scope.Size().Get().Width == 0 {
				return
			}
			offset := paperPadding(window.Get().Width) - 6 - p.scope.Bounds().Y
			if v.doc.pdf != nil {
				v.scroll.Y()
				v.scroll.X()
				offset = -v.viewport.Bounds().Y - 6
			}
			if v.book != nil {
				offset = 44 - 6 - p.scope.Bounds().Y
			}
			positions := make([]float32, len(marks))
			firstIndex, lastIndex := len(marks), -1
			for i, m := range marks {
				first, _ := p.bounds(m.anchor)
				if first.W == 0 && m.anchor.onTranslation() {
					first.Y = v.articleTop(m.anchor.position())
				} else if first.W == 0 {
					continue
				}
				firstIndex = min(firstIndex, i)
				lastIndex = i
				positions[i] = first.Y + offset
			}
			if lastIndex < 0 {
				return
			}
			bottom := func() float32 { return 0 }
			for i := firstIndex; i <= lastIndex; {
				// A note and its gap take about 166 px. Keep adjacent notes
				// on numbered tabs rather than pushing them below their text.
				start := i
				for i <= lastIndex && i-start < 5 && positions[i] < positions[start]+166 {
					i++
				}
				end := i
				prev := bottom
				top := ui.NewMemo(func() float32 { return max(prev(), positions[start]) })
				card := ui.Column().Style(
					s.MarginTop(func() float32 { return top.Get() - prev() }), s.Padding(14, 14, 12, 14),
					s.Radius(12), s.Gap(8), s.Background(t.Panel.Color), s.BorderWidth(1),
					s.BorderColor(func() s.Color {
						if id := v.active.Get(); id != "" {
							for _, m := range marks[start:end] {
								if m.record.ID == id {
									return t.Primary.Alpha(.52)
								}
							}
						}
						return t.Ink.Alpha(.1)
					}),
					s.Shadow(s.BoxShadow{Y: 6, Blur: 16, Color: t.Shadow.Alpha(.09)}),
				)
				card.Children(func() {
					ui.Dynamic(func() {
						selected := v.markIndex(0)
						if selected < start || selected >= end {
							selected = start
						}
						stack := end-start > 1
						if stack {
							ui.Row().Style(s.Position(s.Absolute), s.Top(-20), s.Left(14), s.Gap(6)).Children(func() {
								for j := start; j < end; j++ {
									n := j
									ink := t.Muted.Color
									if n == selected {
										ink = t.Link.Color
									}
									ui.Button(strconv.Itoa(n+1)).Style(v.buttonStyle(), s.FontSize(12), s.Font(t.Serif),
										s.Width(32), s.Height(21), s.Padding(0), s.Radius(7, 7, 0, 0),
										s.TextColor(ink), s.Background(t.Panel.Color), s.BorderColor(t.Ink.Alpha(.1)), s.BorderWidth(1, 1, 0, 1),
									).OnClick(func() { v.active.Set(marks[n].record.ID) })
								}
							})
						}
						m := marks[selected]
						if m.anchor.onTranslation() && v.translated.Get() == nil {
							ui.Column().Style(s.Opacity(.5)).Children(func() { v.card(m, selected, stack) })
						} else {
							v.card(m, selected, stack)
						}
					})
				})
				size := card.Size()
				bottom = func() float32 { return top.Get() + size.Get().Height + 32 }
			}
		})
	})
}

func (l labels) timestamp(raw string) string {
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return raw
	}
	d := time.Since(t)
	const day = 24 * time.Hour
	for _, part := range []struct {
		unit  string
		every time.Duration
	}{
		{"year", 365 * day}, {"month", 30 * day}, {"week", 7 * day}, {"day", day}, {"hour", time.Hour}, {"minute", time.Minute},
	} {
		if d < part.every {
			continue
		}
		n := int(d / part.every)
		unit := part.unit
		if n > 1 && l.RelativeTime[unit+"_other"] != "" {
			unit += "_other"
		}
		return strings.ReplaceAll(l.RelativeTime[unit], "{{count}}", strconv.Itoa(n))
	}
	return l.RelativeTime["justNow"]
}

func (v *View) dismiss() {
	v.selection.Set(nil)
	v.viewport.Focus(ui.FocusOptions{PreventScroll: true})
}

func (v *View) copy(a Anchor) {
	v.paper.ctx.Clipboard().SetText(a.Exact)
	v.sound("action.copy_success")
	v.message.Set(v.words.T("readerUi.copiedSelection"))
	v.dismiss()
}

func parseShortcut(key string) (ui.KeyShortcut, error) {
	return ui.ParseKeyShortcut(strings.NewReplacer("Mod+", "CmdOrCtrl+", "Meta+", "Super+").Replace(key))
}

func (v *View) key(k ui.KeyEvent) bool {
	a := v.selection.Peek()
	if k.Key == ui.KeyEscape && v.toc.Peek() {
		v.toc.Set(false)
		return true
	}
	if v.composing.Peek() {
		return false
	}
	keys := v.opts.Settings.SelectionActionShortcuts
	shortcut := ui.KeyShortcut{Mods: k.Mods, Key: k.Key}
	if v.ask.Peek() && k.Key == ui.KeyEscape {
		v.ask.Set(false)
		v.dismiss()
		return true
	}
	if a == nil {
		if chat, err := parseShortcut(keys.ReaderChat); err == nil && shortcut == chat && !v.ask.Peek() {
			v.ask.Set(true)
			return true
		}
		return false
	}
	if ask, err := parseShortcut(keys.Ask); err == nil && shortcut == ask {
		v.askAbout(a)
		return true
	}
	if k.Key == ui.KeyEscape {
		v.dismiss()
		return true
	}
	if copyKey, err := parseShortcut(keys.Copy); err == nil && shortcut == copyKey {
		v.copy(*a)
		return true
	}
	if annotate, err := parseShortcut(keys.Annotate); err == nil && shortcut == annotate {
		v.composing.Set(true)
		return true
	}
	return false
}

func (v *View) selectionHandle(start bool, adjusting *ui.Signal[bool]) {
	t := v.theme
	label := v.labels.AdjustEnd
	if start {
		label = v.labels.AdjustStart
	}
	box := ui.NewMemo(func() ui.Rect {
		a := v.selection.Get()
		if a == nil {
			return ui.Rect{}
		}
		v.scroll.Y()
		v.scroll.X()
		first, last := v.paper.bounds(*a)
		x, y, height := last.X+last.W, last.Y, last.H
		if start {
			x, y, height = first.X, first.Y, first.H
		}
		return ui.Rect{X: x - 14, Y: y - 9, W: 28, H: height + 18}
	})
	var fixed int
	ui.Box().KeepFocus().Role(ui.RoleButton).Label(label).Hidden(func() bool { return box.Get().Y < 54 }).Style(
		s.Position(s.Absolute), s.Cursor(s.CursorResizeEW),
		s.Left(func() float32 { return box.Get().X }), s.Top(func() float32 { return box.Get().Y }),
		s.Width(28), s.Height(func() float32 { return box.Get().H }),
	).Draw(func(p *ui.Painter, b ui.Rect) {
		p.Fill(ui.Rect{X: b.X + 13, Y: b.Y + 12, W: 2, H: b.H - 24}, t.Primary.Color, 1)
		dot := ui.Rect{X: b.X + 8, Y: b.Y + 4, W: 12, H: 12}
		p.Shadow(dot, 6, 0, 1, 4, 0, t.Shadow.Alpha(.24))
		p.Fill(dot, t.Primary.Color, 6)
		p.Border(dot, t.Paper.Color, 2, 6)
	}).OnPointer(func(e ui.PointerEvent) {
		if e.Button != 0 {
			return
		}
		switch e.Kind {
		case ui.PointerPress:
			a := v.selection.Peek()
			fixed = a.Start
			if start {
				fixed = a.End
			}
			adjusting.Set(true)
		case ui.PointerMove:
			var next Anchor
			var ok bool
			if p := v.doc.pdf; p != nil {
				a := v.selection.Peek()
				if a == nil || a.PDFAnchor == nil {
					return
				}
				offset := p.offsetAt(a.PageIndex, e.Window, true)
				if offset < 0 {
					return
				}
				next, ok = p.anchor(a.PageIndex, min(fixed, offset), max(fixed, offset))
			} else if a := v.selection.Peek(); a != nil {
				next, ok = v.paper.adjust(*a, fixed, e.Window)
			}
			if ok {
				v.selection.Set(&next)
			}
		case ui.PointerRelease, ui.PointerCancel:
			adjusting.Set(false)
		}
	})
}

func (v *View) actions() {
	ctx := ui.Current()
	window := ctx.Size()
	btn := v.buttonStyle()
	l := v.labels
	adjusting := ui.NewSignal(false)
	ui.Show(func() bool { return v.selection.Get() != nil && !v.composing.Get() }, func() {
		v.selectionHandle(true, adjusting)
		v.selectionHandle(false, adjusting)
	})
	ui.Dynamic(func() {
		a := v.selection.Get()
		if a == nil || v.composing.Get() || adjusting.Get() {
			return
		}
		_, last := v.paper.bounds(*a)
		fromTop := last.Y + last.H - 9 + v.scroll.Y()
		if fromTop-v.scroll.Y() < 70 || fromTop-v.scroll.Y() > window.Get().Height {
			return
		}
		bar := ui.Row().KeepFocus()
		bar.Style(v.panelStyle(), s.Position(s.Absolute),
			s.Left(func() float32 { return max(8, min(window.Get().Width-bar.Size().Get().Width-8, last.X+last.W+2)) }),
			s.Top(func() float32 {
				y := fromTop - v.scroll.Y()
				if y > window.Get().Height-48 {
					return y - last.H - 44
				}
				return y
			}),
		).Children(func() {
			action := func(image icon, label, key string, perform func()) {
				ui.Button("").Label(label).Style(btn, s.TextColor(v.theme.Ink.Color), s.Height(32), s.PaddingX(15), s.FontSize(13)).OnClick(perform).Children(func() {
					ui.Icon(image.SVG).Style(s.Width(15), s.Height(15))
					ui.Text(label)
					if key != "" {
						ui.Text(key).Style(s.FontSize(10), s.BorderWidth(1), s.BorderColor(v.theme.Edge.Color), s.Padding(2, 5))
					}
				})
			}
			icons, keys := v.resources.Icons, v.opts.Settings.SelectionActionShortcuts
			action(icons.Copy, l.Copy, keys.Copy, func() { v.copy(*a) })
			action(icons.Highlight, l.Highlight, "", func() { v.save(*a, "") })
			action(icons.Thought, l.Thought, keys.Annotate, func() { v.composing.Set(true) })
			action(v.resources.Symbols["ask"], v.words.T("readerUi.askSelection"), keys.Ask, func() { v.askAbout(a) })
			action(icons.Search, v.words.T("readerUi.findRelated"), "", func() { v.dismiss(); v.related.Set(a.Exact) })
		})
	})
	ui.DialogBase(v.composing, func(_, panel ui.Element) {
		a := v.selection.Peek()
		if a == nil {
			return
		}
		last := ui.Untrack(func() ui.Rect { _, last := v.paper.bounds(*a); return last })
		t := v.theme
		panel.Style(v.panelStyle(), s.Position(s.Absolute), s.Width(520), s.MaxWidth(s.Percent(96)),
			s.Left(func() float32 { return max(8, min(window.Get().Width-panel.Size().Get().Width-8, last.X+last.W+2)) }),
			s.Top(func() float32 {
				h := panel.Size().Get().Height
				if last.Y+last.H+h > window.Get().Height-8 {
					return max(8, last.Y-h)
				}
				return last.Y + last.H
			}),
			s.Radius(8), s.Padding(0), s.Align(s.Stretch), s.Font(t.UI), s.FontSize(14))
		ui.Text(l.Thought).Style(s.Padding(12, 14), s.FontWeight(s.Semibold), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.Edge.Color))
		draft := ui.NewSignal("")
		post := func() { v.save(*a, draft.Peek()) }
		field := v.messageField(draft, l.Placeholder, post)
		field.Label(l.Thought).Style(s.Padding(14), s.MinHeight(100))
		field.Focus()
		ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(8), s.Padding(12, 14), s.FontSize(12)).Children(func() {
			v.mentionButton(field)
			ui.Spacer()
			ui.Show(v.saveFailed, func() { ui.Text(l.SaveFailed).Style(s.TextColor(t.Primary.Color)) })
			ui.Button(l.Cancel).Style(btn, s.Height(32), s.Background(t.Ink.Alpha(.07)), s.TextColor(t.Ink.Color)).OnClick(func() { v.composing.Set(false) })
			ui.Button(func() string {
				if strings.TrimSpace(draft.Get()) == "" {
					return l.Highlight
				}
				return l.Post
			}).Style(btn, s.Height(32), s.Background(t.Primary.Color), s.TextColor(t.Panel.Color), s.Hover(s.Background(t.Link.Color), s.TextColor(t.Panel.Color))).OnClick(post)
		})
	})
	// Closing the modal restores focus to the formerly selected text.
	ui.Watch(v.composing.Get, func(open, wasOpen bool) {
		if wasOpen && !open {
			v.dismiss()
			v.saveFailed.Set(false)
		}
	})
}

func (v *View) search(open *ui.Signal[bool], query *ui.Signal[string], current *ui.Signal[int], found *ui.Memo[[]Anchor]) *ui.TextInputElement {
	icons, l := v.resources.Icons, v.labels
	closeSearch := func() { open.Set(false); v.dismiss() }
	step := func(delta int) {
		if n := len(found.Get()); n > 0 {
			current.Set((current.Peek() + delta + n) % n)
		}
	}
	ui.Icon(icons.Search.SVG).Style(s.MarginX(7), s.Width(16), s.Height(16), s.TextColor(v.theme.Muted.Color))
	field := ui.TextInputBase(query).Placeholder(l.Search)
	field.Label(l.Search).Style(s.Width(230), s.Height(28), s.FontSize(14), s.CaretColor(v.theme.Ink.Color))
	field.OnTextKey(func(k ui.TextKey) bool {
		if field.Composing() {
			return false
		}
		switch k.Key {
		case ui.KeyEscape:
			closeSearch()
		case ui.KeyEnter:
			if k.Mods&ui.Shift != 0 {
				step(-1)
			} else {
				step(1)
			}
		default:
			return false
		}
		return true
	})
	field.Focus()
	field.SetTextSelection(0, len([]rune(query.Peek())))
	ui.Text(func() string {
		if query.Get() == "" {
			return ""
		}
		count := len(found.Get())
		return fmt.Sprintf("%d/%d", min(current.Get()+1, count), count)
	}).Style(s.FontSize(12), s.TextColor(v.theme.Muted.Color), s.MinWidth(38))
	disabled := func() bool { return len(found.Get()) == 0 }
	v.iconButton(icons.Previous, l.PreviousMatch).KeepFocus().Disabled(disabled).OnClick(func() { step(-1) })
	v.iconButton(icons.Next, l.NextMatch).KeepFocus().Disabled(disabled).OnClick(func() { step(1) })
	v.iconButton(icons.Close, l.CloseSearch).OnClick(closeSearch)
	return field
}
