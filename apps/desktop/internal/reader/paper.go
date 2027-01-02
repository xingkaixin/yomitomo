package reader

import (
	"encoding/json"
	"math"
	"slices"
	"sort"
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
	cells     []tableHit
	clickEdge func(ui.Point)
	split     int
	ctx       *ui.Context
	doc       *Document
	elements  []ui.Element
	byID      map[uint64]int
	scope     ui.Element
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
	if len(para.block.runs) > 0 || para.block.emojiSpacing != 0 {
		return p.ctx.ShapeRichText(para.spans(), para.block.font, width)
	}
	return p.ctx.ShapeText(para.text, para.block.font, width)
}

func (p *paper) boxes(anchor Anchor, visit func(ui.Rect)) {
	p.boxesInRange(anchor, float32(math.Inf(-1)), float32(math.Inf(1)), visit)
}

// boxesInRange visits highlight rectangles whose paragraph intersects [minY, maxY]
// and reports whether the anchor's final non-empty paragraph was visited (so
// footnote badges are never misplaced onto an intermediate paragraph).
func (p *paper) boxesInRange(anchor Anchor, minY, maxY float32, visit func(ui.Rect)) bool {
	if p.doc.pdf != nil {
		visited := false
		p.doc.pdf.boxes(anchor, func(r ui.Rect) {
			visited = true
			visit(r)
		})
		return visited
	}
	i := sort.Search(len(p.doc.paragraphs), func(i int) bool {
		return p.doc.paragraphs[i].endOffset() > anchor.position()
	})
	endVisible := false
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
				return false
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
		if box.Y+box.H < minY || box.Y > maxY {
			endVisible = false
			continue
		}
		layout := p.layout(para, box.W)
		emitted := false
		for _, part := range layout.Selection(start, end) {
			if part.W > 0 {
				// A search hit has only offsets. Blink highlights the font box,
				// while an editable selection includes the line's leading.
				if anchor.Exact == "" {
					line := layout.Lines[sort.Search(len(layout.Lines), func(i int) bool { return layout.Lines[i].Y >= part.Y })]
					height := float32(math.Round(float64(line.Ascent)) + math.Round(float64(line.Descent)))
					part.Y += float32(math.Floor(float64(part.H-height))) / 2
					part.H = height
				}
				visit(ui.Rect{X: box.X + part.X, Y: box.Y + part.Y, W: part.W, H: part.H})
				emitted = true
			}
		}
		if emitted {
			endVisible = true
		}
	}
	return endVisible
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

func (p *paper) paragraphAt(point ui.Point) int {
	nearest, distance := -1, float32(math.MaxFloat32)
	for _, cell := range p.cells {
		box := cell.Bounds()
		if point.Y < box.Y || point.Y >= box.Y+box.H {
			continue
		}
		dx := max(box.X-point.X, point.X-box.X-box.W)
		if dx <= 0 {
			return cell.index
		}
		if dx < distance {
			nearest, distance = cell.index, dx
		}
	}
	if nearest >= 0 {
		return nearest
	}
	lo, hi := 0, len(p.elements)
	if p.split > 0 && p.split < hi {
		b := p.scope.Bounds()
		if point.X < b.X+b.W/2 {
			hi = p.split
		} else {
			lo = p.split
		}
	}
	return lo + sort.Search(hi-lo-1, func(i int) bool {
		i += lo
		b := p.elements[i].Bounds()
		return point.Y < (b.Y+b.H+p.elements[i+1].Bounds().Y)/2
	})
}

func (p *paper) adjust(a Anchor, fixed int, point ui.Point) (Anchor, bool) {
	i := p.paragraphAt(point)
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

// Use the same repeating 120 × 8 curve as reader-ui's handDrawnLineMask.
func drawUnderline(p *ui.Painter, b ui.Rect, color s.Color, active bool) {
	scale := float32(.75)
	if active {
		scale = 1
	} else {
		color = color.Alpha(.62)
	}
	drawLine(p, b, b.Y+b.H-2, 1, scale, color)
}

func drawLine(p *ui.Painter, b ui.Rect, y, stretch, scale float32, color s.Color) {
	var line ui.Path
	line.MoveTo(b.X, y+.4*scale)
	for x := b.X; x < b.X+b.W; x += 120 * stretch {
		line.CubeTo(x+10*stretch, y-.4*scale, x+22*stretch, y-.6*scale, x+34*stretch, y+.1*scale)
		line.CubeTo(x+46*stretch, y+.8*scale, x+58*stretch, y+1.3*scale, x+72*stretch, y+.6*scale)
		line.CubeTo(x+86*stretch, y-.1*scale, x+100*stretch, y-.7*scale, x+120*stretch, y+.4*scale)
	}
	p.Clip(ui.Rect{X: b.X, Y: y - 4, W: b.W, H: 8}, 0, func() { p.StrokePath(&line, 3.4*scale, color) })
}

func (v *View) body(doc *Document, match *ui.Memo[Anchor]) {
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
	renderBlock := func(i int) {
		para := &p.doc.paragraphs[i]
		b := para.block
		var el ui.Element
		if b.picture != nil {
			el = b.picture.element(b)
			p.elements = append(p.elements, el)
			return
		}
		render := func() ui.Element {
			if len(b.runs) > 0 || b.emojiSpacing != 0 {
				return ui.Spans(para.spans)
			}
			return ui.Text(para.text)
		}
		if b.translation != nil {
			el = v.translationElement(para, render)
		} else if b.article != nil && b.article.table != nil {
			el = render().Style(b.font, s.NoWrap(true), s.Height(b.height*float32(strings.Count(para.text, "\n")+1)))
			if b.article.tag == "th" {
				el.Style(s.TextAlign(s.Center))
			}
		} else if b.article != nil {
			el = v.articleElement(b, para, render)
		} else {
			el = render().Style(b.font, s.NoShrink(true), s.NoWrap(true), s.MarginTop(b.margin), s.MarginX(b.indent), s.Height(b.height*float32(strings.Count(para.text, "\n")+1)))
		}
		if b.muted {
			el.Style(s.TextColor(v.theme.Muted.Color))
		}
		p.byID[el.ID()] = i
		p.elements = append(p.elements, el)
	}
	renderBlocks := func(from, to int) {
		for i := from; i < to; {
			block := doc.paragraphs[i].block
			if block.article != nil && block.article.table != nil {
				p.table(i, block, renderBlock)
				i += len(block.article.table.cells)
				continue
			}
			renderBlock(i)
			i++
		}
	}
	total := len(doc.paragraphs)
	if v.book != nil && v.book.page().split > 0 {
		page := v.book.page()
		p.split = page.split
		p.scope.Style(s.Direction(s.Horizontal), s.Gap(page.gutter), s.Align(s.Start)).Children(func() {
			column := s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0))
			ui.Column().Style(column).Children(func() { renderBlocks(0, p.split) })
			ui.Column().Style(column).Children(func() { renderBlocks(p.split, total) })
		})
	} else {
		p.scope.Children(func() { renderBlocks(0, total) })
	}
	p.scope.OnPointer(v.paperPointer(p))
	v.paintMarks(match)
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

