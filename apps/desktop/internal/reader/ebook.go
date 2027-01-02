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
	ParagraphID          string `json:"paragraphId"`
	TextStartInParagraph int    `json:"textStartInParagraph"`
	TextEndInParagraph   int    `json:"textEndInParagraph,omitempty"`
	TextStartInBook      int    `json:"textStartInBook"`
	TextEndInBook        int    `json:"textEndInBook"`
}

func (a *Anchor) locateBook(book *importer.EpubBookIndex) {
	start, end := a.Start, a.End
	i := sort.Search(len(book.Paragraphs), func(i int) bool { return book.Paragraphs[i].TextEnd > start })
	if i == len(book.Paragraphs) {
		return
	}
	p := book.Paragraphs[i]
	a.SegmentID = p.SegmentID
	a.BookAnchor = &BookAnchor{ChapterID: p.ChapterID, ParagraphID: p.ID,
		TextStartInParagraph: start - p.TextStart, TextStartInBook: start, TextEndInBook: end}
	if end <= p.TextEnd {
		a.TextEndInParagraph = end - p.TextStart
	}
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
	article                *articleBlock
	size                   float32
	labelGap, emojiSpacing float32
	columns                s.TrackList
	translation            *translationBlockStyle
	picture                *picture
	muted                  bool
	font                   s.Attr
	height, margin, indent float32
	runs                   []importer.TextRun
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
	block.size = size
	block.font = s.Of(s.Font("Source Serif 4, Noto Serif SC, Songti SC, Georgia, serif"), s.FontSize(size), s.LineHeight(block.height/size), weight)
	return block
}

func (b *blockStyle) scriptMetrics() (size, raise, lower float32) {
	if b.article != nil {
		return b.size * .75, b.size * .375, b.size * .1875
	}
	return b.size * 5 / 6, layoutUnit(b.size/3 + .5), layoutUnit(b.size/5 + .5)
}

type bookLine struct {
	end      int
	height   float32
	sup, sub bool
}

func (p *paper) bookLines(para *paragraph, text []rune) []bookLine {
	b := para.block
	var lines []bookLine
	for i, r := range text {
		if r == '\n' {
			lines = append(lines, bookLine{end: i, height: b.height})
		}
	}
	lines = append(lines, bookLine{end: len(text), height: b.height})
	var up, down float32
	for _, run := range b.runs {
		if run.Script == "" {
			continue
		}
		if up == 0 && down == 0 {
			// In an EPUB the raised and lowered runs can extend the line
			// on either side of its baseline. Blink snaps the font metrics
			// to half pixels before distributing the line's leading.
			baseline := func(size, height float32) float32 {
				line := p.ctx.ShapeText("H", s.Of(b.font, s.FontSize(size)), 0).Lines[0]
				a, d := math.Round(float64(line.Ascent)*2)/2, math.Round(float64(line.Descent)*2)/2
				return float32(a + math.Floor(float64(height)-a-d)/2)
			}
			size, raise, lower := b.scriptMetrics()
			height := layoutUnit(size * b.height / b.size)
			diff := baseline(b.size, b.height) - baseline(size, height)
			up, down = max(0, raise-diff), max(0, lower+diff+height-b.height)
		}
		start, end := para.span(Anchor{Start: b.start + run.Start, End: b.start + run.End})
		for i := range lines {
			l := &lines[i]
			if l.end >= start {
				if run.Script == "sup" && !l.sup {
					l.sup = true
					l.height += up
				}
				if run.Script == "sub" && !l.sub {
					l.sub = true
					l.height += down
				}
			}
			if l.end >= end {
				break
			}
		}
	}
	return lines
}

type bookPage struct {
	split                 int
	gutter                float32
	blocks                []paragraph
	chapter, local, count int
	fallbackStart         int
	fraction              float64
}

func (p bookPage) start() int {
	if len(p.blocks) == 0 {
		return p.fallbackStart
	}
	return p.blocks[0].offsets[0]
}

func (p bookPage) location() bookPosition {
	return bookPosition{ChapterIndex: p.chapter, ChapterProgress: float64(p.local) / float64(max(1, p.count-1)), BookProgress: p.fraction}
}

