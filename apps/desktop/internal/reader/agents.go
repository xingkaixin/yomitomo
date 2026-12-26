package reader

import (
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type agentStack struct {
	label, active string
	compact       bool
	disabled      func() bool
	choose        func(store.Agent)
}

func (v *View) agentStack(agents []store.Agent, stack agentStack) {
	if len(agents) == 0 {
		return
	}
	t := v.theme
	if len(agents) > 5 && stack.active != "" {
		if i := slices.IndexFunc(agents, func(a store.Agent) bool { return a.ID == stack.active }); i > 0 {
			agents = slices.Clone(agents)
			current := agents[i]
			copy(agents[1:], agents[:i])
			agents[0] = current
		}
	}
	width, height, raise := float32(30), float32(30), float32(-4)
	if stack.compact {
		width, height, raise = 28, 42, -6
	}
	avatar := func(a store.Agent) {
		v.avatar(store.CommentRecord{Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: a.ID, Nickname: a.Nickname, Username: a.Username}}, width-4, true)
	}
	ui.Row().Role(ui.RoleGroup).Label(stack.label).Style(s.Align(s.Center), s.Height(height)).Children(func() {
		for i, a := range agents[:min(5, len(agents))] {
			left := float32(-8)
			if i == 0 {
				left = 0
			}
			b := ui.ButtonBase().Label("@"+a.Nickname).Tooltip(a.Nickname).KeepFocus().Checked(a.ID == stack.active).
				Style(v.buttonStyle(), s.Width(width), s.Height(30), s.Radius(15), s.Padding(0), s.MarginLeft(left), s.Background(t.Panel.Color),
					s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: t.Ink.Alpha(.12)}), s.Hover(s.Translate(0, -5), s.Scale(1.08), s.ZIndex(3)),
					s.Checked(s.Translate(0, raise), s.Scale(1.12), s.ZIndex(2), s.Shadow(s.BoxShadow{Y: 8, Blur: 18, Color: t.Ink.Alpha(.16)})),
					ui.Animate(&ui.Transition{Pose: true, Animation: ui.Animation{Duration: 160 * time.Millisecond}})).
				OnClick(func() { stack.choose(a) }).Children(func() { avatar(a) })
			if stack.disabled != nil {
				b.Disabled(stack.disabled)
			}
		}
		if len(agents) <= 5 {
			return
		}
		open := ui.NewSignal(false)
		more := ui.Button("+"+strconv.Itoa(len(agents)-5)).KeepFocus().Style(v.buttonStyle(), s.MarginLeft(8), s.Padding(0), s.Height(24), s.TextColor(t.MutedForeground.Color)).
			OnClick(func() { open.Set(!open.Peek()) })
		if stack.compact {
			more.Style(s.MarginLeft(4), s.FontSize(11), s.Radius(13), s.PaddingX(4), s.MinWidth(26), s.Height(26), s.Background(t.Field.Color), s.BorderColor(t.Stroke.Color), s.BorderWidth(1))
		} else {
			more.Label(stack.label).Style(s.FontSize(13), s.FontWeight(s.Medium))
		}
		if stack.disabled != nil {
			more.Disabled(stack.disabled)
		}
		ui.Popover(more, open, func(panel ui.Element) {
			panel.Style(v.panelStyle(), s.Width(200), s.Radius(10), s.Align(s.Stretch), s.Font(t.UI), s.FontSize(13))
			ui.ScrollView().Style(s.MaxHeight(248), s.Gap(2)).Children(func() {
				for _, a := range agents[5:] {
					ui.ButtonBase().Label(a.Nickname).Style(v.buttonStyle(), s.Gap(8), s.Height(34), s.Radius(8), s.Justify(s.Start), s.TextColor(t.Foreground.Color)).
						OnClick(func() { open.Set(false); stack.choose(a) }).Children(func() {
						avatar(a)
						ui.Text(a.Nickname).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(1))
					})
				}
			})
		}, ui.Placement{Side: ui.SideTop, Align: s.End})
	})
}

func (v *View) mentionStack(field *ui.TextAreaElement, draft *ui.Signal[string], label string) {
	if v.chat == nil {
		return
	}
	v.agentStack(v.chat.agents, agentStack{label: label, choose: func(agent store.Agent) {
		insertMention(field, draft.Peek(), agent.Username)
	}})
}

func mentionStart(text []rune, caret int) int {
	i := caret
	for i > 0 {
		r := text[i-1]
		if r == '@' && (i == 1 || unicode.IsSpace(text[i-2])) {
			return i - 1
		}
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '_' && r != '-' {
			break
		}
		i--
	}
	return -1
}

