package reader

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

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
		ui.Button("").Label(w.T("readerUi.openReaderChat")).Tooltip(w.T("readerUi.openReaderChat")).Style(v.buttonStyle(), v.panelStyle(), s.Position(s.Absolute), s.Right(22), s.Bottom(22), s.Width(46), s.Height(46), s.Radius(14), s.BorderColor(t.Stroke.Color), s.TextColor(t.Foreground.Color), s.Background(s.Transparent), s.Pressed(s.Scale(.96))).Draw(c.surface(14)).OnClick(func() { c.keyboard = false; v.ask.Set(true) }).Children(func() {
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
	if c.run.Peek() != nil {
		return
	}
	content := strings.TrimSpace(c.draft.Peek())
	if content == "" {
		return
	}
	state := c.state.Peek()
	agent := c.chosen(state.SelectedAssistantID)
	if agent.ID == "" || c.opts.Settings.TaskProviderID(c.opts.Settings.ReadingAssistantProviderID) == "" {
		c.failure.Set(c.words.T("assistantErrors.providerUnconfigured"))
		return
	}
	message := store.ReaderChatMessage{ID: store.RandomID("reader_chat_message"), Role: "user", Content: content, CreatedAt: store.NowISO()}
	if anchor := c.askQuote.Peek(); anchor != nil {
		message.Context, _ = json.Marshal(map[string]any{"sourceType": c.opts.Article.SourceType, "title": c.opts.Article.Title, "quote": anchor.Exact, "anchor": anchor})
	}
	if !c.update(func(next *store.ReaderChatState, sess *store.ReaderChatSession) {
		next.SelectedAssistantID = agent.ID
		if sess.Title == "" {
			runes := []rune(content)
			sess.Title = string(runes[:min(len(runes), 40)])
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

func (c *readerChat) sessions() {
	t, w, symbols := c.theme, c.words, c.resources.Symbols
	busy := func() bool { return c.run.Get() != nil }
	hasMessages := func() bool { return len(c.activeSession().Messages) > 0 }
	disabled := func() bool { return busy() || !hasMessages() }
	open := ui.NewSignal(false)
	button := c.iconButton(symbols["time"], w.T("readerUi.readerChatSwitchSession")).Disabled(busy).OnClick(func() { open.Set(!open.Peek()) })
	ui.Popover(button, open, func(panel ui.Element) {
		panel.Style(c.panelStyle(), s.Width(248), s.Radius(10), s.Align(s.Stretch), s.Font(t.UI), s.FontSize(13))
		ui.ScrollView().Style(s.MaxHeight(286)).Children(func() {
			for _, session := range c.state.Peek().Sessions {
				title := session.Title
				if title == "" {
					title = w.T("readerUi.readerChatUntitledSession")
				}
				ui.Button("").Label(title).Style(c.buttonStyle(), s.Radius(8), s.Height(32), s.Justify(s.Start)).OnClick(func() {
					open.Set(false)
					if c.update(func(state *store.ReaderChatState, _ *store.ReaderChatSession) { state.ActiveSessionID = session.ID }) {
						c.askQuote.Set(nil)
					}
				}).Children(func() { ui.Text(title).Style(s.MaxLines(1), s.Grow(1)) })
			}
		})
	}, ui.Placement{Align: s.End})
	c.iconButton(symbols["add"], w.T("readerUi.readerChatNewSession")).Disabled(disabled).OnClick(func() {
		if c.update(func(state *store.ReaderChatState, _ *store.ReaderChatSession) {
			session := c.newSession(state.UpdatedAt)
			state.Sessions = append(state.Sessions, session)
			state.ActiveSessionID = session.ID
		}) {
			c.askQuote.Set(nil)
			c.field.Focus()
		}
	})
	c.iconButton(symbols["remove"], w.T("readerUi.readerChatClearSession")).Disabled(disabled).OnClick(func() { c.clear.Set(true) })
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
func (c *readerChat) surface(radius float32) func(*ui.Painter, ui.Rect) {
	return func(p *ui.Painter, b ui.Rect) {
		p.FillGradient(b, ui.LinearGradient{From: c.theme.SurfaceTop.Color, To: c.theme.SurfaceBottom.Color, Angle: 180}, radius)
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

func (c *readerChat) panel() {
	t, w, symbols := c.theme, c.words, c.resources.Symbols
	close := func() { c.ask.Set(false); c.dismiss() }
	panel := ui.Column().Role(ui.RoleGroup).Label(w.T("readerUi.readerChat")).Style(c.panelStyle(),
		s.Position(s.Absolute), s.Bottom(22), s.Right(22), s.Width(func() float32 { return c.fit(c.size.Get()).width }),
		s.Height(func() float32 { return c.fit(c.size.Get()).height }), s.Radius(18), s.Align(s.Stretch), s.Padding(0),
		s.Background(s.Transparent), s.TextColor(t.Foreground.Color), s.BorderColor(t.Stroke.Color), s.Origin(1, 1),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Shadow.Alpha(.08)}, s.BoxShadow{Y: 12, Blur: 28, Spread: -8, Color: t.Shadow.Alpha(.2)}))
	if !c.keyboard && !ui.Untrack(func() bool { return ui.Current().Preferences().ReduceMotion }) {
		off := s.Of(s.Opacity(0), s.Translate(16, 0), s.Scale(.98))
		panel.Style(s.Enter(off), s.Exit(off), ui.Animate(&ui.Transition{Pose: true, Opacity: true, Animation: ui.Animation{Duration: 250 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)}, ExitDuration: 150 * time.Millisecond}))
	}
	panel.Draw(c.surface(18)).Children(func() {
		ui.Row().Style(s.Padding(8, 12, 8, 16), s.Height(46), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.Edge.Color)).Children(func() {
			ui.Text(w.T("readerUi.readerChat")).Style(s.FontWeight(s.Semibold), s.FontSize(14))
			ui.Spacer()
			ui.Show(func() bool { return len(c.activeSession().Messages) > 0 || len(c.state.Get().Sessions) > 1 }, c.sessions)
			c.iconButton(symbols["minimize"], w.T("readerUi.collapseReaderChat")).OnClick(close)
		})
		scroll := ui.NewScrollState()
		ui.ScrollView().TrackScroll(scroll).Style(s.Grow(1), s.MinHeight(0), s.Padding(14), s.Gap(14)).Children(func() {
			ui.Dynamic(func() {
				messages := c.activeSession().Messages
				if len(messages) == 0 {
					ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(s.Percent(50)), s.TranslatePercent(0, -50), s.Align(s.Center), s.Gap(12), s.TextColor(t.Muted.Color)).Children(func() {
						ui.Box().Style(s.Padding(9), s.Radius(10), s.Background(t.Ink.Alpha(.06))).Children(func() { ui.Icon(symbols["ask"].SVG).Style(s.Width(18), s.Height(18)) })
						ui.Text(w.T("readerUi.readerChatEmpty")).Style(s.FontSize(13))
					})
				}
				for _, message := range messages {
					if message.Role == "user" {
						ui.Column().Style(s.AlignSelf(s.End), s.MaxWidth(s.Percent(88)), s.Gap(6), s.Background(t.Ink.Alpha(.055)), s.Radius(12), s.Padding(10, 14)).Children(func() {
							var info struct {
								Quote  string
								Anchor *Anchor
							}
							if json.Unmarshal(message.Context, &info) == nil && info.Quote != "" {
								quote := ui.Text(info.Quote).Style(s.TextColor(t.Muted.Color), s.FontSize(13), s.MaxLines(3))
								if info.Anchor != nil {
									quote.Style(s.Cursor(s.CursorPointer)).OnClick(func() { c.revealQuote(*info.Anchor) })
								}
							}
							ui.Text(message.Content).Style(s.LineHeight(1.6))
						})
						continue
					}
					ui.Column().Style(s.Gap(6)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.TextColor(t.Muted.Color), s.FontSize(12)).Children(func() {
							name := w.T("common.assistant")
							for _, agent := range c.opts.Agents {
								if agent.ID == message.AssistantID {
									name = agent.Nickname
								}
							}
							ui.Text(name)
							ui.Spacer()
							c.iconButton(c.resources.Icons.Copy, w.T("readerUi.readerChatCopyAnswer")).OnClick(func() { c.paper.ctx.Clipboard().SetText(message.Content); c.message.Set(w.T("common.copied")) })
						})
						c.markdownText(message.Content, 14)
					})
				}
			})
			ui.Dynamic(func() {
				if run := c.run.Get(); run != nil {
					if run.Text == "" {
						ui.Text(w.T("readerUi.assistantAnswering")).Style(s.LineHeight(1.65), s.TextColor(t.Muted.Color))
					} else {
						c.markdownText(run.Text, 14)
					}
				}
			})
		})
		ui.Watch(scroll.MaxY, func(y, _ float32) { scroll.ScrollTo(0, y) })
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
		ui.Column().Style(s.Margin(12), s.BorderColor(t.Edge.Color), s.BorderWidth(1), s.Radius(14), s.Padding(2), s.Background(t.Panel.Color)).Children(func() {
			ui.Show(func() bool { return c.askQuote.Get() != nil }, func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(8), s.Radius(9), s.Background(t.Ink.Alpha(.045))).Children(func() {
					ui.Text(func() string {
						if a := c.askQuote.Get(); a != nil {
							return a.Exact
						}
						return ""
					}).Style(s.Grow(1), s.MaxLines(3), s.Font(t.Serif), s.LineHeight(1.5), s.Cursor(s.CursorPointer)).OnClick(func() {
						if a := c.askQuote.Peek(); a != nil {
							c.revealQuote(*a)
						}
					})
					c.iconButton(c.resources.Icons.Close, w.T("readerUi.readerChatClearQuote")).OnClick(func() { c.askQuote.Set(nil) })
				})
			})
			c.field = c.messageField(c.draft, w.T("readerUi.readerChatPlaceholder"), c.send)
			c.field.Lines(2, 6).Style(s.MinHeight(66))
			c.field.Placeholder(func() string {
				if c.askQuote.Get() != nil {
					return w.T("readerUi.readerChatSelectionPlaceholder")
				}
				return w.T("readerUi.readerChatPlaceholder")
			})
			c.field.Focus()
			ui.Row().Style(s.Align(s.Center), s.Padding(6, 10, 10, 10)).Children(func() {
				if len(c.agents) > 0 {
					open := ui.NewSignal(false)
					b := ui.Button(func() string { return c.chosen(c.state.Get().SelectedAssistantID).Nickname }).Label(w.T("readerUi.readerChatAssistantPicker")).Style(c.buttonStyle(), s.MaxWidth(188), s.FontSize(13)).OnClick(func() { open.Set(!open.Peek()) })
					ui.Popover(b, open, func(panel ui.Element) {
						panel.Style(c.panelStyle(), s.Radius(10), s.Align(s.Stretch), s.Font(t.UI), s.FontSize(13), s.MinWidth(150))
						for _, agent := range c.agents {
							ui.Button(agent.Nickname).Style(c.buttonStyle(), s.Radius(7), s.Justify(s.Start)).OnClick(func() {
								open.Set(false)
								c.update(func(state *store.ReaderChatState, _ *store.ReaderChatSession) { state.SelectedAssistantID = agent.ID })
							})
						}
					})
				}
				ui.Spacer()
				ui.Dynamic(func() {
					if c.run.Get() != nil {
						c.menuItem(symbols["stop"], w.T("readerUi.readerChatStop"), c.stop).Style(c.primary())
						return
					}
					c.menuItem(symbols["send"], w.T("common.send"), c.send).Style(c.primary(), s.FontSize(13), s.Radius(16)).Disabled(func() bool { return strings.TrimSpace(c.draft.Get()) == "" })
				})
			})
		})
		c.resizeHandles()
	})
}
