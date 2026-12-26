package reader

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"time"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type BookAnchor struct {
	ChapterID            string `json:"chapterId"`
	SegmentID            string `json:"segmentId"`
	ParagraphID          string `json:"paragraphId"`
	TextStartInParagraph int    `json:"textStartInParagraph"`
	TextEndInParagraph   int    `json:"textEndInParagraph,omitempty"`
	TextStartInBook      int    `json:"textStartInBook"`
	TextEndInBook        int    `json:"textEndInBook"`
}

func bookAnchor(book *importer.EpubBookIndex, start, end int) *BookAnchor {
	i := sort.Search(len(book.Paragraphs), func(i int) bool { return book.Paragraphs[i].TextEnd > start })
	if i == len(book.Paragraphs) {
		return nil
	}
	p := book.Paragraphs[i]
	a := &BookAnchor{ChapterID: p.ChapterID, SegmentID: p.SegmentID, ParagraphID: p.ID,
		TextStartInParagraph: start - p.TextStart, TextStartInBook: start, TextEndInBook: end}
	if end <= p.TextEnd {
		a.TextEndInParagraph = end - p.TextStart
	}
	return a
}

func parseBook(article *store.ArticleRecord) (*Document, error) {
	var chapters []importer.EbookChapter
	if article.Ebook == nil || json.Unmarshal(article.Ebook.Chapters, &chapters) != nil || len(chapters) == 0 {
		return nil, ErrUnsupported
	}
	book := importer.BuildEpubBookIndex(article.ID, chapters)
	if len(book.Chapters) != len(chapters) {
		return nil, ErrUnsupported
	}
	doc := &Document{book: &book, source: make([]uint16, 0, book.TextLength)}
	for _, p := range book.Paragraphs {
		if len(doc.source) > 0 {
			doc.source = append(doc.source, '\n', '\n')
		}
		para := paragraph{text: p.Text, offsets: make([]int, 0, p.TextLength+1)}
		for _, r := range p.Text {
			para.offsets = append(para.offsets, len(doc.source))
			doc.source = utf16.AppendRune(doc.source, r)
		}
		para.offsets = append(para.offsets, len(doc.source))
		doc.paragraphs = append(doc.paragraphs, para)
	}
	return doc, nil
}

type blockStyle struct {
	translation            *store.ArticleTranslationSegment
	picture                *picture
	muted                  bool
	font                   s.Attr
	height, margin, indent float32
	runs                   []importer.EbookRun
	start                  int
}

func (v *View) bookStyle(p importer.EpubParaIndex, size float32) blockStyle {
	block := blockStyle{start: p.TextStart, runs: p.Runs, margin: size, height: layoutUnit(size * v.resources.LineHeight)}
	var weight s.Attr
	if len(p.Tag) == 2 && p.Tag[0] == 'h' && p.Tag[1] >= '1' && p.Tag[1] <= '6' {
		i := int(p.Tag[1] - '1')
		size *= []float32{2, 1.5, 1.17, 1, .83, .67}[i]
		block.margin = layoutUnit(size * []float32{.67, .83, 1, 1.33, 1.67, 2.33}[i])
		block.height = float32(math.Round(float64(size * 1.375)))
		weight = s.FontWeight(s.Bold)
	}
	if p.Tag == "figcaption" {
		block.margin = 6
		block.muted = true
		block.height = layoutUnit(size * 1.375)
	}
	if p.Tag == "blockquote" || p.Tag == "figcaption" {
		block.indent = 40
	}
	block.font = s.Of(s.Font("Source Serif 4, Noto Serif SC, Songti SC, Georgia, serif"), s.FontSize(size), s.LineHeight(block.height/size), weight)
	return block
}

type bookPage struct {
	blocks                []paragraph
	chapter, local, count int
	fraction              float64
}

func (p bookPage) start() int { return p.blocks[0].offsets[0] }

func (p bookPage) location() bookPosition {
	return bookPosition{ChapterIndex: p.chapter, ChapterProgress: float64(p.local) / float64(max(1, p.count-1)), BookProgress: p.fraction}
}

type bookPosition struct {
	ChapterIndex                  int
	ChapterProgress, BookProgress float64
}

type bookCursor struct {
	offset int
	page   int
}

type bookView struct {
	pages  *ui.Memo[[]bookPage]
	cursor *ui.Signal[bookCursor]
	index  *ui.Memo[int]
}

func (b *bookView) page() bookPage {
	return b.pages.Get()[b.index.Get()]
}

