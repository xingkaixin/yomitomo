// Package reader renders articles and books with MyGo.
package reader

import (
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	"golang.org/x/net/html"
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
}

type Anchor struct {
	*BookAnchor
	*PDFAnchor
	Start     int    `json:"start"`
	End       int    `json:"end"`
	Exact     string `json:"exact"`
	Prefix    string `json:"prefix"`
	Suffix    string `json:"suffix"`
	QuoteHash string `json:"quoteHash"`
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
	if !IsPlainText(article.SourceType, article.Text) {
		return nil, ErrUnsupported
	}
	doc := &Document{}
	tokens := html.NewTokenizer(strings.NewReader(article.ContentHTML))
	var p *paragraph
	var display strings.Builder
	space := false
	for {
		kind := tokens.Next()
		switch kind {
		case html.ErrorToken:
			if err := tokens.Err(); err != io.EOF {
				return nil, err
			}
			if len(doc.paragraphs) == 0 || p != nil {
				return nil, ErrUnsupported
			}
			return doc, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			name, _ := tokens.TagName()
			switch {
			case string(name) == "p" && p == nil:
				p = &paragraph{}
			case string(name) == "br" && p != nil:
				p.offsets = append(p.offsets, len(doc.source))
				display.WriteByte('\n')
			default:
				return nil, ErrUnsupported
			}
			space = false
		case html.TextToken:
			value := string(tokens.Text())
			if p == nil && strings.TrimSpace(value) != "" {
				return nil, ErrUnsupported
			}
			for _, r := range value {
				idx := len(doc.source)
				doc.source = utf16.AppendRune(doc.source, r)
				if p == nil {
					continue
				}
				// HTML collapses adjacent ASCII spaces, but selected text must
				// still include the original run verbatim.
				if r == ' ' || r == '\n' || r == '\r' || r == '\t' || r == '\f' {
					if space {
						continue
					}
					r = ' '
				}
				space = r == ' '
				p.offsets = append(p.offsets, idx)
				display.WriteRune(r)
			}
		case html.EndTagToken:
			name, _ := tokens.TagName()
			if string(name) != "p" || p == nil || display.Len() == 0 {
				return nil, ErrUnsupported
			}
			p.offsets = append(p.offsets, len(doc.source))
			p.text = display.String()
			doc.paragraphs = append(doc.paragraphs, *p)
			display.Reset()
			p = nil
		default:
			return nil, ErrUnsupported
		}
	}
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
		a.BookAnchor = bookAnchor(d.book, start, end)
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
