package reader

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/assistant"
)

func buildArticleTextSnapshot(doc *Document) assistant.ArticleTextSnapshot {
	snapshot := assistant.ArticleTextSnapshot{Text: doc.slice(0, len(doc.source)), Sections: []assistant.ArticleTextSection{}}
	if doc.book != nil {
		for _, ch := range doc.book.Chapters {
			snapshot.Sections = append(snapshot.Sections, assistant.ArticleTextSection{ID: ch.ID, Title: ch.Title, Start: ch.TextStart, End: ch.TextEnd})
		}
		return snapshot
	}
	for i, h := range doc.headings {
		if h.title == "" || h.start < 0 || h.start >= len(doc.source) {
			continue
		}
		at := h.start
		for j := len(snapshot.Sections) - 1; j >= 0; j-- {
			sec := &snapshot.Sections[j]
			if sec.Depth < h.depth {
				break
			}
			sec.End = min(sec.End, at)
		}
		snapshot.Sections = append(snapshot.Sections, assistant.ArticleTextSection{
			ID: fmt.Sprintf("h%d", i), Title: h.title, Depth: h.depth, Start: at, End: len(doc.source),
		})
	}
	return snapshot
}

// Passage links use the original text. The renderer may collapse spaces,
// wrap lines or insert translations without changing those offsets.
func (v *View) syncArticleText() {
	if v.opts.Invoke == nil || v.opts.Article == nil || len(v.doc.source) == 0 {
		return
	}
	reqCtx := v.remoteCtx
	if reqCtx == nil {
		reqCtx = context.Background()
	}
	doc := v.doc
	invoke := v.opts.Invoke
	articleID := v.opts.Article.ID
	go func() {
		if reqCtx.Err() != nil {
			return
		}
		snapshot := buildArticleTextSnapshot(doc)
		if reqCtx.Err() != nil || strings.TrimSpace(snapshot.Text) == "" {
			return
		}
		_, _ = invoke(reqCtx, "assistant:save-article-text", map[string]any{"articleId": articleID, "snapshot": snapshot})
	}()
}

func indexUnits(text, title []uint16, from int) int {
	for i := from; i+len(title) <= len(text); i++ {
		if slices.Equal(text[i:i+len(title)], title) {
			return i
		}
	}
	return -1
}

func (v *View) saveArticleText(snapshot assistant.ArticleTextSnapshot) {
	if strings.TrimSpace(snapshot.Text) == "" || v.opts.Invoke == nil || v.opts.Article == nil {
		return
	}
	reqCtx := v.remoteCtx
	if reqCtx == nil {
		reqCtx = context.Background()
	}
	if reqCtx.Err() != nil {
		return
	}
	invoke := v.opts.Invoke
	articleID := v.opts.Article.ID
	go func() {
		if reqCtx.Err() != nil {
			return
		}
		_, _ = invoke(reqCtx, "assistant:save-article-text", map[string]any{"articleId": articleID, "snapshot": snapshot})
	}()
}

func (p *pdfView) indexPages(pages [][]uint16) assistant.ArticleTextSnapshot {
	var text []uint16
	bounds := make([]pdfTextRange, len(pages))
	for i, page := range pages {
		if i > 0 {
			text = append(text, '\n', '\n')
		}
		header := p.words.T("pdfReader.pageLabel", "page", i+1)
		text = append(text, utf16.Encode([]rune(header))...)
		text = append(text, '\n')
		bounds[i] = pdfTextRange{len(text), len(text) + len(page)}
		text = append(text, page...)
	}
	p.doc.source = text
	p.searchText.Set(bounds)
	snapshot := assistant.ArticleTextSnapshot{Text: string(utf16.Decode(text)), Sections: []assistant.ArticleTextSection{}}
	if len(p.file.Bookmarks) > 0 {
		next := map[int]int{}
		for i, mark := range p.file.Bookmarks {
			page := mark.Page
			title := utf16.Encode([]rune(mark.Title))
			start := indexUnits(pages[page], title, next[page])
			if start < 0 {
				start = indexUnits(pages[page], title, 0)
			}
			if start < 0 {
				start = min(next[page], len(pages[page]))
			}
			next[page] = start + len(title)
			id := fmt.Sprintf("pdf-bookmark-%d-%d-%d", page+1, start, i)
			snapshot.Sections = append(snapshot.Sections, assistant.ArticleTextSection{ID: id, Title: mark.Title, Start: bounds[page].start + start})
		}
		slices.SortStableFunc(snapshot.Sections, func(a, b assistant.ArticleTextSection) int { return a.Start - b.Start })
		end := len(text)
		for i := len(snapshot.Sections) - 1; i >= 0; i-- {
			s := &snapshot.Sections[i]
			s.End = end
			end = s.Start
		}
		snapshot.Sections = slices.DeleteFunc(snapshot.Sections, func(s assistant.ArticleTextSection) bool { return s.Start == s.End })
		if len(snapshot.Sections) > 0 {
			return snapshot
		}
	}
	for start := 0; start < len(pages); start += 5 {
		end := min(start+5, len(pages))
		first, last := start, end-1
		empty := func(i int) bool { return strings.TrimSpace(string(utf16.Decode(pages[i]))) == "" }
		for first <= last && empty(first) {
			first++
		}
		for last >= first && empty(last) {
			last--
		}
		if first > last {
			continue
		}
		title := p.words.T("pdfReader.pageRange", "start", start+1, "end", end)
		if end == start+1 {
			title = p.words.T("pdfReader.pageLabel", "page", end)
		}
		snapshot.Sections = append(snapshot.Sections, assistant.ArticleTextSection{ID: fmt.Sprintf("pdf-pages-%d-%d", start+1, end), Title: title, Start: bounds[first].start, End: bounds[last].end})
	}
	return snapshot
}