func (v *View) paginate(ctx *ui.Context, width, height, size float32, media *bookMedia) []bookPage {
	translated := v.translated.Get()
	weights := media.weights
	var pages []bookPage
	shaper := paper{ctx: ctx, size: size}
	var y, margin float32
	next := 0
	for i, ch := range v.doc.book.Chapters {
		first := len(pages)
		newPage := func() {
			pages = append(pages, bookPage{chapter: i, local: len(pages) - first})
			y, margin = 0, 0
		}
		appendText := func(original paragraph, block blockStyle) {
			original.block = &block
			shaper.font = block.font
			para := shaper.wrap(&original, width-2*block.indent)
			text := []rune(para.text)
			var ends []int
			for k, r := range text {
				if r == '\n' {
					ends = append(ends, k)
				}
			}
			ends = append(ends, len(text))
			gap := max(margin, block.margin)
			for line := 0; line < len(ends); {
				left := len(ends) - line
				fit := min(left, int((height-y-gap)/block.height))
				// Match the two-line widows and orphans used for columns.
				if fit == left-1 && left > 2 {
					fit--
				}
				if fit < min(2, left) && y > 0 {
					newPage()
					gap = 0
					continue
				}
				fit = max(1, fit)
				from := 0
				if line > 0 {
					from = ends[line-1] + 1
				}
				to := ends[line+fit-1]
				style := block
				style.margin = gap
				part := paragraph{text: string(text[from:to]), offsets: para.offsets[from : to+1], wrapped: true, block: &style}
				page := &pages[len(pages)-1]
				page.blocks = append(page.blocks, part)
				y += gap + block.height*float32(fit)
				line += fit
				if line < len(ends) {
					newPage()
					gap = 0
				}
			}
			margin = block.margin
		}
		newPage()
		for n := 0; n <= len(ch.ParagraphIDs); n++ {
			at := ch.TextEnd + 1
			if n < len(ch.ParagraphIDs) {
				at = v.doc.book.Paragraphs[next].TextStart - 1
			}
			for _, img := range media.pictures[at] {
				indent := float32(0)
				if img.Figure {
					indent = 40
				}
				h := min(height, img.h*(min(1, (width-indent*2)/img.w)))
				gap := max(size, margin)
				if h+gap+y > height {
					if y > 0 {
						newPage()
					}
					gap = 0
				}
				block := &blockStyle{picture: img, height: h, indent: indent, margin: gap}
				page := &pages[len(pages)-1]
				page.blocks = append(page.blocks, paragraph{wrapped: true, block: block, offsets: []int{at}})
				y += gap + h
				margin = 0
			}
			if n == len(ch.ParagraphIDs) {
				break
			}
			block := v.bookStyle(v.doc.book.Paragraphs[next], size)
			original := v.doc.paragraphs[next]
			next++
			appendText(original, block)
			if seg, ok := translated[original.offsets[0]]; ok {
				para, style := v.translatedParagraph(seg, original.offsets[len(original.offsets)-1], size)
				appendText(para, style)
			}
		}
		count := len(pages) - first
		for k := first; k < len(pages); k++ {
			p := &pages[k]
			p.count = count
			p.fraction = weights[i] + (weights[i+1]-weights[i])*float64(p.local+1)/float64(count)
		}
	}
	return pages
}

func (v *View) openBook(ctx *ui.Context, width func() float32) {
	b := &bookView{}
	v.book = b
	media := v.openMedia()
	size := ctx.Size()
	b.pages = ui.NewMemoFunc(func() []bookPage {
		return v.paginate(ctx, (width()-2)*.84, max(100, size.Get().Height-214), float32(v.fontSize.Get()), media)
	}, nil)
	var saved struct {
		Kind     string
		Progress float64
		bookPosition
	}
	_ = json.Unmarshal(v.opts.Article.ReadingProgress, &saved)
	pages := b.pages.Peek()
	initial := 0
	if saved.Kind == "chapter" {
		for i, p := range pages {
			if p.chapter == saved.ChapterIndex {
				page := int(math.Round(min(1, max(0, saved.ChapterProgress)) * float64(p.count-1)))
				initial = i + page
				break
			}
		}
	} else if saved.Kind == "scroll" {
		i := sort.Search(len(pages), func(i int) bool { return pages[i].fraction >= saved.Progress })
		initial = min(len(pages)-1, i)
	}
	active := ""
	offset := pages[initial].start()
	for _, m := range v.marks.Peek() {
		if m.record.ID == v.initialAnnotation && v.initialAnnotation != "" {
			offset, active = m.anchor.Start, m.record.ID
			break
		}
	}
	v.active = ui.NewSignal(active)
	b.cursor = ui.NewSignal(bookCursor{offset, initial})
	b.index = ui.NewMemo(func() int {
		pages := b.pages.Get()
		// Several full-page illustrations can precede one text offset.
		c := b.cursor.Get()
		if c.page >= 0 && c.page < len(pages) && pages[c.page].start() == c.offset {
			return c.page
		}
		at := c.offset
		return max(0, sort.Search(len(pages), func(i int) bool { return pages[i].start() > at })-1)
	})
	ui.Watch(func() bookPosition { return b.page().location() }, func(p, _ bookPosition) {
		if saved.Kind == "chapter" && p == saved.bookPosition {
			return
		}
		if err := v.opts.SaveProgress(map[string]any{"kind": "chapter", "chapterIndex": p.ChapterIndex, "chapterProgress": p.ChapterProgress, "bookProgress": p.BookProgress}); err != nil {
			v.saveFailed.Set(true)
			return
		}
		saved.Kind, saved.bookPosition = "chapter", p
	})
}

