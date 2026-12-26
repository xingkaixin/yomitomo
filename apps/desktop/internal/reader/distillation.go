package reader

import (
	"cmp"
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type distillationView struct {
	*View
	reviewState
	id            string
	field         *ui.TextAreaElement
	saved         store.AnnotationDistillation
	draft, notice *ui.Signal[string]
	editing, busy *ui.Signal[bool]
}

func (v *View) openDistillation(id string) {
	title := strings.Join(strings.Fields(v.findMark(id).anchor.Exact), " ")
	v.openAnnotationWindow(annotationWindowKey{id, "annotation-sedimentation"}, v.words.T("sedimentation.windowTitle", "title", cmp.Or(title, v.opts.Article.Title)), func() { v.distillation(id) })
}

func (v *View) distillation(id string) {
	t, w := v.theme, v.words
	m := ui.Untrack(func() mark { return v.findMark(id) })
	d := &distillationView{View: v, id: id, notice: ui.NewSignal(""), busy: ui.NewSignal(false)}
	if record := m.record.Distillation; record != nil {
		d.saved = *record
	}
	content := d.saved.Content
	local, err := v.opts.LoadDraft(id)
	if err != nil {
		ui.Text(w.T("sedimentation.loadFailed")).Style(s.Padding(28), s.TextColor(t.Danger.Color))
		return
	}
	if local != nil {
		content = *local
	}
	d.draft = ui.NewSignal(content)
	d.editing = ui.NewSignal(strings.TrimSpace(content) == "")
	d.initReviews()
	ui.Watch(d.draft.Get, func(value, _ string) {
		if err := v.opts.SaveDraft(id, &value); err != nil {
			d.notice.Set(w.T("common.saveFailed"))
		}
	})
	ui.Row().Style(s.Padding(20, 28, 16, 28), s.Align(s.Start), s.Gap(9), s.MinHeight(76)).Children(func() {
		ui.Text("“").Style(s.Font(t.Serif), s.FontSize(34), s.LineHeight(1.04), s.Width(23), s.Height(36), s.FontWeight(s.Bold), s.TextColor(t.Primary.Color))
		ui.ScrollView().Style(s.Grow(1), s.MinWidth(0), s.MaxHeight(100)).Children(func() {
			ui.Text(m.anchor.Exact).Selectable().Style(s.Font(t.Serif), s.FontSize(20), s.FontWeight(s.Semibold), s.LineHeight(1.8))
		})
	})
	size := ui.Current().Size()
	ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch), s.Padding(0, 8, 8, 28), s.Gap(18)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.PaddingBottom(12), s.Gap(14)).Children(func() {
			d.tools()
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Radius(12), s.BorderWidth(1), s.BorderColor(t.Edge.Color)).Draw(func(p *ui.Painter, b ui.Rect) {
				p.FillGradient(b, ui.LinearGradient{From: t.SurfaceTop.Color, To: t.Panel.Color, Angle: 180}, 12)
			}).Children(d.editor)
		})
		ui.Column().Style(s.Width(func() float32 { return max(340, (size.Get().Width-16)*.45) }), s.MinHeight(0), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(t.Faint.Color), s.Radius(12)).Draw(func(p *ui.Painter, b ui.Rect) {
			p.FillGradient(b, ui.LinearGradient{From: t.SurfaceTop.Color, To: t.SurfaceBottom.Color, Angle: 180}, 12)
		}).Children(d.reviewPanel)
	})
	ui.Show(func() bool { return d.notice.Get() != "" }, func() {
		ui.Row().Style(v.panelStyle(), s.Position(s.Absolute), s.AlignSelf(s.Center), s.Align(s.Center), s.Bottom(20), s.Padding(9, 14), s.Gap(8), s.MaxWidth(s.Percent(85))).Children(func() {
			ui.Text(d.notice.Get).Style(s.MinWidth(0))
			v.iconButton(v.resources.Icons.Close, w.T("common.close")).OnClick(func() { d.notice.Set("") })
		})
	})
}

func (d *distillationView) save(next store.AnnotationDistillation) bool {
	var expected *string
	if d.saved.UpdatedAt != "" {
		expected = &d.saved.UpdatedAt
	}
	next.UpdatedAt = store.NowISO()
	out, err := d.opts.Invoke(context.Background(), "article:save-annotation-distillation", map[string]any{
		"articleId": d.opts.Article.ID, "annotationId": d.id, "distillation": next, "expectedDistillationUpdatedAt": expected,
	})
	if err != nil && strings.Contains(err.Error(), "ANNOTATION_DISTILLATION_CONFLICT") {
		d.notice.Set(d.words.T("sedimentation.saveConflict"))
		d.reloadMarks()
		return false
	}
	if err != nil || out == nil {
		d.notice.Set(d.words.T("common.saveFailed"))
		return false
	}
	d.saved = next
	return d.reloadMarks()
}

func (d *distillationView) publish() { d.commit(true) }

func (d *distillationView) commit(publish bool) {
	content := strings.TrimSpace(d.draft.Peek())
	if d.unavailable() || publish && content == "" {
		return
	}
	next := d.saved
	if publish {
		next.Status, next.Content = "published", content
		if next.PublishedAt == "" {
			next.PublishedAt = store.NowISO()
		}
	} else {
		next.Status, next.Content = "unpublished", cmp.Or(next.Content, content)
	}
	if !d.save(next) {
		return
	}
	if publish && d.opts.SaveDraft(d.id, nil) != nil {
		d.notice.Set(d.words.T("common.saveFailed"))
		return
	}
	w := &d.windows
	w.reader.Post(func() {
		for key, win := range w.open {
			if key.id == d.id {
				win.Close()
			} else if key.route == "annotation-discussion" {
				w.dock(key.id)
			} else {
				win.Minimize()
			}
		}
		w.main.Show()
		w.main.Focus()
	})
}

