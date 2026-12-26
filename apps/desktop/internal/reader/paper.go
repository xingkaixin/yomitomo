package reader

import (
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type mark struct {
	record store.AnnotationRecord
	anchor Anchor
}

func (d *Document) marks(records []store.AnnotationRecord) ([]mark, error) {
	var marks []mark
	for _, rec := range records {
		var a Anchor
		if json.Unmarshal(rec.Anchor, &a) != nil || a.Start < 0 || a.End <= a.Start || a.End > len(d.source) || d.slice(a.Start, a.End) != a.Exact {
			return nil, ErrUnsupported
		}
		marks = append(marks, mark{rec, a})
	}
	slices.SortStableFunc(marks, func(a, b mark) int { return a.anchor.Start - b.anchor.Start })
	return marks, nil
}

// A paragraph may contain <br>, which gives two native boundaries for
// one stored offset. A new selection starts after the break and ends before it.
func (p paragraph) span(a Anchor) (int, int) {
	start := sort.Search(len(p.offsets), func(i int) bool { return p.offsets[i] > a.Start }) - 1
	end := sort.SearchInts(p.offsets, a.End)
	return max(start, 0), min(end, len(p.offsets)-1)
}

type paper struct {
	ctx      *ui.Context
	doc      *Document
	elements []ui.Element
	byID     map[uint64]int
	scope    ui.Element
	font     s.Attr
}

func (p *paper) selection(parts []ui.SelectedText) (Anchor, bool) {
	if len(parts) == 0 {
		return Anchor{}, false
	}
	first, last := parts[0], parts[len(parts)-1]
	f, ok := p.byID[first.Element.ID()]
	if !ok {
		return Anchor{}, false
	}
	l, ok := p.byID[last.Element.ID()]
	if !ok {
		return Anchor{}, false
	}
	return p.doc.anchor(p.doc.paragraphs[f].offsets[first.Start], p.doc.paragraphs[l].offsets[last.End])
}

func cjk(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana)
}

func (p *paper) layout(text string, width float32) *ui.TextLayout {
	if strings.ContainsFunc(text, cjk) {
		return p.ctx.ShapeText(text, p.font, width)
	}
	return ui.ShapeRichTextWith([]ui.Span{{Text: text}}, p.font, ui.TextShape{Width: width, Pretty: true})
}

// MyGo counts whitespace-separated words for pretty wrapping. For CJK
// carry one more character instead of pulling back a whole run of text.
func (p *paper) paragraphWidth(text string) s.Length {
	width := p.scope.Size().Get().Width
	if width == 0 {
		return s.Fill
	}
	layout := p.ctx.ShapeText(text, p.font, width)
	lines := layout.Lines
	for i := 1; i < len(lines); i++ {
		prev, last := lines[i-1], lines[i]
		if i+1 < len(lines) && lines[i+1].Start == last.End {
			continue
		}
		tail := layout.Runes[last.Start:last.End]
		if prev.End != last.Start || len(tail) == 0 || len(tail) > 2 || !cjk(tail[0]) || len(tail) == 2 && !unicode.IsPunct(tail[1]) {
			continue
		}
		narrow := prev.Width - 1
		for j, line := range lines {
			if j != i-1 && line.Width > narrow {
				return s.Fill
			}
		}
		return s.Px(narrow)
	}
	return s.Fill
}

func (p *paper) boxes(anchor Anchor, visit func(ui.Rect)) {
	i := sort.Search(len(p.doc.paragraphs), func(i int) bool {
		offsets := p.doc.paragraphs[i].offsets
		return offsets[len(offsets)-1] > anchor.Start
	})
	for ; i < len(p.doc.paragraphs); i++ {
		para := p.doc.paragraphs[i]
		if para.offsets[0] >= anchor.End {
			break
		}
		start, end := para.span(anchor)
		if start >= end {
			continue
		}
		box := p.elements[i].Bounds()
		layout := p.layout(para.text, box.W)
		for _, part := range layout.Selection(start, end) {
			if part.W > 0 {
				visit(ui.Rect{X: box.X + part.X, Y: box.Y + part.Y, W: part.W, H: part.H})
			}
		}
	}
}

func (p *paper) bounds(anchor Anchor) (first, last ui.Rect) {
	p.boxes(anchor, func(r ui.Rect) {
		if first.W == 0 {
			first = r
		}
		last = r
	})
	return first, last
}

func (p *paper) offsetAt(point ui.Point) int {
	i := sort.Search(len(p.elements)-1, func(i int) bool {
		b := p.elements[i].Bounds()
		return point.Y < (b.Y+b.H+p.elements[i+1].Bounds().Y)/2
	})
	b := p.elements[i].Bounds()
	para := &p.doc.paragraphs[i]
	pos := p.layout(para.text, b.W).PositionAt(point.X-b.X, point.Y-b.Y)
	return para.offsets[pos.Index]
}

