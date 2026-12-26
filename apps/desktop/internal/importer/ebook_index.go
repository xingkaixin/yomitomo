package importer

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"

	"golang.org/x/net/html"
)

type EpubBookIndex struct {
	Version    int                `json:"version"`
	ArticleID  string             `json:"articleId"`
	TextLength int                `json:"textLength"`
	Chapters   []EpubChapterIndex `json:"chapters"`
	Segments   []EpubSegmentIndex `json:"segments"`
	Paragraphs []EpubParaIndex    `json:"paragraphs"`
}

type EpubTextRange struct {
	ID           string `json:"id"`
	TextStart    int    `json:"textStart"`
	TextEnd      int    `json:"textEnd"`
	TextLength   int    `json:"textLength"`
	PreviewStart string `json:"previewStart"`
	PreviewEnd   string `json:"previewEnd"`
}

type EpubImage struct {
	Before int
	Alt    string
	Figure bool
}

type EpubChapterIndex struct {
	Images  []EpubImage    `json:"-"`
	Targets map[string]int `json:"-"`
	EpubTextRange
	Title        string   `json:"title"`
	Href         string   `json:"href,omitempty"`
	IndexInBook  int      `json:"indexInBook"`
	SegmentIDs   []string `json:"segmentIds"`
	ParagraphIDs []string `json:"paragraphIds"`
}

type EpubSegmentIndex struct {
	EpubTextRange
	ChapterID      string   `json:"chapterId"`
	IndexInChapter int      `json:"indexInChapter"`
	ParagraphIDs   []string `json:"paragraphIds"`
}

type EpubParaIndex struct {
	HasCode bool `json:"-"`
	EpubTextRange
	ChapterID      string    `json:"chapterId"`
	SegmentID      string    `json:"segmentId"`
	IndexInChapter int       `json:"indexInChapter"`
	IndexInSegment int       `json:"indexInSegment"`
	Text           string    `json:"-"`
	Tag            string    `json:"-"`
	Runs           []TextRun `json:"-"`
}

type TextRun struct {
	Start, End   int
	Bold, Italic bool
	Code, Strike bool
	Href         string
	Script       string
}

func (run TextRun) Styled() bool {
	return run.Bold || run.Italic || run.Code || run.Strike || run.Href != "" || run.Script != ""
}

// The reader's DOM index uses textContent, not innerText. Inline tags do
// not introduce spaces and the two newlines between blocks count in anchors.
func ebookBlocks(raw string, chapter *EpubChapterIndex) []EpubParaIndex {
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		return nil
	}
	return chapterBlocks(doc, chapter)
}

