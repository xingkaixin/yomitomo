package reader

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func timestamp(raw string) int64 {
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}

// Electron groups all descendants under their first available ancestor,
// including legacy replies whose immediate parent is missing.
type commentThread []store.CommentRecord

func commentThreads(comments []store.CommentRecord) []commentThread {
	index := make(map[string]int, len(comments))
	for i, c := range comments {
		index[c.ID] = i
	}
	roots := make(map[int]int, len(comments))
	groups := make([]commentThread, len(comments))
	for i := range comments {
		j := i
		var path []int
		for {
			if root, ok := roots[j]; ok {
				j = root
				break
			}
			parent, ok := index[comments[j].ReplyTo]
			if !ok || comments[j].ReplyTo == "" {
				break
			}
			if at := slices.Index(path, j); at >= 0 {
				j = slices.Min(path[at:])
				break
			}
			path = append(path, j)
			j = parent
		}
		for _, k := range path {
			roots[k] = j
		}
		if groups[j] == nil {
			groups[j] = commentThread{comments[j]}
		}
		if j != i {
			groups[j] = append(groups[j], comments[i])
		}
	}
	older := func(a, b store.CommentRecord) int { return cmp.Compare(timestamp(a.CreatedAt), timestamp(b.CreatedAt)) }
	groups = slices.DeleteFunc(groups, func(g commentThread) bool { return g == nil })
	for _, g := range groups {
		slices.SortStableFunc(g[1:], older)
	}
	slices.SortStableFunc(groups, func(a, b commentThread) int { return older(a[0], b[0]) })
	return groups
}

func (v *View) author() store.AnnotationAuthorRef {
	user := v.opts.User
	return store.AnnotationAuthorRef{Kind: "user", UserID: user.ID, Username: user.Username, Nickname: user.Nickname, AnnotationColor: user.AnnotationColor}
}

func (v *View) notifications() {
	ctx := ui.Current()
	ui.Effect(func() {
		if v.message.Get() != "" {
			ui.OnCleanup(ctx.After(2200*time.Millisecond, func() { v.message.Set("") }))
		}
	})
	ui.Show(func() bool { return v.message.Get() != "" }, func() {
		ui.Text(v.message.Get).Style(v.panelStyle(), s.Padding(10, 18), s.Radius(14), s.Position(s.Absolute), s.AlignSelf(s.Center), s.Bottom(20), s.MaxWidth(s.Percent(80)))
	})
}

func (v *View) lineColor(rec store.AnnotationRecord) string {
	a := rec.Author
	if rec.Color != "" && rec.Color != a.AnnotationColor {
		return rec.Color
	}
	if dist := rec.Distillation; dist != nil && dist.Status == "published" && v.distillationColor.Get() != "" {
		return v.distillationColor.Get()
	}
	if a.Kind == "agent" {
		for _, agent := range v.opts.Agents {
			if agent.ID == a.AgentID || agent.Username == a.Username {
				return cmp.Or(agent.AnnotationColor, a.AnnotationColor, rec.Color)
			}
		}
	} else if a.UserID == "" || a.UserID == v.opts.User.ID {
		return cmp.Or(v.opts.User.AnnotationColor, a.AnnotationColor, rec.Color)
	}
	return cmp.Or(a.AnnotationColor, rec.Color, v.opts.User.AnnotationColor)
}

type noteSummary struct {
	body      string
	published bool
	thought   store.CommentRecord
	count     int
}

func summarizeNote(m mark) noteSummary {
	if d := m.record.Distillation; d != nil && d.Status == "published" && strings.TrimSpace(d.Content) != "" {
		return noteSummary{body: strings.Join(strings.Fields(d.Content), " "), published: true}
	}
	threads := commentThreads(m.record.Comments)
	preview := noteSummary{body: m.anchor.Exact, count: len(threads)}
	for _, thread := range threads {
		c := thread[0]
		if strings.TrimSpace(c.Content) != "" && (preview.thought.ID == "" || c.Author.Kind == "user") {
			preview.thought, preview.body = c, c.Content
			if c.Author.Kind == "user" {
				break
			}
		}
	}
	return preview
}

