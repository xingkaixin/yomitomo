package reader

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/assistant"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type chatSize struct{ width, height float32 }

type readerChat struct {
	*View
	notes          *ui.Signal[[]noteRun]
	afterUnlock    []assistant.RunEvent
	agents         []store.Agent
	state          *ui.Signal[*store.ReaderChatState]
	run            *ui.Signal[*assistant.RunEvent]
	draft, failure *ui.Signal[string]
	clear          *ui.Signal[bool]
	field          *ui.TextAreaElement
	size           *ui.Signal[chatSize]
	keyboard       bool
}

func (v *View) askAbout(a *Anchor) {
	v.dismiss()
	v.askQuote.Set(a)
	v.chat.keyboard = false
	if v.ask.Peek() {
		v.chat.field.Focus()
	}
	v.ask.Set(true)
}

func (v *View) readerQuestions() {
	c := &readerChat{View: v, run: ui.NewSignal[*assistant.RunEvent](nil), draft: ui.NewSignal(""), failure: ui.NewSignal(""), clear: ui.NewSignal(false)}
	v.chat = c
	c.size = ui.NewSignal(chatSize{410, 640})
	c.notes = ui.NewSignalFunc([]noteRun(nil), nil)
	for _, agent := range v.opts.Agents {
		if agent.Enabled && agent.Kind != "review" {
			c.agents = append(c.agents, agent)
		}
	}
	initial := c.decode(v.opts.Article.ReaderChatState)
	if initial == nil {
		now := store.NowISO()
		session := c.newSession(now)
		initial = &store.ReaderChatState{ArticleID: session.ArticleID, ActiveSessionID: session.ID, Sessions: []store.ReaderChatSession{session}, CreatedAt: now, UpdatedAt: now}
	}
	c.state = ui.NewSignal(initial)
	if v.opts.WatchRuns != nil {
		ctx := ui.Current()
		closed := false
		stop := v.opts.WatchRuns(func(ev assistant.RunEvent) {
			if ev.ArticleID != v.opts.Article.ID {
				return
			}
			ctx.Post(func() {
				if !closed {
					c.receive(ev)
				}
			})
		})
		ui.OnCleanup(func() { closed = true; stop() })
	}
	t, w := v.theme, v.words
	ui.Show(func() bool { return !v.ask.Get() }, func() {
		ui.Button("").Label(w.T("readerUi.openReaderChat")).Tooltip(w.T("readerUi.openReaderChat")).Style(v.buttonStyle(), v.panelStyle(), s.Position(s.Absolute), s.Right(22), s.Bottom(22), s.Width(46), s.Height(46), s.Radius(14), s.BorderColor(t.Stroke.Color), s.TextColor(t.Foreground.Color), s.Background(s.Transparent), s.Pressed(s.Scale(.96))).Draw(chatSurface(t.SurfaceTop, t.SurfaceBottom, 14)).OnClick(func() { c.keyboard = false; v.ask.Set(true) }).Children(func() {
			ui.Icon(v.resources.Symbols["ask"].SVG).Style(s.Width(20), s.Height(20))
			if key := v.opts.Settings.SelectionActionShortcuts.ReaderChat; len([]rune(key)) == 1 {
				ui.Text(key).Style(s.Position(s.Absolute), s.Right(-5), s.Top(-6), s.TextAlign(s.Center), s.MinWidth(22), s.Height(20), s.Font("JetBrains Mono"), s.FontSize(11), s.FontWeight(s.Medium), s.LineHeight(20.0/11), s.PaddingX(5), s.Background(t.Foreground.Color), s.TextColor(t.Paper.Color), s.Radius(10), s.Shadow(s.BoxShadow{Spread: 2, Color: t.Panel.Color}, s.BoxShadow{Y: 6, Blur: 14, Color: t.Ink.Alpha(.2)}))
			}
		})
	})
	ui.Show(v.ask, c.panel)
}

func (c *readerChat) newSession(now string) store.ReaderChatSession {
	return store.ReaderChatSession{ID: store.RandomID("reader_chat_session"), ArticleID: c.opts.Article.ID, CreatedAt: now, UpdatedAt: now, Messages: []store.ReaderChatMessage{}}
}

