package reader

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/assistant"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type reviewSession struct {
	ID            string           `json:"id"`
	AgentID       string           `json:"agentId"`
	AgentUsername string           `json:"agentUsername,omitempty"`
	AgentNickname string           `json:"agentNickname,omitempty"`
	AgentAvatar   string           `json:"agentAvatar,omitempty"`
	Messages      []*reviewMessage `json:"messages"`
	CreatedAt     string           `json:"createdAt"`
	UpdatedAt     string           `json:"updatedAt"`
}

type reviewMessage struct {
	ID        string                    `json:"id"`
	Author    store.AnnotationAuthorRef `json:"author"`
	Content   string                    `json:"content"`
	CreatedAt string                    `json:"createdAt"`
	Status    string                    `json:"status,omitempty"`
	Error     string                    `json:"errorMessage,omitempty"`
	Progress  json.RawMessage           `json:"assistantProgress,omitempty"`
	Items     []reviewItem              `json:"items,omitempty"`
	Proposals []reviewItem              `json:"proposals,omitempty"`
}

type reviewItem map[string]any

func (r reviewItem) text(key string) string {
	value, _ := r[key].(string)
	return value
}

func (m *reviewMessage) proposals(fn func(reviewItem)) {
	for _, p := range m.Proposals {
		fn(p)
	}
	for _, item := range m.Items {
		if p, ok := item["proposal"].(map[string]any); ok {
			fn(p)
		}
	}
}

type reviewState struct {
	ctx          context.Context
	reviewers    []store.Agent
	reviewer     *ui.Signal[int]
	sessions     []*reviewSession
	revision     *ui.Signal[int]
	organization *ui.Signal[*reviewMessage]
	preview      *ui.Signal[*draftPreview]
	request      *ui.Signal[string]
	afterUnlock  func()
}

func (d *distillationView) initReviews() {
	ctx, cancel := context.WithCancel(context.Background())
	ui.OnCleanup(cancel)
	r := &d.reviewState
	r.ctx = ctx
	r.reviewer = ui.NewSignal(0)
	r.revision = ui.NewSignal(0)
	r.organization = ui.NewSignal[*reviewMessage](nil)
	r.preview = ui.NewSignal[*draftPreview](nil)
	r.request = ui.NewSignal("")
	if data := d.saved.ReviewSessions; len(data) > 0 && json.Unmarshal(data, &r.sessions) != nil {
		d.notice.Set(d.words.T("sedimentation.loadFailed"))
		d.busy.Set(true)
		return
	}
	for _, a := range d.opts.Agents {
		if a.Kind == "review" && a.Enabled {
			r.reviewers = append(r.reviewers, a)
		}
	}
	ui.Watch(d.windows.locked.Get, func(locked, _ bool) {
		if !locked && r.afterUnlock != nil {
			r.afterUnlock()
			r.afterUnlock = nil
		}
	})
}

func (d *distillationView) timeline() []*reviewMessage {
	d.revision.Get()
	var all []*reviewMessage
	seen := map[string]bool{}
	for _, session := range d.sessions {
		for _, m := range session.Messages {
			if m.Author.Kind == "user" {
				if seen[m.ID] {
					continue
				}
				seen[m.ID] = true
			}
			all = append(all, m)
		}
	}
	slices.SortStableFunc(all, func(a, b *reviewMessage) int {
		if c := cmp.Compare(timestamp(a.CreatedAt), timestamp(b.CreatedAt)); c != 0 {
			return c
		}
		return cmp.Compare(b.Author.Kind, a.Author.Kind)
	})
	return all
}

func (d *distillationView) saveReviews() bool {
	data, err := json.Marshal(d.sessions)
	if err != nil {
		d.notice.Set(d.words.T("common.saveFailed"))
		return false
	}
	next := d.saved
	next.Status = cmp.Or(next.Status, "unpublished")
	next.ReviewSessions = data
	return d.save(next)
}

func (d *distillationView) unavailable() bool { return d.busy.Get() || d.preview.Get() != nil }

