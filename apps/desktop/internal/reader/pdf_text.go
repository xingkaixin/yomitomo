package reader

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/pdfium"
)

type PDFAnchor struct {
	Kind       string    `json:"kind"`
	PageIndex  int       `json:"pageIndex"`
	PageWidth  float32   `json:"pageWidth"`
	PageHeight float32   `json:"pageHeight"`
	Rects      []PDFRect `json:"rects"`
}

type PDFRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func compareAnchors(a, b Anchor) int {
	if a.PDFAnchor != nil && b.PDFAnchor != nil && a.PageIndex != b.PageIndex {
		return a.PageIndex - b.PageIndex
	}
	if a.position() != b.position() {
		return a.position() - b.position()
	}
	return a.Start - b.Start
}

func (d *Document) validAnchor(a Anchor) bool {
	if a.Start < 0 || a.End <= a.Start {
		return false
	}
	if d.pdf != nil {
		return a.PDFAnchor != nil && a.Kind == "pdf-text" && a.PageIndex >= 0 && len(a.Rects) > 0
	}
	return a.End <= len(d.source) && d.slice(a.Start, a.End) == a.Exact
}

func (p *pdfView) text(page int) pdfium.Text {
	text, ok := p.geometry[page]
	if !ok {
		text, _ = p.file.Text(page, true)
		p.geometry[page] = text
	}
	return text
}

type pdfRun struct {
	x, y, right, bottom, font float32
	chars                     int
}

func (a pdfRun) joins(b pdfRun) bool {
	if a.chars == 0 || min(a.font, b.font) > 0 && max(a.font, b.font) > 1.5*min(a.font, b.font) {
		return false
	}
	height := max(a.bottom, b.bottom) - min(a.y, b.y)
	overlap := min(a.bottom, b.bottom) - max(a.y, b.y)
	if height > max(a.bottom-a.y, b.bottom-b.y) && overlap < .8*height {
		return false
	}
	padding := (a.right-a.x)/float32(a.chars) + (b.right-b.x)/float32(b.chars)
	return a.x-b.right < padding && b.x-a.right < padding
}

// A line can switch PDF text objects for every font. Follow EmbedPDF's
// overlap and spacing thresholds to join adjacent runs without underlining
// the empty gutter between columns.
func (p *pdfView) rectangles(page, start, end int) []PDFRect {
	glyphs := p.text(page).Glyphs
	var previous, run pdfRun
	var lines []pdfRun
	flush := func() {
		if run.chars == 0 {
			return
		}
		if previous.joins(run) {
			last := &lines[len(lines)-1]
			last.x, last.y = min(last.x, run.x), min(last.y, run.y)
			last.right, last.bottom = max(last.right, run.right), max(last.bottom, run.bottom)
		} else {
			lines = append(lines, run)
		}
		previous, run = run, pdfRun{}
	}
	var widthSum, lastRight float32
	for i := start; i < min(end, len(glyphs)); i++ {
		g := glyphs[i]
		if g.W == 0 || g.H == 0 {
			flush()
			continue
		}
		if run.chars > 0 && (g.Run != glyphs[i-1].Run || max(g.X-lastRight, lastRight-g.X) > 2.5*widthSum/float32(run.chars)) {
			flush()
		}
		if run.chars == 0 {
			run = pdfRun{x: g.X, y: g.Y, right: g.X + g.W, bottom: g.Y + g.H, font: g.FontSize}
			widthSum = 0
		}
		run.x, run.y = min(run.x, g.X), min(run.y, g.Y)
		run.right, run.bottom = max(run.right, g.X+g.W), max(run.bottom, g.Y+g.H)
		run.chars++
		widthSum += g.W
		lastRight = g.X + g.W
	}
	flush()
	size := p.file.Pages[page]
	w, h := float64(size.Width), float64(size.Height)
	clamp := func(x float64) float64 { return min(1, max(0, x)) }
	rects := make([]PDFRect, len(lines))
	for i, r := range lines {
		rects[i] = PDFRect{clamp(float64(r.x) / w), clamp(float64(r.y) / h), clamp(float64(r.right-r.x) / w), clamp(float64(r.bottom-r.y) / h)}
	}
	return rects
}

func (p *pdfView) anchor(page, start, end int) (Anchor, bool) {
	text := p.text(page)
	if start > 0 && start < len(text.Units) && text.Units[start] >= 0xdc00 && text.Units[start] <= 0xdfff {
		start--
	}
	if end > 0 && end < len(text.Units) && text.Units[end-1] >= 0xd800 && text.Units[end-1] <= 0xdbff {
		end++
	}
	doc := Document{source: text.Units}
	a, ok := doc.anchor(start, end)
	if !ok {
		return Anchor{}, false
	}
	size := p.file.Pages[page]
	a.PDFAnchor = &PDFAnchor{Kind: "pdf-text", PageIndex: page, PageWidth: size.Width, PageHeight: size.Height, Rects: p.rectangles(page, start, end)}
	return a, len(a.Rects) > 0
}