func (c *readerChat) decode(raw json.RawMessage) *store.ReaderChatState {
	var state store.ReaderChatState
	if len(raw) == 0 || json.Unmarshal(raw, &state) != nil || state.ArticleID != c.opts.Article.ID || len(state.Sessions) == 0 {
		return nil
	}
	if sessionIndex(&state) < 0 {
		state.ActiveSessionID = state.Sessions[0].ID
	}
	return &state
}
func (c *readerChat) load(raw json.RawMessage) bool {
	state := c.decode(raw)
	if state == nil {
		return false
	}
	c.state.Set(state)
	return true
}

func sessionIndex(state *store.ReaderChatState) int {
	return slices.IndexFunc(state.Sessions, func(s store.ReaderChatSession) bool { return s.ID == state.ActiveSessionID })
}

func (c *readerChat) activeSession() store.ReaderChatSession {
	state := c.state.Get()
	return state.Sessions[sessionIndex(state)]
}

func (c *readerChat) update(change func(*store.ReaderChatState, *store.ReaderChatSession)) bool {
	state := *c.state.Peek()
	state.Sessions = slices.Clone(state.Sessions)
	state.UpdatedAt = store.NowISO()
	change(&state, &state.Sessions[sessionIndex(&state)])
	out, err := c.opts.Invoke(context.Background(), "article:reader-chat-state", map[string]any{"articleId": state.ArticleID, "readerChatState": state})
	patch, ok := out.(map[string]any)
	raw, _ := patch["readerChatState"].(json.RawMessage)
	if err != nil || !ok || !c.load(raw) {
		c.failure.Set(c.labels.SaveFailed)
		return false
	}
	c.failure.Set("")
	return true
}

func (c *readerChat) chosen(id string) store.Agent {
	if len(c.agents) == 0 {
		return store.Agent{}
	}
	for _, agent := range c.agents {
		if agent.ID == id {
			return agent
		}
	}
	return c.agents[0]
}

func (c *readerChat) receive(ev assistant.RunEvent) {
	// The host denies article:get while locked, even for a reply already saved.
	if ev.Status == "done" && c.windows.locked.Peek() {
		c.afterUnlock = append(c.afterUnlock, ev)
		return
	}
	if ev.Channel.Kind != "chat" {
		c.noteEvent(ev)
		return
	}
	if ev.Status == "running" {
		if ev.Channel.SessionID == c.state.Peek().ActiveSessionID {
			c.run.Set(&ev)
		}
		return
	}
	if ev.Status == "done" {
		out, err := c.opts.Invoke(context.Background(), "article:get", c.opts.Article.ID)
		art, ok := out.(*store.ArticleRecord)
		if err != nil || !ok || art == nil || !c.load(art.ReaderChatState) {
			c.failure.Set(c.labels.SaveFailed)
		} else {
			c.sound("assistant.reply_ready")
		}
	}
	if run := c.run.Peek(); run != nil && run.RunKey == ev.RunKey {
		c.run.Set(nil)
		if ev.Status == "failed" {
			c.failure.Set(c.errorLabel(ev.Error))
		}
	}
}

func (c *readerChat) errorLabel(code string) string {
	key := "networkError"
	switch {
	case strings.Contains(code, "PROVIDER_ROUTE_REQUIRED"), strings.Contains(code, "AGENT_NOT_FOUND"):
		key = "providerUnconfigured"
	case strings.Contains(code, "AUTH"), strings.Contains(code, "401"):
		key = "authFailed"
	case strings.Contains(code, "429"):
		key = "rateLimited"
	case code == "aborted":
		key = "aborted"
	}
	return c.words.T("assistantErrors." + key)
}

