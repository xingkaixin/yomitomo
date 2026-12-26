package reader

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type discussionView struct {
	*View
	id                string
	threads           *ui.Memo[[]commentThread]
	selected, failure *ui.Signal[string]
	pinned            *ui.Signal[[]string]
	editing, deleting *ui.Signal[*store.CommentRecord]
	left, collapsed   *ui.Signal[bool]
	replies           map[string]*ui.Signal[string]
}

func (g commentThread) latest() int64 {
	return max(timestamp(g[0].CreatedAt), timestamp(g[len(g)-1].CreatedAt))
}

func (v *View) thread(id string) {
	w, t := v.words, v.theme
	width := ui.Current().Size()
	d := &discussionView{View: v, id: id, selected: ui.NewSignal(""), pinned: ui.NewSignalFunc([]string(nil), slices.Equal[[]string]),
		editing: ui.NewSignal[*store.CommentRecord](nil), deleting: ui.NewSignal[*store.CommentRecord](nil),
		failure: ui.NewSignal(""), collapsed: ui.NewSignal(false), left: ui.NewSignal(false), replies: make(map[string]*ui.Signal[string])}
	d.threads = ui.NewMemoFunc(func() []commentThread {
		threads := commentThreads(v.findMark(id).record.Comments)
		pins := d.pinned.Get()
		slices.SortStableFunc(threads, func(a, b commentThread) int {
			x, y := slices.Contains(pins, a[0].ID), slices.Contains(pins, b[0].ID)
			if x != y {
				if x {
					return -1
				}
				return 1
			}
			return cmp.Compare(b.latest(), a.latest())
		})
		return threads
	}, nil)
	ui.WatchFunc(d.threads.Get, func(groups, _ []commentThread) {
		if len(groups) == 0 {
			d.selected.Set("")
			return
		}
		if !slices.ContainsFunc(groups, func(g commentThread) bool { return g[0].ID == d.selected.Peek() }) {
			d.selected.Set(groups[0][0].ID)
		}
	}, nil)
	ui.Watch(func() bool { return width.Get().Width < 760 }, func(narrow, _ bool) { d.collapsed.Set(narrow) })
	ui.Column().Style(s.Padding(20, 28), s.Gap(7)).Children(func() {
		ui.Row().Style(s.Height(22), s.Align(s.Center), s.Gap(10), s.FontSize(12), s.TextColor(t.Muted.Color)).Children(func() {
			ui.Text(w.T("discussion.quoteTitle"))
			v.menuItem(v.resources.Icons.Search, w.T("readerUi.findRelated"), func() {
				v.windows.dock(id)
				v.related.Set(v.findMark(id).anchor.Exact)
			}).Style(s.Padding(2, 6), s.Height(22), s.FontSize(12), s.TextColor(t.Muted.Color), s.Gap(5))
			ui.Spacer()
			v.colorChoices(w.T("discussion.highlightColor"), func() string { return v.lineColor(v.findMark(id).record) }, func(hex string) {
				if !v.mutate(id, "save-annotation-color", map[string]any{"color": hex}) {
					d.failure.Set(w.T("discussion.colorFailed"))
				}
			})
		})
		ui.ScrollView().Style(s.MaxHeight(96)).Children(func() {
			ui.Text(func() string { return v.findMark(id).anchor.Exact }).Selectable().Style(s.Font(t.Serif), s.FontSize(20), s.FontWeight(s.Semibold), s.LineHeight(1.6))
		})
	})
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
		d.sidebar()
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Margin(0, 8, 8, 0), s.BorderWidth(1), s.BorderColor(t.Faint.Color), s.Radius(12), s.Padding(16, 18), s.Gap(12)).Draw(func(p *ui.Painter, b ui.Rect) {
			p.FillGradient(b, ui.LinearGradient{From: t.SurfaceTop.Color, To: t.SurfaceBottom.Color, Angle: 180}, 12)
		}).Children(d.conversation)
	})
	ui.DialogFor(d.deleting, d.confirmDelete)
	ui.DialogFor(d.editing, d.editor)
}

