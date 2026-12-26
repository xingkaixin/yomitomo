package reader

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (v *View) headerActions(height, right float32) {
	t, w, symbols := v.theme, v.words, v.resources.Symbols
	button := s.Of(s.Width(30), s.Height(30), s.Radius(6), s.TextColor(t.Foreground.Color), s.Hover(s.Background(t.Foreground.Alpha(.08)), s.TextColor(t.Foreground.Color)))
	ui.Row().Style(s.Position(s.Absolute), s.Top((height-30)/2), s.Right(right), s.Gap(6)).Children(func() {
		open := ui.NewSignal(false)
		b := v.iconButton(symbols["export"], w.T("markdownExport.menuAria")).Style(button).Disabled(func() bool { return len(v.marks.Get()) == 0 }).OnClick(func() { open.Set(!open.Peek()) })
		if v.doc.book != nil {
			b.Style(s.BorderWidth(1), s.BorderColor(t.Border.Alpha(.88)), s.Radius(0), s.Background(t.Panel.Color), s.Hover(s.Background(t.Foreground.Color), s.TextColor(t.Panel.Color), s.BorderColor(t.Foreground.Color)))
		}
		ui.Popover(b, open, func(panel ui.Element) {
			panel.Style(v.panelStyle(), s.Align(s.Stretch), s.Radius(10), s.Background(t.Paper.Color), s.Font(t.UI), s.FontSize(13))
			v.menuItem(v.resources.Icons.Copy, w.T("markdownExport.copyAction"), func() {
				ui.Current().Clipboard().SetText(v.markdown())
				open.Set(false)
				v.sound("action.copy_success")
				v.message.Set(w.T("markdownExport.copied"))
			})
			v.menuItem(symbols["export"], w.T("markdownExport.saveAction"), func() {
				open.Set(false)
				saved, err := SaveMarkdown(v.opts.Invoke, v.opts.Article.Title, v.markdown())
				if err != nil {
					v.message.Set(w.T("markdownExport.saveFailed"))
					return
				}
				if saved {
					v.sound("sync.complete")
					v.message.Set(w.T("markdownExport.saved"))
				}
			})
		})
		if v.opts.Article.SourceType == "ebook" || v.opts.Article.SourceType == "pdf" {
			return
		}
		url := v.sourceURL()
		v.iconButton(symbols["external"], w.T("common.openOriginalLink")).Style(button).Disabled(url == "").OnClick(func() {
			if _, err := v.opts.Invoke(context.Background(), "url:open", url); err != nil {
				v.message.Set(w.T("common.originalLinkUnavailable"))
			}
		})
	})
}

func (v *View) menuItem(image icon, label string, action func()) ui.Element {
	return ui.Button("").Label(label).Style(v.buttonStyle(), s.Radius(6), s.Height(32), s.TextColor(v.theme.Ink.Color), s.Justify(s.Start), s.Gap(8)).OnClick(action).Children(func() {
		ui.Icon(image.SVG).Style(s.Width(15), s.Height(15))
		ui.Text(label)
	})
}

func (v *View) sourceURL() string {
	a := v.opts.Article
	if a.SourceType == "web" {
		link := strings.TrimSpace(cmp.Or(a.CanonicalURL, a.URL))
		if scheme, _, ok := strings.Cut(link, "://"); ok && (strings.EqualFold(scheme, "https") || strings.EqualFold(scheme, "http")) {
			return link
		}
	}
	return ""
}

func (v *View) nickname(c store.CommentRecord) string {
	author := c.Author
	saved := cmp.Or(author.Nickname, author.Username)
	if author.Kind == "user" {
		if author.UserID == "" || author.UserID == v.opts.User.ID {
			return cmp.Or(v.opts.User.Nickname, saved)
		}
		return saved
	}
	for _, agent := range v.opts.Agents {
		if author.AgentID == agent.ID {
			return cmp.Or(agent.Nickname, saved)
		}
	}
	for _, agent := range v.opts.Agents {
		if author.Username == agent.Username {
			return cmp.Or(agent.Nickname, saved)
		}
	}
	return saved
}