func (c *readerChat) deliver(req assistant.DeliveryRequest) {
	out, err := c.opts.Invoke(context.Background(), "assistant:deliver", req)
	if err != nil {
		c.failure.Set(c.errorLabel(err.Error()))
		return
	}
	result, _ := out.(map[string]any)
	runKey, _ := result["runKey"].(string)
	if runKey == "" {
		c.failure.Set(c.errorLabel(""))
		return
	}
	c.failure.Set("")
	c.run.Set(&assistant.RunEvent{RunKey: runKey, ArticleID: req.ArticleID, Channel: req.Channel, AgentID: req.AgentID, Status: "running"})
}

func (c *readerChat) send() {
	if c.run.Peek() != nil || len(c.agents) == 0 {
		return
	}
	content := strings.TrimSpace(c.draft.Peek())
	if content == "" {
		return
	}
	state := c.state.Peek()
	agent := c.chosen(state.SelectedAssistantID)
	if c.opts.Settings.TaskProviderID(c.opts.Settings.ReadingAssistantProviderID) == "" {
		c.failure.Set(c.words.T("assistantErrors.providerUnconfigured"))
		return
	}
	message := store.ReaderChatMessage{ID: store.RandomID("reader_chat_message"), Role: "user", Content: content, CreatedAt: store.NowISO()}
	if anchor := c.askQuote.Peek(); anchor != nil {
		quote := map[string]any{"sourceType": c.opts.Article.SourceType, "title": c.opts.Article.Title, "quote": anchor.Exact, "anchor": anchor}
		if location := c.location(anchor); location != "" {
			quote["locationLabel"] = location
		}
		message.Context, _ = json.Marshal(quote)
	}
	if !c.update(func(next *store.ReaderChatState, sess *store.ReaderChatSession) {
		next.SelectedAssistantID = agent.ID
		if sess.Title == "" {
			sess.Title = questionTitle(content)
		}
		sess.Messages = append(slices.Clone(sess.Messages), message)
		sess.UpdatedAt = next.UpdatedAt
	}) {
		return
	}
	c.draft.Set("")
	c.sound("action.send_message")
	c.askQuote.Set(nil)
	c.deliver(assistant.DeliveryRequest{ArticleID: state.ArticleID, AgentID: agent.ID, TriggerID: message.ID, Channel: assistant.Channel{Kind: "chat", SessionID: state.ActiveSessionID}})
}

func (c *readerChat) stop() {
	if run := c.run.Peek(); run != nil {
		_, err := c.opts.Invoke(context.Background(), "assistant:cancel", assistant.CancelRequest{ArticleID: run.ArticleID, Channel: run.Channel, RunKey: run.RunKey})
		if err != nil {
			c.failure.Set(c.errorLabel(err.Error()))
		}
	}
}

func questionTitle(question string) string {
	line := strings.Join(strings.Fields(question), " ")
	units := utf16.Encode([]rune(line))
	if len(units) > 48 {
		return string(utf16.Decode(units[:47])) + "…"
	}
	return line
}

func (c *readerChat) sessionTitle(session store.ReaderChatSession) string {
	if title := strings.TrimSpace(session.Title); title != "" {
		return title
	}
	for _, m := range session.Messages {
		if m.Role == "user" {
			if title := strings.Join(strings.Fields(m.Content), " "); title != "" {
				return title
			}
			break
		}
	}
	return c.words.T("readerUi.readerChatUntitledSession")
}