type bookPosition struct {
	ChapterIndex                  int
	ChapterProgress, BookProgress float64
}

type bookCursor struct {
	chapter int
	offset  int
	local   int
}

type bookLayoutSpec struct {
	column float32
	height float32
	size   float32
	gutter float32
}

type chapterCacheKey struct {
	chapter int
	spec    bookLayoutSpec
	trVer   uint64
}

type bookView struct {
	view         *View
	ctx          *ui.Context
	media        *bookMedia
	paraStarts   []int
	layout       *ui.Memo[bookLayoutSpec]
	trVer        *ui.Memo[uint64]
	cache        *lruCache[chapterCacheKey, []bookPage]
	cursor       *ui.Signal[bookCursor]
	chapter      *ui.Memo[int]
	chapterPages *ui.Memo[[]bookPage]
	localIndex   *ui.Memo[int]
}

func (b *bookView) page() bookPage {
	pages := b.chapterPages.Get()
	return pages[b.localIndex.Get()]
}

func (b *bookView) chapterForOffset(offset int) int {
	chapters := b.view.doc.book.Chapters
	i := sort.Search(len(chapters), func(i int) bool { return chapters[i].TextEnd > offset })
	if i >= len(chapters) {
		return len(chapters) - 1
	}
	return i
}

func (b *bookView) jumpToOffset(offset int) {
	b.cursor.Set(bookCursor{chapter: b.chapterForOffset(offset), offset: offset, local: -1})
}

func (b *bookView) jumpToChapterOffset(chapter, offset int) {
	b.cursor.Set(bookCursor{chapter: chapter, offset: offset, local: -1})
}

func (b *bookView) chapterHasTranslation(ch int, translated map[int]store.ArticleTranslationSegment) bool {
	if len(translated) == 0 {
		return false
	}
	c := b.view.doc.book.Chapters[ch]
	for offset := range translated {
		if offset >= c.TextStart && offset <= c.TextEnd {
			return true
		}
	}
	return false
}

func (b *bookView) pagesForChapter(ch int, spec bookLayoutSpec, translated map[int]store.ArticleTranslationSegment, trVer uint64) []bookPage {
	ver := uint64(0)
	if b.chapterHasTranslation(ch, translated) {
		ver = trVer
	}
	key := chapterCacheKey{chapter: ch, spec: spec, trVer: ver}
	if cached, ok := b.cache.get(key); ok {
		return cached
	}
	pages := b.view.paginateChapter(b.ctx, ch, b.paraStarts[ch], spec.column, spec.height, spec.size, spec.gutter, b.media, translated)
	b.cache.put(key, pages, 0)
	return pages
}

func (b *bookView) peekChapterPages(ch int) []bookPage {
	return b.pagesForChapter(ch, b.layout.Peek(), b.view.translated.Peek(), b.trVer.Peek())
}