func (d *View) avatar(c store.CommentRecord, size float32, badge bool) {
	t := d.theme
	src := c.Author.Avatar
	var img *ui.Bitmap
	if c.Author.Kind == "user" {
		src = cmp.Or(d.opts.User.Avatar, src)
	} else {
		for _, a := range d.opts.Agents {
			if a.ID == c.Author.AgentID || a.Username == c.Author.Username {
				src = cmp.Or(a.Avatar, src)
				img = d.resources.MediaImage(d.opts.Settings.UILanguage + "/" + a.PresetID + ".webp")
				break
			}
		}
	}
	if img == nil {
		img = DataImage(src)
	}
	if img != nil {
		ui.Image(img).Fit(ui.Cover).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size/2))
		return
	}
	n := []rune(strings.TrimSpace(d.nickname(c)))
	name := "AI"
	if len(n) > 0 && c.Author.Kind != "agent" {
		name = string(n[:1])
	}
	if !badge {
		ui.Text(name).Style(s.Width(size), s.FontSize(12), s.TextAlign(s.Center))
		return
	}
	bg, err := s.ParseHex(d.lineColor(store.AnnotationRecord{Author: c.Author}))
	if err != nil {
		bg = d.resources.Line.Color
	}
	ui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center), s.Radius(size/2), s.Background(bg), s.TextColor(t.OnContrast.Color), s.FontSize(11), s.FontWeight(s.Semibold)).Children(func() { ui.Text(name) })
}

func (d *discussionView) sidebar() {
	w, t, symbols := d.words, d.theme, d.resources.Symbols
	toggle := func() { d.collapsed.Set(!d.collapsed.Peek()) }
	add := func() { d.editing.Set(&store.CommentRecord{}) }
	distill := func() { d.openDistillation(d.id) }
	entry := func(collapsed bool) {
		ui.Dynamic(func() {
			label := w.T("discussion.createDistillation")
			if rec := d.findMark(d.id).record; rec.Distillation != nil && rec.Distillation.Status == "published" {
				label = w.T("discussion.viewDistillation")
			}
			outline := s.Of(s.BorderWidth(1), s.BorderColor(t.Edge.Color), s.Background(t.Panel.Color))
			if collapsed {
				d.iconButton(symbols["layers"], label).Style(outline, s.Width(28), s.Height(28)).OnClick(distill)
				return
			}
			d.menuItem(symbols["layers"], label, distill).Style(outline, s.Height(38), s.Radius(10), s.Justify(s.Center), s.FontSize(13), s.FontWeight(s.Medium))
		})
	}
	tool := s.Of(s.Width(28), s.Height(28), s.BorderWidth(1), s.BorderColor(t.Edge.Color), s.Background(t.Panel.Color), s.TextColor(t.Ink.Color))
	ui.Dynamic(func() {
		if d.collapsed.Get() {
			ui.Column().Style(s.Width(68), s.Align(s.Center), s.PaddingY(12), s.Gap(10)).Children(func() {
				d.iconButton(symbols["toc"], w.T("discussion.expandThoughts")).Style(tool).OnClick(toggle)
				d.iconButton(symbols["add"], w.T("discussion.addThought.title")).Style(tool).OnClick(add)
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(10), s.Padding(2)).Children(func() {
					ui.Dynamic(func() {
						for _, group := range d.threads.Get() {
							c := group[0]
							ui.Button("").Label(c.Content).Style(d.buttonStyle(), s.Padding(2), s.Radius(18), s.BorderWidth(1), s.BorderColor(d.selectedColor(c.ID))).OnClick(func() { d.selected.Set(c.ID) }).Children(func() { d.avatar(c, 28, true) })
						}
					})
				})
				entry(true)
			})
			return
		}
		ui.Column().Style(s.Width(s.Percent(30)), s.MinWidth(220), s.Padding(4, 12, 16, 20), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Height(28), s.Align(s.Center), s.Gap(10), s.FontSize(13), s.FontWeight(s.Semibold)).Children(func() {
				d.iconButton(symbols["toc"], w.T("discussion.collapseThoughts")).Style(tool).OnClick(toggle)
				ui.Text(w.T("discussion.thoughts"))
				ui.Text(func() string { return strconv.Itoa(len(d.threads.Get())) }).Style(s.TextColor(t.Muted.Color))
				ui.Spacer()
				d.iconButton(symbols["add"], w.T("discussion.addThought.title")).Style(tool).OnClick(add)
			})
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(10), s.PaddingRight(2)).Children(func() {
				d.activity("")
				ui.Dynamic(func() {
					threads := d.threads.Get()
					if len(threads) == 0 {
						ui.Text(w.T("discussion.noThoughts")).Style(s.TextColor(t.Muted.Color), s.FontSize(13))
					}
					for _, g := range threads {
						d.thought(g)
					}
				})
			})
			ui.Box().Style(s.Height(1), s.Background(t.Edge.Color))
			entry(false)
		})
	})
}