func (d *distillationView) runReview(organize bool) {
	if len(d.reviewers) == 0 || d.unavailable() || d.windows.locked.Peek() {
		return
	}
	w := d.words
	a := d.reviewers[d.reviewer.Peek()]
	now := store.NowISO()
	var session *reviewSession
	for _, s := range d.sessions {
		if s.AgentID == a.ID {
			session = s
			break
		}
	}
	if session == nil {
		session = &reviewSession{ID: store.RandomID("distillation_review"), AgentID: a.ID, AgentUsername: a.Username, AgentNickname: a.Nickname, AgentAvatar: a.Avatar, CreatedAt: now}
		if !organize {
			d.sessions = append(d.sessions, session)
		}
	}
	var transcript []string
	for _, m := range session.Messages {
		role := "assistantRole"
		if m.Author.Kind == "user" {
			role = "userRole"
		}
		transcript = append(transcript, w.T("sedimentation.reviewPrompt.transcriptLine", "role", w.T("sedimentation.reviewPrompt."+role), "content", m.Content))
	}
	msg := &reviewMessage{ID: store.RandomID("distillation_review_message"), Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: a.ID, Username: a.Username, Nickname: a.Nickname, Avatar: a.Avatar, AnnotationColor: a.AnnotationColor}, Status: "pending", CreatedAt: now}
	draft := d.draft.Peek()
	request := strings.TrimSpace(d.request.Peek())
	mode := "review"
	if organize {
		mode = "organize_discussion"
		request = w.T("sedimentation.organizeDiscussionInstruction")
		d.organization.Set(msg)
	} else {
		if request != "" {
			session.Messages = append(session.Messages, &reviewMessage{ID: store.RandomID("distillation_review_message"), Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"}, Content: request, CreatedAt: now})
		}
		session.Messages = append(session.Messages, msg)
		session.UpdatedAt = now
		d.request.Set("")
	}
	payload := assistant.DistillationReviewPayload{
		AgentID: a.ID, AgentUsername: a.Username, UILanguage: d.opts.Settings.UILanguage, ReviewMessageID: msg.ID, DistillationReviewMode: mode,
		DistillationDraft: draft, Instruction: draft, DistillationReviewRequest: cmp.Or(request, w.T("sedimentation.reviewPrompt.defaultReviewRequest")),
		DistillationReviewTranscript: strings.Join(transcript, "\n"), Annotation: d.findMark(d.id).record,
	}
	art := d.opts.Article
	payload.Article.ID, payload.Article.Title, payload.Article.URL = art.ID, art.Title, art.URL
	raw, err := json.Marshal(payload)
	if err != nil {
		d.notice.Set(w.T("sedimentation.reviewFailed"))
		return
	}
	d.busy.Set(true)
	d.revision.Set(d.revision.Peek() + 1)
	d.notice.Set("")
	win := ui.Current()
	ctx := d.ctx
	finish := func() {
		d.busy.Set(false)
		msg.proposals(func(p reviewItem) {
			p["sourceDraftHash"], p["sourceReviewSessionId"] = importer.HashText(draft), session.ID
			p["sourceReviewMessageId"], p["sourceAgentId"] = msg.ID, a.ID
		})
		d.revision.Set(d.revision.Peek() + 1)
		if !organize {
			session.UpdatedAt = store.NowISO()
			if !d.saveReviews() {
				return
			}
		}
		if msg.Status == "done" && draft == d.draft.Peek() {
			d.planPreview(msg, organize, false)
		}
	}
	go d.opts.Review(ctx, raw, func(event map[string]any) {
		if ctx.Err() != nil {
			return
		}
		win.Post(func() {
			if ctx.Err() != nil {
				return
			}
			switch event["type"] {
			case "item":
				if item, ok := event["item"].(map[string]any); ok {
					msg.Items = append(msg.Items, item)
					d.revision.Set(d.revision.Peek() + 1)
				}
				return
			case "done":
				data, _ := json.Marshal(event["message"])
				var result reviewMessage
				if json.Unmarshal(data, &result) == nil {
					msg.Content, msg.Items, msg.Proposals = result.Content, result.Items, result.Proposals
					msg.Status = "done"
				} else {
					msg.Status, msg.Error = "failed", w.T("sedimentation.reviewFailed")
				}
			case "error":
				msg.Status, msg.Error = "failed", w.T("sedimentation.reviewFailed")
				if detail, ok := event["error"].(map[string]any); ok {
					msg.Error = d.chat.errorLabel(reviewItem(detail).text("code"))
				}
			default:
				return
			}
			if d.windows.locked.Peek() {
				d.afterUnlock = finish
			} else {
				finish()
			}
		})
	})
}
