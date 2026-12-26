package reader

import (
	"cmp"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (d *distillationView) organizeButton(button s.Attr) {
	w, t := d.words, d.theme
	confirm := ui.NewSignal(false)
	d.iconButton(d.resources.Symbols["agents"], w.T("sedimentation.organizeDiscussion")).Tooltip(w.T("sedimentation.organizeTooltip")).Style(button).Disabled(func() bool { return len(d.reviewers) == 0 || d.unavailable() }).OnClick(func() { confirm.Set(true) })
	ui.DialogFor(confirm, func(_ bool, panel ui.Element) {
		panel.Style(d.dialogStyle())
		ui.Text(w.T("sedimentation.organizeConfirmTitle")).Style(s.FontWeight(s.Semibold), s.FontSize(17))
		ui.Text(w.T("sedimentation.organizeConfirmDescription")).Style(s.TextColor(t.Muted.Color), s.LineHeight(1.6))
		ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Button(w.T("sedimentation.organizeConfirmCancel")).Style(d.buttonStyle()).OnClick(func() { confirm.Set(false) })
			ui.Button(w.T("sedimentation.organizeConfirmSubmit")).Style(d.primary()).OnClick(func() { confirm.Set(false); d.runReview(true) })
		})
	})
}

func (d *distillationView) reviewPanel() {
	t, w, symbols := d.theme, d.words, d.resources.Symbols
	ui.Row().Style(s.Height(52), s.Align(s.Center), s.PaddingX(20), s.BorderWidth(0, 0, 1, 0), s.BorderColor(t.Faint.Color)).Children(func() {
		ui.Text(w.T("sedimentation.reviewTitle")).Style(s.FontWeight(s.Semibold), s.FontSize(14))
	})
	scroll := d.messageList(s.Of(s.Padding(18, 20, 10, 20), s.Gap(22)), func(list *turns) {
		timeline := d.timeline()
		organization := d.organization.Get()
		if len(timeline) == 0 && organization == nil {
			ui.Column().Style(s.Position(s.Absolute), s.Left(8), s.Right(8), s.Top(s.Percent(50)), s.TranslatePercent(0, -50), s.Align(s.Center), s.Gap(11), s.TextColor(t.Muted.Color)).Children(func() {
				ui.Icon(symbols["ask"].SVG).Style(s.Width(20), s.Height(20))
				ui.Text(w.T("sedimentation.noReviewTitle")).Style(s.TextColor(t.Ink.Color), s.FontWeight(s.Semibold))
				ui.Text(w.T("sedimentation.noReviewDescription")).Style(s.FontSize(12), s.TextAlign(s.Center))
			})
		}
		for _, m := range timeline {
			badge := ""
			if n := len(m.Proposals); n > 0 {
				badge = w.T("sedimentation.proposals") + " · " + strconv.Itoa(n)
			}
			list.add(d.reviewBubble(m, false), m.Author.Kind == "user", m.Content, badge)
		}
		if organization != nil {
			d.reviewBubble(organization, true)
		}
	})
	ui.Watch(scroll.MaxY, func(y, _ float32) { scroll.ScrollTo(0, y) })
	send := func() { d.runReview(false) }
	ui.Column().Style(s.Margin(0, 20, 18, 20), s.MinHeight(124), s.BorderWidth(1), s.BorderColor(t.Stroke.Color), s.Radius(12), s.Padding(10), s.Gap(8)).Draw(chatSurface(t.Field, t.FieldBottom, 12)).Children(func() {
		d.messageField(d.request, w.T("sedimentation.reviewPlaceholder"), send).Lines(1, 5).Style(s.FontSize(13), s.LineHeight(1.5), s.Padding(0), s.MinHeight(40), s.Grow(1))
		ui.Row().Style(s.Height(30), s.Align(s.Center), s.Gap(8)).Children(func() {
			d.reviewAgents()
			ui.Spacer()
			d.menuItem(symbols["send"], w.T("sedimentation.send"), send).Tooltip(w.T("sedimentation.sendReviewRequest")).Style(s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color), s.FontSize(12), s.Height(30), s.Padding(0, 13), s.Radius(15), s.Disabled(s.Opacity(1), s.Background(t.Well.Color), s.TextColor(t.Muted.Color))).Disabled(func() bool { return len(d.reviewers) == 0 || d.unavailable() })
		})
	})
}

