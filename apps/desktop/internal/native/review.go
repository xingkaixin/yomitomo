package native

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/memory"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type reviewSession struct {
	item     memory.ReviewQueueItem
	id       string
	revealed map[string]any
	decision string
}

func (a *App) shortDate(raw string) string {
	d, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return raw
	}
	if a.data.Peek().Settings.UILanguage == "en" {
		return d.Local().Format("1/2/06")
	}
	return d.Local().Format("2006/1/2")
}

func (a *App) reconsider() {
	t := a.theme
	w := func(k string, args ...any) string { return a.t("readingMemory.review."+k, args...) }
	session := ui.NewSignal[*reviewSession](nil)
	completed := ui.NewSignal(0)
	reload := ui.NewSignal(0)
	title := func(text string) { ui.Text(text).Style(s.Font(t.Serif), s.FontSize(18), s.FontWeight(s.Semibold)) }
	closeReview := func() {
		if current := session.Peek(); current != nil {
			_, _ = a.invoke("reading-memory:review:cancel", map[string]string{"requestId": current.id})
		}
	}
	ui.OnCleanup(closeReview)
	leave := func() { closeReview(); session.Set(nil) }
	start := func(item memory.ReviewQueueItem) {
		id := store.RandomID("review")
		_, err := a.invoke("reading-memory:review:start", map[string]any{"asset": item.Asset, "requestId": id})
		if err != nil {
			a.notify(noticeError, w("startFailed"))
			return
		}
		closeReview()
		session.Set(&reviewSession{item: item, id: id})
	}
	quote := func(row memory.ReviewQueueItem) {
		ui.Text(row.Source.Title).Style(s.Font(t.Serif), s.FontWeight(s.Semibold))
		text := row.Quote
		if text == "" {
			text = w("missingQuote")
		}
		ui.Text(text).Style(s.BorderWidth(0, 0, 0, 2), s.BorderColor(t.Link.Color), s.Padding(3, 12), s.Font(t.Serif), s.FontSize(16), s.LineHeight(1.55))
		last := w("neverReviewed")
		if row.LastReviewedAt != nil {
			last = w("lastReviewedAt", "date", a.shortDate(*row.LastReviewedAt))
		}
		a.hint(w("formedAt", "date", a.shortDate(row.FormedAt)) + "   " + last)
	}
	a.hint(w("description"))
	ui.Text(func() string { return w("completedCount", "count", completed.Get()) }).Style(s.TextColor(t.Muted.Color), s.FontSize(13))
	ui.Dynamic(func() {
		current := session.Get()
		if current == nil {
			reload.Get()
			data, err := a.invoke("reading-memory:review:queue")
			if err != nil {
				a.hint(w("queueFailed"))
				ui.Button(w("retryQueue")).Style(a.raised()).OnClick(func() { reload.Set(reload.Peek() + 1) })
				return
			}
			queue, _ := data.(map[string]any)
			items, _ := queue["items"].([]memory.ReviewQueueItem)
			if len(items) == 0 {
				title(w("emptyQueue"))
				a.hint(w("emptyHint"))
				return
			}
			title(w("queueCount", "count", len(items)))
			for _, item := range items {
				ui.Row().Style(s.Gap(14), s.Align(s.Center), s.PaddingY(16), s.BorderWidth(1, 0, 0, 0), s.BorderColor(t.Faint.Color)).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(9)).Children(func() { quote(item) })
					ui.Button(w("start")).Style(a.flat(), s.TextColor(t.Ink.Color)).OnClick(func() { start(item) })
				})
			}
			return
		}
		if current.decision != "" {
			title(w("doneTitle"))
			a.hint(w("doneDescription"))
			ui.Text(w("decisions." + current.decision))
			ui.Row().Style(s.Gap(10)).Children(func() {
				ui.Button(w("returnQueue")).Style(a.raised()).OnClick(leave)
				ui.Button(w("next")).Style(a.primary()).OnClick(func() {
					data, _ := a.invoke("reading-memory:review:queue")
					queue, _ := data.(map[string]any)
					items, _ := queue["items"].([]memory.ReviewQueueItem)
					for _, item := range items {
						if item.Asset != current.item.Asset {
							start(item)
							return
						}
					}
					leave()
				})
			})
			return
		}
		if current.revealed == nil {
			title(w("blindTitle"))
			quote(current.item)
			a.hint(w("blindDescription"))
			answer := ui.NewSignal("")
			ui.Text(w("answer")).Style(s.FontWeight(s.Semibold))
			field := ui.TextAreaBase(answer).Placeholder(w("placeholder")).Lines(4, 10).MaxLength(8192)
			field.Label(w("answer")).Style(a.field(), s.LineHeight(1.55), s.MinHeight(100))
			field.Focus()
			reveal := func(value string) {
				data, err := a.invoke("reading-memory:review:reveal", map[string]string{"requestId": current.id, "answer": value})
				if err != nil {
					a.notify(noticeError, w("revealFailed"))
					return
				}
				next := *current
				next.revealed, _ = data.(map[string]any)
				session.Set(&next)
			}
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Button(w("cancel")).Style(a.flat()).OnClick(leave)
				ui.Spacer()
				ui.Button(w("needEvidenceFirst")).Style(a.raised()).Disabled(func() bool { return strings.TrimSpace(answer.Get()) != "" }).OnClick(func() { reveal("") })
				ui.Button(w("reveal")).Style(a.primary()).Disabled(func() bool { return strings.TrimSpace(answer.Get()) == "" }).OnClick(func() { reveal(answer.Peek()) })
			})
			return
		}
		result := current.revealed
		title(w("revealedTitle"))
		quote(current.item)
		answer, _ := result["answer"].(string)
		a.group(w("currentAnswer"), func() {
			if answer == "" {
				a.hint(w("noAnswer"))
			} else {
				ui.Text(answer).Style(s.LineHeight(1.6))
				a.hint(w("answerFrozen"))
			}
		})
		judgment, _ := result["currentJudgment"].(string)
		a.group(w("previousJudgment"), func() { ui.Text(judgment).Style(s.LineHeight(1.6)) })
		title(w("decisionPrompt"))
		eventID := store.RandomID("review_event")
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			for _, decision := range []string{"still_agree", "changed", "need_evidence"} {
				ui.Button(w("decisions." + decision)).Style(a.raised()).Disabled(answer == "" && decision != "need_evidence").OnClick(func() {
					_, err := a.invoke("reading-memory:review:submit", map[string]string{"requestId": current.id, "eventId": eventID, "decision": decision})
					if err != nil {
						if strings.Contains(err.Error(), "concurrently") {
							a.notify(noticeWarning, w("conflict"))
						} else {
							a.notify(noticeError, w("submitFailed"))
						}
						return
					}
					a.recordMemoryUsage("review_" + decision)
					completed.Set(completed.Peek() + 1)
					next := *current
					next.decision = decision
					session.Set(&next)
				})
			}
			ui.Spacer()
			ui.Button(w("cancel")).Style(a.flat()).OnClick(leave)
		})
		title(w("evidence.title"))
		a.hint(w("evidence.description"))
		if result["provider"] == nil {
			a.hint(w("evidence.noProvider"))
		}
		a.evidenceSearch(current.id, result, nil, nil)
		title(w("history.title"))
		original, _ := result["baseJudgment"].(string)
		a.hint(w("history.originalJudgment"))
		ui.Text(original).Style(s.LineHeight(1.55))
		initial, _ := result["history"].(memory.ReviewHistoryPage)
		history := ui.NewSignal(&initial)
		ui.Dynamic(func() {
			page := history.Get()
			if len(page.Events) == 0 {
				a.hint(w("history.empty"))
			}
			for _, event := range page.Events {
				a.group(a.shortDate(event.CreatedAt)+" · "+w("decisions."+event.Decision), func() {
					a.hint(w("history.snapshot"))
					ui.Text(event.JudgmentSnapshot)
					if event.Answer != "" {
						a.hint(w("history.answer"))
						ui.Text(event.Answer)
					}
				})
			}
			if page.NextCursor != nil {
				ui.Button(w("history.loadMore")).Style(a.raised()).OnClick(func() {
					out, err := a.invoke("reading-memory:review:history", map[string]any{"requestId": current.id, "cursor": page.NextCursor})
					if err != nil {
						a.notify(noticeError, w("history.failed"))
						return
					}
					next, _ := out.(memory.ReviewHistoryPage)
					next.Events = append(page.Events, next.Events...)
					history.Set(&next)
				})
			}
		})
	})
}
