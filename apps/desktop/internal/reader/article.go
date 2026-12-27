package reader

import (
	"bytes"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type articleContent struct {
	targets      map[string]int
	translations []translationBlock
}

type heading struct {
	title        string
	start, depth int
}

type articleBlock struct {
	table        *articleTable
	local        *Document
	tag          string
	nested       bool
	quote        bool
	continuation bool
	list         int
	first, last  bool
	label        string
	image        ui.ImageSource
	imageURL     string
	imgW, imgH   float32
	alt          string
}

type articleParser struct {
	doc                   *Document
	baseURL               *url.URL
	text                  strings.Builder
	offsets               []int
	runs                  []importer.TextRun
	space                 bool
	web, inBlock, hasCode bool
	blockIndex            int
}

var chapterPattern = regexp.MustCompile(`^(?:第?[一二三四五六七八九十百]+|[0-9]+)[、.．]`)

func parseArticleBaseURL(article *store.ArticleRecord) *url.URL {
	for _, raw := range []string{article.CanonicalURL, article.URL} {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			return u
		}
	}
	return nil
}

func parseArticle(article *store.ArticleRecord) (*Document, error) {
	raw := article.ContentHTML
	if raw == "" {
		raw = "<p>" + html.EscapeString(article.Excerpt) + "</p>"
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	children, err := html.ParseFragment(strings.NewReader(raw), root)
	if err != nil {
		return nil, err
	}
	for _, child := range children {
		root.AppendChild(child)
	}
	body := &articleContent{targets: map[string]int{}}
	doc := &Document{article: body}
	parser := articleParser{doc: doc, baseURL: parseArticleBaseURL(article), web: article.SourceType == "web"}
	if !parser.visit(root, articleBlock{}, importer.TextRun{}) || len(doc.paragraphs) == 0 {
		return nil, ErrUnsupported
	}
	doc.inferHeadings()
	return doc, nil
}

func parsePixelDimension(raw string) float32 {
	raw = strings.TrimSpace(strings.TrimSuffix(strings.ToLower(raw), "px"))
	v, err := strconv.ParseFloat(raw, 32)
	if err != nil || v <= 0 || v > 16000 {
		return 0
	}
	return float32(v)
}

func resolveArticleMediaURL(raw string, base *url.URL) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "data:image/") {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if base != nil {
		u = base.ResolveReference(u)
	}
	if u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return u.String()
}

func firstImageSrc(n *html.Node, base *url.URL) string {
	for _, key := range []string{"src", "data-src", "data-original", "data-lazy-src", "data-actualsrc"} {
		if resolved := resolveArticleMediaURL(attr(n, key), base); resolved != "" {
			return resolved
		}
	}
	for _, key := range []string{"srcset", "data-srcset"} {
		for candidate := range strings.SplitSeq(attr(n, key), ",") {
			fields := strings.Fields(candidate)
			if len(fields) == 0 {
				continue
			}
			if resolved := resolveArticleMediaURL(fields[0], base); resolved != "" {
				return resolved
			}
		}
	}
	return ""
}

