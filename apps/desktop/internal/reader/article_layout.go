package reader

import (
	"bytes"
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
)

type remoteImageState struct {
	img  ui.ImageSource
	done bool
}

func decodeRemoteImage(raw []byte, contentType string) ui.ImageSource {
	if len(raw) == 0 {
		return nil
	}
	trimmed := bytes.TrimSpace(raw)
	if strings.Contains(strings.ToLower(contentType), "svg") || bytes.HasPrefix(trimmed, []byte("<svg")) || (bytes.HasPrefix(trimmed, []byte("<?xml")) && bytes.Contains(trimmed, []byte("<svg"))) {
		if svg, err := ui.ParseSVG(raw); err == nil {
			if w, h := svg.Size(); w > 0 && h > 0 {
				return svg
			}
		}
		return nil
	}
	if bmp, err := ui.DecodeBitmapScaled(raw, 2400); err == nil {
		return bmp
	}
	img, _ := ui.DecodeImage(raw)
	return img
}

func (v *View) remoteImage(ctx *ui.Context, rawURL string) *ui.Signal[remoteImageState] {
	if sig, ok := v.remoteImages[rawURL]; ok {
		return sig
	}
	sig := ui.NewSignal(remoteImageState{})
	v.remoteImages[rawURL] = sig
	reqCtx := v.remoteCtx
	if reqCtx == nil {
		reqCtx = context.Background()
	}
	referer := v.opts.Article.CanonicalURL
	if referer == "" {
		referer = v.opts.Article.URL
	}
	fetch := v.opts.FetchImage
	go func() {
		var raw []byte
		var ct string
		if fetch != nil {
			raw, ct = fetch(reqCtx, rawURL, referer)
		} else {
			raw, ct = importer.FetchImageBytes(reqCtx, rawURL, referer, 12<<20, 15*time.Second)
		}
		img := decodeRemoteImage(raw, ct)
		if reqCtx.Err() != nil {
			return
		}
		ctx.Post(func() {
			sig.Set(remoteImageState{img: img, done: true})
		})
	}()
	return sig
}

func (v *View) articleLayout(ctx *ui.Context, width float32) (*Document, float32) {
	doc := *v.doc
	doc.paragraphs = nil
	size := float32(v.fontSize.Get())
	shaper := paper{ctx: ctx}
	translated := v.translated.Get()
	labelWidth := float32(0)
	meta := s.Of(s.Font(v.theme.Serif), s.FontSize(.82*size), s.FontWeight(s.Semibold))
	for _, p := range v.doc.paragraphs {
		if label := p.block.article.label; label != "" {
			labelWidth = max(labelWidth, ctx.ShapeText(label, meta, 0).Width)
		}
	}
	// Adjacent vertical margins collapse in the article body.
	previous := float32(0)
	for i := 0; i < len(v.doc.paragraphs); i++ {
		p := v.doc.paragraphs[i]
		b := *p.block
		info := b.article
		if table := info.table; table != nil {
			cells := v.tableLayout(&shaper, v.doc.paragraphs[i:i+len(table.cells)], width, size)
			cells[0].block.margin = previous
			doc.paragraphs = append(doc.paragraphs, cells...)
			i += len(table.cells) - 1
			previous = 0
			continue
		}
		font, scale, leading := v.theme.Serif, size, v.resources.LineHeight
		var weight s.Attr
		var top, bottom float32
		switch info.tag {
		case "h1", "h2", "h3", "h4", "h5", "h6":
			scale *= map[string]float32{"h1": 1.52, "h2": 1.28, "h3": 1.14, "h4": 1, "h5": 1, "h6": 1}[info.tag]
			top, bottom = scale*1.55, scale*.45
			if info.tag == "h1" || info.tag == "h2" {
				top, bottom = scale*1.9, scale*.5
			}
			font, leading, weight = v.theme.UI, 1.28, s.FontWeight(650)
		case "p":
			bottom = size * 1.05
		case "pre":
			font, scale, leading = "JetBrains Mono", size*.84, 1.6
		case "hr":
			top, bottom = size*1.35, size*.8
		case "metadata":
			scale *= .82
			if !info.first {
				top = 2
			}
			if info.last {
				bottom = scale * 1.6
			}
			leading = 1.6
			if info.label != "" {
				b.labelGap = labelWidth - ctx.ShapeText(info.label, meta, 0).Width + 12
			}
		case "figcaption":
			font, scale, leading = v.theme.UI, size*.72, 1.4
			top = scale * .45
			b.muted = true
			if info.last {
				bottom = size
			}
		case "img":
			if info.first {
				top = size
			}
			if info.last {
				bottom = size
			}
		}
		if info.list > 0 {
			top, bottom = size*.35, size*.35
			if info.first {
				top = size
			}
			if info.last {
				bottom = size
			}
			b.indent = layoutUnit(size * 1.35 * float32(info.list))
		}
		if info.quote {
			b.indent += 26
		}
		b.size = scale
		b.height = layoutUnit(scale * leading)
		b.font = s.Of(s.Font(font), s.FontSize(scale), s.LineHeight(b.height/scale), weight)
		if len(doc.paragraphs) > 0 || info.nested {
			b.margin = max(previous, layoutUnit(top))
		}
		previous = layoutUnit(bottom)
		p.block = &b
		doc.paragraphs = append(doc.paragraphs, *shaper.wrap(&p, b.available(width)))
		if seg, ok := translated[p.offsets[0]]; ok {
			translation, style := v.translatedParagraph(seg, p.offsets[len(p.offsets)-1], size)
			style.article = &articleBlock{tag: "translation", nested: info.nested}
			if seg.Status == "ready" {
				local := &Document{}
				parser := articleParser{doc: local}
				parser.append(strings.TrimSpace(seg.TranslatedText), importer.TextRun{}, false)
				translation.text = parser.text.String()
				translation.offsets = append(parser.offsets, len(local.source))
				style.article.local = local
			}
			if info.list > 0 {
				style.indent = b.indent
			}
			style.margin, previous = max(0, previous-layoutUnit(.2*style.size)), style.margin
			translation.block = &style
			wrapped := shaper.wrap(&translation, style.available(width)-style.translation.spaceX)
			if v.opts.Settings.BilingualTranslationStyle == "border" && !strings.ContainsRune(wrapped.text, '\n') {
				// A one-line inline-block shares the parent line's baseline.
				style.margin += (layoutUnit(size*v.resources.LineHeight) - style.height) / 2
			}
			doc.paragraphs = append(doc.paragraphs, *wrapped)
		}
	}
	// Only direct children lose their outer margins at the edge of the body.
	if !doc.paragraphs[len(doc.paragraphs)-1].block.article.nested {
		previous = 0
	}
	return &doc, previous
}