func (v *View) turnTo(page int) {
	b := v.book
	pages := b.pages.Peek()
	if page < 0 || page >= len(pages) || v.composing.Peek() {
		return
	}
	v.dismiss()
	v.active.Set("")
	b.cursor.Set(bookCursor{pages[page].start(), page})
}

func (v *View) pageKey(k ui.KeyEvent) bool {
	if k.Mods != 0 && !(k.Key == ui.KeySpace && k.Mods == ui.Shift) {
		return false
	}
	switch k.Key {
	case ui.KeyHome:
		v.turnTo(0)
	case ui.KeyEnd:
		v.turnTo(len(v.book.pages.Peek()) - 1)
	case ui.KeyLeft, ui.KeyUp, ui.KeyPageUp:
		v.turnTo(v.book.index.Peek() - 1)
	case ui.KeyRight, ui.KeyDown, ui.KeyPageDown, ui.KeySpace:
		delta := 1
		if k.Mods == ui.Shift {
			delta = -1
		}
		v.turnTo(v.book.index.Peek() + delta)
	default:
		return false
	}
	return true
}

func (v *View) bookWheel() func(ui.ScrollEvent) bool {
	var pending float32
	var turned bool
	var last time.Time
	return func(e ui.ScrollEvent) bool {
		if e.Momentum || v.composing.Peek() {
			return true
		}
		if e.Phase == ui.ScrollBegan || time.Since(last) > 180*time.Millisecond {
			turned = false
			pending = 0
		}
		last = time.Now()
		if turned {
			return true
		}
		d := e.DY
		if math.Abs(float64(e.DX)) > math.Abs(float64(d)) {
			d = e.DX
		}
		pending += d
		if math.Abs(float64(pending)) >= 36 {
			delta := 1
			if pending < 0 {
				delta = -1
			}
			v.turnTo(v.book.index.Peek() + delta)
			turned = true
		}
		return true
	}
}

func (v *View) bookControls() {
	b := v.book
	w, t, icons := v.words, v.theme, v.resources.Icons
	v.iconButton(icons.Back, w.T("readerControls.previousPage")).Disabled(func() bool { return b.index.Get() == 0 }).OnClick(func() { v.turnTo(b.index.Peek() - 1) })
	ui.Text(func() string { return fmt.Sprintf("%d / %d", b.index.Get()+1, len(b.pages.Get())) }).Style(s.FontSize(12), s.MinWidth(38), s.TextAlign(s.Center), s.TextColor(t.Muted.Color))
	seek := ui.NewSignal(ui.Untrack(func() float64 { return b.page().fraction }))
	ui.Slider(seek, 0, 1).Label(w.T("readerControls.jumpEbookProgress")).Style(s.Width(94)).Draw(v.seekBar(seek))
	ui.Watch(func() float64 { return b.page().fraction }, func(f, _ float64) { seek.Set(f) })
	ui.Watch(seek.Get, func(f, _ float64) {
		if f == b.page().fraction {
			return
		}
		pages := b.pages.Peek()
		page := sort.Search(len(pages), func(i int) bool { return pages[i].fraction >= f })
		v.turnTo(min(page, len(pages)-1))
	})
	v.iconButton(icons.Back, w.T("readerControls.nextPage")).Style(s.Rotate(180)).Disabled(func() bool { return b.index.Get()+1 >= len(b.pages.Get()) }).OnClick(func() { v.turnTo(b.index.Peek() + 1) })
}