func (d *distillationView) markdownDraft() string {
	sections := []string{d.markdownHeader()}
	if quote := d.findMark(d.id).anchor.Exact; strings.TrimSpace(quote) != "" {
		sections = append(sections, MarkdownQuote(quote))
	}
	if draft := d.draft.Peek(); strings.TrimSpace(draft) != "" {
		sections = append(sections, draft)
	}
	return strings.Join(sections, "\n\n") + "\n"
}

func (d *distillationView) blank() bool { return strings.TrimSpace(d.draft.Get()) == "" }

func (d *distillationView) tools() {
	t, w, icons := d.theme, d.words, d.resources.Symbols
	status, action := "draft", "publish"
	published := d.saved.Status == "published"
	if published {
		status, action = "published", "updatePublish"
	}
	button := s.Of(s.Width(29), s.Height(29), s.Radius(16), s.Background(t.Panel.Color), s.BorderWidth(1), s.BorderColor(t.Edge.Color))
	size := ui.Current().Size()
	ui.Row().Style(s.Height(44), s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
		ui.Text(w.T("sedimentation.draftTitle")).Style(s.MinWidth(0), s.Font(t.Serif), s.FontWeight(s.Semibold), s.FontSize(15), s.MaxLines(1))
		statusLabel := ui.Text(w.T("sedimentation.status."+status)).Style(s.Padding(2, 5), s.BorderWidth(1), s.BorderColor(t.Edge.Color), s.Radius(6), s.FontSize(11), s.NoShrink(true))
		if published {
			statusLabel.Style(s.Background(t.Primary.Color), s.TextColor(t.Panel.Color), s.BorderColor(t.Primary.Color))
		}
		ui.Spacer()
		ui.Dynamic(func() {
			icon, label := "edit", "editDraft"
			if d.editing.Get() {
				icon, label = "tick", "finishEditing"
			}
			d.iconButton(icons[icon], w.T("sedimentation."+label)).Style(button).Disabled(func() bool { return d.blank() || d.preview.Get() != nil }).OnClick(func() { d.editing.Set(!d.editing.Peek()) })
		})
		d.organizeButton(button)
		open := ui.NewSignal(false)
		more := d.iconButton(icons["more"], w.T("markdownExport.menuAria")).Style(button).Disabled(func() bool { return !published && d.blank() }).OnClick(func() { open.Set(!open.Peek()) })
		ui.Popover(more, open, func(panel ui.Element) {
			panel.Style(d.panelStyle(), s.Font(t.UI), s.FontSize(13), s.Align(s.Stretch), s.Radius(10))
			d.menuItem(d.resources.Icons.Copy, w.T("markdownExport.copyAction"), func() {
				open.Set(false)
				ui.Current().Clipboard().SetText(d.markdownDraft())
				d.sound("action.copy_success")
				d.notice.Set(w.T("markdownExport.copied"))
			}).Disabled(d.blank)
			d.menuItem(icons["export"], w.T("markdownExport.saveAction"), func() {
				open.Set(false)
				saved, err := SaveMarkdown(d.opts.Invoke, cmp.Or(d.opts.Article.Title, w.T("discussion.untitledArticle"))+"-"+w.T("markdownExport.distillation"), d.markdownDraft())
				if err != nil {
					d.notice.Set(w.T("markdownExport.saveFailed"))
				} else if saved {
					d.sound("sync.complete")
					d.notice.Set(w.T("markdownExport.saved"))
				}
			}).Disabled(d.blank)
			if published {
				d.menuItem(icons["hideTranslation"], w.T("sedimentation.unpublish"), func() { open.Set(false); d.commit(false) }).Tooltip(w.T("sedimentation.unpublishTooltip")).Disabled(d.unavailable)
			}
		}, ui.Placement{Align: s.End, Offset: 6})
		ui.Dynamic(func() {
			label := w.T("sedimentation." + action)
			var b ui.Element
			if size.Get().Width < 840 {
				b = d.iconButton(icons["upload"], label).Style(s.Width(32), s.Height(32)).OnClick(d.publish)
			} else {
				b = d.menuItem(icons["upload"], label, d.publish).Style(s.Padding(0, 8), s.FontSize(12), s.Gap(3))
			}
			b.Style(s.Radius(17), s.NoShrink(true), s.Background(t.Contrast.Color), s.TextColor(t.OnContrast.Color)).Disabled(func() bool { return d.unavailable() || d.blank() })
		})
	})
}

func (d *distillationView) editor() {
	t, w := d.theme, d.words
	ui.Dynamic(func() {
		if preview := d.preview.Get(); preview != nil {
			d.showPreview(preview)
			return
		}
		if !d.editing.Get() {
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(24), s.Gap(12), s.Font(t.Serif)).Children(func() { d.markdownText(strings.TrimSpace(d.draft.Get()), 16) })
			return
		}
		field := ui.TextAreaBase(d.draft).Placeholder(w.T("sedimentation.draftPlaceholder")).OnSubmit(d.publish)
		field.Label(w.T("sedimentation.draftLabel")).Style(s.Grow(1), s.MinHeight(0), s.Padding(24), s.FontSize(14), s.LineHeight(1.75), s.CaretColor(t.Ink.Color), s.TextColor(t.Ink.Color))
		field.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods != 0 || field.Composing() || d.opts.Settings.MessageSendShortcut != "enter" {
				return false
			}
			d.publish()
			return true
		})
		d.field = field
		ui.OnCleanup(func() { d.field = nil })
		field.Focus()
	})
}
