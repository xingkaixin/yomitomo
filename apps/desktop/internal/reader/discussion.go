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
	ui.Watch(v.message.Get, func(msg, _ string) {
		if msg != "" {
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

func (v *View) card(m mark, index int, stack bool) {
	t, w, symbols := v.theme, v.words, v.resources.Symbols
	rec := m.record
	date, actions, published := rec.CreatedAt, "readerUi.openHighlightActions", ""
	if d := rec.Distillation; d != nil && d.Status == "published" && strings.TrimSpace(d.Content) != "" {
		date, actions, published = cmp.Or(d.UpdatedAt, d.PublishedAt, rec.UpdatedAt), "readerUi.openDistillationActions", strings.TrimSpace(d.Content)
	}
	muted, link := t.Muted.Color, t.Link.Color
	if v.active.Get() != rec.ID {
		muted = muted.Alpha(.6)
		link = link.Alpha(.65)
	}
	ui.Row().Style(s.Align(s.Center), s.Height(20), s.FontSize(12), s.TextColor(muted), s.Gap(7)).Children(func() {
		if !stack {
			ui.Textf("%d", index+1).Style(s.Font(t.Serif), s.TextColor(t.Link.Color))
		}
		if published != "" {
			ui.Text(w.T("readerUi.distillations")).Style(s.FontWeight(s.Medium), s.TextColor(link))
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
			if published != "" {
				v.menuItem(symbols["discussion"], w.T("readerUi.enterDiscussion"), func() { open.Set(false); v.openDiscussion(rec.ID) })
			}
			v.menuItem(v.resources.Icons.Search, w.T("readerUi.findRelated"), func() { open.Set(false); v.related.Set(m.anchor.Exact) })
			v.menuItem(symbols["remove"], w.T("readerUi.deleteAnnotation"), func() { open.Set(false); v.deleting.Set(rec.ID) }).Style(s.TextColor(t.Primary.Color))
		}, ui.Placement{Align: s.End, Offset: 6})
	})
	if published != "" {
		ui.Text(published).Style(s.FontSize(15), s.LineHeight(26.0/15), s.MaxLines(6), s.Cursor(s.CursorPointer)).OnClick(func() { v.navigate(index) })
		return
	}
	threads := commentThreads(rec.Comments)
	var first string
	for _, thread := range threads {
		c := thread[0]
		if strings.TrimSpace(c.Content) != "" && (first == "" || c.Author.Kind == "user") {
			first = c.Content
			if c.Author.Kind == "user" {
				break
			}
		}
	}
	ui.Column().Style(s.Cursor(s.CursorPointer)).OnClick(func() { v.navigate(index) }).Children(func() {
		if first == "" {
			ui.Text(m.anchor.Exact).Style(s.TextColor(muted), s.Font(t.Serif), s.FontSize(15), s.LineHeight(26.0/15), s.Pretty(true), s.MaxLines(2))
		} else {
			ui.Text(first).Style(s.FontSize(15), s.LineHeight(26.0/15), s.MaxLines(6))
		}
	})
	ui.Row().Style(s.Height(32), s.Align(s.Center), s.FontSize(12), s.TextColor(muted), s.Gap(5)).Children(func() {
		ui.Text(strconv.Itoa(len(threads)))
		ui.Icon(symbols["bulb"].SVG).Style(s.Width(14), s.Height(14), s.TextColor(link))
		ui.Spacer()
		v.menuItem(symbols["discussion"], w.T("readerUi.enterDiscussion"), func() { v.openDiscussion(rec.ID) }).Style(s.Padding(0), s.Gap(5), s.FontSize(12), s.TextColor(link))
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

func (v *View) messageField(draft *ui.Signal[string], placeholder string, post func()) *ui.TextAreaElement {
	field := ui.TextAreaBase(draft).Lines(3, 8).Placeholder(placeholder).OnSubmit(post)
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
	field.Label(placeholder).Style(s.Padding(12), s.LineHeight(1.6), s.MinHeight(80), s.CaretColor(v.theme.Ink.Color), s.TextColor(v.theme.Ink.Color))
	field.OnTextKey(func(k ui.TextKey) bool {
		if k.Key != ui.KeyEnter || k.Mods != 0 || field.Composing() || v.opts.Settings.MessageSendShortcut != "enter" {
			return false
		}
		post()
		return true
	})
	return field
}

var mentionPattern = regexp.MustCompile("@([\\p{L}\\p{N}_-]+)")

func (v *View) mentionButton(field *ui.TextAreaElement) {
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
					start, end := field.TextSelection()
					field.ReplaceText(start, end, "@"+ag.Username+" ")
					field.Focus()
				})
			}
		})
	})
}