func (d *discussionView) selectedColor(id string) func() s.Color {
	return func() s.Color {
		if d.selected.Get() == id {
			return d.theme.Primary.Alpha(.46)
		}
		return s.Transparent
	}
}

func (d *discussionView) thought(g commentThread) {
	t, w, symbols := d.theme, d.words, d.resources.Symbols
	c := g[0]
	pinned := slices.Contains(d.pinned.Get(), c.ID)
	ui.Row().Style(s.Padding(12, 8, 12, 12), s.Align(s.Start), s.NoShrink(true), s.Gap(8), s.BorderWidth(1), s.BorderColor(d.selectedColor(c.ID)), s.Radius(11), s.Background(func() s.Color {
		if d.selected.Get() == c.ID {
			return t.Panel.Color
		}
		return s.Transparent
	}), s.Hover(s.Background(t.Ink.Alpha(.025)))).Children(func() {
		ui.Button("").Label(c.Content).Style(d.buttonStyle(), s.Grow(1), s.MinWidth(0), s.Padding(0), s.Align(s.Start), s.Justify(s.Start), s.Gap(12), s.TextColor(t.Ink.Color)).OnClick(func() { d.selected.Set(c.ID) }).Children(func() {
			d.avatar(c, 28, true)
			ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(4), s.FontSize(12)).Children(func() {
					if pinned {
						ui.Icon(symbols["pin"].SVG).Style(s.Width(14), s.Height(14))
					}
					ui.Text(d.nickname(c)).Style(s.FontWeight(s.Medium), s.MaxLines(1), s.LineHeight(18.0/12))
				})
				ui.Text(c.Content).Style(s.FontSize(12), s.LineHeight(1.45), s.MaxLines(1), s.TextColor(t.Muted.Color))
				ui.Text(w.T("discussion.replyMeta", "time", d.labels.timestamp(c.CreatedAt), "count", len(g)-1)).Style(s.MaxLines(1), s.LineHeight(1.35), s.FontSize(11), s.TextColor(t.Muted.Color))
			})
		})
		pop := ui.NewSignal(false)
		b := d.iconButton(symbols["more"], w.T("discussion.moreThoughtActions")).Style(s.Width(24), s.Height(24)).OnClick(func() { pop.Set(!pop.Peek()) })
		ui.Popover(b, pop, func(panel ui.Element) {
			panel.Style(d.panelStyle(), s.Align(s.Stretch), s.Radius(10), s.Font(t.UI), s.FontSize(13))
			label := "discussion.pinThought"
			if pinned {
				label = "discussion.unpinThought"
			}
			d.menuItem(symbols["pin"], w.T(label), func() {
				pop.Set(false)
				ids := slices.Clone(d.pinned.Peek())
				if pinned {
					ids = slices.DeleteFunc(ids, func(id string) bool { return id == c.ID })
				} else {
					ids = append(ids, c.ID)
				}
				d.pinned.Set(ids)
			})
			if d.canEdit(c) {
				d.menuItem(symbols["edit"], w.T("readerUi.editThought"), func() { pop.Set(false); d.editing.Set(&c) })
			}
			d.menuItem(symbols["remove"], w.T("discussion.deleteThought"), func() { pop.Set(false); d.deleting.Set(&c) }).Style(s.TextColor(t.Danger.Color))
		})
	})
}

func (d *View) canEdit(c store.CommentRecord) bool {
	return !c.Pending && c.Author.Kind == "user" && (c.Author.UserID == "" || d.opts.User.ID == "" || c.Author.UserID == d.opts.User.ID)
}