func chapterBlocks(doc *html.Node, chapter *EpubChapterIndex) []EpubParaIndex {
	isBlock := func(n *html.Node) bool {
		if n.Type != html.ElementNode {
			return false
		}
		switch n.Data {
		case "h1", "h2", "h3", "h4", "h5", "h6", "p", "li", "blockquote", "pre", "figcaption", "td", "th":
			return true
		}
		return false
	}
	var blocks []EpubParaIndex
	at := 0
	// A reference can point inside a paragraph that spans several pages.
	// Record its UTF-16 position while normalizing that paragraph's text.
	target := func(node *html.Node, pos int) {
		if chapter == nil || node.Type != html.ElementNode {
			return
		}
		id := attrVal(node, "id")
		if id == "" && node.Data == "a" {
			id = attrVal(node, "name")
		}
		if id == "" {
			return
		}
		if chapter.Targets == nil {
			chapter.Targets = map[string]int{}
		}
		if _, ok := chapter.Targets[id]; !ok {
			chapter.Targets[id] = at + pos
		}
	}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if chapter != nil && node.Type == html.ElementNode {
			target(node, 0)
			if node.Data == "img" || node.Data == "image" {
				chapter.Images = append(chapter.Images, EpubImage{Before: len(blocks), Alt: attrVal(node, "alt"), Figure: node.Parent != nil && node.Parent.Data == "figure"})
			}
		}
		if isBlock(node) {
			childBlock := false
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				if isBlock(child) {
					childBlock = true
					break
				}
			}
			if !childBlock {
				if p := ebookParagraph(node, target); p.Text != "" {
					blocks = append(blocks, p)
					at += p.TextLength + 2
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	if len(blocks) == 0 {
		if p := ebookParagraph(doc, target); p.Text != "" {
			blocks = append(blocks, p)
		}
	}
	return blocks
}

func chapterTextLength(doc *html.Node) int {
	n := 0
	for i, block := range chapterBlocks(doc, nil) {
		if i > 0 {
			n += 2
		}
		for _, r := range block.Text {
			n += utf16.RuneLen(r)
		}
	}
	return n
}

func ebookParagraph(node *html.Node, target func(*html.Node, int)) EpubParaIndex {
	p := EpubParaIndex{Tag: node.Data}
	var text strings.Builder
	pos, space := 0, false
	var walk func(*html.Node, TextRun)
	walk = func(n *html.Node, run TextRun) {
		if n.Type == html.TextNode {
			run.Start = pos
			for _, r := range n.Data {
				if unicode.IsSpace(r) || r == '\ufeff' {
					space = pos > 0
					continue
				}
				if space {
					text.WriteByte(' ')
					pos++
					space = false
				}
				text.WriteRune(r)
				pos += utf16.RuneLen(r)
			}
			if pos > run.Start && run.Styled() {
				run.End = pos
				p.Runs = append(p.Runs, run)
			}
			return
		}
		offset := pos
		if space {
			offset++
		}
		target(n, offset)
		switch n.Data {
		case "sup", "sub":
			run.Script = n.Data
		case "b", "strong":
			run.Bold = true
		case "i", "em":
			run.Italic = true
		case "kbd", "code", "pre", "samp":
			p.HasCode = true
		case "a":
			run.Href = attrVal(n, "href")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, run)
		}
	}
	walk(node, TextRun{})
	p.Text, p.TextLength = text.String(), pos
	return p
}

// BuildEpubBookIndex follows packages/core/src/epub/ebook-index.ts. File
// offsets and previews are UTF-16 units in both directions across the two apps.
func BuildEpubBookIndex(articleID string, chapters []EbookChapter) EpubBookIndex {
	index := EpubBookIndex{Version: 1, ArticleID: articleID, Chapters: []EpubChapterIndex{}, Segments: []EpubSegmentIndex{}, Paragraphs: []EpubParaIndex{}}
	for i, chapter := range chapters {
		if chapter.ID == "" {
			chapter.ID = fmt.Sprintf("chapter-%d", i+1)
		}
		ch := EpubChapterIndex{EpubTextRange: EpubTextRange{ID: chapter.ID}, Title: chapter.Title, Href: chapter.Href, IndexInBook: i}
		blocks := ebookBlocks(chapter.HTML, &ch)
		if len(blocks) == 0 {
			continue
		}
		if len(index.Chapters) > 0 {
			index.TextLength += 2
		}
		ch.TextStart = index.TextLength
		var segment *EpubSegmentIndex
		for n, p := range blocks {
			if n > 0 {
				index.TextLength += 2
			}
			units := utf16.Encode([]rune(p.Text))
			p.ID = fmt.Sprintf("%s-paragraph-%d", ch.ID, n+1)
			p.TextStart, p.TextLength = index.TextLength, len(units)
			index.TextLength += p.TextLength
			p.TextEnd = index.TextLength
			p.PreviewStart = string(utf16.Decode(units[:min(80, len(units))]))
			p.PreviewEnd = string(utf16.Decode(units[max(0, len(units)-80):]))
			if segment == nil || segment.TextLength >= 900 && p.TextEnd-segment.TextStart > 2800 {
				id := fmt.Sprintf("%s-segment-%d", ch.ID, len(ch.SegmentIDs)+1)
				index.Segments = append(index.Segments, EpubSegmentIndex{EpubTextRange: EpubTextRange{ID: id, TextStart: p.TextStart, PreviewStart: p.PreviewStart}, IndexInChapter: len(ch.SegmentIDs), ChapterID: ch.ID})
				segment = &index.Segments[len(index.Segments)-1]
				ch.SegmentIDs = append(ch.SegmentIDs, id)
			}
			p.ChapterID, p.SegmentID = ch.ID, segment.ID
			p.IndexInChapter, p.IndexInSegment = n, len(segment.ParagraphIDs)
			segment.TextEnd, segment.TextLength = p.TextEnd, p.TextEnd-segment.TextStart
			segment.PreviewEnd = p.PreviewEnd
			segment.ParagraphIDs = append(segment.ParagraphIDs, p.ID)
			ch.ParagraphIDs = append(ch.ParagraphIDs, p.ID)
			if n == 0 {
				ch.PreviewStart = p.PreviewStart
			}
			ch.PreviewEnd = p.PreviewEnd
			index.Paragraphs = append(index.Paragraphs, p)
		}
		ch.TextEnd, ch.TextLength = index.TextLength, index.TextLength-ch.TextStart
		index.Chapters = append(index.Chapters, ch)
	}
	return index
}
