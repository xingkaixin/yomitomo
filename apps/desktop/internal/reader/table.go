package reader

import (
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/net/html"
)

type tableArea struct {
	row, col, rows, cols int
}

type articleTable struct {
	cells     []tableArea
	occupied  []int
	row, next int
}

func (t *articleTable) place(node *html.Node) bool {
	cols, _ := strconv.Atoi(attr(node, "colspan"))
	if cols > 1000 {
		return false
	}
	cols = max(cols, 1)
	span, err := strconv.Atoi(attr(node, "rowspan"))
	rows := 1
	// A zero rowspan reaches the end of the current header, body or footer.
	if err == nil && (span == 0 || span > 1) {
		for next := node.Parent.NextSibling; next != nil && (span == 0 || rows < span); next = next.NextSibling {
			if next.Data == "tr" {
				rows++
			}
		}
	}
	for t.next < len(t.occupied) && t.occupied[t.next] >= t.row {
		t.next++
	}
	end := t.next + cols
	for len(t.occupied) < end {
		t.occupied = append(t.occupied, 0)
	}
	for i := t.next; i < end; i++ {
		if t.occupied[i] >= t.row {
			return false
		}
		t.occupied[i] = t.row + rows - 1
	}
	t.cells = append(t.cells, tableArea{t.row, t.next, rows, cols})
	t.next = end
	return true
}

// The browser distributes the extra width of a spanning cell in proportion
// to the widths already requested by cells with fewer columns.
func fitColumns(columns []float32, width float32) {
	current := sumColumns(columns)
	if width <= current {
		return
	}
	for i, w := range columns {
		if current == 0 {
			columns[i] = width / float32(len(columns))
		} else {
			columns[i] = w * width / current
		}
	}
}

func sumColumns(columns []float32) float32 {
	var total float32
	for _, w := range columns {
		total += w
	}
	return total
}

func (v *View) tableLayout(shaper *paper, source []paragraph, width, size float32) []paragraph {
	table := source[0].block.article.table
	minimum, preferred := make([]float32, len(table.occupied)), make([]float32, len(table.occupied))
	cells := make([]paragraph, len(source))
	type request struct {
		tableArea
		min, width float32
	}
	var spans []request
	for i, p := range source {
		b := *p.block
		b.size, b.height = size, layoutUnit(size*v.resources.LineHeight)
		b.font = s.Of(s.Font(v.theme.Serif), s.FontSize(size), s.LineHeight(b.height/size))
		if b.article.tag == "th" {
			b.font = s.Of(b.font, s.FontWeight(s.Bold))
		}
		p.block = &b
		p.measureEmoji(shaper.ctx)
		cells[i] = p
		r := request{tableArea: table.cells[i]}
		for _, line := range shaper.layout(&p, 0).Lines {
			r.width = max(r.width, line.Width)
			for _, glyph := range line.Glyphs {
				r.min = max(r.min, glyph.Advance)
			}
		}
		if r.cols > 1 {
			spans = append(spans, r)
		} else {
			minimum[r.col] = max(minimum[r.col], r.min)
			preferred[r.col] = max(preferred[r.col], r.width)
		}
	}
	slices.SortStableFunc(spans, func(a, b request) int { return a.cols - b.cols })
	for _, r := range spans {
		fitColumns(minimum[r.col:r.col+r.cols], r.min)
		fitColumns(preferred[r.col:r.col+r.cols], r.width)
	}
	low, high := sumColumns(minimum), sumColumns(preferred)
	if high > width && high > low {
		factor := max(0, (width-low)/(high-low))
		for i, w := range preferred {
			preferred[i] = minimum[i] + factor*(w-minimum[i])
		}
	}
	columns := make([]s.Track, len(preferred))
	for i, w := range preferred {
		columns[i] = s.Fixed(w)
	}
	cells[0].block.columns = s.Tracks(columns...)
	for i, p := range cells {
		c := table.cells[i]
		cells[i] = *shaper.wrap(&p, sumColumns(preferred[c.col:c.col+c.cols]))
	}
	return cells
}

type tableHit struct {
	ui.Element
	index int
}

func (p *paper) table(start int, b *blockStyle, render func(int)) {
	// Keep children in source order so a selection across rows still uses
	// the original textContent offsets, including whitespace between cells.
	ui.Box().Style(s.Columns(b.columns), s.Align(s.Stretch), s.NoShrink(true), s.MarginTop(b.margin), s.Overflow(s.ScrollX)).Children(func() {
		for i, c := range b.article.table.cells {
			index := start + i
			el := ui.Column().Style(s.ColumnStart(c.col+1), s.ColumnSpan(c.cols), s.RowStart(c.row), s.RowSpan(c.rows), s.Justify(s.Center))
			if p.doc.paragraphs[index].block.article.tag == "th" {
				el.Style(s.Align(s.Center))
			} else {
				el.Style(s.Align(s.Start))
			}
			p.cells = append(p.cells, tableHit{el, index})
			el.Children(func() { render(index) })
		}
	})
}