func (c *readerChat) sessionPicker() {
	t, w := c.theme, c.words
	open := ui.NewSignal(false)
	state := c.state.Get()
	title := c.sessionTitle(c.activeSession())
	b := ui.ButtonBase().Label(w.T("readerUi.readerChatSwitchSession")).Tooltip(title).
		Style(c.buttonStyle(), s.MarginLeft(-8), s.MaxWidth(s.Fill), s.Height(30), s.PaddingX(8), s.PaddingY(0),
			s.Radius(8), s.Gap(4), s.TextColor(t.Foreground.Color), s.FontWeight(s.Semibold)).
		Disabled(func() bool { return c.run.Get() != nil }).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Text(title).Style(s.MinWidth(0), s.MaxLines(1))
		ui.Icon(c.resources.Icons.Next.SVG).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(t.MutedForeground.Color))
	})
	ui.Popover(b, open, func(panel ui.Element) {
		width := float32(200)
		for _, session := range state.Sessions {
			width = max(width, ui.ShapeText(c.sessionTitle(session), s.Of(s.Font(t.UI), s.FontSize(13)), 0).Width+52)
		}
		panel.Style(c.panelStyle(), s.Width(min(280, width)), s.Padding(4), s.Radius(10), s.Align(s.Stretch), s.Font(t.UI), s.FontSize(13))
		ui.ScrollView().Style(s.MaxHeight(248), s.Gap(2)).Children(func() {
			for _, session := range slices.Backward(state.Sessions) {
				active := state.ActiveSessionID == session.ID
				label := c.sessionTitle(session)
				ui.ButtonBase().Label(label).Style(c.buttonStyle(), s.PaddingX(8), s.Height(32), s.Radius(8),
					s.TextColor(t.Foreground.Color), s.Justify(s.Start), s.Gap(8)).
					Checked(active).OnClick(func() {
					open.Set(false)
					if !active {
						c.update(func(next *store.ReaderChatState, _ *store.ReaderChatSession) { next.ActiveSessionID = session.ID })
					}
				}).Children(func() {
					ui.Text(label).Style(s.MaxLines(1), s.Grow(1), s.MinWidth(0))
					if active {
						ui.Icon(c.resources.Symbols["tick"].SVG).Style(s.Width(13), s.Height(13))
					}
				})
			}
		})
	}, ui.Placement{Align: s.Start, Offset: 6})
}

func (c *readerChat) sessionHeader() {
	t, w, symbols := c.theme, c.words, c.resources.Symbols
	busy := func() bool { return c.run.Get() != nil }
	action := func(icon icon, key string) ui.Element {
		return c.tool(icon, 15, w.T("readerUi."+key)).Style(s.Width(28), s.Height(28), s.Radius(7))
	}
	ui.Row().Style(s.Padding(8, 10, 8, 16), s.Gap(2), s.Align(s.Center), s.MinHeight(46), s.NoShrink(true), s.FontSize(14),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.Faint.Color)).Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.MarginRight(8)).Children(func() {
			ui.Dynamic(func() {
				if len(c.state.Get().Sessions) > 1 {
					c.sessionPicker()
				} else {
					ui.Text(w.T("readerUi.readerChat")).Style(s.FontWeight(s.Semibold), s.MaxLines(1))
				}
			})
		})
		ui.Show(func() bool { return len(c.activeSession().Messages) > 0 }, func() {
			action(symbols["add"], "readerChatNewSession").Disabled(busy).OnClick(func() {
				if c.update(func(state *store.ReaderChatState, _ *store.ReaderChatSession) {
					session := c.newSession(state.UpdatedAt)
					state.Sessions = append(state.Sessions, session)
					state.ActiveSessionID = session.ID
				}) {
					c.askQuote.Set(nil)
					c.field.Focus()
				}
			})
			action(symbols["remove"], "readerChatClearSession").Style(s.Hover(s.TextColor(t.Danger.Color))).Disabled(busy).OnClick(func() { c.clear.Set(true) })
			ui.Box().Style(s.Width(1), s.Height(14), s.MarginX(4), s.Background(t.Ink.Alpha(.12)))
		})
		action(symbols["minimize"], "collapseReaderChat").OnClick(func() { c.ask.Set(false); c.dismiss() })
	})
	ui.DialogBase(c.clear, func(_, panel ui.Element) {
		close := func() { c.clear.Set(false) }
		c.confirm(panel, w.T("readerUi.readerChatClearConfirmTitle"), w.T("readerUi.readerChatClearConfirmDescription"), w.T("readerUi.readerChatClearConfirmAction"), close, func() {
			close()
			c.update(func(state *store.ReaderChatState, session *store.ReaderChatSession) {
				session.Title = ""
				session.Messages = []store.ReaderChatMessage{}
				session.UpdatedAt = state.UpdatedAt
			})
		})
	})
}

func chatSurface(top, bottom color, radius float32) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, b ui.Rect) {
		inside := ui.Rect{X: b.X + 1, Y: b.Y + 1, W: b.W - 2, H: b.H - 2}
		p.FillGradient(inside, ui.LinearGradient{From: top.Color, To: bottom.Color, Angle: 180}, radius-1)
	}
}