func (d *discussionView) conversation() {
	t, w := d.theme, d.words
	ui.Row().Style(s.Height(30), s.Align(s.Center)).Children(func() {
		ui.Text(w.T("discussion.thread")).Style(s.FontWeight(s.Semibold), s.FontSize(13))
		ui.Spacer()
		ui.Row().Label(w.T("discussion.layout.label")).Style(s.Background(t.Well.Color), s.BorderWidth(1), s.BorderColor(t.Edge.Color), s.Radius(15)).Children(func() {
			ui.Dynamic(func() {
				for _, mode := range []string{"split", "left"} {
					left := mode == "left"
					b := ui.Button("").Label(w.T("discussion.layout."+mode)).Style(d.buttonStyle(), s.Radius(0), s.FontSize(12), s.Width(58), s.Height(28), s.Padding(0), s.Gap(4)).OnClick(func() { d.left.Set(left) }).Children(func() {
						ui.Icon(d.resources.Symbols[mode].SVG).Style(s.Width(13), s.Height(13))
						ui.Text(w.T("discussion.layout." + mode))
					})
					if left {
						b.Style(s.Radius(0, 14, 14, 0))
					} else {
						b.Style(s.Radius(14, 0, 0, 14))
					}
					if d.left.Get() == left {
						b.Style(s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color))
					}
				}
			})
		})
	})
	ui.Dynamic(func() {
		id := d.selected.Get()
		if id == "" {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				ui.Icon(d.resources.Symbols["discussion"].SVG).Style(s.Width(20), s.Height(20), s.TextColor(t.Muted.Color))
				ui.Text(w.T("discussion.selectThoughtTitle")).Style(s.FontWeight(s.Semibold))
				ui.Text(w.T("discussion.selectThoughtDescription")).Style(s.FontSize(12), s.TextColor(t.Muted.Color))
			})
			return
		}
		scroll := d.messageList(s.Of(s.Gap(16), s.Padding(2, 6, 10, 2)), func(list *turns) {
			for _, group := range d.threads.Get() {
				if group[0].ID == id {
					for i, c := range group {
						list.add(d.bubble(c, i > 0), c.Author.Kind == "user", c.Content, "")
					}
				}
			}
			d.activity(id)
		})
		ui.Watch(scroll.MaxY, func(y, previous float32) {
			if previous-scroll.Y() <= 56 {
				scroll.ScrollTo(0, y)
			}
		})
		d.composer(id, scroll)
	})
	ui.Show(func() bool { return d.failure.Get() != "" }, func() {
		ui.Text(d.failure.Get).Style(s.TextColor(t.Danger.Color), s.FontSize(12), s.TextAlign(s.Center))
	})
}

func (d *discussionView) bubble(c store.CommentRecord, reply bool) ui.Element {
	t, w, symbols := d.theme, d.words, d.resources.Symbols
	right := !d.left.Get() && c.Author.Kind == "user"
	hover := ui.NewSignal(false)
	actions := func() {
		actions := ui.Row()
		actions.Style(s.AlignSelf(s.Center), s.Gap(2), s.Opacity(func() float32 {
			if hover.Get() || actions.FocusWithin() {
				return 1
			}
			return 0
		})).Children(func() {
			if d.canEdit(c) {
				d.iconButton(symbols["edit"], w.T("discussion.editMessageAria")).Style(s.Width(24), s.Height(24)).OnClick(func() { d.editing.Set(&c) })
			}
			if reply && !c.Pending {
				d.iconButton(symbols["remove"], w.T("discussion.deleteReplyAria")).Style(s.Width(24), s.Height(24)).OnClick(func() { d.deleting.Set(&c) })
			}
		})
	}
	return ui.Row().OnHover(func(on bool) { hover.Set(on) }).Style(s.Gap(8), s.Align(s.Start), s.NoShrink(true)).Children(func() {
		if right {
			ui.Spacer()
			actions()
		} else {
			d.avatar(c, 30, false)
		}
		ui.Column().Style(s.MaxWidth(s.Percent(78)), s.Gap(4)).Children(func() {
			if !right {
				ui.Row().Style(s.Height(18), s.Align(s.Center), s.Gap(6), s.FontSize(12)).Children(func() {
					ui.Text(d.nickname(c)).Style(s.FontWeight(s.Semibold))
					ui.Text(d.labels.timestamp(c.CreatedAt)).Style(s.TextColor(t.Muted.Color))
				})
			}
			material := t.BubbleThem
			if c.Author.Kind == "user" {
				material = t.BubbleMe
			}
			ui.Column().Style(s.Radius(20), s.Padding(9, 15), s.BorderWidth(1), s.BorderColor(material.Edge.Color), s.TextColor(material.Foreground.Color), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: t.Shadow.Alpha(.14)}, s.BoxShadow{Y: 8, Blur: 18, Spread: -8, Color: t.Shadow.Alpha(.32)})).Draw(func(p *ui.Painter, b ui.Rect) {
				p.FillGradient(b, ui.LinearGradient{From: material.Top.Color, To: material.Bottom.Color, Angle: 180}, 20)
			}).Children(func() {
				if c.Author.Kind == "agent" {
					d.markdownText(c.Content, 15)
				} else {
					ui.Text(c.Content).Selectable().Style(s.FontSize(15), s.LineHeight(1.6))
				}
			})
		})
		if !right {
			actions()
		}
	})
}

