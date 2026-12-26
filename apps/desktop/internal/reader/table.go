package reader

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type articleTable struct {
	cells, columns int
}

// Keep cells in DOM order in the document. Row boundaries change the layout
// but add no text to quotes, search matches or assistant references.
func (v *View) tableLayout(shaper *paper, source []paragraph, width, size float32) []paragraph {
	table := source[0].block.article.table
	type column struct{ min, preferred float32 }
	cols := make([]column, table.columns)
	cells := make([]paragraph, len(source))
	for i, p := range source {
		b := *p.block
		b.size, b.height = size, layoutUnit(size*v.resources.LineHeight)
		b.font = s.Of(s.Font(v.theme.Serif), s.FontSize(size), s.LineHeight(b.height/size))
		if b.article.tag == "th" {
			b.font = s.Of(b.font, s.FontWeight(s.Bold))
		}
		p.block = &b
		cells[i] = p
		col := &cols[i%table.columns]
		layout := shaper.layout(&p, 0)
		for _, line := range layout.Lines {
			col.preferred = max(col.preferred, line.Width)
			for _, glyph := range line.Glyphs {
				col.min = max(col.min, glyph.Advance)
			}
		}
	}
	var minWidth, preferred float32
	for _, col := range cols {
		minWidth += col.min
		preferred += col.preferred
	}
	if preferred > width && preferred > minWidth {
		factor := max(0, (width-minWidth)/(preferred-minWidth))
		for i, col := range cols {
			cols[i].preferred = col.min + factor*(col.preferred-col.min)
		}
	}
	for i, p := range cells {
		w := cols[i%table.columns].preferred
		p.block.cellWidth = w
		cells[i] = *shaper.wrap(&p, w)
	}
	return cells
}

type tableRow struct {
	ui.Element
	first, end int
}

func (p *paper) table(start int, b *blockStyle, render func(int)) {
	table := b.article.table
	ui.Column().Style(s.NoShrink(true), s.MarginTop(b.margin), s.Overflow(s.ScrollX)).Children(func() {
		for i := start; i < start+table.cells; i += table.columns {
			row := ui.Row().Style(s.NoShrink(true), s.Align(s.Center))
			p.rows = append(p.rows, tableRow{row, i, i + table.columns})
			row.Children(func() {
				for j := range table.columns {
					render(i + j)
				}
			})
		}
	})
}

func tableCell(b *blockStyle, para *paragraph, render func() ui.Element) ui.Element {
	align := s.Start
	if b.article.tag == "th" {
		align = s.Center
	}
	var el ui.Element
	ui.Column().Style(s.NoShrink(true), s.Width(b.cellWidth), s.Align(align)).Children(func() {
		el = render().Style(b.font, s.NoWrap(true), s.Height(b.height*float32(strings.Count(para.text, "\n")+1)))
		if b.article.tag == "th" {
			el.Style(s.TextAlign(s.Center))
		}
	})
	return el
}