func (v *View) markdownHeader() string {
	a, w := v.opts.Article, v.words
	title := cmp.Or(strings.TrimSpace(a.Title), w.T("discussion.untitledArticle"))
	header := "# " + title
	author := strings.TrimSpace(a.Byline)
	if author == "" && a.SourceType == "pdf" && a.Pdf != nil {
		var metadata struct{ Author string }
		if json.Unmarshal(a.Pdf.Metadata, &metadata) == nil {
			author = strings.TrimSpace(metadata.Author)
		}
	}
	var meta []string
	if author != "" {
		meta = append(meta, "- "+w.T("markdownExport.author")+": "+author)
	}
	if url := v.sourceURL(); url != "" {
		meta = append(meta, "- "+w.T("markdownExport.source")+": "+url)
	}
	if len(meta) > 0 {
		header += "\n\n" + strings.Join(meta, "\n")
	}
	return header
}

func (v *View) markdown() string {
	marks := slices.Clone(v.marks.Peek())
	slices.SortStableFunc(marks, func(a, b mark) int {
		if a.anchor.PDFAnchor != nil && b.anchor.PDFAnchor != nil && a.anchor.PageIndex != b.anchor.PageIndex {
			return a.anchor.PageIndex - b.anchor.PageIndex
		}
		if a.anchor.Start != b.anchor.Start {
			return a.anchor.Start - b.anchor.Start
		}
		return cmp.Compare(timestamp(a.record.CreatedAt), timestamp(b.record.CreatedAt))
	})
	var blocks []string
	for _, m := range marks {
		var parts []string
		if strings.TrimSpace(m.anchor.Exact) != "" {
			parts = append(parts, MarkdownQuote(m.anchor.Exact))
		}
		if d := m.record.Distillation; d != nil && d.Status == "published" && strings.TrimSpace(d.Content) != "" {
			parts = append(parts, "### "+v.words.T("markdownExport.distillation")+"\n\n"+d.Content)
		}
		var items []string
		for _, thread := range commentThreads(m.record.Comments) {
			for depth, c := range thread {
				if strings.TrimSpace(c.Content) == "" {
					continue
				}
				tag, indent := "", ""
				if c.Author.Kind == "agent" {
					tag = " (" + v.words.T("markdownExport.aiTag") + ")"
				}
				if depth > 0 {
					indent = "  "
				}
				lines := markdownLines(c.Content)
				for i, line := range lines {
					if line != "" {
						lines[i] = indent + "  " + line
					}
				}
				items = append(items, fmt.Sprintf("%s- **%s**%s:\n\n%s", indent, v.nickname(c), tag, strings.Join(lines, "\n")))
			}
		}
		if len(items) > 0 {
			parts = append(parts, strings.Join(items, "\n"))
		}
		if len(parts) > 0 {
			blocks = append(blocks, strings.Join(parts, "\n\n"))
		}
	}
	header := v.markdownHeader()
	if len(blocks) == 0 {
		return header + "\n"
	}
	return header + "\n\n" + strings.Join(blocks, "\n\n---\n\n") + "\n"
}

func markdownFileName(title string) string {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune("\\/:*?\"<>|", r) || r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, title)
	if strings.HasSuffix(strings.ToLower(name), ".md") {
		name = name[:len(name)-3]
	}
	name = strings.Trim(strings.Join(strings.Fields(name), " "), ".")
	units := utf16.Encode([]rune(name))
	if len(units) > 80 {
		name = string(utf16.Decode(units[:80]))
	}
	return cmp.Or(strings.TrimSpace(name), "notes") + ".md"
}

func SaveMarkdown(invoke Invoke, title, markdown string) (bool, error) {
	out, err := invoke(context.Background(), "app:save-markdown-file", map[string]string{"defaultFileName": markdownFileName(title), "content": markdown})
	if err != nil {
		return false, err
	}
	result, _ := out.(map[string]any)
	return result["canceled"] == false, nil
}

func markdownLines(text string) []string {
	return strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
}

func MarkdownQuote(text string) string {
	var out strings.Builder
	for _, line := range markdownLines(text) {
		out.WriteByte('>')
		if line != "" {
			out.WriteByte(' ')
		}
		for _, r := range line {
			if r >= '!' && r <= '~' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				out.WriteByte('\\')
			}
			out.WriteRune(r)
		}
		out.WriteByte('\n')
	}

	return strings.TrimSuffix(out.String(), "\n")
}