func (note noteSummary) textStyle(t Theme) s.Attr {
	font, lines := t.UI, 6
	if note.thought.ID == "" {
		font = t.Serif
		if !note.published {
			lines = 2
		}
	}
	return s.Of(s.Font(font), s.FontSize(15), s.LineHeight(26.0/15), s.Pretty(true), s.MaxLines(lines))
}

func (v *View) card(m mark, index int, stack bool, note noteSummary) {
	t, w, symbols := v.theme, v.words, v.resources.Symbols
	rec := m.record
	date, actions := rec.CreatedAt, "readerUi.openHighlightActions"
	if note.published {
		d := rec.Distillation
		date, actions = cmp.Or(d.UpdatedAt, d.PublishedAt, rec.UpdatedAt), "readerUi.openDistillationActions"
	}
	// Each card can be rebuilt when another note changes or the page reflows.
	edit := ui.NewSignal(v.inlineDrafts[note.thought.ID])
	startEdit := func() {
		if edit.Peek() == nil {
			draft := ui.NewSignal(note.thought.Content)
			v.inlineDrafts[note.thought.ID] = draft
			edit.Set(draft)
		}
	}
	muted, link := t.Muted.Color, t.Link.Color
	ui.Row().Style(s.Align(s.Center), s.Height(20.5), s.FontSize(12), s.TextColor(muted), s.Gap(8)).Children(func() {
		if !stack {
			ui.Textf("%d", index+1).Style(s.Font(t.Serif), s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(t.Link.Color))
		}
		if note.published {
			ui.Text(w.T("readerUi.distillations")).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(link))
		}
		ui.Text(v.labels.timestamp(date))
		ui.Spacer()
		open := ui.NewSignal(false)
		button := v.iconButton(symbols["more"], w.T(actions)).Style(s.Width(24), s.Height(24), s.TextColor(muted), s.MarginRight(-4)).OnClick(func() { open.Set(!open.Peek()) })
		ui.Popover(button, open, func(panel ui.Element) {
			panel.Style(v.panelStyle(), s.Width(142), s.Radius(10), s.Background(t.Paper.Color), s.Font(t.UI), s.FontSize(12), s.Align(s.Stretch))
			v.colorChoices(w.T("readerUi.highlightColor"), func() string { return v.lineColor(rec) }, func(hex string) {
				open.Set(false)
				if !v.mutate(rec.ID, "save-annotation-color", map[string]any{"color": hex}) {
					v.message.Set(w.T("discussion.colorFailed"))
				}
			})
			ui.Box().Style(s.Height(1), s.MarginY(5), s.Background(t.Edge.Color))
			if note.thought.ID != "" && v.canEdit(note.thought) {
				v.menuItem(symbols["edit"], w.T("readerUi.editThought"), func() { open.Set(false); startEdit() })
			}
			v.menuItem(v.resources.Icons.Search, w.T("readerUi.findRelated"), func() { open.Set(false); v.related.Set(m.anchor.Exact) })
			if note.published {
				v.menuItem(symbols["discussion"], w.T("readerUi.enterDiscussion"), func() { open.Set(false); v.openDiscussion(rec.ID) })
			}
			v.menuItem(symbols["remove"], w.T("readerUi.deleteAnnotation"), func() { open.Set(false); v.deleting.Set(rec.ID) }).Style(s.TextColor(t.Primary.Color))
		}, ui.Placement{Align: s.End, Offset: 6})
	})
	ui.Dynamic(func() {
		if draft := edit.Get(); draft != nil {
			v.inlineThought(rec.ID, note.thought, draft, v.message, func() {
				delete(v.inlineDrafts, note.thought.ID)
				edit.Set(nil)
			})
			return
		}
		el := ui.Text(note.body).Style(note.textStyle(t), s.Cursor(s.CursorPointer)).OnClick(func() { v.navigate(index) })
		if !note.published && note.thought.ID == "" {
			el.Style(s.TextColor(muted))
		}
	})
	if note.published {
		return
	}
	ui.Row().Style(s.Height(32), s.Align(s.Center), s.FontSize(12), s.TextColor(muted), s.Gap(5)).Children(func() {
		ui.Dynamic(func() {
			var pending []store.CommentRecord
			if v.chat != nil {
				for _, run := range v.chat.notes.Get() {
					e := run.event
					if e.Channel.AnnotationID == rec.ID && e.Channel.Kind == "annotation" && e.Status != "failed" {
						pending = append(pending, store.CommentRecord{Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: e.AgentID}})
					}
				}
			}
			ui.Text(strconv.Itoa(note.count + len(pending)))
			ui.Icon(symbols["bulb"].SVG).Style(s.Width(14), s.Height(14), s.TextColor(link))
			seen := map[string]bool{}
			for _, c := range append(slices.Clone(rec.Comments), pending...) {
				id := cmp.Or(c.Author.AgentID, c.Author.Username)
				if c.Author.Kind != "agent" || seen[id] {
					continue
				}
				seen[id] = true
				if len(seen) > 4 {
					continue
				}
				margin := float32(3)
				if len(seen) > 1 {
					margin = -12
				}
				ui.Box().Style(s.MarginLeft(margin), s.MaxWidth(23)).Children(func() { v.avatar(c, 23, true) })
			}
			if len(seen) > 4 {
				ui.Textf("+%d", len(seen)-4)
			}
		})
		ui.Spacer()
		v.menuItem(symbols["discussion"], w.T("readerUi.enterDiscussion"), func() { v.openDiscussion(rec.ID) }).Style(s.Padding(0, 2, 0, 8), s.MarginRight(-2), s.Gap(5), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(link), s.NoShrink(true))
	})
}

