package importer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type PreparedTextItem struct {
	OK              bool        `json:"ok"`
	Format          string      `json:"format,omitempty"`
	FileName        string      `json:"fileName,omitempty"`
	SuggestedTitle  string      `json:"suggestedTitle,omitempty"`
	SuggestedAuthor string      `json:"suggestedAuthor,omitempty"`
	Body            string      `json:"body,omitempty"`
	FrontMatter     FrontMatter `json:"frontMatter,omitempty"`
	Reason          string      `json:"reason,omitempty"`
}

func PrepareTextPaste(content, format string) PreparedTextItem {
	if format != "markdown" {
		format = "plain"
	}
	text := content
	if strings.TrimSpace(text) == "" {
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
	text := decoded
	if strings.TrimSpace(text) == "" {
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
	var fm FrontMatter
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
			if v := fm.get(k); v != "" {
				title = v
				break
			}
		}
		for _, k := range []string{"author", "Author", "authors", "by"} {
			if v := fm.get(k); v != "" {
				author = v
				break
			}
		}
	}
	if title == "" && format == "markdown" {
		for _, line := range strings.Split(body, "\n") {
			trimmed := strings.TrimSpace(line)
			if h := mdHeading.FindStringSubmatch(trimmed); len(h) != 0 {
				title = strings.TrimSpace(strings.TrimRight(h[2], "#"))
				break
			}
		}
	}
	if title == "" {
		title = baseName
	}
	if title == "" {
		for _, line := range strings.Split(body, "\n") {
			if t := strings.TrimSpace(line); t != "" {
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
		Body:            body,
		FrontMatter:     fm,
	}
}

var frontPattern = regexp.MustCompile(`(?s)^\x{FEFF}?---[ \t]*\r?\n(.*?)\r?\n---[ \t]*(?:\r?\n|$)`)

// Import passes an object through IPC. Retain its field order because the
// visible fields count toward the offsets of every quote below them.
type FrontMatter []Field
type Field struct{ Key, Value string }

func (f FrontMatter) get(key string) string {
	for _, entry := range f {
		if entry.Key == key {
			return strings.TrimSpace(entry.Value)
		}
	}
	return ""
}

func (f FrontMatter) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, entry := range f {
		if i != 0 {
			b.WriteByte(',')
		}
		key, _ := json.Marshal(entry.Key)
		value, _ := json.Marshal(entry.Value)
		b.Write(key)
		b.WriteByte(':')
		b.Write(value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func (f *FrontMatter) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*f = nil
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return fmt.Errorf("invalid front matter")
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		var value string
		if err := d.Decode(&value); err != nil {
			return err
		}
		*f = append(*f, Field{key.(string), value})
	}
	return nil
}

func parseYAMLFrontMatter(text string) (FrontMatter, string) {
	match := frontPattern.FindStringSubmatch(text)
	if match == nil {
		return nil, text
	}
	var fields FrontMatter
	positions := map[string]int{}
	for _, line := range strings.Split(match[1], "\n") {
		key, value, ok := strings.Cut(line, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" {
			continue
		}
		if len(value) >= 2 && (value[0] == '"' || value[0] == 39) && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		if i, exists := positions[key]; exists {
			fields[i].Value = value
			continue
		}
		positions[key] = len(fields)
		fields = append(fields, Field{key, value})
	}
	return fields, text[len(match[0]):]
}

func BuildTextArticle(title, author, format, body string, frontMatter FrontMatter) store.ArticleRecord {
	now := store.NowISO()
	if format != "markdown" {
		format = "plain"
	}
	prefix := utf16.Encode([]rune(body[:min(len(body), 12000*utf8.UTFMax)]))
	hash := hashUnits(append(utf16.Encode([]rune("text:"+format+":")), prefix[:min(12000, len(prefix))]...))
	id := store.RandomID("text")
	var sb strings.Builder
	for _, entry := range frontMatter {
		if entry.Key == "" || entry.Value == "" {
			continue
		}
		if sb.Len() == 0 {
			sb.WriteString(`<dl class="text-frontmatter">`)
		}
		fmt.Fprintf(&sb, "<dt>%s</dt><dd>%s</dd>", escapeBody(entry.Key), escapeBody(entry.Value))
	}
	if sb.Len() > 0 {
		sb.WriteString("</dl>")
	}
	if format == "markdown" {
		sb.WriteString(RenderMarkdownToHTML(body))
	} else {
		sb.WriteString(plainTextToHTML(body))
	}
	metaJSON, _ := json.Marshal(map[string]string{"format": format})
	return store.ArticleRecord{
		ID:           id,
		URL:          "text:" + id,
		CanonicalURL: "text:" + id,
		SourceType:   "text",
		Title:        strings.TrimSpace(title),
		Byline:       strings.TrimSpace(author),
		ContentHTML:  sb.String(),
		ContentHash:  hash,
		Text:         metaJSON,
		Annotations:  []store.AnnotationRecord{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

var (
	escapeBody  = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\u00a0", "&nbsp;").Replace
	emptyLine   = regexp.MustCompile(`\n[ \t]*\n`)
	mdHeading   = regexp.MustCompile(`^(#{1,6})[ \t]+(.+)$`)
	mdQuote     = regexp.MustCompile(`^\s*>\s?`)
	mdBullet    = regexp.MustCompile(`^\s*[-*+]\s+`)
	mdNumber    = regexp.MustCompile(`^\s*\d+\.\s+`)
	mdReference = regexp.MustCompile(`^#(?:passage:[0-9]+-[0-9]+|discussion:[\w-]+)$`)
	mdToken     = regexp.MustCompile("`([^`]+)`|" + `\[([^\]]+)\]\(([^)\s]+)\)`)
	mdBold      = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	mdEm        = regexp.MustCompile(`(^|[^*])\*([^*]+)\*`)
	mdUnderBold = regexp.MustCompile(`__([^_]+)__`)
	mdUnderEm   = regexp.MustCompile(`(^|[^_])_([^_]+)_`)
)

func plainTextToHTML(body string) string {
	var sb strings.Builder
	for _, p := range emptyLine.Split(strings.ReplaceAll(body, "\r\n", "\n"), -1) {
		p = strings.TrimSpace(p)
		if p != "" {
			sb.WriteString("<p>")
			sb.WriteString(strings.ReplaceAll(escapeBody(p), "\n", "<br>"))
			sb.WriteString("</p>")
		}
	}
	return sb.String()
}

func RenderMarkdownToHTML(md string) string {
	lines := strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(md), "\n")
	var sb strings.Builder
	open := ""
	group := func(tag string) {
		if open == tag {
			return
		}
		if open != "" {
			sb.WriteString("</" + open + ">")
		}
		if tag != "" {
			sb.WriteString("<" + tag + ">")
		}
		open = tag
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			group("")
			continue
		}
		if strings.HasPrefix(line, "```") {
			group("")
			start := i + 1
			for i++; i < len(lines) && !strings.HasPrefix(lines[i], "```"); i++ {
			}
			sb.WriteString("<pre><code>" + escapeBody(strings.Join(lines[start:i], "\n")) + "</code></pre>")
			continue
		}
		if h := mdHeading.FindStringSubmatch(line); h != nil {
			group("")
			fmt.Fprintf(&sb, "<h%d>%s</h%d>", len(h[1]), renderInlineMD(strings.TrimSpace(h[2])), len(h[1]))
			continue
		}
		tag := "p"
		if marker := mdBullet.FindStringIndex(line); marker != nil {
			tag, line = "ul", line[marker[1]:]
		} else if marker := mdNumber.FindStringIndex(line); marker != nil {
			tag, line = "ol", line[marker[1]:]
		} else if marker := mdQuote.FindStringIndex(line); marker != nil {
			tag, line = "blockquote", line[marker[1]:]
		}
		if tag == "ul" || tag == "ol" {
			group(tag)
			sb.WriteString("<li>" + renderInlineMD(line) + "</li>")
		} else {
			if tag == open {
				sb.WriteString("<br>")
			}
			group(tag)
			sb.WriteString(renderInlineMD(line))
		}
	}
	group("")
	return sb.String()
}

func renderInlineMD(line string) string {
	// Keep code and link labels literal while parsing emphasis around them.
	var tokens []string
	text := mdToken.ReplaceAllStringFunc(strings.ReplaceAll(line, "\x00", ""), func(raw string) string {
		m := mdToken.FindStringSubmatch(raw)
		token := "<code>" + escapeBody(m[1]) + "</code>"
		if m[3] != "" {
			label := escapeBody(m[2])
			token = label
			href := strings.ToLower(m[3])
			switch {
			case mdReference.MatchString(m[3]):
				token = `<a href="` + m[3] + `">` + label + "</a>"
			case strings.HasPrefix(href, "https://"), strings.HasPrefix(href, "http://"):
				token = `<a href="` + html.EscapeString(m[3]) + `" rel="noreferrer">` + label + "</a>"
			case strings.HasPrefix(href, "mailto:"):
				token = `<a rel="noreferrer">` + label + "</a>"
			}
		}
		tokens = append(tokens, token)
		return "\x00"
	})
	text = escapeBody(text)
	text = mdBold.ReplaceAllString(text, "<strong>$1</strong>")
	text = mdUnderBold.ReplaceAllString(text, "<strong>$1</strong>")
	text = mdEm.ReplaceAllString(text, "$1<em>$2</em>")
	text = mdUnderEm.ReplaceAllString(text, "$1<em>$2</em>")
	if len(tokens) == 0 {
		return text
	}
	var sb strings.Builder
	for i, part := range strings.Split(text, "\x00") {
		if i > 0 {
			sb.WriteString(tokens[i-1])
		}
		sb.WriteString(part)
	}
	return sb.String()
}