func (b *blockStyle) available(width float32) float32 {
	width -= b.indent
	if b.article.tag == "pre" {
		width -= 36
	}
	return width
}

func (v *View) articleElement(b *blockStyle, para *paragraph, render func() ui.Element) ui.Element {
	info := b.article
	if info.tag == "hr" {
		return ui.Box().Style(s.MarginTop(b.margin), s.Height(1), s.Background(v.theme.Ink.Alpha(.48)))
	}
	if img := info.image; img != nil {
		w, h := ui.ImageSize(img)
		return Image(img).Fit(ui.Contain).Label(info.alt).Style(s.MarginTop(b.margin), s.MaxWidth(s.Fill), s.Width(w), s.AspectRatio(w/h), s.Radius(14), s.AlignSelf(s.Start))
	}
	if info.imageURL != "" {
		sig := v.remoteImage(ui.Current(), info.imageURL)
		return ui.Box().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
			ui.Dynamic(func() {
				st := sig.Get()
				if st.img != nil {
					w, h := ui.ImageSize(st.img)
					Image(st.img).Fit(ui.Contain).Label(info.alt).Style(s.MarginTop(b.margin), s.MaxWidth(s.Fill), s.Width(w), s.AspectRatio(w/h), s.Radius(14), s.AlignSelf(s.Start))
					return
				}
				if !st.done {
					placeholder := ui.Box().Style(s.MarginTop(b.margin), s.MaxWidth(s.Fill), s.Radius(14), s.Background(v.theme.Well.Color), s.AlignSelf(s.Start))
					if info.imgW > 0 && info.imgH > 0 {
						placeholder.Style(s.Width(info.imgW), s.AspectRatio(info.imgW/info.imgH))
					} else {
						placeholder.Style(s.Width(s.Fill), s.Height(180))
					}
					return
				}
				if info.alt != "" {
					ui.Text(info.alt).Unselectable().Style(s.MarginTop(b.margin), s.Font(v.theme.UI), s.FontSize(12), s.TextColor(v.theme.MutedForeground.Color))
				}
			})
		})
	}
	outer := ui.Column().Style(s.NoShrink(true), s.MarginTop(b.margin), s.PaddingLeft(b.indent))
	if info.quote {
		outer.Style(s.BorderWidth(0, 0, 0, 4), s.BorderColor(v.theme.Accent.Color), s.PaddingLeft(b.indent-4))
		if info.continuation {
			outer.Style(s.MarginTop(0), s.PaddingTop(b.margin))
		}
	}
	if info.tag == "pre" {
		outer.Style(s.Radius(16), s.Background(v.theme.CodeBackground.Color), s.TextColor(v.theme.CodeForeground.Color), s.Padding(18))
	}
	if info.tag == "metadata" {
		outer.Style(s.Opacity(.72))
		if info.last {
			outer.Style(s.BorderWidth(0, 0, 1, 0), s.BorderColor(v.theme.Edge.Color), s.PaddingBottom(layoutUnit(.9*b.size)))
		}
	}
	var el ui.Element
	outer.Children(func() {
		el = render().Style(b.font, s.NoShrink(true), s.NoWrap(true), s.Height(b.height*float32(strings.Count(para.text, "\n")+1)))
	})
	return el
}