func (v *View) inlineThought(id string, c store.CommentRecord, draft, failure *ui.Signal[string], close func()) {
	t, w := v.theme, v.words
	disabled := func() bool { return strings.TrimSpace(draft.Get()) == "" || draft.Get() == c.Content }
	save := func() {
		if disabled() {
			return
		}
		updated := c
		updated.Content = draft.Peek()
		if !v.mutate(id, "save-comment", map[string]any{"comment": updated}) {
			failure.Set(w.T("discussion.editFailed"))
			return
		}
		failure.Set("")
		close()
	}
	field := ui.TextAreaBase(draft).Lines(3, 8).OnSubmit(save)
	v.retainFocus(field)
	rail := ui.Current() == v.windows.reader
	field.Style(s.CaretColor(t.Ink.Color), s.TextColor(t.Ink.Color))
	if rail {
		field.Label(w.T("readerUi.thoughtContent")).Style(s.Padding(8), s.BorderWidth(1), s.BorderColor(t.Edge.Color), s.Radius(8), s.LineHeight(1.6))
	} else {
		field.Label(w.T("discussion.editMessageAria")).Style(s.Padding(0), s.MinHeight(68), s.FontSize(14), s.LineHeight(1.65))
	}
	field.OnTextKey(func(k ui.TextKey) bool {
		if k.Key != ui.KeyEscape || field.Composing() {
			return false
		}
		close()
		return true
	})
	field.Focus()
	row := ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.FontSize(12), s.Gap(6))
	row.Children(func() {
		cancel := ui.Button(v.labels.Cancel).Style(v.buttonStyle()).OnClick(close)
		submit := ui.Button(w.T("common.save")).Style(v.primary()).Disabled(disabled).OnClick(save)
		if !rail {
			row.Style(s.Gap(8))
			style := s.Of(s.Height(28), s.Padding(0, 12), s.Radius(8), s.FontWeight(s.Medium))
			cancel.Style(style, s.BorderWidth(1), s.BorderColor(t.Edge.Color))
			submit.Style(style, s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color), s.Disabled(s.Opacity(.45)))
		}
	})
}

func (v *View) mutate(id, op string, input map[string]any) bool {
	input["articleId"], input["annotationId"] = v.opts.Article.ID, id
	out, err := v.opts.Invoke(context.Background(), "article:"+op, input)
	if err != nil || out == nil {
		return false
	}
	return v.reloadMarks()
}

func (v *View) reloadMarks() bool {
	out, err := v.opts.Invoke(context.Background(), "article:get", v.opts.Article.ID)
	art, ok := out.(*store.ArticleRecord)
	if err != nil || !ok || art == nil {
		return false
	}
	marks, err := v.doc.marks(art.Annotations)
	if err != nil {
		return false
	}
	v.opts.Article.Annotations = art.Annotations
	v.marks.Set(marks)
	return true
}