func (d *discussionView) composer(id string, scroll *ui.ScrollState) {
	t, w := d.theme, d.words
	if d.replies[id] == nil {
		d.replies[id] = ui.NewSignal("")
	}
	draft := d.replies[id]
	placeholder := w.T("discussion.replyPlaceholder")
	minLines := 2
	root := d.comment(id)
	if root != nil && root.Author.Kind == "agent" {
		placeholder = w.T("discussion.replyAgentPlaceholder", "name", d.nickname(*root))
		minLines = 3
	}
	post := func() {
		if strings.TrimSpace(draft.Peek()) == "" {
			return
		}
		if d.save(store.CommentRecord{Content: draft.Peek(), ReplyTo: id}) {
			draft.Set("")
		}
	}
	ui.Column().Style(s.AlignSelf(s.Center), s.Width(s.Percent(80)), s.MaxWidth(860), s.Gap(10), s.Padding(12, 14), s.BorderColor(t.Stroke.Color), s.BorderWidth(1), s.Radius(16)).Draw(chatSurface(t.Field, t.FieldBottom, 16)).Children(func() {
		ui.Show(func() bool { return scroll.MaxY()-scroll.Y() > 56 }, func() {
			d.tool(d.resources.Icons.Next, 16, w.T("discussion.threadView.scrollBottom")).Style(d.panelStyle(), s.Position(s.Absolute), s.AlignSelf(s.Center),
				s.Bottom(s.Percent(100)), s.MarginBottom(10), s.Width(34), s.Height(34), s.Radius(17)).KeepFocus().OnClick(func() { scrollConversation(scroll, scroll.MaxY()) })
		})
		field := d.mentionField(draft, placeholder, post)
		field.Lines(1, 6).Style(s.Padding(0), s.MinHeight(float32(minLines*20)), s.MarginBottom(6.5), s.FontSize(15), s.LineHeight(24.0/15))
		ui.Row().Style(s.Height(32), s.Align(s.Center)).Children(func() {
			d.mentionStack(field, draft, w.T("discussion.threadView.mentionableAssistants"))
			ui.Spacer()
			d.menuItem(d.resources.Symbols["send"], w.T("discussion.threadView.reply"), post).Style(d.buttonStyle(), s.Padding(6, 15), s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color), s.Radius(16), s.FontSize(13), s.Disabled(s.Opacity(1), s.Background(t.Well.Color), s.TextColor(t.Muted.Color))).Disabled(func() bool { return strings.TrimSpace(draft.Get()) == "" })
		})
		field.Focus()
	})
}

func (d *discussionView) comment(id string) *store.CommentRecord {
	comments := ui.Untrack(func() []store.CommentRecord { return d.findMark(d.id).record.Comments })
	i := slices.IndexFunc(comments, func(c store.CommentRecord) bool { return c.ID == id })
	if i < 0 {
		return nil
	}
	return &comments[i]
}

func (d *discussionView) save(c store.CommentRecord) bool {
	if strings.TrimSpace(c.Content) == "" {
		return false
	}
	newComment := c.ID == ""
	if newComment {
		c.ID, c.CreatedAt, c.Author = store.RandomID("comment"), store.NowISO(), d.author()
	}
	if !d.mutate(d.id, "save-comment", map[string]any{"comment": c}) {
		d.failure.Set(d.words.T("discussion.replyFailed"))
		return false
	}
	d.failure.Set("")
	if newComment {
		d.sound("action.send_message")
		d.invite(d.id, c)
		if c.ReplyTo == "" {
			d.selected.Set(c.ID)
		}
	}
	return true
}

