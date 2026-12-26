package reader

import (
	"fmt"
	"slices"
	"sort"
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

func (v *View) pageSlider(name string, value *ui.Signal[float64], lo, hi, step float64) ui.Element {
	t := v.theme
	bar := ui.SliderBase(value, lo, hi, ui.SliderOptions{Step: step}).Label(name).Style(s.Height(24), s.PaddingX(7), s.Cursor(s.CursorPointer))
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		f := float32(0)
		if hi > lo {
			f = float32((value.Peek() - lo) / (hi - lo))
		}
		x, y := r.X+7+(r.W-14)*f, r.Y+r.H/2
		p.Fill(ui.Rect{X: r.X, Y: y - 2.5, W: r.W, H: 5}, t.Foreground.Alpha(.08), 2.5)
		if f > 0 {
			p.Fill(ui.Rect{X: r.X, Y: y - 2.5, W: r.W * f, H: 5}, t.Foreground.Color, 2.5)
		}
		knob := ui.Rect{X: x - 7, Y: y - 7, W: 14, H: 14}
		p.Shadow(knob, 7, 0, 2, 8, 0, t.Shadow.Alpha(.24))
		p.Fill(knob, t.Foreground.Color, 7)
		p.Border(knob, t.Panel.Color, 2, 7)
	})
	ui.Effect(func() { value.Get(); bar.Repaint() })
	return bar
}

func (v *View) toolbarPanel() s.Attr {
	t := v.theme
	return s.Of(v.panelStyle(), s.BorderColor(t.Stroke.Color), s.Background(t.Paper.Alpha(.92)), s.Radius(8), s.Shadow(s.BoxShadow{}), s.Font(t.UI))
}

func (v *View) slider(image icon, size float32, name string, value *ui.Signal[float64], delta, lo, hi float64) {
	open := ui.NewSignal(false)
	b := v.popoverButton(image, size, name, open)
	ui.Popover(b, open, func(panel ui.Element) {
		panel.Style(v.toolbarPanel(), s.Width(190), s.Padding(9))
		v.sliderRow(name, value, lo, hi, delta, func() string { return fmt.Sprintf("%.0fpx", value.Get()) })
	}, ui.Placement{Align: s.Center, Offset: 8})
}

func (v *View) sliderRow(name string, value *ui.Signal[float64], lo, hi, delta float64, label func() string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Width(s.Fill)).Children(func() {
		btn := s.Of(v.buttonStyle(), s.Width(24), s.Height(24), s.Padding(0), s.Radius(6), s.TextColor(v.theme.Foreground.Color))
		ui.Button("−").Style(btn).Disabled(func() bool { return value.Get() <= lo }).OnClick(func() { value.Set(max(lo, value.Peek()-delta)) })
		bar := ui.SliderBase(value, lo, hi, ui.SliderOptions{Step: delta}).Label(name).Style(s.Grow(1), s.MinWidth(0), s.Height(24), s.PaddingX(7.5), s.Cursor(s.CursorPointer))
		bar.Draw(func(p *ui.Painter, r ui.Rect) {
			f := float32((value.Peek() - lo) / (hi - lo))
			x, y := r.X+7.5+(r.W-15)*f, r.Y+r.H/2
			track := ui.Rect{X: r.X, Y: y - 2, W: r.W, H: 4}
			// Electron's floating controls use Chromium's default range accent.
			blue := s.Hex("#0075ff")
			p.Fill(track, v.theme.Foreground.Alpha(.05), 2)
			p.Border(track, v.theme.Foreground.Alpha(.28), 1, 2)
			track.W = x - r.X
			p.Fill(track, blue, 2)
			knob := ui.Rect{X: x - 7.5, Y: y - 7.5, W: 15, H: 15}
			p.Shadow(knob, 7.5, 0, 2, 7, 0, v.theme.Shadow.Alpha(.16))
			p.Fill(knob, blue, 7.5)
		})
		ui.Effect(func() { value.Get(); bar.Repaint() })
		ui.Button("+").Style(btn).Disabled(func() bool { return value.Get() >= hi }).OnClick(func() { value.Set(min(hi, value.Peek()+delta)) })
		ui.Text(label).Style(s.FontSize(12), s.MinWidth(43.2), s.TextAlign(s.End), s.FontWeight(s.Semibold))
	})
}

// Between highlights, Next visits the first one ahead. When it is
// already visible or selected, Next advances past it instead.
type markCursor struct {
	index  int
	onMark bool
}

func (v *View) nearestMark(notes []railNote) markCursor {
	marks := v.marks.Get()
	if id := v.active.Get(); id != "" {
		i := slices.IndexFunc(marks, func(m mark) bool { return m.record.ID == id })
		if i >= 0 && (v.book == nil || slices.ContainsFunc(notes, func(n railNote) bool { return n.index == i })) {
			return markCursor{i, true}
		}
	}
	if p := v.doc.pdf; p != nil {
		page := p.current.Get()
		return markCursor{index: sort.Search(len(marks), func(i int) bool { return marks[i].anchor.PageIndex >= page })}
	}
	if v.book != nil {
		if len(notes) > 0 {
			return markCursor{notes[0].index, true}
		}
		blocks := v.book.page().blocks
		end := blocks[len(blocks)-1].endOffset()
		return markCursor{index: sort.Search(len(marks), func(i int) bool { return marks[i].anchor.position() >= end })}
	}
	if len(notes) == 0 {
		return markCursor{}
	}
	v.scroll.Y()
	top := v.viewport.Bounds().Y + v.articleRailOffset()
	bottom := top + v.viewport.Size().Get().Height
	for _, note := range notes {
		if note.top > bottom {
			return markCursor{index: note.index}
		}
		if note.bottom >= top && note.box.W > 0 {
			return markCursor{note.index, true}
		}
	}
	return markCursor{index: len(marks)}
}

func (v *View) markIndex(direction int) int {
	pos := v.markCursor.Get()
	if direction == 0 {
		return min(pos.index, len(v.marks.Get())-1)
	}
	if direction > 0 && !pos.onMark {
		return pos.index
	}
	return pos.index + direction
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
