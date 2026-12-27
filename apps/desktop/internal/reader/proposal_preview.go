package reader

import (
	"cmp"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (d *distillationView) planPreview(m *reviewMessage, organize, manual bool) {
	if d.unavailable() {
		return
	}
	base := d.draft.Peek()
	selection := -1
	if !organize && d.field != nil && len(m.Proposals) == 1 {
		start, end := d.field.TextSelection()
		if start > 0 || end > 0 {
			selection = len(string([]rune(base)[:max(start, end)]))
		}
	}
	changes, problem := draftChanges(base, m.Proposals, selection)
	if problem != "" {
		if manual {
			d.notice.Set(d.words.T("sedimentation.proposalErrors." + problem))
		}
		return
	}
	if len(changes) > 0 {
		d.preview.Set(&draftPreview{message: m, organize: organize, draft: base, changes: changes})
	}
}

func (d *distillationView) decisions(m *reviewMessage, organize bool, statuses map[string]string) {
	now := store.NowISO()
	m.proposals(func(p reviewItem) {
		status := statuses[p.text("id")]
		if status == "" {
			return
		}
		p["status"], p["updatedAt"] = status, now
		delete(p, "ignoredAt")
		if status == "ignored" {
			p["ignoredAt"] = now
		}
		if status == "accepted" {
			p["acceptedAt"] = now
		}
	})
	d.preview.Set(nil)
	d.revision.Set(d.revision.Peek() + 1)
	if !organize {
		for _, session := range d.sessions {
			if slices.Contains(session.Messages, m) {
				session.UpdatedAt = now
			}
		}
		d.saveReviews()
	}
}

func (d *distillationView) decide(p *draftPreview, status string) {
	next := *p
	next.changes = slices.Clone(p.changes)
	next.changes[p.current].decision = status
	for i := 1; i < len(next.changes); i++ {
		j := (i + p.current) % len(next.changes)
		if next.changes[j].decision == "" {
			next.current = j
			d.preview.Set(&next)
			return
		}
	}
	value := next.result()
	d.draft.Set(value)
	d.editing.Set(strings.TrimSpace(value) == "")
	decisions := make(map[string]string)
	for _, change := range next.changes {
		decisions[change.id] = change.decision
	}
	d.decisions(p.message, p.organize, decisions)
}

func (d *distillationView) showPreview(p *draftPreview) {
	w, t := d.words, d.theme
	var remaining int
	for _, change := range p.changes {
		if change.decision == "" {
			remaining++
		}
	}
	step := func(delta int) {
		next := *p
		for {
			next.current = (next.current + delta + len(p.changes)) % len(p.changes)
			if next.changes[next.current].decision == "" {
				break
			}
		}
		d.preview.Set(&next)
	}
	ui.Row().Style(s.Padding(10, 14), s.Align(s.Center), s.Gap(6), s.FontSize(12)).Children(func() {
		ui.Text(w.T("sedimentation.pendingChanges", "count", remaining))
		ui.Spacer()
		d.iconButton(d.resources.Icons.Previous, w.T("sedimentation.previousChange")).Disabled(remaining < 2).OnClick(func() { step(-1) })
		d.iconButton(d.resources.Icons.Next, w.T("sedimentation.nextChange")).Disabled(remaining < 2).OnClick(func() { step(1) })
	})
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(6, 20), s.Gap(10), s.LineHeight(1.7)).Children(func() {
		at := 0
		var diff ui.Element
		for i, c := range p.changes {
			if at < c.start {
				ui.Text(p.draft[at:c.start]).Selectable()
			}
			at = c.end
			if c.decision != "" {
				text := c.inserted
				if c.decision == "ignored" {
					text = p.draft[c.start:c.end]
				}
				if text != "" {
					ui.Text(text).Selectable()
				}
				continue
			}
			item := ui.Column().Style(s.Padding(12), s.Radius(8), s.Background(t.Well.Color), s.Gap(7), s.BorderWidth(1), s.BorderColor(s.Transparent)).Children(func() {
				ui.Text(c.title).Style(s.FontWeight(s.Semibold), s.FontSize(13))
				if c.end > c.start {
					ui.Text(p.draft[c.start:c.end]).Selectable().Style(s.TextColor(t.Danger.Color), s.Strikethrough(true))
				}
				if c.inserted != "" {
					ui.Text(strings.TrimSpace(c.inserted)).Selectable().Style(s.TextColor(t.Link.Color), s.FontWeight(s.Medium))
				}
			})
			if i == p.current {
				diff = item.Style(s.BorderColor(t.Link.Color))
			}
		}
		if at < len(p.draft) {
			ui.Text(p.draft[at:]).Selectable()
		}
		diff.ScrollIntoView(ui.ScrollIntoViewOptions{})
	})
	ui.Row().Style(s.Padding(12, 16), s.Justify(s.End), s.Gap(10)).Children(func() {
		ui.Button(w.T("sedimentation.discardProposalChange")).Style(d.buttonStyle()).OnClick(func() { d.decide(p, "ignored") })
		ui.Button(w.T("sedimentation.keepProposalChange")).Style(d.primary()).OnClick(func() { d.decide(p, "accepted") })
	})
}

func (d *distillationView) proposalCard(m *reviewMessage, p reviewItem, organize bool) {
	w, t := d.words, d.theme
	set := func(status string) { d.decisions(m, organize, map[string]string{p.text("id"): status}) }
	ui.Column().Style(s.Background(t.Panel.Color), s.BorderWidth(1), s.BorderColor(t.Faint.Color), s.Padding(12), s.Radius(10), s.Gap(8)).Children(func() {
		ui.Text(w.T("sedimentation.proposalKind."+p.text("kind"))+"  "+p.text("title")).Style(s.FontWeight(s.Medium), s.Strikethrough(p.text("status") == "ignored"))
		if p.text("status") == "pending" {
			if before := p.text("targetText"); before != "" {
				ui.Text(before).Selectable().Style(s.Strikethrough(true), s.TextColor(t.Muted.Color))
			}
			if after := cmp.Or(p.text("replacementText"), p.text("content")); after != "" {
				ui.Text(after).Selectable()
			}
		}
		if text := p.text("rationale"); text != "" {
			d.markdownText(text, 12)
		}
		ui.Row().Style(s.Align(s.Center), s.Justify(s.End), s.Gap(5), s.FontSize(12)).Children(func() {
			switch p.text("status") {
			case "accepted":
				ui.Text(w.T("sedimentation.acceptedProposal")).Style(s.TextColor(t.Link.Color))
			case "ignored":
				ui.Text(w.T("sedimentation.discardedProposal")).Style(s.TextColor(t.Muted.Color))
				ui.Button(w.T("sedimentation.restoreProposal")).Style(d.buttonStyle()).Disabled(d.unavailable).OnClick(func() { set("pending") })
			default:
				ui.Button(w.T("sedimentation.ignoreProposal")).Style(d.buttonStyle()).Disabled(d.unavailable).OnClick(func() { set("ignored") })
				ui.Button(w.T("sedimentation.previewProposal")).Style(d.buttonStyle(), s.TextColor(t.Link.Color)).Disabled(d.busy).OnClick(func() {
					if d.preview.Peek() == nil {
						d.planPreview(m, organize, true)
					}
					if preview := d.preview.Peek(); preview != nil && preview.message == m {
						next := *preview
						for i, c := range next.changes {
							if c.id == p.text("id") && c.decision == "" {
								next.current = i
								d.preview.Set(&next)
							}
						}
					}
				})
			}
		})
	})
}
