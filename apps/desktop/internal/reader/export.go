package reader

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (v *View) headerActions(height float32) {
	t, w, symbols := v.theme, v.words, v.resources.Symbols
	ui.Row().Style(s.Position(s.Absolute), s.Top((height-30)/2), s.Right(22), s.Gap(6)).Children(func() {
		open := ui.NewSignal(false)
		b := v.iconButton(symbols["export"], w.T("markdownExport.menuAria")).Disabled(func() bool { return len(v.marks.Get()) == 0 }).OnClick(func() { open.Set(!open.Peek()) })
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
		v.iconButton(symbols["external"], w.T("common.openOriginalLink")).Disabled(url == "").OnClick(func() {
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
	if v.opts.Article.SourceType == "web" {
		for _, link := range []string{v.opts.Article.CanonicalURL, v.opts.Article.URL} {
			if strings.HasPrefix(link, "https://") || strings.HasPrefix(link, "http://") {
				return link
			}
		}
	}
	return ""
}

func (v *View) nickname(c store.CommentRecord) string {
	if c.Author.Kind == "user" && c.Author.UserID == v.opts.User.ID && v.opts.User.Nickname != "" {
		return v.opts.User.Nickname
	}
	for _, a := range v.opts.Agents {
		if c.Author.AgentID == a.ID {
			return a.Nickname
		}
	}
	if c.Author.Nickname != "" {
		return c.Author.Nickname
	}
	return c.Author.Username
}

func (v *View) markdown() string {
	article, w := v.opts.Article, v.words
	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n", strings.TrimSpace(article.Title))
	url := v.sourceURL()
	if article.Byline != "" || url != "" {
		out.WriteByte('\n')
	}
	if article.Byline != "" {
		fmt.Fprintf(&out, "- %s: %s\n", w.T("markdownExport.author"), article.Byline)
	}
	if url != "" {
		fmt.Fprintf(&out, "- %s: %s\n", w.T("markdownExport.source"), url)
	}
	for i, m := range v.marks.Peek() {
		if i > 0 {
			out.WriteString("\n---\n")
		}
		out.WriteByte('\n')
		out.WriteString(MarkdownQuote(m.anchor.Exact))
		out.WriteByte('\n')
		if d := m.record.Distillation; d != nil && d.Status == "published" {
			fmt.Fprintf(&out, "\n### %s\n\n%s\n", w.T("markdownExport.distillation"), d.Content)
		}
		comments := slices.Clone(m.record.Comments)
		slices.SortStableFunc(comments, func(a, b store.CommentRecord) int { return strings.Compare(a.CreatedAt, b.CreatedAt) })
		if len(comments) > 0 {
			out.WriteByte('\n')
		}
		write := func(c store.CommentRecord, indent string) {
			tag := ""
			if c.Author.Kind == "agent" {
				tag = " (" + w.T("markdownExport.aiTag") + ")"
			}
			fmt.Fprintf(&out, "%s- **%s**%s:\n\n", indent, v.nickname(c), tag)
			for _, line := range strings.Split(strings.ReplaceAll(c.Content, "\r\n", "\n"), "\n") {
				if line != "" {
					out.WriteString(indent + "  " + line)
				}
				out.WriteByte('\n')
			}
		}
		for _, root := range comments {
			if root.ReplyTo != "" {
				continue
			}
			write(root, "")
			for _, reply := range comments {
				if reply.ReplyTo == root.ID {
					write(reply, "  ")
				}
			}
		}
	}
	return out.String()
}

func SaveMarkdown(invoke Invoke, title, markdown string) (bool, error) {
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune("\\/:*?\"<>|", r) || unicode.IsControl(r) {
			return '-'
		}
		return r
	}, title)
	out, err := invoke(context.Background(), "app:save-markdown-file", map[string]string{"defaultFileName": name + ".md", "content": markdown})
	if err != nil {
		return false, err
	}
	result, _ := out.(map[string]any)
	return result["canceled"] == false, nil
}

func MarkdownQuote(text string) string {
	var out strings.Builder
	for _, line := range strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n") {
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
