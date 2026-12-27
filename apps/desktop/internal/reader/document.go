// Package reader renders articles and books with MyGo.
package reader

import (
	"encoding/json"
	"errors"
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
	search     *searchIndex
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