func (p *paragraph) spans() []ui.Span {
	text := []rune(p.text)
	var spans []ui.Span
	at := 0
	for _, run := range p.block.runs {
		start, end := p.span(Anchor{Start: p.block.start + run.Start, End: p.block.start + run.End})
		if end <= start {
			continue
		}
		if at < start {
			spans = append(spans, ui.Span{Text: string(text[at:start])})
		}
		style := s.Italic(run.Italic)
		if run.Href != "" {
			style = s.Of(style, s.Underline(true), s.UnderlineOffset(3))
		}
		if run.Bold {
			style = s.Of(style, s.FontWeight(s.Bold))
		}
		spans = append(spans, ui.Span{Text: string(text[start:end]), Style: style})
		at = end
	}
	if at < len(text) {
		spans = append(spans, ui.Span{Text: string(text[at:])})
	}
	return spans
}

func (v *View) bookHeader() {
	t := v.theme
	article := v.opts.Article
	ui.Row().Style(s.Translate(34, 0), s.Align(s.Center), s.Gap(26), s.MaxWidth(s.Percent(60))).Children(func() {
		if cover := DataImage(article.LeadImageURL); cover != nil {
			w, h := cover.Size()
			ui.Image(cover).Fit(ui.Contain).Style(s.Height(40), s.Width(min(140, 40*float32(w)/float32(h))), s.Radius(4))
		} else {
			ui.Box().Style(s.Width(32), s.Height(40), s.Radius(4), s.Background(s.Hex("#284371")), s.Padding(5, 4)).Children(func() {
				ui.Text(article.Title).Style(s.FontSize(5), s.TextColor(s.Hex("#ffffff")), s.TextAlign(s.Center), s.FontWeight(s.Bold), s.MaxLines(3))
			})
		}
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text(article.Title).Style(s.Font(t.Serif), s.FontWeight(s.Bold), s.FontSize(15), s.MaxLines(1))
			if article.Byline != "" {
				ui.Text(article.Byline).Style(s.FontSize(12), s.TextColor(t.Muted.Color), s.MaxLines(1))
			}
		})
	})
}

func (v *View) chapters() {
	t := v.theme
	size := ui.Current().Size()
	ui.ScrollView().Style(s.MaxHeight(func() float32 { return size.Get().Height - 226 }), s.MinHeight(0)).Children(func() {
		for i, ch := range v.doc.book.Chapters {
			ui.Button("").Label(ch.Title).Style(v.buttonStyle(), s.Radius(8), s.Height(37), s.NoShrink(true), s.Background(func() s.Color {
				if v.book.page().chapter == i {
					return t.Ink.Alpha(.045)
				}
				return s.Transparent
			})).OnClick(func() {
				pages := v.book.pages.Peek()
				v.turnTo(sort.Search(len(pages), func(j int) bool { return pages[j].chapter >= i }))
				v.active.Set("")
				v.toc.Set(false)
				v.dismiss()
			}).Children(func() {
				ui.Box().Style(s.Width(func() float32 {
					if v.book.page().chapter == i {
						return 22
					}
					return 10
				}), s.Height(1), s.Background(func() s.Color {
					if v.book.page().chapter == i {
						return t.Primary.Color
					}
					return t.Edge.Color
				}))
				ui.Text(ch.Title).Style(s.Grow(1), s.MaxLines(1), s.MarginLeft(6), s.FontSize(13), s.TextColor(t.Ink.Color))
				ui.Text(func() string {
					n := 0
					for _, m := range v.marks.Get() {
						if m.anchor.Start >= ch.TextStart && m.anchor.Start < ch.TextEnd {
							n++
						}
					}
					if n == 0 {
						return ""
					}
					return fmt.Sprint(n)
				}).Style(s.FontSize(12), s.TextColor(t.Muted.Color))
			})
		}
	})
}

func (v *View) seekBar(seek *ui.Signal[float64]) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, r ui.Rect) {
		t := v.theme
		x, y := r.X+10+(r.W-20)*float32(seek.Peek()), r.Y+r.H/2
		p.Fill(ui.Rect{X: r.X, Y: y - 2, W: r.W, H: 4}, t.Ink.Alpha(.09), 2)
		p.Fill(ui.Rect{X: r.X, Y: y - 2, W: x - r.X, H: 4}, t.Ink.Color, 2)
		knob := ui.Rect{X: x - 6, Y: y - 6, W: 12, H: 12}
		p.Shadow(knob, 6, 0, 2, 5, 0, t.Shadow.Alpha(.3))
		p.Fill(knob, t.Ink.Color, 6)
		p.Border(knob, t.Panel.Color, 1, 6)
	}
}