func (v *View) primary() s.Attr {
	t := v.theme
	return s.Of(v.buttonStyle(), s.Padding(7, 14), s.Background(t.Primary.Color), s.TextColor(t.Panel.Color), s.Hover(s.Background(t.Link.Color), s.TextColor(t.Panel.Color)))
}

func (v *View) dialogStyle() s.Attr {
	return s.Of(v.panelStyle(), s.Align(s.Stretch), s.Radius(14), s.Padding(20), s.Gap(14), s.Font(v.theme.UI), s.FontSize(14), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(92)), s.Width(410))
}

func (v *View) confirm(panel ui.Element, title, detail, action string, close, submit func()) {
	t := v.theme
	panel.Style(v.dialogStyle())
	ui.Text(title).Style(s.FontSize(17), s.FontWeight(s.Semibold))
	ui.Text(detail).Style(s.TextColor(t.Muted.Color), s.LineHeight(1.6))
	ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Button(v.labels.Cancel).Style(v.buttonStyle()).OnClick(close)
		ui.Button(action).Style(v.primary()).OnClick(submit)
	})
}

func (v *View) discussion() {
	w := v.words
	ui.DialogFor(v.deleting, func(id string, panel ui.Element) {
		close := func() { v.deleting.Set("") }
		v.confirm(panel, w.T("readerUi.deleteAnnotationConfirmTitle"), w.T("readerUi.deleteAnnotationConfirmDescription"), w.T("readerUi.deleteAnnotationConfirmAction"), close, func() {
			close()
			if !v.mutate(id, "delete-annotation", map[string]any{}) {
				v.message.Set(w.T("discussion.deleteFailed"))
				return
			}
			if v.active.Peek() == id {
				v.active.Set("")
			}
		})
	})
	v.annotationWindows()
}

func (v *View) findMark(id string) mark {
	marks := v.marks.Get()
	if i := slices.IndexFunc(marks, func(m mark) bool { return m.record.ID == id }); i >= 0 {
		return marks[i]
	}
	return mark{}
}

func (v *View) retainFocus(field *ui.TextAreaElement) {
	if ui.Current() == v.windows.reader {
		field.OnFocus(func(focused bool) {
			if focused {
				v.draftField = field
			}
		})
		ui.OnCleanup(func() {
			if v.draftField == field {
				v.draftField = nil
			}
		})
	}
}

func (v *View) messageField(draft *ui.Signal[string], placeholder string, post func()) *ui.TextAreaElement {
	field := ui.TextAreaBase(draft).Lines(3, 8).Placeholder(placeholder).OnSubmit(post)
	v.retainFocus(field)
	field.Label(placeholder).Style(s.Padding(12), s.LineHeight(1.6), s.MinHeight(80), s.CaretColor(v.theme.Ink.Color), s.TextColor(v.theme.Ink.Color))
	field.OnTextKey(func(k ui.TextKey) bool { return v.submitMessage(k, field, post) })
	return field
}

func (v *View) submitMessage(k ui.TextKey, field *ui.TextAreaElement, post func()) bool {
	if k.Key != ui.KeyEnter || k.Mods != 0 || field.Composing() || v.opts.Settings.MessageSendShortcut != "enter" {
		return false
	}
	post()
	return true
}

var mentionPattern = regexp.MustCompile("@([\\p{L}\\p{N}_-]+)")

func (v *View) mentionButton(field *ui.TextAreaElement, draft *ui.Signal[string]) {
	if v.chat == nil || len(v.chat.agents) == 0 {
		return
	}
	open := ui.NewSignal(false)
	b := ui.Button("@").Label(v.words.T("discussion.addThought.insertMention")).KeepFocus().Style(v.buttonStyle(), s.FontSize(16)).OnClick(func() { open.Set(!open.Peek()) })
	ui.Popover(b, open, func(panel ui.Element) {
		panel.Style(v.panelStyle(), s.Align(s.Stretch), s.Radius(10), s.Font(v.theme.UI), s.FontSize(13))
		ui.ScrollView().Style(s.MaxHeight(240)).Children(func() {
			for _, ag := range v.chat.agents {
				ui.Button(ag.Nickname+" @"+ag.Username).Style(v.buttonStyle(), s.Radius(6), s.Justify(s.Start)).OnClick(func() {
					open.Set(false)
					insertMention(field, draft.Peek(), ag.Username)
				})
			}
		})
	})
}
