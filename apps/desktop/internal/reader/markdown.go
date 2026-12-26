package reader

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (v *View) markdownText(text string, size float32) {
	doc, err := parseArticle(&store.ArticleRecord{ContentHTML: importer.RenderMarkdownToHTML(text)})
	if err != nil {
		ui.Text(text).Selectable().Style(s.FontSize(size), s.LineHeight(1.65))
		return
	}
	ui.Column().Selectable().Style(s.Gap(size*.65), s.FontSize(size), s.LineHeight(1.65)).Children(func() {
		for _, p := range doc.paragraphs {
			block := p.block.article
			p.block.size = size
			if block.tag == "hr" {
				ui.Box().Style(s.Height(1), s.Background(v.theme.Edge.Color))
				continue
			}
			el := ui.RichText(func() {
				if block.tag == "li" {
					ui.Text("•  ")
				}
				p.eachSpan(func(span ui.Span, href string) {
					run := ui.Text(span.Text).Style(span.Style)
					if href != "" {
						run.Style(s.TextColor(v.theme.Link.Color), s.Cursor(s.CursorPointer)).OnClick(func() { v.openReference(href) })
					}
				})
			})
			switch {
			case strings.HasPrefix(block.tag, "h") && len(block.tag) == 2:
				el.Style(s.FontSize(size*max(1, 1.45-.12*float32(block.tag[1]-'1'))), s.FontWeight(s.Semibold))
			case block.tag == "pre":
				el.Style(s.Padding(10), s.Font("JetBrains Mono"), s.FontSize(size*.88), s.Background(v.theme.CodeBackground.Color), s.TextColor(v.theme.CodeForeground.Color), s.Radius(7))
			case block.quote:
				el.Style(s.PaddingLeft(12), s.BorderWidth(0, 0, 0, 2), s.BorderColor(v.theme.Edge.Color), s.TextColor(v.theme.Muted.Color))
			}
		}
	})
}
