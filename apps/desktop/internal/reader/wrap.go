package reader

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/go-text/typesetting/segmenter"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
)

type wordEnd struct {
	index        int
	advance, ink float32
}

// Natural breaks include trailing whitespace, which the browser omits
// when measuring what fits on a line.
func breaks(layout *ui.TextLayout, anywhere bool) []wordEnd {
	text := layout.Runes
	var seg segmenter.Segmenter
	seg.Init(text)
	words := []wordEnd{{}}
	add := func(i int) {
		x, _, _ := layout.Caret(i)
		j := i
		for j > 0 && text[j-1] == ' ' {
			j--
		}
		ink, _, _ := layout.Caret(j)
		words = append(words, wordEnd{i, x, ink})
	}
	if anywhere {
		for it := seg.GraphemeIterator(); it.Next(); {
			g := it.Grapheme()
			add(g.Offset + len(g.Text))
		}
		return words
	}
	for iter := seg.LineIterator(); iter.Next(); {
		part := iter.Line()
		// CSS line-break: normal allows a break before small kana.
		for i := 1; i < len(part.Text); i++ {
			if unicode.In(part.Text[i-1], unicode.Hiragana, unicode.Katakana, unicode.Han) &&
				strings.ContainsRune("ぁぃぅぇぉゃゅょっゎゕゖァィゥェォャュョッヮヵヶー", part.Text[i]) {
				add(part.Offset + i)
			}
		}
		add(part.Offset + len(part.Text))
	}
	return words
}

func wrapLines(words []wordEnd, width float32) []int {
	lines := []int{0}
	for start := 0; start < len(words)-1; {
		j := start
		for j+1 < len(words) && words[j+1].ink-words[start].advance <= width {
			j++
		}
		if j == start {
			return nil
		}
		lines = append(lines, j)
		start = j
	}
	n := len(lines) - 1
	end := len(words) - 1
	if n < 2 || lines[n-1] != end-1 || words[end].ink-words[end-1].advance >= width/3 {
		return lines
	}

	// Only a short, isolated last word justifies reflow. Keep the same
	// number of lines and minimize squared slack on the preceding lines.
	// Blink optimizes the last four lines. A lone final word adds
	// 10,000 to its break and four times that again at paragraph end.
	const orphanCost = 5 * 10000
	first := max(0, n-4)
	start := lines[first]
	type entry struct {
		score float32
		prev  int
	}
	scores := make([][]entry, n-first+1)
	for i := range scores {
		scores[i] = make([]entry, end-start+1)
		for j := range scores[i] {
			scores[i][j].score = math.MaxFloat32
		}
	}
	scores[0][0].score = 0
	for k := 1; k < len(scores); k++ {
		for j := start + k; j <= end; j++ {
			for i := j - 1; i >= start+k-1; i-- {
				gap := width - (words[j].ink - words[i].advance)
				if gap < 0 {
					break
				}
				cost := gap * gap
				if j == end {
					cost = 0
					if i == end-1 {
						cost = orphanCost
					}
				}
				score := scores[k-1][i-start].score + cost
				if score < scores[k][j-start].score {
					scores[k][j-start] = entry{score, i}
				}
			}
		}
	}
	for k := n; k > first+1; k-- {
		lines[k-1] = scores[k-first][lines[k]-start].prev
	}
	return lines
}

func emojiRune(r rune) bool {
	return r >= 0x1f000 && r <= 0x1faff || r == 0xfe0f
}

// Apple Color Emoji can advance more than one em. Apply the correction
// to whole graphemes so wrapping, painting and selection use the same width.
func (p *paragraph) measureEmoji(ctx *ui.Context) {
	if strings.IndexFunc(p.text, emojiRune) >= 0 {
		b := p.block
		b.emojiSpacing = min(0, b.size-ctx.ShapeText("📖", b.font, 0).Width)
	}
}

func (p *paragraph) spans() []ui.Span {
	var out []ui.Span
	p.eachSpan(func(span ui.Span, _ importer.TextRun) {
		if p.block.emojiSpacing == 0 || strings.IndexFunc(span.Text, emojiRune) < 0 {
			out = append(out, span)
			return
		}
		text := []rune(span.Text)
		var seg segmenter.Segmenter
		seg.Init(text)
		start := 0
		for it := seg.GraphemeIterator(); it.Next(); {
			g := it.Grapheme()
			if !slices.ContainsFunc(g.Text, emojiRune) {
				continue
			}
			if start < g.Offset {
				out = append(out, ui.Span{Text: string(text[start:g.Offset]), Style: span.Style})
			}
			out = append(out, ui.Span{Text: string(g.Text), Style: s.Of(span.Style, s.LetterSpacing(p.block.emojiSpacing))})
			start = g.Offset + len(g.Text)
		}
		if start < len(text) {
			out = append(out, ui.Span{Text: string(text[start:]), Style: span.Style})
		}
	})
	return out
}

func (p *paper) wrap(original *paragraph, width float32) *paragraph {
	original.measureEmoji(p.ctx)
	if width <= 0 || original.wrapped {
		return original
	}
	var points []int
	offset := 0
	for _, line := range strings.Split(original.text, "\n") {
		part := *original
		part.text = line
		part.offsets = original.offsets[offset : offset+utf8.RuneCountInString(line)+1]
		layout := p.layout(&part, 0)
		if len(layout.Lines) > 0 && layout.Width > width {
			rtl := false
			for _, g := range layout.Lines[0].Glyphs {
				if g.RTL {
					rtl = true
					break
				}
			}
			var words []wordEnd
			var lines []int
			if !rtl {
				words = breaks(layout, false)
				lines = wrapLines(words, width)
				if len(lines) == 0 {
					words = breaks(layout, true)
					lines = wrapLines(words, width)
				}
			}
			if len(lines) < 2 {
				// A paginated block cannot rely on the widget to wrap an
				// unbroken URL later. Count the shaper's grapheme breaks now.
				for _, row := range p.layout(&part, width).Lines[1:] {
					points = append(points, offset+row.Start)
				}
			} else {
				for _, idx := range lines[1 : len(lines)-1] {
					points = append(points, offset+words[idx].index)
				}
			}
		}
		offset += len(layout.Runes) + 1
	}
	if len(points) == 0 {
		return original
	}
	// A soft break has no source units. Reuse a trailing space where
	// possible so selecting either side keeps its original boundaries.
	out := &paragraph{block: original.block, offsets: make([]int, 0, len(original.offsets)+len(points)), wrapped: true}
	var b strings.Builder
	i := 0
	for _, r := range original.text {
		if len(points) > 0 && points[0] == i {
			b.WriteByte('\n')
			out.offsets = append(out.offsets, original.offsets[i])
			points = points[1:]
		}
		if r == ' ' && len(points) > 0 && points[0] == i+1 {
			r = '\n'
			points = points[1:]
		}
		b.WriteRune(r)
		out.offsets = append(out.offsets, original.offsets[i])
		i++
	}
	out.offsets = append(out.offsets, original.offsets[i])
	out.text = b.String()
	return out
}