func attr(node *html.Node, key string) string {
	for _, a := range node.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

// textContent includes whitespace between elements. Keep those UTF-16
// positions even when HTML collapses several characters into one glyph.
func (a *articleParser) append(text string, run importer.TextRun, pre bool) {
	run.Start = len(a.doc.source)
	for _, r := range text {
		pos := len(a.doc.source)
		a.doc.source = utf16.AppendRune(a.doc.source, r)
		if !pre && strings.ContainsRune(" \t\r\n\f", r) {
			if a.space || a.text.Len() == 0 {
				continue
			}
			r = ' '
		}
		a.space = r == ' '
		a.offsets = append(a.offsets, pos)
		a.text.WriteRune(r)
	}
	if run.Styled() {
		run.End = len(a.doc.source)
		a.runs = append(a.runs, run)
	}
}

func (a *articleParser) flush(block articleBlock) {
	text := a.text.String()
	if a.space && block.tag != "pre" {
		text = strings.TrimSuffix(text, " ")
		a.offsets = a.offsets[:len(a.offsets)-1]
	}
	if text != "" || block.tag == "hr" || block.tag == "td" || block.tag == "th" || block.image != nil || block.imageURL != "" {
		offsets := append(a.offsets, len(a.doc.source))
		b := &blockStyle{article: &block, runs: a.runs}
		a.doc.paragraphs = append(a.doc.paragraphs, paragraph{text: text, offsets: offsets, block: b})
		if len(block.tag) == 2 && block.tag[0] == 'h' && block.tag[1] >= '1' && block.tag[1] <= '4' {
			a.doc.headings = append(a.doc.headings, heading{strings.Join(strings.Fields(text), " "), offsets[0], int(block.tag[1] - '1')})
		}
	}
	a.text.Reset()
	a.offsets, a.runs, a.space = nil, nil, false
}

func (a *articleParser) visit(n *html.Node, block articleBlock, run importer.TextRun) bool {
	switch n.Type {
	case html.TextNode:
		a.append(n.Data, run, block.tag == "pre")
		return true
	case html.CommentNode:
		return true
	}
	for _, key := range []string{"id", "name"} {
		if id := attr(n, key); id != "" {
			if _, exists := a.doc.article.targets[id]; !exists {
				a.doc.article.targets[id] = len(a.doc.source)
			}
		}
	}
	name := n.Data
	separate := false
	inCell := block.table != nil && (block.tag == "td" || block.tag == "th")
	cellBreak := func() {
		if a.text.Len() > 0 && !strings.HasSuffix(a.text.String(), "\n") {
			a.offsets = append(a.offsets, len(a.doc.source))
			a.text.WriteByte('\n')
			a.space = false
		}
	}
	emitImage := func(src, alt string, w, h float32) {
		if src == "" {
			return
		}
		imgBlock := articleBlock{tag: "img", alt: alt, imgW: w, imgH: h}
		if img := DataImage(src); img != nil {
			imgBlock.image = img
		} else if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") {
			imgBlock.imageURL = src
		} else {
			return
		}
		a.flush(block)
		a.flush(imgBlock)
	}
	switch name {
	case "style", "link", "script", "meta", "noscript", "source", "track", "colgroup", "col", "input", "area":
		return true
	case "br":
		a.offsets = append(a.offsets, len(a.doc.source))
		a.text.WriteByte('\n')
		a.space = false
		return true
	case "table":
		if block.table != nil {
			return false
		}
		a.flush(block)
		block = articleBlock{table: &articleTable{}}
	case "caption":
		if block.table != nil {
			if len(block.table.cells) > 0 {
				return false
			}
			captionBlock := articleBlock{tag: "figcaption"}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if !a.visit(c, captionBlock, run) {
					return false
				}
			}
			a.flush(captionBlock)
			return true
		}
		a.flush(block)
		block.tag = "figcaption"
		separate = true
	case "thead", "tbody", "tfoot", "tr":
		if block.table == nil {
			return false
		}
		if name == "tr" {
			block.table.row++
			block.table.next = 0
		}
	case "td", "th":
		if block.table == nil || !block.table.place(n) {
			return false
		}
		block.tag = name
		separate = true
	case "hr":
		if block.table != nil {
			if inCell {
				cellBreak()
				return true
			}
			return false
		}
		a.flush(block)
		a.flush(articleBlock{tag: "hr"})
		return true
	case "img":
		if block.table != nil {
			return true
		}
		emitImage(firstImageSrc(n, a.baseURL), attr(n, "alt"), parsePixelDimension(attr(n, "width")), parsePixelDimension(attr(n, "height")))
		return true
	case "svg":
		// Keep DOM textContent offsets aligned if the inline SVG contains text or title nodes.
		for _, r := range nodeText(n) {
			a.doc.source = utf16.AppendRune(a.doc.source, r)
		}
		if block.table == nil && attr(n, "aria-hidden") != "true" {
			var buf bytes.Buffer
			if html.Render(&buf, n) == nil {
				if svg, err := ui.ParseSVG(buf.Bytes()); err == nil {
					if w, h := svg.Size(); w > 0 && h > 0 {
						a.flush(block)
						a.flush(articleBlock{tag: "img", image: svg, alt: attr(n, "aria-label")})
					}
				}
			}
		}
		return true
	case "video", "audio":
		if block.table == nil {
			if poster := resolveArticleMediaURL(attr(n, "poster"), a.baseURL); poster != "" {
				emitImage(poster, attr(n, "title"), parsePixelDimension(attr(n, "width")), parsePixelDimension(attr(n, "height")))
			}
		}
	case "dt":
		if block.table != nil {
			if !inCell {
				return false
			}
			cellBreak()
		}
		run.Bold = true
	case "dd":
		if block.table != nil {
			if !inCell {
				return false
			}
			cellBreak()
			break
		}
		if prev := n.PrevSibling; prev != nil && prev.Data == "dt" {
			block.label = nodeText(prev)
		}
		block.tag = "metadata"
		separate = true
	case "summary":
		run.Bold = true
		if block.table != nil {
			if !inCell {
				return false
			}
			cellBreak()
			break
		}
		a.flush(block)
		block.tag = "p"
		separate = true
	case "p", "div", "section", "article", "header", "main", "footer", "aside", "blockquote", "h1", "h2", "h3", "h4", "h5", "h6", "pre", "figure", "figcaption", "ul", "ol", "li", "dl", "details", "center", "hgroup", "nav", "search", "fieldset", "dialog":
		if block.table != nil {
			if !inCell {
				return false
			}
			if name != "ul" && name != "ol" && name != "dl" {
				cellBreak()
			}
			break
		}
		a.flush(block)
		separate = true
		block.nested = n.Parent != nil && n.Parent.Parent != nil
		if name == "blockquote" {
			block.quote = true
		}
		if name == "ol" || name == "ul" {
			block.list++
		}
		block.tag = name
	case "sub", "sup":
		run.Script = name
	case "b", "strong":
		run.Bold = true
	case "em", "i", "cite":
		run.Italic = true
	case "del", "s", "strike":
		run.Strike = true
	case "code", "kbd", "samp", "tt", "var":
		run.Code = block.tag != "pre"
	case "a":
		run.Href = strings.TrimSpace(attr(n, "href"))
	case "span", "time", "mark", "abbr", "small", "wbr", "bdi", "bdo", "data", "address", "picture", "map", "u", "ins", "q", "dfn", "big", "font", "ruby", "rb", "rt", "rp", "rtc", "label", "legend", "output", "meter", "progress":
	default:
		return false
	}
	source := a.web && !a.inBlock && translationTag(name)
	if source {
		a.inBlock, a.hasCode = true, false
		a.blockIndex++
	} else if name == "pre" || name == "code" || name == "kbd" || name == "samp" {
		a.hasCode = true
	}
	from := len(a.doc.source)
	start := len(a.doc.paragraphs)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if !a.visit(c, block, run) {
			return false
		}
	}
	if separate {
		a.flush(block)
		if source {
			a.inBlock = false
			if !a.hasCode && len(a.doc.paragraphs) > start {
				// A blockquote or list item can contain several paragraphs. Its
				// translation follows the last one, with a single shared block ID.
				last := a.doc.paragraphs[len(a.doc.paragraphs)-1]
				text := a.doc.slice(from, len(a.doc.source))
				if entry, ok := translationSource(a.blockIndex, name, text, last.offsets[0]); ok {
					entry.End = last.offsets[len(last.offsets)-1]
					a.doc.article.translations = append(a.doc.article.translations, entry)
				}
			}
		}
		if (name == "ol" || name == "ul" || name == "dl" || name == "figure") && len(a.doc.paragraphs) > start {
			a.doc.paragraphs[start].block.article.first = true
			a.doc.paragraphs[len(a.doc.paragraphs)-1].block.article.last = true
		}
		if name == "blockquote" {
			for i := start + 1; i < len(a.doc.paragraphs); i++ {
				if a.doc.paragraphs[i].block.article.table == nil {
					a.doc.paragraphs[i].block.article.continuation = true
				}
			}
		}
	}
	return true
}

