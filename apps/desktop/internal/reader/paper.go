package reader

import (
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"strings"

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
		if json.Unmarshal(rec.Anchor, &a) != nil {
			return nil, ErrUnsupported
		}
		if a.onTranslation() {
			if d.article == nil || a.Start < 0 || a.End <= a.Start {
				return nil, ErrUnsupported
			}
			i := slices.IndexFunc(d.article.translations, func(b translationBlock) bool { return b.ID == a.SegmentID })
			if i < 0 {
				return nil, ErrUnsupported
			}
			a.translationAt = d.article.translations[i].End - 1
		} else if !d.validAnchor(a) {
			return nil, ErrUnsupported
		}
		marks = append(marks, mark{rec, a})
	}
	slices.SortStableFunc(marks, func(a, b mark) int { return compareAnchors(a.anchor, b.anchor) })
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
}

// Translated quotes use offsets within a single segment. Keep the source
// position for navigation without including translation text in that source.
func (p paragraph) endOffset() int {
	if p.block.translation != nil {
		return p.block.start
	}
	return p.offsets[len(p.offsets)-1]
}

func (p paragraph) translatedAnchor(start, end int) (Anchor, bool) {
	b := p.block
	if b.article == nil || b.article.local == nil {
		return Anchor{}, false
	}
	a, ok := b.article.local.anchor(start, end)
	a.SegmentID, a.translationAt = b.translation.SourceBlockID, b.start-1
	return a, ok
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
	start, end := p.doc.paragraphs[f].offsets[first.Start], p.doc.paragraphs[l].offsets[last.End]
	if f == l && p.doc.paragraphs[f].block.translation != nil {
		return p.doc.paragraphs[f].translatedAnchor(start, end)
	}
	for _, para := range p.doc.paragraphs[f : l+1] {
		if para.block.translation != nil {
			return Anchor{}, false
		}
	}
	return p.doc.anchor(start, end)
}

func (p *paper) layout(para *paragraph, width float32) *ui.TextLayout {
	if para.wrapped {
		width = 0
	}
	if len(para.block.runs) > 0 {
		return p.ctx.ShapeRichText(para.spans(), para.block.font, width)
	}
	return p.ctx.ShapeText(para.text, para.block.font, width)
}