func (v *View) paginateChapter(ctx *ui.Context, chIdx, paraStart int, width, height, size, gutter float32, media *bookMedia, translated map[int]store.ArticleTranslationSegment) []bookPage {
	ch := v.doc.book.Chapters[chIdx]
	weights := media.weights
	var pages []bookPage
	shaper := paper{ctx: ctx}
	var y, margin float32
	next := paraStart

	newColumn := func() {
		y, margin = 0, 0
		if gutter > 0 && len(pages) > 0 {
			page := &pages[len(pages)-1]
			if page.split == 0 {
				page.split = len(page.blocks)
				return
			}
		}
		pages = append(pages, bookPage{chapter: chIdx, local: len(pages), gutter: gutter, fallbackStart: ch.TextStart})
	}
	appendText := func(original paragraph, block blockStyle) {
		original.block = &block
		spaceX, spaceY := float32(0), float32(0)
		if tr := block.translation; tr != nil {
			spaceX, spaceY = tr.spaceX, tr.spaceY
		}
		para := shaper.wrap(&original, width-2*block.indent-spaceX)
		text := []rune(para.text)
		lines := shaper.bookLines(para, text)
		gap := max(margin, block.margin)
		for line := 0; line < len(lines); {
			left := len(lines) - line
			fit := 0
			remaining := height - y - gap - spaceY
			for fit < left && remaining >= lines[line+fit].height {
				remaining -= lines[line+fit].height
				fit++
			}
			// Match the two-line widows and orphans used for columns.
			if fit == left-1 && left > 2 {
				fit--
			}
			if fit < min(2, left) && y > 0 {
				newColumn()
				gap = 0
				continue
			}
			for limit := line + max(1, fit); line < limit; {
				nextLine := line + 1
				for nextLine < limit && lines[nextLine].height == lines[line].height {
					nextLine++
				}
				from := 0
				if line > 0 {
					from = lines[line-1].end + 1
				}
				to := lines[nextLine-1].end
				style := block
				style.margin = gap
				if h := lines[line].height; h != style.height {
					style.height = h
					style.font = s.Of(style.font, s.LineHeight(h/style.size))
				}
				part := paragraph{text: string(text[from:to]), offsets: para.offsets[from : to+1], wrapped: true, block: &style}
				page := &pages[len(pages)-1]
				page.blocks = append(page.blocks, part)
				y += gap + spaceY + style.height*float32(nextLine-line)
				gap = 0
				line = nextLine
			}
			if line < len(lines) {
				newColumn()
				gap = 0
			}
		}
		margin = block.margin
	}

	newColumn()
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
					newColumn()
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
	count := len(pages)
	for k := range pages {
		p := &pages[k]
		if gutter > 0 && p.split == 0 {
			p.split = len(p.blocks)
		}
		p.count = count
		p.fraction = weights[chIdx] + (weights[chIdx+1]-weights[chIdx])*float64(p.local+1)/float64(count)
	}
	return pages
}

