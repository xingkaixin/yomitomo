package reader

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type translationBlock struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Offset int    `json:"-"`
	End    int    `json:"-"`
}

type translations struct {
	*View
	scope   string
	source  func() string
	blocks  func() []translationBlock
	saved   *ui.Signal[*store.ArticleTranslation]
	visible *ui.Signal[bool]
	pending *ui.Signal[string]
	busy    *ui.Signal[bool]
	closed  bool
}

func (v *View) initTranslation(scope string, source func() string, blocks func() []translationBlock) {
	if v.opts.Invoke == nil {
		return
	}
	tr := &translations{View: v, scope: "readerTranslation." + scope + ".", source: source, blocks: blocks, pending: ui.NewSignal("")}
	v.translation = tr
	ui.OnCleanup(func() { tr.closed = true })
	var current *store.ArticleTranslation
	if v.doc.article != nil {
		current = tr.read(source())
	}
	tr.saved = ui.NewSignal(current)
	tr.visible = ui.NewSignal(current != nil)
	tr.busy = ui.NewSignal(current != nil && current.Status == "translating")
	if v.doc.article == nil {
		ui.Watch(source, func(id, _ string) {
			tr.pending.Set("")
			tr.show(tr.read(id))
		})
	}
	// Reflowing a chapter under an active drag would move the quote before
	// the reader releases the pointer. Apply completed paragraphs afterwards.
	ui.Watch(func() *store.ArticleTranslation {
		if !tr.visible.Get() {
			return nil
		}
		return tr.saved.Get()
	}, func(value, _ *store.ArticleTranslation) {
		if value == nil {
			tr.render(nil)
			return
		}
		applied := false
		ui.Watch(func() bool {
			return v.selection.Get() == nil && !v.composing.Get() && (v.paper == nil || !v.paper.scope.Selecting())
		}, func(ready, _ bool) {
			if ready && !applied {
				applied = true
				tr.render(value)
			}
		})
	})
	if v.opts.WatchTranslation == nil {
		return
	}
	ctx := ui.Current()
	var cancel func()
	stop := v.opts.WatchTranslation(func(id string) {
		ctx.Post(func() {
			if tr.closed || source() != id || cancel != nil {
				return
			}
			cancel = ctx.After(180*time.Millisecond, func() {
				cancel = nil
				if source() == id && tr.busy.Peek() {
					tr.show(tr.read(id))
				}
			})
		})
	})
	ui.OnCleanup(func() {
		stop()
		if cancel != nil {
			cancel()
		}
	})
}

func (tr *translations) read(id string) *store.ArticleTranslation {
	value, err := tr.opts.Invoke(context.Background(), "article-translation:get-current", tr.request(id))
	if err != nil {
		ui.Current().Post(func() { tr.message.Set(tr.label("translationFailed")) })
	}
	current, _ := value.(*store.ArticleTranslation)
	return current
}

func translationTag(tag string) bool {
	switch tag {
	case "p", "li", "blockquote", "h1", "h2", "h3", "h4", "h5", "h6":
		return true
	}
	return false
}