func (c *readerChat) fit(size chatSize) chatSize {
	viewport := c.paper.ctx.Size().Get()
	return chatSize{
		width:  min(max(1, viewport.Width-32), max(320, float32(math.Round(float64(size.width))))),
		height: min(max(1, viewport.Height-112), max(360, float32(math.Round(float64(size.height))))),
	}
}

func (c *readerChat) resizeHandles() {
	handle := func(left, top bool, attrs ...s.Attr) {
		var start ui.Point
		var initial chatSize
		ui.Box().Style(s.Position(s.Absolute), s.Of(attrs...)).OnPointer(func(e ui.PointerEvent) {
			if e.Button != 0 {
				return
			}
			switch e.Kind {
			case ui.PointerPress:
				start, initial = e.Window, c.fit(c.size.Peek())
			case ui.PointerMove:
				next := initial
				if left {
					next.width += start.X - e.Window.X
				}
				if top {
					next.height += start.Y - e.Window.Y
				}
				c.size.Set(c.fit(next))
			}
		})
	}
	handle(true, false, s.Left(0), s.Top(18), s.Bottom(18), s.Width(8), s.Cursor(s.CursorResizeEW))
	handle(false, true, s.Left(18), s.Right(18), s.Top(0), s.Height(8), s.Cursor(s.CursorResizeNS))
	handle(true, true, s.Left(0), s.Top(0), s.Width(24), s.Height(24), s.Cursor(s.CursorResizeNWSE))
}

func (c *readerChat) chatMessage(m store.ReaderChatMessage, streaming bool) {
	t, w := c.theme, c.words
	me := m.Role == "user"
	colors, tail := t.BubbleThem, s.Radius(14, 14, 14, 6)
	if me {
		colors, tail = t.BubbleMe, s.Radius(14, 14, 6, 14)
	}
	agent := store.CommentRecord{Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: m.AssistantID, Nickname: w.T("common.assistant")}}
	row := ui.Row().Style(s.Gap(8), s.Align(s.Start), s.NoShrink(true), s.AlignSelf(s.Start), s.MaxWidth(s.Percent(94)))
	if me {
		row.Style(s.AlignSelf(s.End))
	}
	row.Children(func() {
		if !me {
			c.avatar(agent, 28, true)
		}
		ui.Column().Style(s.MinWidth(0), s.Gap(6), s.BorderWidth(1), s.BorderColor(colors.Edge.Color), s.Padding(9, 11), tail,
			s.TextColor(colors.Foreground.Color), s.Overflow(s.Clip), s.FontSize(13), s.LineHeight(1.55),
			s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: t.Shadow.Alpha(.09)}, s.BoxShadow{Y: 6, Blur: 14, Spread: -6, Color: t.Shadow.Alpha(.22)})).Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).Draw(func(p *ui.Painter, b ui.Rect) {
				p.FillGradient(b, ui.LinearGradient{From: colors.Top.Color, To: colors.Bottom.Color, Angle: 180}, 0)
			})
			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				if !me {
					ui.Text(c.nickname(agent)).Style(s.FontSize(12), s.FontWeight(s.Medium), s.LineHeight(1.4), s.MaxLines(1))
				}
				ui.Spacer()
				if m.CreatedAt != "" {
					ui.Text(c.labels.timestamp(m.CreatedAt)).Style(s.FontSize(11), s.Opacity(.62), s.NoShrink(true))
				}
				if !me && !streaming {
					c.tool(c.resources.Icons.Copy, 12, w.T("readerUi.readerChatCopyAnswer")).
						Style(s.Width(22), s.Height(22), s.Radius(6), s.Opacity(.55), s.Hover(s.Opacity(1))).
						OnClick(func() { c.paper.ctx.Clipboard().SetText(m.Content); c.message.Set(w.T("common.copied")) })
				}
			})
			if me {
				var info struct {
					Quote  string
					Anchor *Anchor
				}
				if json.Unmarshal(m.Context, &info) == nil && info.Quote != "" {
					quote := ui.Text(info.Quote).Style(s.FontSize(11), s.FontWeight(s.Medium), s.LineHeight(1.35), s.MaxLines(2),
						s.BorderWidth(0, 0, 0, 3), s.BorderColor(colors.Foreground.Color), s.PaddingLeft(7), s.Opacity(.62))
					if info.Anchor != nil {
						quote.Style(s.Cursor(s.CursorPointer)).OnClick(func() { c.revealQuote(*info.Anchor) })
					}
				}
				ui.Text(m.Content).Selectable()
			} else if streaming && m.Content == "" {
				ui.Text(w.T("readerUi.assistantAnswering")).Style(s.TextColor(t.MutedForeground.Color))
			} else {
				c.renderMarkdown(m.Content, 14, true)
			}
		})
	})
}