func (d *discussionView) confirmDelete(c *store.CommentRecord, panel ui.Element) {
	w := d.words
	close := func() { d.deleting.Set(nil) }
	key := "discussion.deleteThoughtConfirm"
	if c.ReplyTo != "" {
		key = "discussion.deleteReplyConfirm"
	}
	d.confirm(panel, w.T(key+"Title"), w.T(key+"Description"), w.T(key), close, func() {
		close()
		if !d.mutate(d.id, "delete-comment", map[string]any{"commentId": c.ID}) {
			d.failure.Set(w.T("discussion.deleteFailed"))
			return
		}
		delete(d.replies, c.ID)
	})
}

func (d *discussionView) editor(entry *store.CommentRecord, panel ui.Element) {
	t, w := d.theme, d.words
	draft := ui.NewSignal(entry.Content)
	ask := ui.NewSignal(false)
	close := func() { d.editing.Set(nil) }
	title, action := w.T("discussion.addThought.title"), w.T("discussion.addThought.add")
	editing := entry.ID != ""
	if editing {
		title, action = w.T("discussion.editMessageAria"), w.T("common.save")
	}
	failed := ui.NewSignal("")
	post := func() {
		c := *entry
		c.Content = draft.Peek()
		if strings.TrimSpace(c.Content) == "" {
			return
		}
		if ask.Peek() {
			if d.askAssistants(c.Content) {
				close()
			}
			return
		}
		if !d.save(c) {
			failed.Set(w.T("discussion.editFailed"))
			return
		}
		close()
	}
	panel.Style(d.dialogStyle(), s.Width(820), s.MaxWidth(s.Percent(89)), s.Padding(0), s.Gap(0))
	ui.Row().Style(s.Height(61), s.Align(s.Center), s.PaddingX(22), s.Gap(12), s.BorderColor(t.Edge.Color), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		if !editing {
			ui.Icon(d.resources.Symbols["add"].SVG).Style(s.Width(18), s.Height(18))
		}
		ui.Text(title).Style(s.FontSize(16), s.FontWeight(s.Semibold))
		ui.Spacer()
		d.iconButton(d.resources.Icons.Close, w.T("discussion.addThought.close")).OnClick(close)
	})
	ui.Column().Style(s.Padding(10), s.Gap(16)).Children(func() {
		field := d.mentionField(draft, w.T("discussion.addThought.selfPlaceholder"), post)
		field.Lines(6, 12).Placeholder(func() string {
			if ask.Get() {
				return w.T("discussion.addThought.assistantPlaceholder")
			}
			return w.T("discussion.addThought.selfPlaceholder")
		}).Label(func() string {
			if ask.Get() {
				return w.T("discussion.addThought.assistantTextarea")
			}
			return w.T("discussion.addThought.selfTextarea")
		}).Style(s.Padding(0), s.MinHeight(150))
		ui.Row().Style(s.Height(32), s.Align(s.Center), s.Gap(10)).Children(func() {
			if !editing {
				ui.Dynamic(func() {
					for _, mode := range []string{"self", "assistant"} {
						selected := mode == "assistant"
						b := ui.Button(w.T("discussion.addThought."+mode+"Mode")).KeepFocus().Style(d.buttonStyle(), s.Radius(16), s.BorderWidth(1), s.BorderColor(t.Edge.Color), s.Padding(0, 14), s.Height(32), s.FontSize(12)).OnClick(func() { ask.Set(selected); field.Focus() })
						if ask.Get() == selected {
							b.Style(s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color))
						}
					}
				})
			}
			d.mentionStack(field, draft, w.T("discussion.addThought.insertMention"))
			ui.Text(failed.Get).Style(s.TextColor(t.Danger.Color))
			ui.Spacer()
			ui.Button(action).Style(d.primary(), s.Radius(16), s.FontSize(13), s.Disabled(s.Opacity(1), s.Background(t.Well.Color), s.TextColor(t.Muted.Color))).Disabled(func() bool {
				return strings.TrimSpace(draft.Get()) == "" || ask.Get() && len(d.chat.mentioned(draft.Get())) == 0
			}).OnClick(post)
		})
		field.Focus()
	})
}