func translationSource(index int, tag, text string, offset int) (translationBlock, bool) {
	text = strings.Join(strings.Fields(text), " ")
	heading := tag[0] == 'h'
	length := len(utf16.Encode([]rune(text)))
	url := (strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://")) && !strings.Contains(text, " ")
	if url || heading && length < 2 || !heading && length < 12 && !strings.ContainsFunc(text, func(r rune) bool { return r >= 0x3400 && r <= 0x9fff }) {
		return translationBlock{}, false
	}
	return translationBlock{ID: fmt.Sprintf("block_%d_%s", index, importer.HashText(text)), Text: text, Offset: offset}, true
}

func (v *View) bookTranslation() {
	var meta struct{ Format string }
	if json.Unmarshal(v.opts.Article.Ebook.Metadata, &meta) != nil || meta.Format != "epub" {
		return
	}
	current := func() importer.EpubChapterIndex { return v.doc.book.Chapters[v.book.page().chapter] }
	v.initTranslation("chapter", func() string { return current().ID }, func() []translationBlock {
		ch := current()
		var blocks []translationBlock
		index := 0
		for _, p := range v.doc.book.Paragraphs {
			if p.ChapterID != ch.ID {
				continue
			}
			if !translationTag(p.Tag) {
				continue
			}
			index++
			if p.HasCode {
				continue
			}
			if block, ok := translationSource(index, p.Tag, p.Text, p.TextStart); ok {
				blocks = append(blocks, block)
			}
		}
		return blocks
	})
}

func (tr *translations) request(source string) map[string]any {
	return map[string]any{"articleId": tr.opts.Article.ID, "sourceId": source, "targetLanguage": tr.opts.Settings.BilingualTranslationTargetLanguage}
}

func (tr *translations) label(key string) string { return tr.words.T(tr.scope + key) }

func (tr *translations) show(value *store.ArticleTranslation) {
	tr.saved.Set(value)
	tr.visible.Set(value != nil)
	tr.busy.Set(value != nil && value.Status == "translating")
}

func (tr *translations) render(value *store.ArticleTranslation) {
	if value == nil {
		if tr.translated.Peek() != nil {
			tr.translated.Set(nil)
		}
		return
	}
	byID := make(map[string]store.ArticleTranslationSegment)
	for _, seg := range value.Segments {
		byID[seg.SourceBlockID] = seg
	}
	shown := make(map[int]store.ArticleTranslationSegment)
	for _, block := range tr.blocks() {
		if seg, ok := byID[block.ID]; ok && seg.SourceText == block.Text {
			shown[block.Offset] = seg
		}
	}
	tr.translated.Set(shown)
}

func (tr *translations) run(action, retry string, replaced []string) {
	if tr.busy.Peek() {
		return
	}
	id := tr.source()
	input := tr.request(id)
	command := "article-translation:translate"
	if action == "DeleteTranslation" {
		command = "article-translation:delete-current"
	} else {
		blocks := tr.blocks()
		if len(blocks) == 0 {
			tr.message.Set(tr.label("translationNoText"))
			return
		}
		input["sourceBlocks"] = blocks
		input["force"] = action == "Retranslate"
		if retry != "" {
			input["sourceBlockIds"] = []string{retry}
		}
	}
	opening := action != "DeleteTranslation" && !tr.visible.Peek()
	tr.busy.Set(true)
	ctx := ui.Current()
	go func() {
		result, err := tr.opts.Invoke(context.Background(), command, input)
		// A missing model can reject a retranslation before it replaces
		// anything. Keep the old notes until the replacement succeeds.
		removed := true
		if err == nil {
			for _, annotationID := range replaced {
				out, deleteErr := tr.opts.Invoke(context.Background(), "article:delete-annotation", map[string]string{
					"articleId": tr.opts.Article.ID, "annotationId": annotationID,
				})
				if deleteErr != nil || out == nil {
					removed = false
					break
				}
			}
		}
		ctx.Post(func() {
			if tr.closed {
				return
			}
			if id != tr.source() {
				return
			}
			tr.busy.Set(false)
			if err != nil {
				msg := tr.label("translationFailed")
				if action == "DeleteTranslation" {
					msg = tr.label("deleteTranslationFailed")
				}
				if strings.Contains(err.Error(), "PROVIDER_") {
					msg = tr.words.T("assistantErrors.providerUnconfigured")
				}
				tr.message.Set(msg)
				return
			}
			if opening && result != nil {
				tr.sound("reader.translation_on")
			}
			switch value := result.(type) {
			case store.ArticleTranslation:
				tr.show(&value)
			case *store.ArticleTranslation:
				tr.show(value)
			case nil:
				tr.show(nil)
			}
			if len(replaced) > 0 {
				if !tr.reloadMarks() || !removed {
					tr.message.Set(tr.words.T("discussion.deleteFailed"))
				}
				if tr.findMark(tr.active.Peek()).record.ID == "" {
					tr.active.Set("")
				}
			}
		})
	}()
}

func (tr *translations) confirmAction() {
	ui.DialogFor(tr.pending, func(action string, panel ui.Element) {
		close := func() { tr.pending.Set("") }
		var replaced []string
		if current := tr.saved.Peek(); tr.doc.article != nil && current != nil && action != "Translate" {
			blocks := map[string]bool{}
			for _, seg := range current.Segments {
				blocks[seg.SourceBlockID] = true
			}
			for _, m := range tr.marks.Peek() {
				if m.anchor.onTranslation() && blocks[m.anchor.SegmentID] {
					replaced = append(replaced, m.record.ID)
				}
			}
		}
		detail := tr.label("confirm" + action + "Description")
		if n := len(replaced); n > 0 {
			key := tr.scope + "translationAnnotationsRemovalNotice"
			if n > 1 && tr.words.T(key+"_other") != "" {
				key += "_other"
			}
			detail += "\n\n" + tr.words.T(key, "count", n)
		}
		tr.confirm(panel, tr.label("confirm"+action+"Title"), detail, tr.label("confirm"+action), close, func() {
			close()
			tr.run(action, "", replaced)
		})
	})
}

func (v *View) translationButton() {
	icons, t := v.resources.Symbols, v.theme
	tr := v.translation
	if tr == nil {
		v.iconButton(icons["translate"], v.words.T("readerTranslation.article.translate")).Disabled(true)
		return
	}
	ui.Dynamic(func() {
		if tr.busy.Get() {
			v.iconButton(icons["refresh"], tr.label("translating")).Disabled(true)
			return
		}
		if tr.saved.Get() == nil {
			v.iconButton(icons["translate"], tr.label("translate")).OnClick(func() { tr.pending.Set("Translate") })
			return
		}
		state := "showTranslation"
		if tr.visible.Get() {
			state = "hideTranslation"
		}
		name := tr.label(state)
		open := ui.NewSignal(false)
		b := v.iconButton(icons[state], name).OnClick(func() { open.Set(!open.Peek()) })
		if tr.visible.Get() {
			b.Style(s.Background(t.Ink.Alpha(.1)), s.TextColor(t.Ink.Color))
		}
		ui.Popover(b, open, func(panel ui.Element) {
			panel.Style(v.panelStyle(), s.Align(s.Stretch), s.Radius(10), s.Background(t.Paper.Color), s.FontSize(13))
			v.menuItem(icons[state], name, func() {
				open.Set(false)
				if tr.visible.Peek() {
					tr.visible.Set(false)
					tr.sound("reader.translation_off")
				} else {
					tr.visible.Set(true)
					tr.sound("reader.translation_on")
				}
			})
			v.menuItem(icons["refresh"], tr.label("retranslate"), func() { open.Set(false); tr.pending.Set("Retranslate") })
			v.menuItem(icons["remove"], tr.label("deleteTranslation"), func() { open.Set(false); tr.pending.Set("DeleteTranslation") })
		}, ui.Placement{Align: s.End})
	})
}

type translationBlockStyle struct {
	*store.ArticleTranslationSegment
	frame          s.Attr
	spaceX, spaceY float32
}

func (v *View) translatedParagraph(seg store.ArticleTranslationSegment, at int, size float32) (paragraph, blockStyle) {
	text := strings.Join(strings.Fields(seg.TranslatedText), " ")
	if seg.Status == "failed" {
		text = v.words.T("readerTranslation.common.retryTranslationSegment")
	}
	if seg.Status == "translating" {
		text = "…"
	}
	size *= .9
	offsets := make([]int, len([]rune(text))+1)
	for i := range offsets {
		offsets[i] = at
	}
	tr := &translationBlockStyle{ArticleTranslationSegment: &seg}
	// Only the text is selectable. Reserve the frame separately so the
	// reader uses the same text origin for dragging, wrapping and highlights.
	switch v.opts.Settings.BilingualTranslationStyle {
	case "blockquote":
		top, left, bottom := layoutUnit(size*.42), layoutUnit(size*.9), layoutUnit(size*.46)
		tr.spaceX, tr.spaceY = left+3, top+bottom
		tr.frame = s.Of(s.BorderWidth(0, 0, 0, 3), s.BorderColor(v.theme.Primary.Alpha(.68)), s.Padding(top, 0, bottom, left))
	case "border":
		x, y := layoutUnit(size*.42), layoutUnit(size*.18)
		tr.spaceX, tr.spaceY = 2*(x+1), 2*(y+1)
		tr.frame = s.Of(s.AlignSelf(s.Start), s.MaxWidth(s.Fill), s.BorderWidth(1), s.BorderColor(v.theme.Primary.Alpha(.45)), s.Radius(6), s.Padding(y, x))
	}
	style := blockStyle{start: at, size: size, height: layoutUnit(size * 1.72), margin: layoutUnit(size * 1.14), translation: tr,
		font: s.Of(s.Font(v.theme.UI), s.FontSize(size), s.LineHeight(1.72))}
	return paragraph{text: text, offsets: offsets}, style
}

func (v *View) translationElement(para *paragraph) ui.Element {
	b := para.block
	var el ui.Element
	ui.Column().Style(s.NoShrink(true), s.MarginTop(b.margin), s.MarginLeft(b.indent), b.translation.frame).Children(func() {
		el = ui.Text(para.text).Style(b.font, s.NoWrap(true), s.Height(b.height*float32(strings.Count(para.text, "\n")+1)))
		if b.translation.Status == "failed" {
			el.Role(ui.RoleButton).Label(v.words.T("readerTranslation.common.retryTranslationSegment")).Style(s.Cursor(s.CursorPointer), s.TextColor(v.theme.Primary.Color)).OnClick(func() {
				v.translation.run("Translate", b.translation.SourceBlockID, nil)
			})
			return
		}
		el.Style(s.TextColor(func() s.Color {
			paper := v.paperTone.Get()
			return paper.Ink.Mix(paper.Muted.Color, .24)
		}))
		switch v.opts.Settings.BilingualTranslationStyle {
		case "blur":
			el.Style(s.Blur(4), s.Opacity(.75), s.Hover(s.Blur(0), s.Opacity(1)))
		case "weakened":
			el.Style(s.TextColor(func() s.Color { return v.paperTone.Get().Muted.Color }))
		case "dashedLine", "":
			el.Style(s.DottedUnderline(true), s.UnderlineOffset(5), s.DecorationColor(v.theme.Primary.Alpha(.72)))
		}
	})
	return el
}