func (c *readerChat) history() {
	t, w := c.theme, c.words
	scroll := ui.NewScrollState()
	ui.ScrollView().TrackScroll(scroll).Style(s.Grow(1), s.MinHeight(0), s.Padding(12, 14), s.Gap(11)).Children(func() {
		ui.Dynamic(func() {
			messages := c.activeSession().Messages
			if len(messages) == 0 {
				ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(s.Percent(50)), s.TranslatePercent(0, -50), s.MarginTop(-8),
					s.Align(s.Center), s.Gap(10), s.TextColor(t.MutedForeground.Color)).Children(func() {
					ui.Box().Style(s.Padding(9), s.Radius(10), s.Background(t.Ink.Alpha(.08))).Children(func() { ui.Icon(c.resources.Symbols["ask"].SVG).Style(s.Width(18), s.Height(18)) })
					ui.Text(w.T("readerUi.readerChatEmpty")).Style(s.FontSize(13), s.LineHeight(1.5))
				})
			}
			for _, m := range messages {
				c.chatMessage(m, false)
			}
		})
		ui.Dynamic(func() {
			if run := c.run.Get(); run != nil {
				c.chatMessage(store.ReaderChatMessage{AssistantID: run.AgentID, Content: run.Text}, true)
			}
		})
	})
	ui.Watch(scroll.MaxY, func(y, _ float32) { scroll.ScrollTo(0, y) })
}

func (c *readerChat) location(a *Anchor) string {
	if a.PDFAnchor != nil {
		return c.words.T("pdfReader.pageLabel", "page", a.PageIndex+1)
	}
	if book := c.doc.book; book != nil && a.BookAnchor != nil {
		for _, chapter := range book.Chapters {
			if chapter.ID == a.ChapterID {
				return chapter.Title
			}
		}
	}
	return ""
}

func (c *readerChat) quote(a *Anchor) {
	t, w := c.theme, c.words
	title := cmp.Or(c.location(a), c.opts.Article.Title, w.T("readerUi.currentSelection"))
	ui.Column().Style(s.Padding(10), s.Gap(7), s.MarginBottom(9), s.Radius(12), s.Background(t.Link.Alpha(.08)), s.TextColor(t.MutedForeground.Color),
		s.Shadow(s.BoxShadow{Inset: true, Spread: 1, Color: t.Link.Alpha(.24)})).Children(func() {
		ui.ButtonBase().Label(title).Style(c.buttonStyle(), s.AlignSelf(s.Start), s.MaxWidth(s.Fill), s.Padding(5, 9), s.FontSize(11),
			s.FontWeight(s.Medium), s.Radius(14), s.Background(t.Foreground.Alpha(.05))).OnClick(func() { c.revealQuote(*a) }).
			Children(func() { ui.Text(title).Style(s.MaxLines(1)) })
		ui.ScrollView().Style(s.MaxHeight(84), s.MinHeight(0)).Children(func() {
			ui.Text(a.Exact).Style(s.Font(t.Serif), s.FontWeight(s.Medium), s.FontSize(13), s.LineHeight(1.48))
		})
		ui.Button(w.T("readerUi.readerChatClearQuote")).Style(c.buttonStyle(), s.AlignSelf(s.Start), s.FontSize(11), s.FontWeight(s.Medium),
			s.Radius(14), s.Background(t.Foreground.Alpha(.05))).OnClick(func() { c.askQuote.Set(nil) })
	})
}