func nodeText(n *html.Node) string {
	var b strings.Builder
	for child := range n.Descendants() {
		if child.Type == html.TextNode {
			b.WriteString(child.Data)
		}
	}
	return b.String()
}

func (doc *Document) inferHeadings() {
	if len(doc.headings) > 0 {
		return
	}
	for _, p := range doc.paragraphs {
		text := strings.TrimSpace(p.text)
		if !chapterPattern.MatchString(text) {
			continue
		}
		if n := len(utf16.Encode([]rune(text))); n >= 3 && n <= 80 {
			doc.headings = append(doc.headings, heading{text, p.offsets[0], 1})
			if len(doc.headings) == 24 {
				break
			}
		}
	}
}

func (v *View) articleTop(offset int) float32 {
	p := v.paper
	i := sort.Search(len(p.doc.paragraphs), func(i int) bool {
		return p.doc.paragraphs[i].endOffset() > offset
	})
	return p.elements[min(i, len(p.elements)-1)].Bounds().Y
}

func (v *View) scrollToSection(offset int, inset float32) {
	v.scroll.ScrollTo(0, max(0, v.scroll.Y()+v.articleTop(offset)-v.viewport.Bounds().Y-inset), ui.Smooth)
}

func (v *View) articleLink(link *url.URL, hashOnly bool) *url.URL {
	if hashOnly && link.Fragment == "" {
		v.scroll.ScrollTo(0, 0, ui.Smooth)
		return nil
	}
	local := hashOnly
	for _, href := range []string{v.opts.Article.CanonicalURL, v.opts.Article.URL} {
		base, err := url.Parse(href)
		if err != nil || (base.Scheme != "http" && base.Scheme != "https") {
			continue
		}
		link = base.ResolveReference(link)
		if link.Fragment != "" && link.Scheme == base.Scheme && strings.EqualFold(link.Host, base.Host) && link.Path == base.Path && link.RawQuery == base.RawQuery {
			local = true
		}
	}
	if local {
		for _, key := range []string{link.EscapedFragment(), link.Fragment} {
			if offset, ok := v.doc.article.targets[key]; ok {
				v.scrollToSection(offset, 24)
				return nil
			}
		}
		if hashOnly {
			return nil
		}
	}
	return link
}