func (d *distillationView) reviewAgents() {
	t, w := d.theme, d.words
	choose := func(i int) {
		if d.reviewer.Peek() == i {
			d.notice.Set(w.T("sedimentation.selectReviewerRequired"))
			return
		}
		d.reviewer.Set(i)
	}
	if len(d.reviewers) == 0 {
		return
	}
	ui.Row().Label(w.T("sedimentation.reviewAgents")).Style(s.Align(s.Center)).Children(func() {
		for i, ag := range d.reviewers[:min(len(d.reviewers), 5)] {
			margin := float32(-7)
			if i == 0 {
				margin = 0
			}
			ui.Button("").Label(ag.Nickname).Tooltip(ag.Nickname).Style(d.buttonStyle(), s.MarginLeft(margin), s.Padding(1), s.Background(t.Panel.Color), s.Width(30), s.Height(30), s.Radius(15), s.Opacity(func() float32 {
				if d.reviewer.Get() == i {
					return 1
				}
				return .48
			}), s.Hover(s.Opacity(1))).Disabled(d.unavailable).OnClick(func() { choose(i) }).Children(func() {
				d.avatar(store.CommentRecord{Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: ag.ID, Nickname: ag.Nickname, Username: ag.Username}}, 28, true)
			})
		}
		if len(d.reviewers) > 5 {
			open := ui.NewSignal(false)
			b := ui.Button("+"+strconv.Itoa(len(d.reviewers)-5)).Label(w.T("sedimentation.reviewAgents")).Style(d.buttonStyle(), s.Padding(2), s.FontSize(12)).Disabled(d.unavailable).OnClick(func() { open.Set(!open.Peek()) })
			ui.Popover(b, open, func(panel ui.Element) {
				panel.Style(d.panelStyle(), s.Font(t.UI), s.FontSize(13), s.Align(s.Stretch), s.Radius(10))
				for i, agent := range d.reviewers {
					ui.Button(agent.Nickname).Style(d.buttonStyle(), s.Justify(s.Start), s.Radius(7)).OnClick(func() { open.Set(false); choose(i) })
				}
			})
		}
	})
}

func (d *distillationView) reviewBubble(m *reviewMessage, organize bool) ui.Element {
	w, t := d.words, d.theme
	comment := store.CommentRecord{Author: m.Author}
	return ui.Row().Style(s.Gap(9), s.Align(s.Start), s.NoShrink(true)).Children(func() {
		d.avatar(comment, 30, true)
		ui.Column().Style(s.MinWidth(0), s.Grow(1), s.Gap(8), s.FontSize(13)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7), s.TextColor(t.Muted.Color), s.FontSize(12)).Children(func() {
				name := cmp.Or(d.nickname(comment), w.T("sedimentation.reviewAssistant"))
				if organize {
					name = w.T("sedimentation.organizeCardTitle")
				}
				ui.Text(name).Style(s.FontWeight(s.Semibold), s.TextColor(t.Ink.Color), s.MaxLines(1))
				ui.Text(d.labels.timestamp(m.CreatedAt))
				if organize && m.Status != "pending" {
					d.iconButton(d.resources.Icons.Close, w.T("sedimentation.organizeCardClose")).OnClick(func() {
						if p := d.preview.Peek(); p != nil && p.message == m {
							d.preview.Set(nil)
						}
						d.organization.Set(nil)
					})
				}
			})
			if m.Author.Kind == "user" {
				ui.Text(m.Content).Selectable().Style(s.LineHeight(1.6))
				return
			}
			if len(m.Items) == 0 && m.Content != "" {
				d.markdownText(m.Content, 13)
			}
			for _, item := range m.Items {
				if item.text("type") == "proposal" {
					continue
				}
				ui.Column().Style(s.Background(t.Ink.Alpha(.046)), s.Radius(8), s.Padding(10), s.Gap(6)).Children(func() {
					label := w.T("sedimentation.stance." + item.text("stance"))
					if item.text("type") == "finding" {
						label = w.T("sedimentation.category."+item.text("category")) + " · " + w.T("sedimentation.severity."+item.text("severity"))
					}
					ui.Text(label).Style(s.FontSize(12), s.TextColor(t.Muted.Color))
					if title := item.text("title"); title != "" {
						ui.Text(title).Style(s.FontWeight(s.Semibold))
					}
					if body := item.text("content"); strings.TrimSpace(body) != "" {
						d.markdownText(body, 13)
					}
				})
			}
			if m.Status == "pending" {
				label := "sedimentation.reviewing"
				if organize {
					label = "sedimentation.organizeCardRunning"
				}
				ui.Text(w.T(label)).Style(s.TextColor(t.Muted.Color))
			}
			if m.Status == "failed" {
				ui.Text(cmp.Or(m.Error, w.T("sedimentation.reviewFailed"))).Style(s.TextColor(t.Danger.Color))
				if organize {
					ui.Button(w.T("sedimentation.organizeCardRetry")).Style(d.buttonStyle()).Disabled(d.unavailable).OnClick(func() { d.runReview(true) })
				}
				return
			}
			for _, proposal := range m.Proposals {
				d.proposalCard(m, proposal, organize)
			}
		})

	})
}