func (p *paper) boxes(anchor Anchor, visit func(ui.Rect)) {
	if p.doc.pdf != nil {
		p.doc.pdf.boxes(anchor, visit)
		return
	}
	i := sort.Search(len(p.doc.paragraphs), func(i int) bool {
		return p.doc.paragraphs[i].endOffset() > anchor.position()
	})
	for ; i < len(p.doc.paragraphs); i++ {
		para := &p.doc.paragraphs[i]
		if anchor.onTranslation() {
			if para.endOffset() > anchor.translationAt+1 {
				break
			}
			if seg := para.block.translation; seg == nil || seg.SourceBlockID != anchor.SegmentID {
				continue
			}
			if local := para.block.article.local; local == nil || !local.validAnchor(anchor) {
				return
			}
		} else if para.block.translation != nil {
			continue
		} else if para.offsets[0] >= anchor.End {
			break
		}
		start, end := para.span(anchor)
		if start >= end {
			continue
		}
		box := p.elements[i].Bounds()
		layout := p.layout(para, box.W)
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

func (p *paper) adjust(a Anchor, fixed int, point ui.Point) (Anchor, bool) {
	i := sort.Search(len(p.elements)-1, func(i int) bool {
		b := p.elements[i].Bounds()
		return point.Y < (b.Y+b.H+p.elements[i+1].Bounds().Y)/2
	})
	b := p.elements[i].Bounds()
	para := &p.doc.paragraphs[i]
	offset := para.offsets[0]
	if len(para.offsets) > 1 {
		pos := p.layout(para, b.W).PositionAt(point.X-b.X, point.Y-b.Y)
		offset = para.offsets[pos.Index]
	}
	if a.onTranslation() {
		if seg := para.block.translation; seg == nil || seg.SourceBlockID != a.SegmentID {
			return Anchor{}, false
		}
		return para.translatedAnchor(min(fixed, offset), max(fixed, offset))
	}
	if para.block.translation != nil {
		return Anchor{}, false
	}
	offset = max(0, min(len(p.doc.source), offset))
	return p.doc.anchor(min(fixed, offset), max(fixed, offset))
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

func (v *View) body(doc *Document, found *ui.Memo[[]Anchor], current *ui.Signal[int]) {
	p := &paper{ctx: ui.Current(), doc: doc, byID: map[uint64]int{}}
	v.paper = p
	p.scope = ui.Column().Selectable().Style(
		s.Width(s.Fill), s.TextColor(func() s.Color { return v.paperTone.Get().Ink.Color }),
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
		if anchor, ok := p.selection(parts); ok {
			return transfer.TextData(anchor.Exact)
		}
		var text []string
		for _, part := range parts {
			text = append(text, string([]rune(part.Text)[part.Start:part.End]))
		}
		return transfer.TextData(strings.Join(text, "\n"))
	})
	p.scope.Children(func() {
		for i := range p.doc.paragraphs {
			para := &p.doc.paragraphs[i]
			b := para.block
			var el ui.Element
			if b.picture != nil {
				el = b.picture.element(b)
				p.elements = append(p.elements, el)
				continue
			}
			render := func() ui.Element {
				if len(b.runs) > 0 {
					return ui.Spans(para.spans)
				}
				return ui.Text(para.text)
			}
			if b.article != nil {
				el = v.articleElement(b, para, render)
			} else {
				el = render().Style(b.font, s.NoShrink(true), s.NoWrap(true), s.MarginTop(b.margin), s.MarginX(b.indent), s.Height(b.height*float32(strings.Count(para.text, "\n")+1)))
			}
			if b.translation != nil {
				v.styleTranslation(el, b.translation)
			}
			if b.muted {
				el.Style(s.TextColor(v.theme.Muted.Color))
			}
			if len(b.runs) > 0 {
				el.OnPointer(func(e ui.PointerEvent) {
					if e.Kind != ui.PointerRelease || e.Button != 0 || len(p.scope.SelectedTexts()) > 0 {
						return
					}
					for _, run := range b.runs {
						if run.Href == "" {
							continue
						}
						start, end := para.span(Anchor{Start: b.start + run.Start, End: b.start + run.End})
						for _, r := range p.layout(para, 0).Selection(start, end) {
							if ui.Rect(r).Contains(ui.Point{X: e.X, Y: e.Y}) {
								v.followLink(run.Href)
								return
							}
						}
					}
				})
			}
			p.byID[el.ID()] = i
			p.elements = append(p.elements, el)
		}
	})
	p.scope.OnPointer(func(e ui.PointerEvent) {
		if e.Kind != ui.PointerRelease || e.Button != 0 || len(p.scope.SelectedTexts()) != 0 {
			return
		}
		v.hitMark(e.Window)
	})
	v.paintMarks(found, current)
	type selected struct {
		anchor  *Anchor
		warning string
	}
	ui.Watch(func() selected {
		if p.scope.Selecting() {
			return selected{}
		}
		parts := p.scope.SelectedTexts()
		if len(parts) == 0 {
			return selected{}
		}
		if tr := v.translation; tr != nil && p.doc.article != nil && tr.visible.Peek() && tr.busy.Peek() {
			return selected{warning: tr.label("translationSelectionDisabledToast")}
		}
		if a, ok := p.selection(parts); ok {
			return selected{anchor: &a}
		}
		if len(parts) > 1 && p.doc.article != nil && len(v.translated.Peek()) > 0 {
			return selected{warning: v.words.T("source.mixedSelectionToast")}
		}
		return selected{}
	}, func(next, _ selected) {
		if v.composing.Peek() {
			return
		}
		v.selection.Set(next.anchor)
		if next.warning != "" {
			v.dismiss()
			v.message.Set(next.warning)
		}
	})
}

func (v *View) hitMark(point ui.Point) {
	p := v.paper
	for i, m := range v.marks.Peek() {
		hit := false
		var last ui.Rect
		p.boxes(m.anchor, func(r ui.Rect) {
			hit = hit || r.Contains(point)
			last = r
		})
		badge, _ := v.badge(last, i)
		if hit || last.W > 0 && badge.Contains(point) {
			v.active.Set(m.record.ID)
			if pdf := v.doc.pdf; pdf != nil && pdf.layout.Peek().railWidth == 0 {
				v.openDiscussion(m.record.ID)
			}
			return
		}
	}
	v.active.Set("")
}

func (v *View) paintMarks(found *ui.Memo[[]Anchor], current *ui.Signal[int]) {
	p := v.paper
	drawSelection := func(painter *ui.Painter, _ ui.Rect) {
		for i, a := range found.Peek() {
			alpha := float32(.35)
			if current.Peek() == i {
				alpha = .8
			}
			p.boxes(a, func(b ui.Rect) { painter.Fill(b, v.resources.Line.Alpha(alpha), 3) })
		}
		// The selection can outlive native focus and move when a handle is dragged.
		if a := v.selection.Peek(); a != nil {
			p.boxes(*a, func(b ui.Rect) {
				b.Y += 3
				b.H -= 6
				painter.Fill(b, v.theme.Selection.Color, 3)
			})
		}
	}
	if v.doc.pdf == nil {
		p.scope.Draw(drawSelection)
	}
	p.scope.DrawOver(func(painter *ui.Painter, b ui.Rect) {
		if v.doc.pdf != nil {
			drawSelection(painter, b)
		}
		for i, m := range v.marks.Peek() {
			hex := m.record.Color
			if d := m.record.Distillation; d != nil && d.Status == "published" {
				hex = v.distillationColor.Peek()
			}
			color, err := s.ParseHex(hex)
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
		v.distillationColor.Get()
		v.active.Get()
		v.selection.Get()
		found.Get()
		current.Get()
		p.scope.Repaint()
	})
}
