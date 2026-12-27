package reader

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/assistant"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type noteRun struct {
	request assistant.DeliveryRequest
	event   assistant.RunEvent
}

func (c *readerChat) mentioned(text string) []store.Agent {
	var targets []store.Agent
	for _, m := range mentionPattern.FindAllStringSubmatch(text, -1) {
		for _, a := range c.agents {
			if a.Username != m[1] && a.Nickname != m[1] {
				continue
			}
			if !slices.ContainsFunc(targets, func(x store.Agent) bool { return x.ID == a.ID }) {
				targets = append(targets, a)
			}
			break
		}
	}
	return targets
}

func (v *View) invite(id string, comment store.CommentRecord) {
	if v.chat == nil {
		return
	}
	req := assistant.DeliveryRequest{ArticleID: v.opts.Article.ID, TriggerID: comment.ID, Channel: assistant.Channel{Kind: "thread", AnnotationID: id, ThreadID: cmp.Or(comment.ReplyTo, comment.ID)}}
	targets := v.chat.mentioned(comment.Content)
	if len(targets) == 0 && comment.ReplyTo != "" {
		comments := ui.Untrack(func() []store.CommentRecord { return v.findMark(id).record.Comments })
		for _, root := range comments {
			if root.ID != comment.ReplyTo || root.Author.Kind != "agent" {
				continue
			}
			for _, a := range v.opts.Agents {
				if a.Kind == "annotation" && (a.ID == root.Author.AgentID || a.Username == root.Author.Username) {
					targets = append(targets, a)
					req.AllowDisabledAgentForRule = true
					break
				}
			}
		}
	}
	for _, a := range targets {
		req.AgentID = a.ID
		v.chat.deliverNote(req)
	}
}

func (d *discussionView) askAssistants(text string) bool {
	targets := d.chat.mentioned(text)
	if len(targets) == 0 {
		return false
	}
	instruction := text
	for _, a := range targets {
		for _, handle := range []string{a.Username, a.Nickname} {
			if handle == "" {
				continue
			}
			re := regexp.MustCompile(`(^|[\s\pZ])@` + regexp.QuoteMeta(handle) + `([\s\pZ，。,.!?！？、;；:]|$)`)
			instruction = re.ReplaceAllString(instruction, " $2")
		}
	}
	instruction = cmp.Or(strings.Join(strings.Fields(instruction), " "), strings.TrimSpace(text))
	d.sound("discussion.assistant_thought_writing")
	for _, a := range targets {
		d.chat.deliverNote(assistant.DeliveryRequest{ArticleID: d.opts.Article.ID, TriggerID: store.RandomID("ask"), AgentID: a.ID, Instruction: instruction, Channel: assistant.Channel{Kind: "annotation", AnnotationID: d.id}})
	}
	return true
}

func (c *readerChat) deliverNote(req assistant.DeliveryRequest) {
	ctx := c.windows.reader
	ev := assistant.RunEvent{ArticleID: req.ArticleID, AgentID: req.AgentID, Channel: req.Channel, Status: "running"}
	c.setNoteRun(noteRun{req, ev})
	go func() {
		if _, err := c.opts.Invoke(context.Background(), "assistant:deliver", req); err != nil {
			ctx.Post(func() {
				ev.Status, ev.Error = "failed", err.Error()
				c.noteEvent(ev)
			})
		}
	}()
}

func (c *readerChat) setNoteRun(next noteRun) {
	ev := next.event
	runs := slices.Clone(c.notes.Peek())
	index := slices.IndexFunc(runs, func(run noteRun) bool {
		return run.event.Channel == ev.Channel && run.event.AgentID == ev.AgentID
	})
	if ev.Status == "done" || ev.Error == "aborted" {
		if index >= 0 {
			c.notes.Set(slices.Delete(runs, index, index+1))
		}
		return
	}
	if index < 0 {
		runs = append(runs, next)
	} else {
		if next.request.TriggerID == "" {
			next.request = runs[index].request
		}
		runs[index] = next
	}
	c.notes.Set(runs)
}

func (c *readerChat) noteEvent(ev assistant.RunEvent) {
	c.setNoteRun(noteRun{event: ev})
	if ev.Status == "done" {
		c.reloadMarks()
	}
	if ev.Status == "failed" && ev.Error != "aborted" {
		c.message.Set(c.errorLabel(ev.Error))
	}
}

func (d *discussionView) activity(thread string) {
	t, w := d.theme, d.words
	ui.Dynamic(func() {
		for _, run := range d.chat.notes.Get() {
			ev := run.event
			if ev.Channel.AnnotationID != d.id || ev.Channel.ThreadID != thread {
				continue
			}
			name := w.T("common.assistant")
			for _, a := range d.opts.Agents {
				if a.ID == ev.AgentID {
					name = a.Nickname
					break
				}
			}
			ui.Column().Style(s.Gap(5), s.NoShrink(true), s.Padding(10), s.Background(t.Field.Color), s.Radius(10), s.FontSize(13)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(name).Style(s.Grow(1), s.MaxLines(1), s.FontWeight(s.Semibold))
					if ev.Status == "failed" {
						if run.request.TriggerID != "" {
							ui.Button(w.T("discussion.retry")).Style(d.buttonStyle()).OnClick(func() { d.chat.deliverNote(run.request) })
						}
					} else if ev.RunKey != "" {
						d.iconButton(d.resources.Symbols["stop"], w.T("readerUi.readerChatStop")).OnClick(func() {
							_, _ = d.opts.Invoke(context.Background(), "assistant:cancel", assistant.CancelRequest{ArticleID: ev.ArticleID, Channel: ev.Channel, RunKey: ev.RunKey})
						})
					}
				})
				if ev.Status == "failed" {
					ui.Text(d.chat.errorLabel(ev.Error)).Style(s.TextColor(t.Danger.Color), s.LineHeight(1.5))
				} else {
					ui.Text(cmp.Or(ev.Text, w.T("readerUi.assistantAnswering"))).Style(s.MaxLines(6), s.TextColor(t.Muted.Color), s.LineHeight(1.6))
				}
			})
		}
	})
}