func (v *View) badge(last ui.Rect, index int) (ui.Rect, *ui.TextLayout) {
	label := v.paper.ctx.ShapeText(strconv.Itoa(index+1), s.Of(s.Font(v.theme.UI), s.FontSize(11), s.FontWeight(s.Semibold)), 0)
	return ui.Rect{X: last.X + last.W + 2, Y: last.Y - 8, W: max(16, label.Width+8), H: 16}, label
}

// Use the same repeating 120 × 8 curve as reader-ui's handDrawnLineMask.
func drawUnderline(p *ui.Painter, b ui.Rect, color s.Color, active bool) {
	scale := float32(.75)
	if active {
		scale = 1
	} else {
		color = color.Alpha(.62)
	}
	y := b.Y + b.H - 2
	var line ui.Path
	line.MoveTo(b.X, y+.4*scale)
	for x := b.X; x < b.X+b.W; x += 120 {
		line.CubeTo(x+10, y-.4*scale, x+22, y-.6*scale, x+34, y+.1*scale)
		line.CubeTo(x+46, y+.8*scale, x+58, y+1.3*scale, x+72, y+.6*scale)
		line.CubeTo(x+86, y-.1*scale, x+100, y-.7*scale, x+120, y+.4*scale)
	}
	p.Clip(ui.Rect{X: b.X, Y: y - 4, W: b.W, H: 8}, 0, func() { p.StrokePath(&line, 3.4*scale, color) })
}

func (v *View) body(find *ui.TextHighlight) {
	p := &paper{ctx: ui.Current(), doc: v.doc, byID: map[uint64]int{}}
	v.paper = p
	size := float32(v.fontSize.Get())
	p.font = s.Of(s.Font(v.theme.Serif), s.FontSize(size), s.LineHeight(layoutUnit(size*v.resources.LineHeight)/size))
	p.scope = ui.Column().Selectable().HighlightText(find).Style(
		s.Gap(layoutUnit(size*1.05)), s.Width(s.Fill), s.TextColor(func() s.Color { return v.paperTone.Get().Ink.Color }),
		s.SelectionColor(func() s.Color {
			if v.selection.Get() != nil {
				return s.Transparent
			}
			return v.theme.Selection.Color
		}),
	).CopyData(func(parts []ui.SelectedText) transfer.Data {
		if a := v.selection.Peek(); a != nil {
			return transfer.TextData(a.Exact)
		}
		anchor, _ := p.selection(parts)
		return transfer.TextData(anchor.Exact)
	})
	p.scope.Children(func() {
		for i, para := range p.doc.paragraphs {
			el := ui.Text(para.text).Style(p.font, s.Width(s.Fill))
			if strings.ContainsFunc(para.text, cjk) {
				el.Style(s.Width(func() s.Length { return p.paragraphWidth(para.text) }))
			} else {
				el.Style(s.Pretty(true))
			}
			p.byID[el.ID()] = i
			p.elements = append(p.elements, el)
		}
	})
	p.scope.OnPointer(func(e ui.PointerEvent) {
		if e.Kind != ui.PointerRelease || e.Button != 0 || len(p.scope.SelectedTexts()) != 0 {
			return
		}
		for i, m := range v.marks.Peek() {
			hit := false
			var last ui.Rect
			p.boxes(m.anchor, func(r ui.Rect) {
				hit = hit || r.Contains(e.Window)
				last = r
			})
			badge, _ := v.badge(last, i)
			if hit || last.W > 0 && badge.Contains(e.Window) {
				v.active.Set(m.record.ID)
				return
			}
		}
		v.active.Set("")
	})
	p.scope.Draw(func(painter *ui.Painter, _ ui.Rect) {
		// The selection can outlive native focus and move when a handle is dragged.
		if a := v.selection.Peek(); a != nil {
			p.boxes(*a, func(b ui.Rect) {
				b.Y += 3
				b.H -= 6
				painter.Fill(b, v.theme.Selection.Color, 3)
			})
		}
	})
	p.scope.DrawOver(func(painter *ui.Painter, _ ui.Rect) {
		for i, m := range v.marks.Peek() {
			color, err := s.ParseHex(m.record.Color)
			if err != nil {
				color = v.resources.Line.Color
			}
			var last ui.Rect
			p.boxes(m.anchor, func(b ui.Rect) {
				drawUnderline(painter, b, color, v.active.Peek() == m.record.ID)
				last = b
			})
			if last.W == 0 {
				continue
			}
			badge, label := v.badge(last, i)
			painter.Fill(badge, v.theme.Paper.Color, 8)
			painter.Border(badge, v.theme.Link.Alpha(.6), 1, 8)
			painter.Text(label, badge.X+(badge.W-label.Width)/2, badge.Y+(badge.H-label.Height)/2, v.theme.Link.Color)
		}
	})
	ui.Effect(func() {
		v.marks.Get()
		v.active.Get()
		v.selection.Get()
		p.scope.Repaint()
	})
	ui.Watch(func() *Anchor {
		if p.scope.Selecting() {
			return nil
		}
		a, ok := p.selection(p.scope.SelectedTexts())
		if !ok {
			return nil
		}
		return &a
	}, func(a, _ *Anchor) {
		if !v.composing.Peek() {
			v.selection.Set(a)
		}
	})
}