func (c *readerChat) agentPicker() {
	if len(c.agents) == 0 {
		return
	}
	t := c.theme
	agents := c.agents
	active := c.chosen(c.state.Get().SelectedAssistantID)
	if len(agents) > 5 && agents[0].ID != active.ID {
		agents = []store.Agent{active}
		for _, a := range c.agents {
			if a.ID != active.ID {
				agents = append(agents, a)
			}
		}
	}
	choose := func(a store.Agent) {
		if a.ID != active.ID {
			c.update(func(state *store.ReaderChatState, _ *store.ReaderChatSession) { state.SelectedAssistantID = a.ID })
		}
		c.field.Focus()
	}
	avatar := func(a store.Agent) {
		c.avatar(store.CommentRecord{Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: a.ID, Nickname: a.Nickname}}, 24, true)
	}
	ui.Row().Role(ui.RoleGroup).Label(c.words.T("readerUi.readerChatAssistantPicker")).Style(s.Align(s.Center), s.Height(42)).Children(func() {
		for i, a := range agents[:min(5, len(agents))] {
			left := float32(-8)
			if i == 0 {
				left = 0
			}
			ui.ButtonBase().Label("@"+a.Nickname).Tooltip(a.Nickname).Checked(a.ID == active.ID).
				Style(c.buttonStyle(), s.Width(28), s.Height(30), s.Radius(15), s.Padding(0), s.MarginLeft(left), s.Background(t.Panel.Color),
					s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Ink.Alpha(.12)}), s.Hover(s.Translate(0, -5), s.Scale(1.08), s.ZIndex(3)),
					s.Checked(s.Translate(0, -6), s.Scale(1.12), s.ZIndex(2), s.Shadow(s.BoxShadow{Y: 8, Blur: 18, Color: t.Ink.Alpha(.16)})),
					ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 160 * time.Millisecond}})).
				OnClick(func() { choose(a) }).Children(func() { avatar(a) })
		}
		if len(agents) <= 5 {
			return
		}
		open := ui.NewSignal(false)
		more := ui.Button("+"+strconv.Itoa(len(agents)-5)).Style(c.buttonStyle(), s.MarginLeft(4), s.FontSize(11), s.TextColor(t.MutedForeground.Color),
			s.Radius(13), s.PaddingX(4), s.MinWidth(26), s.Height(26), s.Background(t.Field.Color), s.BorderColor(t.Stroke.Color), s.BorderWidth(1)).
			OnClick(func() { open.Set(!open.Peek()) })
		ui.Popover(more, open, func(panel ui.Element) {
			panel.Style(c.panelStyle(), s.Width(200), s.Radius(10), s.Align(s.Stretch), s.Font(t.UI), s.FontSize(13))
			ui.ScrollView().Style(s.MaxHeight(248), s.Gap(2)).Children(func() {
				for _, a := range agents[5:] {
					ui.ButtonBase().Label(a.Nickname).Style(c.buttonStyle(), s.Gap(8), s.Height(34), s.Radius(8), s.Justify(s.Start), s.TextColor(t.Foreground.Color)).
						OnClick(func() { open.Set(false); choose(a) }).Children(func() {
						avatar(a)
						ui.Text(a.Nickname).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
					})
				}
			})
		}, ui.Placement{Side: ui.SideTop, Align: s.End})
	})
}