func (p *pdfView) offsetAt(page int, point ui.Point, caret bool) int {
	size := p.file.Pages[page]
	box := p.box(page)
	if !box.Contains(point) {
		return -1
	}
	x := (point.X - box.X) * size.Width / box.W
	y := (point.Y - box.Y) * size.Height / box.H
	// Dragging selects both endpoint glyphs. Only handle adjustment uses
	// a caret between glyphs. Ignore drags started out in the page margin.
	glyphs := p.text(page).Glyphs
	if caret {
		best, offset := math.Inf(1), -1
		for i, g := range glyphs {
			if g.W == 0 || g.H == 0 {
				continue
			}
			dx := max(0, g.X-x, x-g.X-g.W)
			dy := max(0, g.Y-y, y-g.Y-g.H)
			cx, cy := g.X+g.W/2, g.Y+g.H/2
			score := float64(dx*dx+dy*dy)*1e6 + math.Hypot(float64(x-cx), float64(y-cy))
			if score < best {
				best, offset = score, i
				if x > cx {
					offset++
				}
			}
		}
		return offset
	}
	var height, n float32
	for i, g := range glyphs {
		b := g.Tight
		if b.W == 0 {
			continue
		}
		if x >= b.X && x <= b.X+b.W && y >= b.Y && y <= b.Y+b.H {
			return i
		}
		height += g.H
		n++
	}
	tolerance := height * .75 / max(1, n)
	best, offset := math.Inf(1), -1
	for i, g := range glyphs {
		b := g.Tight
		if b.W == 0 || x < b.X-tolerance || x > b.X+b.W+tolerance || y < b.Y-tolerance || y > b.Y+b.H+tolerance {
			continue
		}
		dx, dy := math.Abs(float64(x-b.X)), math.Abs(float64(y-b.Y))
		dist := min(dx, math.Abs(float64(x-b.X-b.W))) + min(dy, math.Abs(float64(y-b.Y-b.H)))
		if dist < best {
			best, offset = dist, i
		}
	}
	return offset
}

func (p *pdfView) boxes(a Anchor, visit func(ui.Rect)) {
	if a.PDFAnchor == nil || a.PageIndex < 0 || a.PageIndex >= len(p.file.Pages) {
		return
	}
	box := p.box(a.PageIndex)
	viewport := p.viewport.Bounds()
	if box.Y+box.H < viewport.Y || box.Y > viewport.Y+viewport.H {
		return
	}
	rects := a.Rects
	if len(rects) == 0 {
		rects = p.rectangles(a.PageIndex, a.Start, a.End)
	}
	for _, r := range rects {
		b := ui.Rect{X: box.X + float32(r.X)*box.W, Y: box.Y + float32(r.Y)*box.H, W: max(1, float32(r.Width)*box.W), H: max(2, float32(r.Height)*box.H)}
		if b.Y+b.H >= viewport.Y && b.Y <= viewport.Y+viewport.H && b.X+b.W >= viewport.X && b.X <= viewport.X+viewport.W {
			visit(b)
		}
	}
}

func (p *pdfView) find(query string) []Anchor {
	if query == "" {
		return nil
	}
	var matches []Anchor
	for page, text := range p.searchText.Get() {
		doc := Document{source: text}
		for _, anchor := range doc.find(query) {
			anchor.PDFAnchor = &PDFAnchor{PageIndex: page}
			matches = append(matches, anchor)
			if len(matches) == 500 {
				return matches
			}
		}
	}
	return matches
}

func (p *pdfView) indexText() {
	if p.indexing || p.searchText.Peek() != nil {
		return
	}
	p.indexing = true
	ctx, file := ui.Current(), p.file
	go func() {
		pages := make([][]uint16, len(file.Pages))
		for i := range pages {
			text, err := file.Text(i, false)
			if err != nil {
				ctx.Post(func() { p.indexing = false })
				return
			}
			pages[i] = text.Units
		}
		ctx.Post(func() {
			p.indexing = false
			if p.closed {
				return
			}
			p.saveArticleText(p.indexPages(pages))
			p.searchText.Set(pages)
			if follow := p.pendingPassage; follow != nil {
				p.pendingPassage = nil
				follow()
			}
		})
	}()
}

func (p *pdfView) navigateTo(a Anchor) {
	if a.PDFAnchor == nil || a.PageIndex >= len(p.file.Pages) {
		return
	}
	r := p.layout.Peek().pages[a.PageIndex]
	p.selection.Set(nil)
	if len(a.Rects) > 0 {
		p.scroll.ScrollTo(0, max(0, r.Y-10), ui.Smooth)
		return
	}
	rects := p.rectangles(a.PageIndex, a.Start, a.End)
	y := r.Y
	if len(rects) > 0 {
		y += float32(rects[0].Y)*r.H - p.viewport.Bounds().H/2
	}
	p.scroll.ScrollTo(p.scroll.X(), max(0, y), ui.Smooth)
}

func (p *pdfView) pageAt(point ui.Point) int {
	return slices.IndexFunc(p.layout.Peek().pages, func(r ui.Rect) bool {
		r.X += p.paper.scope.Bounds().X
		r.Y += p.paper.scope.Bounds().Y
		return r.Contains(point)
	})
}

func (p *pdfView) expand(page, index int, line bool) {
	t := p.text(page)
	g := t.Glyphs[index]
	within := func(i int) bool {
		other := t.Glyphs[i]
		if other.H == 0 {
			return false
		}
		if !line {
			return t.Units[i] != ' '
		}
		top, bottom := max(g.Y, other.Y), min(g.Y+g.H, other.Y+other.H)
		return bottom-top >= (max(g.Y+g.H, other.Y+other.H)-min(g.Y, other.Y))*.5
	}
	start, end := index, index+1
	for start > 0 && within(start-1) {
		start--
	}
	for end < len(t.Units) && within(end) {
		end++
	}
	if a, ok := p.anchor(page, start, end); ok {
		p.selection.Set(&a)
	}
}
