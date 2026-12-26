package importer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"

	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/store"
)

type PreparedTextItem struct {
	OK              bool              `json:"ok"`
	Format          string            `json:"format,omitempty"`
	FileName        string            `json:"fileName,omitempty"`
	SuggestedTitle  string            `json:"suggestedTitle,omitempty"`
	SuggestedAuthor string            `json:"suggestedAuthor,omitempty"`
	Body            string            `json:"body,omitempty"`
	FrontMatter     map[string]string `json:"frontMatter,omitempty"`
	Reason          string            `json:"reason,omitempty"`
}

func PrepareTextPaste(content, format string) PreparedTextItem {
	if format != "markdown" {
		format = "plain"
	}
	text := strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	if text == "" {
		return PreparedTextItem{OK: false, Reason: "empty"}
	}
	return buildPreparedText("", format, text)
}

func PrepareTextItem(fileName string, raw []byte) PreparedTextItem {
	if len(raw) == 0 {
		return PreparedTextItem{OK: false, FileName: fileName, Reason: "empty"}
	}
	decoded, reason := decodeTextBytes(raw)
	if reason != "" {
		return PreparedTextItem{OK: false, FileName: fileName, Reason: reason}
	}
	text := strings.TrimSpace(strings.ReplaceAll(decoded, "\r\n", "\n"))
	if text == "" {
		return PreparedTextItem{OK: false, FileName: fileName, Reason: "empty"}
	}
	format := "plain"
	ext := strings.ToLower(filepath.Ext(fileName))
	if ext == ".md" || ext == ".markdown" {
		format = "markdown"
	}
	return buildPreparedText(fileName, format, text)
}

func decodeTextBytes(raw []byte) (string, string) {
	// UTF-16LE / UTF-16BE BOM detection.
	if len(raw) >= 2 && raw[0] == 0xff && raw[1] == 0xfe {
		out, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(raw)
		if err != nil {
			return "", "undecodable"
		}
		return string(out), ""
	}
	if len(raw) >= 2 && raw[0] == 0xfe && raw[1] == 0xff {
		out, err := unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewDecoder().Bytes(raw)
		if err != nil {
			return "", "undecodable"
		}
		return string(out), ""
	}
	// Strip UTF-8 BOM if present.
	if len(raw) >= 3 && raw[0] == 0xef && raw[1] == 0xbb && raw[2] == 0xbf {
		raw = raw[3:]
	}
	// Binary sniff on first 4096 bytes.
	sniffLen := len(raw)
	if sniffLen > 4096 {
		sniffLen = 4096
	}
	if bytes.IndexByte(raw[:sniffLen], 0) >= 0 {
		return "", "binary"
	}
	if utf8.Valid(raw) {
		return string(raw), ""
	}
	// Fallback to GB18030 for legacy Chinese plain text files.
	out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(raw)
	if err != nil {
		return "", "undecodable"
	}
	return string(out), ""
}

func buildPreparedText(fileName, format, text string) PreparedTextItem {
	var fm map[string]string
	body := text
	if format == "markdown" {
		fm, body = parseYAMLFrontMatter(text)
	}
	baseName := ""
	if fileName != "" {
		baseName = strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	}
	title := ""
	author := ""
	if len(fm) > 0 {
		for _, k := range []string{"title", "Title"} {
			if v := strings.TrimSpace(fm[k]); v != "" {
				title = v
				break
			}
		}
		for _, k := range []string{"author", "Author", "authors", "by"} {
			if v := strings.TrimSpace(fm[k]); v != "" {
				author = v
				break
			}
		}
	}
	if title == "" && format == "markdown" {
		for _, line := range strings.Split(body, "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "#") {
				h := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
				if h != "" {
					title = h
					break
				}
			}
		}
	}
	if title == "" {
		title = baseName
	}
	if title == "" {
		for _, line := range strings.Split(body, "\n") {
			if t := strings.TrimSpace(line); t != "" {
				r := []rune(t)
				if len(r) > 80 {
					t = string(r[:80])
				}
				title = t
				break
			}
		}
	}
	if title == "" {
		title = "Untitled"
	}
	return PreparedTextItem{
		OK:              true,
		Format:          format,
		FileName:        fileName,
		SuggestedTitle:  title,
		SuggestedAuthor: author,
		Body:            strings.TrimSpace(body),
		FrontMatter:     fm,
	}
}

func parseYAMLFrontMatter(text string) (map[string]string, string) {
	if !strings.HasPrefix(text, "---\n") {
		return nil, text
	}
	rest := text[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return nil, text
	}
	block := rest[:end]
	after := rest[end+4:]
	after = strings.TrimLeft(after, "\r\n")
	fm := map[string]string{}
	for _, line := range strings.Split(block, "\n") {
		idx := strings.IndexByte(line, ':')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.TrimSpace(line[idx+1:])
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		if k != "" && v != "" {
			fm[k] = v
		}
	}
	if len(fm) == 0 {
		return nil, text
	}
	return fm, after
}

