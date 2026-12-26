package reader

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/pdfium"
)

func (p *pdfView) pageTranslation() {
	p.initTranslation("pdfPage", func() string { return fmt.Sprintf("pdf-page-%d", p.current.Get()) }, func() []translationBlock {
		page := p.current.Peek()
		return pdfTranslationBlocks(page, p.text(page))
	})
}

// PDFium uses the same line break for wrapping and for paragraphs.
// Keep the renderer’s font and leading thresholds so previously translated
// pages retain their block IDs and never get attached to a different quote.
func pdfTranslationBlocks(page int, text pdfium.Text) []translationBlock {
	units := text.Units
	var breaks []int
	var gaps []float32
	var offsets []int
	var previousY, previousSize float32
	lineBreaks := 0
	for i, u := range units {
		if unicode.IsSpace(rune(u)) {
			if u == '\n' {
				lineBreaks++
			} else if u == '\r' && (i+1 == len(units) || units[i+1] != '\n') {
				lineBreaks++
			}
			continue
		}
		if lineBreaks > 1 {
			breaks = append(breaks, i)
		}
		if i >= len(text.Glyphs) || text.Glyphs[i].H <= 0 {
			continue
		}
		g := text.Glyphs[i]
		size := g.FontSize
		if size <= 0 {
			size = g.H
		}
		if previousSize > 0 && g.Y > previousY && lineBreaks > 0 {
			if max(size, previousSize)/min(size, previousSize) >= 1.3 {
				breaks = append(breaks, i)
			} else {
				offsets = append(offsets, i)
				gaps = append(gaps, (g.Y-previousY)/size)
			}
		}
		previousY, previousSize, lineBreaks = g.Y, size, 0
	}
	if len(gaps) > 0 {
		sorted := slices.Clone(gaps)
		slices.Sort(sorted)
		threshold := min(float32(1.75), sorted[(len(sorted)-1)/4]*1.3)
		for i, gap := range gaps {
			if gap > threshold {
				breaks = append(breaks, offsets[i])
			}
		}
	}
	slices.Sort(breaks)
	var blocks []translationBlock
	cursor := 0
	for _, offset := range append(breaks, len(units)) {
		start, end := cursor, offset
		cursor = offset
		for start < end && unicode.IsSpace(rune(units[start])) {
			start++
		}
		for end > start && unicode.IsSpace(rune(units[end-1])) {
			end--
		}
		if end-start < 2 {
			continue
		}
		body := strings.Join(strings.Fields(string(utf16.Decode(units[start:end]))), " ")
		id := fmt.Sprintf("pdf-p%d-b%d-%s", page, len(blocks), importer.HashText(body))
		blocks = append(blocks, translationBlock{ID: id, Text: body, Offset: start, End: end})
	}
	return blocks
}

func (p *pdfView) translationOverlay(page int) {
	ui.Dynamic(func() {
		if page != p.current.Get() {
			return
		}
		shown := p.translated.Get()
		if len(shown) == 0 {
			return
		}
		r := p.layout.Get().pages[page]
		t := p.theme
		for _, b := range p.translation.blocks() {
			seg, ok := shown[b.Offset]
			if !ok || seg.SourceBlockID != b.ID {
				continue
			}
			x, y, right, bottom := 1., 1., 0., 0.
			for _, rect := range p.rectangles(page, b.Offset, b.End) {
				x, y = min(x, rect.X), min(y, rect.Y)
				right, bottom = max(right, rect.X+rect.Width), max(bottom, rect.Y+rect.Height)
			}
			if right <= x || bottom <= y {
				continue
			}
			ui.Column().Style(s.Position(s.Absolute), s.Left(float32(x)*r.W), s.Top(float32(y)*r.H), s.Width(max(.12, float32(right-x))*r.W), s.MinHeight(float32(bottom-y)*r.H), s.FontSize(min(18, max(10, r.W*.0175))), s.LineHeight(1.42), s.Padding(3, 8), s.Radius(4), s.Background(t.Paper.Alpha(.94)), s.BorderWidth(0, 0, 0, 2.5), s.BorderColor(t.Primary.Color)).Children(func() {
				switch seg.Status {
				case "failed":
					ui.Button(p.words.T("readerTranslation.common.retryTranslationSegment")).Style(p.buttonStyle(), s.FontSize(12)).OnClick(func() { p.translation.run("Translate", seg.SourceBlockID, nil) })
				case "translating":
					ui.Text(p.translation.label("translating")).Style(s.TextColor(t.Muted.Color))
				default:
					ui.Text(seg.TranslatedText)
				}
			})
		}
	})
}