// Keep inline links inside the same selection scope as their surrounding text.
func (v *View) paperPointer(p *paper) func(ui.PointerEvent) {
	var start ui.Point
	return func(e ui.PointerEvent) {
		if e.Kind == ui.PointerPress {
			start = e.Window
			return
		}
		if e.Kind != ui.PointerRelease || e.Button != 0 || len(p.scope.SelectedTexts()) != 0 {
			return
		}
		dx, dy := e.Window.X-start.X, e.Window.Y-start.Y
		if dx*dx+dy*dy > 16 || v.hitMark(e.Window) {
			return
		}
		for i, el := range p.elements {
			para := &p.doc.paragraphs[i]
			b := para.block
			if len(b.runs) == 0 {
				continue
			}
			box := el.Bounds()
			if !box.Contains(e.Window) {
				continue
			}
			for _, run := range b.runs {
				if run.Href == "" {
					continue
				}
				start, end := para.span(Anchor{Start: b.start + run.Start, End: b.start + run.End})
				for _, r := range p.layout(para, box.W).Selection(start, end) {
					if ui.Rect(r).Contains(ui.Point{X: e.Window.X - box.X, Y: e.Window.Y - box.Y}) {
						v.followLink(run.Href)
						return
					}
				}
			}
		}
		if p.clickEdge != nil {
			p.clickEdge(e.Window)
		}
	}
}

func (v *View) paintMatch(painter *ui.Painter, a Anchor) {
	if a.End == 0 {
		return
	}
	ink := v.theme.Primary
	v.paper.boxes(a, func(b ui.Rect) {
		painter.Shadow(b, 3, 0, 0, 0, 3, ink.Alpha(.08))
		painter.Shadow(b, 3, 0, 0, 0, 1, ink.Alpha(.48))
		painter.Fill(b, ink.Alpha(.32), 3)
	})
}

func (v *View) paintMarks(match *ui.Memo[Anchor]) {
	p := v.paper
	drawSelection := func(painter *ui.Painter, _ ui.Rect) {
		if flash := v.flash.Peek(); flash != nil {
			if opacity := flash.opacity(painter); opacity > 0 {
				p.boxes(flash.anchor, func(b ui.Rect) {
					painter.Fill(b, v.theme.Primary.Alpha(.24*opacity), 3)
					painter.Border(b, v.theme.Primary.Alpha(.32*opacity), 1, 3)
				})
			}
		}
		if p.doc.pdf == nil {
			v.paintMatch(painter, match.Peek())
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
		t := v.theme
		active := v.active.Peek()
		minY, maxY := v.visibleYRange(120)
		v.eachMarkInRange(minY, maxY, func(m mark, rect ui.Rect) {
			color, err := s.ParseHex(v.lineColor(m.record))
			if err != nil {
				color = v.resources.Line.Color
			}
			drawUnderline(painter, rect, color, active == m.record.ID)
		}, func(b footnote) {
			painter.Fill(b.rect, t.Paper.Color, 8)
			painter.Clip(b.rect, 8, func() {
				for i, n := range b.entries {
					ink := t.Link.Color
					if n.published {
						painter.Fill(n.rect, ink, 0)
						ink = t.OnContrast.Color
					} else if n.id == active {
						painter.Fill(n.rect, t.Selected.Color, 0)
					}
					if i != 0 {
						painter.Fill(ui.Rect{X: n.rect.X, Y: n.rect.Y, W: 1, H: n.rect.H}, t.SelectedBorder.Color, 0)
					}
					painter.Text(n.label, n.rect.X+(n.rect.W-n.label.Width)/2, n.rect.Y+(n.rect.H-n.label.Height)/2, ink)
				}
			})
			painter.Border(b.rect, t.SelectedBorder.Color, 1, 8)
		})
	})
	ui.Effect(func() {
		v.marks.Get()
		v.distillationColor.Get()
		v.active.Get()
		v.selection.Get()
		match.Get()
		v.flash.Get()
		p.scope.Repaint()
	})
}