func (v *View) openBook(ctx *ui.Context, width func() float32, spread func() bool) {
	chapters := v.doc.book.Chapters
	paraStarts := make([]int, len(chapters))
	offsetIdx := 0
	for i, ch := range chapters {
		paraStarts[i] = offsetIdx
		offsetIdx += len(ch.ParagraphIDs)
	}
	media := v.openMedia()
	size := ctx.Size()

	b := &bookView{
		view:       v,
		ctx:        ctx,
		media:      media,
		paraStarts: paraStarts,
		cache:      newLRU[chapterCacheKey, []bookPage](16, 0),
	}
	v.book = b
	b.layout = ui.NewMemo(func() bookLayoutSpec {
		inner := width() - 2
		column, gutter := inner*.84, float32(0)
		if spread() {
			gutter = inner * .08
			column = (column - gutter) / 2
		}
		return bookLayoutSpec{
			column: column,
			height: max(100, size.Get().Height-214),
			size:   float32(v.fontSize.Get()),
			gutter: gutter,
		}
	})
	var trSeq uint64
	b.trVer = ui.NewMemo(func() uint64 {
		v.translated.Get()
		trSeq++
		return trSeq
	})

	var saved struct {
		Kind     string
		Progress float64
		bookPosition
	}
	_ = json.Unmarshal(v.opts.Article.ReadingProgress, &saved)

	initialChapter := 0
	initialLocal := 0
	if saved.Kind == "chapter" && saved.ChapterIndex >= 0 && saved.ChapterIndex < len(chapters) {
		initialChapter = saved.ChapterIndex
		chPages := b.peekChapterPages(initialChapter)
		initialLocal = int(math.Round(min(1, max(0, saved.ChapterProgress)) * float64(len(chPages)-1)))
	} else if saved.Kind == "scroll" {
		ch := sort.Search(len(chapters), func(i int) bool { return media.weights[i+1] >= saved.Progress })
		initialChapter = min(len(chapters)-1, ch)
		chPages := b.peekChapterPages(initialChapter)
		i := sort.Search(len(chPages), func(i int) bool { return chPages[i].fraction >= saved.Progress })
		initialLocal = min(len(chPages)-1, i)
	}
	chPages := b.peekChapterPages(initialChapter)
	cursor := bookCursor{chapter: initialChapter, offset: chPages[initialLocal].start(), local: initialLocal}
	active := ""
	for _, m := range v.marks.Peek() {
		if m.record.ID == v.initialAnnotation && v.initialAnnotation != "" {
			cursor = bookCursor{chapter: b.chapterForOffset(m.anchor.Start), offset: m.anchor.Start, local: -1}
			active = m.record.ID
			break
		}
	}
	v.active = ui.NewSignal(active)
	b.cursor = ui.NewSignal(cursor)
	b.chapter = ui.NewMemo(func() int {
		return b.cursor.Get().chapter
	})
	b.chapterPages = ui.NewMemoFunc(func() []bookPage {
		ch := b.chapter.Get()
		spec := b.layout.Get()
		ver := b.trVer.Get()
		return b.pagesForChapter(ch, spec, v.translated.Peek(), ver)
	}, nil)
	b.localIndex = ui.NewMemo(func() int {
		pages := b.chapterPages.Get()
		if len(pages) == 0 {
			return 0
		}
		// Several full-page illustrations can precede one text offset.
		c := b.cursor.Get()
		if c.local >= 0 && c.local < len(pages) && pages[c.local].start() == c.offset {
			return c.local
		}
		return max(0, sort.Search(len(pages), func(i int) bool { return pages[i].start() > c.offset })-1)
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

func (v *View) turnToChapterPage(ch, local int) {
	b := v.book
	chapters := v.doc.book.Chapters
	if ch < 0 || ch >= len(chapters) || v.composing.Peek() {
		return
	}
	pages := b.peekChapterPages(ch)
	if local < 0 || local >= len(pages) {
		return
	}
	v.dismiss()
	v.active.Set("")
	b.cursor.Set(bookCursor{chapter: ch, offset: pages[local].start(), local: local})
}

func (v *View) stepBookPage(delta int) {
	b := v.book
	if delta == 0 || v.composing.Peek() {
		return
	}
	ch := b.chapter.Peek()
	pages := b.chapterPages.Peek()
	local := b.localIndex.Peek() + delta
	if local >= 0 && local < len(pages) {
		v.turnToChapterPage(ch, local)
		return
	}
	if delta > 0 {
		if ch+1 < len(v.doc.book.Chapters) {
			v.turnToChapterPage(ch+1, 0)
		}
		return
	}
	if ch > 0 {
		prevPages := b.peekChapterPages(ch - 1)
		v.turnToChapterPage(ch-1, len(prevPages)-1)
	}
}

func (v *View) pageKey(k ui.KeyEvent) bool {
	if k.Mods != 0 && !(k.Key == ui.KeySpace && k.Mods == ui.Shift) {
		return false
	}
	switch k.Key {
	case ui.KeyHome:
		v.turnToChapterPage(0, 0)
	case ui.KeyEnd:
		lastCh := len(v.doc.book.Chapters) - 1
		lastPages := v.book.peekChapterPages(lastCh)
		v.turnToChapterPage(lastCh, len(lastPages)-1)
	case ui.KeyLeft, ui.KeyUp, ui.KeyPageUp:
		v.stepBookPage(-1)
	case ui.KeyRight, ui.KeyDown, ui.KeyPageDown, ui.KeySpace:
		delta := 1
		if k.Mods == ui.Shift {
			delta = -1
		}
		v.stepBookPage(delta)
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
			v.stepBookPage(delta)
			turned = true
		}
		return true
	}
}

func (v *View) bookControls() {
	b := v.book
	w, t, icons := v.words, v.theme, v.resources.Icons
	v.tool(icons.Back, 17, w.T("readerControls.previousPage")).OnClick(func() { v.stepBookPage(-1) })
	ui.Text(func() string {
		p := b.page()
		return fmt.Sprintf("%d / %d", p.local+1, p.count)
	}).Style(s.FontSize(11), s.FontWeight(s.Medium), s.MinWidth(58), s.TextAlign(s.Center), s.TextColor(t.Muted.Color))
	seek := ui.NewSignal(ui.Untrack(func() float64 { return b.page().fraction }))
	v.pageSlider(w.T("readerControls.jumpEbookProgress"), seek, 0, 1, 0).Style(s.Width(92))
	ui.Watch(func() float64 { return b.page().fraction }, func(f, _ float64) { seek.Set(f) })
	ui.Watch(seek.Get, func(f, _ float64) {
		if f == b.page().fraction {
			return
		}
		chapters := v.doc.book.Chapters
		ch := sort.Search(len(chapters), func(i int) bool { return b.media.weights[i+1] >= f })
		ch = min(ch, len(chapters)-1)
		pages := b.peekChapterPages(ch)
		local := sort.Search(len(pages), func(i int) bool { return pages[i].fraction >= f })
		v.turnToChapterPage(ch, min(local, len(pages)-1))
	})
	v.tool(icons.Back, 17, w.T("readerControls.nextPage")).Style(s.Rotate(180)).OnClick(func() { v.stepBookPage(1) })
}

func (p *paragraph) eachSpan(visit func(ui.Span, importer.TextRun)) {
	text := []rune(p.text)
	at := 0
	for _, run := range p.block.runs {
		start, end := p.span(Anchor{Start: p.block.start + run.Start, End: p.block.start + run.End})
		if end <= start {
			continue
		}
		if at < start {
			visit(ui.Span{Text: string(text[at:start])}, importer.TextRun{})
		}
		style := s.Italic(run.Italic)
		if run.Href != "" {
			style = s.Of(style, s.Underline(true), s.UnderlineOffset(3))
		}
		if run.Bold {
			weight := s.FontWeight(s.Bold)
			if p.block.article != nil {
				weight = s.FontWeight(s.Semibold)
			}
			style = s.Of(style, weight)
		}
		if run.Strike {
			style = s.Of(style, s.Strikethrough(true))
		}
		if run.Code {
			size := p.block.size * .84
			style = s.Of(style, s.Font("JetBrains Mono"), s.FontSize(size), s.MarginX(.3*size), s.Padding(.08*size, .3*size), s.Background(s.RGBA(67, 54, 42, .06)), s.Radius(4))
		}
		if run.Script != "" {
			size, raise, lower := p.block.scriptMetrics()
			if run.Script == "sub" {
				raise = -lower
			}
			style = s.Of(style, s.FontSize(size), s.BaselineShift(raise))
		}
		if p.block.labelGap > 0 && at == 0 {
			style = s.Of(style, s.MarginRight(p.block.labelGap))
		}
		visit(ui.Span{Text: string(text[start:end]), Style: style}, run)
		at = end
	}
	if at < len(text) {
		visit(ui.Span{Text: string(text[at:])}, importer.TextRun{})
	}
}

func (v *View) bookEdges(sheet ui.Element) {
	p, t := v.paper, v.theme
	direction := func(x float32) int {
		width := sheet.Bounds().W - 2
		edge := min(120, max(48, width*.12))
		switch {
		case x >= 1 && x <= 1+edge:
			return -1
		case x >= width+1-edge && x <= width+1:
			return 1
		}
		return 0
	}
	p.clickEdge = func(pt ui.Point) {
		if delta := direction(pt.X - sheet.Bounds().X); delta != 0 {
			v.stepBookPage(delta)
		}
	}
	hover := ui.NewSignal(0)
	sheet.OnPointer(v.paperPointer(p)).OnPointerMove(func(x, _ float32) { hover.Set(direction(x)) }).OnHover(func(on bool) {
		if !on {
			hover.Set(0)
		}
	})
	ui.Dynamic(func() {
		side := hover.Get()
		if side == 0 || v.selection.Get() != nil || p.scope.Selecting() {
			return
		}
		position := s.Left(10)
		rotation := float32(0)
		if side > 0 {
			position = s.Right(10)
			rotation = 180
		}
		ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), position, s.Top(s.Percent(50)), s.TranslatePercent(0, -50), s.Width(38), s.Height(54), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(t.Ink.Alpha(.12)), s.Background(v.paperTone.Get().Value.Alpha(.76)), s.Shadow(s.BoxShadow{Y: 3, Blur: 10, Color: t.Shadow.Alpha(.1)}), s.Opacity(.72)).Children(func() {
			ui.Icon(v.resources.Icons.Back.SVG).Style(s.Width(24), s.Height(24), s.TextColor(t.Ink.Color), s.Rotate(rotation))
		})
	})
}
