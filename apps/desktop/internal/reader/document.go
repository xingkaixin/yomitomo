// Package reader renders articles and books with MyGo.
package reader

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

var ErrUnsupported = errors.New("this source needs the standard reader")

// The saved offsets count UTF-16 units in textContent. Paragraph boundaries
// and <br> have no units there, even though the latter draws a newline.
type paragraph struct {
	wrapped bool
	text    string
	offsets []int
	block   *blockStyle
}

type Document struct {
	paragraphs []paragraph
	source     []uint16
	book       *importer.EpubBookIndex
	pdf        *pdfView
	article    *articleContent
	headings   []heading
}

type Anchor struct {
	*BookAnchor
	*PDFAnchor
	SegmentID     string `json:"segmentId,omitempty"`
	translationAt int
	Start         int    `json:"start"`
	End           int    `json:"end"`
	Exact         string `json:"exact"`
	Prefix        string `json:"prefix"`
	Suffix        string `json:"suffix"`
	QuoteHash     string `json:"quoteHash"`
}

func (a Anchor) onTranslation() bool {
	return a.SegmentID != "" && a.BookAnchor == nil
}

func (a Anchor) position() int {
	if a.onTranslation() {
		return a.translationAt
	}
	return a.Start
}

func IsPlainText(sourceType string, data json.RawMessage) bool {
	var metadata struct{ Format string }
	return sourceType == "text" && json.Unmarshal(data, &metadata) == nil && metadata.Format == "plain"
}

func parseDocument(article *store.ArticleRecord) (*Document, error) {
	if article.SourceType == "pdf" {
		return &Document{pdf: &pdfView{}}, nil
	}
	if article.SourceType == "ebook" {
		return parseBook(article)
	}
	if article.SourceType == "web" || article.SourceType == "text" {
		return parseArticle(article)
	}
	return nil, ErrUnsupported
}

func (d *Document) slice(start, end int) string {
	return string(utf16.Decode(d.source[start:end]))
}

func (d *Document) anchor(start, end int) (Anchor, bool) {
	if start < 0 || end <= start || end > len(d.source) {
		return Anchor{}, false
	}
	exact := d.slice(start, end)
	normalized := strings.Join(strings.Fields(exact), " ")
	if normalized == "" {
		return Anchor{}, false
	}
	a := Anchor{Start: start, End: end, Exact: exact,
		Prefix: d.slice(max(0, start-48), start), Suffix: d.slice(end, min(len(d.source), end+48)),
		QuoteHash: importer.HashText(normalized)}
	if d.book != nil {
		a.locateBook(d.book)
	}
	return a, true
}

// Search the same source used for quotes. Soft line breaks and collapsed
// spaces in the rendered paragraphs must not alter a match or its offsets.
func (d *Document) find(query string) []Anchor {
	if d.pdf != nil {
		return d.pdf.find(query)
	}
	words := strings.Fields(query)
	if len(words) == 0 {
		return nil
	}
	for i, word := range words {
		words[i] = regexp.QuoteMeta(word)
	}
	re, err := regexp.Compile("(?i)" + strings.Join(words, `[\s\pZ]+`))
	if err != nil {
		return nil
	}
	source := d.slice(0, len(d.source))
	var matches []Anchor
	cursor, offset := 0, 0
	advance := func(end int) int {
		for _, r := range source[cursor:end] {
			offset += utf16.RuneLen(r)
		}
		cursor = end
		return offset
	}
	for _, m := range re.FindAllStringIndex(source, 500) {
		start, end := advance(m[0]), advance(m[1])
		matches = append(matches, Anchor{Start: start, End: end})
	}
	return matches
}