func (c *readerChat) composer() {
	t, w, icons := c.theme, c.words, c.resources.Symbols
	action := t.PrimaryAction
	ui.Column().Style(s.Margin(0, 12, 12, 12), s.BorderColor(t.Stroke.Color), s.BorderWidth(1), s.Radius(13), s.Padding(12, 14), s.Gap(9)).
		Draw(chatSurface(t.Field, t.FieldBottom, 13)).Children(func() {
		ui.Dynamic(func() {
			if a := c.askQuote.Get(); a != nil {
				c.quote(a)
			}
		})
		c.field = c.messageField(c.draft, w.T("readerUi.readerChatContent"), c.send)
		c.field.Lines(2, 8).Style(s.MinHeight(54), s.FontSize(14), s.Padding(0), s.TextColor(t.Foreground.Color))
		c.field.Placeholder(func() string {
			if c.askQuote.Get() != nil {
				return w.T("readerUi.readerChatSelectionPlaceholder")
			}
			return w.T("readerUi.readerChatPlaceholder")
		})
		c.field.Focus()
		ui.Row().Style(s.Align(s.End), s.Gap(10)).Children(func() {
			ui.Dynamic(c.agentPicker)
			ui.Spacer()
			ui.Dynamic(func() {
				image, label, submit := icons["send"], w.T("common.send"), c.send
				stopping := c.run.Get() != nil
				if stopping {
					image, label, submit = icons["stop"], w.T("readerUi.readerChatStop"), c.stop
				}
				c.menuItem(image, label, submit).Style(s.Radius(16), s.Height(32), s.Gap(5), s.Padding(0, 14), s.FontSize(13), s.FontWeight(s.Medium),
					s.BorderWidth(1), s.BorderColor(action.Border.Color), s.Background(action.Background.Color), s.TextColor(action.Foreground.Color),
					s.Hover(s.Background(action.HoverBackground.Color), s.TextColor(action.Foreground.Color)),
					s.Disabled(s.Opacity(1), s.BorderColor(s.Transparent), s.Background(action.DisabledBackground.Color), s.TextColor(action.DisabledForeground.Color))).
					Disabled(func() bool { return !stopping && (len(c.agents) == 0 || strings.TrimSpace(c.draft.Get()) == "") })
			})
		})
	})
}

func (c *readerChat) panel() {
	t, w := c.theme, c.words
	panel := ui.Column().Role(ui.RoleGroup).Label(w.T("readerUi.readerChat")).Style(c.panelStyle(),
		s.Position(s.Absolute), s.Bottom(22), s.Right(22), s.Width(func() float32 { return c.fit(c.size.Get()).width }),
		s.Height(func() float32 { return c.fit(c.size.Get()).height }), s.Radius(18), s.Align(s.Stretch), s.Padding(0),
		s.Background(s.Transparent), s.TextColor(t.Foreground.Color), s.BorderColor(t.Stroke.Color), s.Origin(1, 1),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Shadow.Alpha(.08)}, s.BoxShadow{Y: 12, Blur: 28, Spread: -8, Color: t.Shadow.Alpha(.2)}))
	if !c.keyboard && !ui.Untrack(func() bool { return ui.Current().Preferences().ReduceMotion }) {
		off := s.Of(s.Opacity(0), s.Translate(16, 0), s.Scale(.98))
		panel.Style(s.Enter(off), s.Exit(off), ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: 250 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}, ExitDuration: 150 * time.Millisecond}))
	}
	panel.Draw(chatSurface(t.SurfaceTop, t.SurfaceBottom, 18)).Children(func() {
		c.sessionHeader()
		c.history()
		ui.Show(func() bool { return c.failure.Get() != "" }, func() {
			ui.Row().Style(s.Padding(4, 16), s.Align(s.Center), s.Gap(6), s.FontSize(13)).Children(func() {
				ui.Text(c.failure.Get).Style(s.Grow(1), s.TextColor(t.Primary.Color), s.LineHeight(1.5))
				ui.Dynamic(func() {
					sess := c.activeSession()
					if len(sess.Messages) == 0 || c.run.Get() != nil {
						return
					}
					last := sess.Messages[len(sess.Messages)-1]
					if last.Role == "user" {
						ui.Button(w.T("discussion.retry")).Style(c.buttonStyle()).OnClick(func() {
							c.deliver(assistant.DeliveryRequest{ArticleID: sess.ArticleID, Channel: assistant.Channel{Kind: "chat", SessionID: sess.ID}, TriggerID: last.ID, AgentID: c.chosen(c.state.Peek().SelectedAssistantID).ID})
						})
					}
				})
			})
		})
		c.composer()
		c.resizeHandles()
	})
}