func insertMention(field *ui.TextAreaElement, draft, username string) {
	start, end := field.TextSelection()
	text := []rune(draft)
	mention := "@" + username
	if at := mentionStart(text, start); at >= 0 && start == end {
		field.ReplaceText(at, end, mention+" ")
	} else {
		if start > 0 && !unicode.IsSpace(text[start-1]) {
			mention = " " + mention
		}
		if end == len(text) || !unicode.IsSpace(text[end]) {
			field.ReplaceText(start, end, mention+" ")
		} else {
			field.ReplaceText(start, end, mention)
			pos := start + len([]rune(mention)) + 1
			field.SetTextSelection(pos, pos)
		}
	}
	field.Focus()
}

func (v *View) mentionField(draft *ui.Signal[string], placeholder string, post func()) *ui.TextAreaElement {
	field := v.messageField(draft, placeholder, post)
	if v.chat == nil || len(v.chat.agents) == 0 {
		return field
	}
	t := v.theme
	open := ui.NewSignal(false)
	selected := ui.NewSignal(0)
	matches := ui.NewSignalFunc([]store.Agent(nil), slices.Equal[[]store.Agent])
	normalize := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }
	refresh := func() {
		selected.Set(0)
		start, end := field.TextSelection()
		text := []rune(draft.Peek())
		if start != end || end > len(text) || field.Composing() {
			open.Set(false)
			return
		}
		at := mentionStart(text, start)
		if at < 0 {
			open.Set(false)
			return
		}
		query := normalize(string(text[at+1 : start]))
		var found []store.Agent
		for _, a := range v.chat.agents {
			if strings.Contains(normalize(a.Nickname), query) || strings.Contains(normalize(a.Username), query) ||
				slices.ContainsFunc(v.resources.Personas[v.opts.Settings.UILanguage], func(p Persona) bool {
					return p.ID == a.PresetID && strings.Contains(normalize(p.Pinyin), query)
				}) {
				found = append(found, a)
			}
		}
		matches.Set(found)
		open.Set(len(found) > 0)
	}
	ui.Watch(draft.Get, func(_, _ string) { refresh() })
	field.OnKeyUp(func(k ui.KeyEvent) bool {
		switch k.Key {
		case ui.KeyLeft, ui.KeyRight, ui.KeyHome, ui.KeyEnd:
			refresh()
		}
		return false
	})
	choose := func(a store.Agent) {
		open.Set(false)
		insertMention(field, draft.Peek(), a.Username)
	}
	field.OnTextKey(func(k ui.TextKey) bool {
		if open.Peek() && !field.Composing() && k.Mods == 0 {
			agents := matches.Peek()
			i := selected.Peek()
			switch k.Key {
			case ui.KeyDown:
				selected.Set((i + 1) % len(agents))
				return true
			case ui.KeyUp:
				selected.Set((i + len(agents) - 1) % len(agents))
				return true
			case ui.KeyTab, ui.KeyEnter:
				choose(agents[i])
				return true
			}
		}
		return v.submitMessage(k, field, post)
	})
	ui.Popover(field.Element, open, func(panel ui.Element) {
		panel.Style(v.panelStyle(), s.Align(s.Stretch), s.Width(254), s.Radius(10), s.Font(t.UI), s.FontSize(13))
		ui.ScrollView().Style(s.MaxHeight(238), s.Gap(2)).Children(func() {
			ui.Dynamic(func() {
				for i, a := range matches.Get() {
					b := ui.ButtonBase().KeepFocus().Label(a.Nickname+" @"+a.Username).Checked(func() bool { return selected.Get() == i }).
						Style(v.buttonStyle(), s.Gap(8), s.Height(36), s.Radius(6), s.Justify(s.Start), s.TextColor(t.Foreground.Color), s.Checked(s.Background(t.Selected.Color))).
						OnClick(func() { choose(a) }).Children(func() {
						v.avatar(store.CommentRecord{Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: a.ID, Nickname: a.Nickname, Username: a.Username}}, 24, true)
						ui.Text(a.Nickname).Style(s.FontWeight(s.Medium), s.MaxLines(1))
						ui.Text("@"+a.Username).Style(s.FontSize(11), s.TextColor(t.Muted.Color), s.MaxLines(1))
					})
					ui.Watch(selected.Get, func(next, _ int) {
						if next == i {
							b.ScrollIntoView(ui.ScrollIntoViewOptions{})
						}
					})
				}
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 8})
	return field
}