func BuildTextArticle(title, author, format, body string, frontMatter map[string]string) store.ArticleRecord {
	now := store.NowISO()
	if format != "markdown" {
		format = "plain"
	}
	prefix := body
	if r := []rune(prefix); len(r) > 12000 {
		prefix = string(r[:12000])
	}
	sum := sha256.Sum256([]byte("text:" + format + ":" + prefix))
	hash := hex.EncodeToString(sum[:])
	id := store.RandomID("text")

	var contentHTML string
	if format == "markdown" {
		contentHTML = renderMarkdownToHTML(body, frontMatter)
	} else {
		contentHTML = plainTextToHTML(body)
	}
	excerpt := strings.TrimSpace(body)
	if r := []rune(excerpt); len(r) > 180 {
		excerpt = string(r[:180]) + "…"
	}
	metaJSON, _ := json.Marshal(map[string]string{"format": format})
	return store.ArticleRecord{
		ID:           id,
		URL:          "text:" + id,
		CanonicalURL: "text:" + id,
		SourceType:   "text",
		Title:        strings.TrimSpace(title),
		Byline:       strings.TrimSpace(author),
		Excerpt:      excerpt,
		ContentHTML:  contentHTML,
		ContentHash:  hash,
		Text:         metaJSON,
		Annotations:  []store.AnnotationRecord{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

var (
	mdInlineCodeRe = regexp.MustCompile("`([^`]+)`")
	mdBoldRe       = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdItalicRe     = regexp.MustCompile(`\*([^*]+)\*`)
	mdLinkRe       = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)`)
	mdOLRe         = regexp.MustCompile(`^\d+\.\s+(.+)$`)
)

func renderMarkdownToHTML(md string, frontMatter map[string]string) string {
	var sb strings.Builder
	if len(frontMatter) > 0 {
		sb.WriteString(`<dl class="text-frontmatter">`)
		for k, v := range frontMatter {
			fmt.Fprintf(&sb, "<dt>%s</dt><dd>%s</dd>", html.EscapeString(k), html.EscapeString(v))
		}
		sb.WriteString("</dl>")
	}
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	inCode := false
	var codeBuf []string
	var paraBuf []string
	listTag := ""

	flushPara := func() {
		if len(paraBuf) == 0 {
			return
		}
		sb.WriteString("<p>")
		for i, l := range paraBuf {
			if i > 0 {
				sb.WriteString("<br/>")
			}
			sb.WriteString(renderInlineMD(l))
		}
		sb.WriteString("</p>")
		paraBuf = nil
	}
	flushList := func() {
		if listTag != "" {
			sb.WriteString("</" + listTag + ">")
			listTag = ""
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			flushPara()
			flushList()
			if inCode {
				fmt.Fprintf(&sb, "<pre><code>%s</code></pre>", html.EscapeString(strings.Join(codeBuf, "\n")))
				codeBuf = nil
				inCode = false
			} else {
				inCode = true
			}
			continue
		}
		if inCode {
			codeBuf = append(codeBuf, line)
			continue
		}
		if trimmed == "" {
			flushPara()
			flushList()
			continue
		}
		if trimmed == "---" || trimmed == "***" {
			flushPara()
			flushList()
			sb.WriteString("<hr/>")
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			lvl := 0
			for lvl < len(trimmed) && lvl < 6 && trimmed[lvl] == '#' {
				lvl++
			}
			if lvl < len(trimmed) && trimmed[lvl] == ' ' {
				flushPara()
				flushList()
				fmt.Fprintf(&sb, "<h%d>%s</h%d>", lvl, renderInlineMD(strings.TrimSpace(trimmed[lvl+1:])), lvl)
				continue
			}
		}
		if strings.HasPrefix(trimmed, "> ") {
			flushPara()
			flushList()
			fmt.Fprintf(&sb, "<blockquote><p>%s</p></blockquote>", renderInlineMD(strings.TrimSpace(trimmed[2:])))
			continue
		}
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			flushPara()
			if listTag != "ul" {
				flushList()
				sb.WriteString("<ul>")
				listTag = "ul"
			}
			fmt.Fprintf(&sb, "<li>%s</li>", renderInlineMD(strings.TrimSpace(trimmed[2:])))
			continue
		}
		if m := mdOLRe.FindStringSubmatch(trimmed); len(m) == 2 {
			flushPara()
			if listTag != "ol" {
				flushList()
				sb.WriteString("<ol>")
				listTag = "ol"
			}
			fmt.Fprintf(&sb, "<li>%s</li>", renderInlineMD(m[1]))
			continue
		}
		flushList()
		paraBuf = append(paraBuf, line)
	}
	flushPara()
	flushList()
	if inCode && len(codeBuf) > 0 {
		fmt.Fprintf(&sb, "<pre><code>%s</code></pre>", html.EscapeString(strings.Join(codeBuf, "\n")))
	}
	return sb.String()
}

func renderInlineMD(s string) string {
	esc := html.EscapeString(s)
	esc = mdInlineCodeRe.ReplaceAllString(esc, "<code>$1</code>")
	esc = mdLinkRe.ReplaceAllString(esc, `<a href="$2">$1</a>`)
	esc = mdBoldRe.ReplaceAllString(esc, "<strong>$1</strong>")
	esc = mdItalicRe.ReplaceAllString(esc, "<em>$1</em>")
	return esc
}
