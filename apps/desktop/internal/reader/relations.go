package reader

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/memory"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (v *View) relations(quote string, panel ui.Element) {
	t, w := v.theme, v.words
	if v.opts.Invoke != nil {
		_, _ = v.opts.Invoke(context.Background(), "reading-memory:record-usage", "feature_opened")
	}
	panel.Style(v.dialogStyle(), s.Width(600))
	ui.Row().Style(s.Align(s.Center)).Children(func() {
		ui.Text(w.T("readingMemory.relations.title")).Style(s.FontSize(17), s.FontWeight(s.Semibold))
		ui.Spacer()
		v.iconButton(v.resources.Icons.Close, w.T("discussion.close")).OnClick(func() { v.related.Set("") })
	})
	ui.Text(quote).Style(s.Font(t.Serif), s.LineHeight(1.6), s.MaxLines(4), s.TextColor(t.Muted.Color))
	draft, query := ui.NewSignal(""), ui.NewSignal("")
	results := ui.NewAsync(query.Get, func(ctx context.Context, q string) ([]memory.Evidence, error) {
		id := store.RandomID("relations")
		out, err := v.opts.Invoke(ctx, "reading-memory:relations:search", map[string]any{
			"requestId": id, "articleId": v.opts.Article.ID, "question": q, "context": map[string]string{"quote": quote},
		})
		if err != nil {
			return nil, err
		}
		_, _ = v.opts.Invoke(context.Background(), "reading-memory:relations:cancel", map[string]string{"requestId": id})
		res, _ := out.(map[string]any)
		v.recordRelationsQuery(res)
		hits, _ := res["evidence"].([]memory.Evidence)
		return hits, nil
	})
	search := func() {
		q := strings.TrimSpace(draft.Peek())
		if q == query.Peek() {
			ui.Refresh(results)
		} else {
			query.Set(q)
		}
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.TextInputBase(draft).OnSubmit(search).Label(w.T("readerUi.findRelated")).Style(s.Grow(1), s.MinWidth(0), s.Padding(9, 12), s.Background(t.Paper.Color), s.Radius(9), s.BorderWidth(1), s.BorderColor(t.Edge.Color), s.CaretColor(t.Ink.Color))
		ui.Button(w.T("readingMemory.relations.search")).Style(v.primary()).OnClick(search)
	})
	ui.Errored(func(_ error, _ func()) {
		ui.Text(w.T("readingMemory.relations.searchFailed")).Style(s.TextColor(t.Primary.Color))
	}, func() {
		ui.Loading(func() { ui.Text(w.T("readingMemory.relations.searching")) }, func() {
			ui.Dynamic(func() {
				hits := results.Get()
				if len(hits) == 0 {
					ui.Text(w.T("readingMemory.relations.empty")).Style(s.TextColor(t.Muted.Color), s.LineHeight(1.6))
					return
				}
				ui.ScrollView().Style(s.MaxHeight(340), s.Gap(10)).Children(func() {
					for _, hit := range hits {
						row := ui.Column().Style(s.Background(t.Paper.Color), s.Radius(10), s.Padding(12), s.Gap(6))
						if v.opts.OpenEvidence != nil {
							row.Role(ui.RoleButton).Label(hit.Source.Title).Style(s.Cursor(s.CursorPointer), s.Hover(s.Background(t.Ink.Alpha(.06)))).OnClick(func() {
								if v.opts.Invoke != nil {
									_, _ = v.opts.Invoke(context.Background(), "reading-memory:record-usage", "source_jump")
								}
								v.related.Set("")
								v.opts.OpenEvidence(hit.Source.Ref.ID, hit.Location.AnnotationID)
							})
						}
						row.Children(func() {
							ui.Text(hit.Source.Title).Style(s.FontWeight(s.Semibold), s.MaxLines(1))
							ui.Text(hit.Content).Style(s.LineHeight(1.6), s.MaxLines(5))
						})
					}
				})
			})
		})
	})
}

func (v *View) recordRelationsQuery(res map[string]any) {
	if v.opts.Invoke == nil || res == nil {
		return
	}
	record := func(key string) {
		_, _ = v.opts.Invoke(context.Background(), "reading-memory:record-usage", key)
	}
	record("query_completed")
	if mode, _ := res["mode"].(string); mode == "keyword" {
		record("fallback_keyword")
	}
	if isPartialReadingMemoryIndex(res) {
		record("fallback_partial_index")
	}
	if res["provider"] == nil {
		record("fallback_no_provider")
	}
}

func isPartialReadingMemoryIndex(res map[string]any) bool {
	if proj, ok := res["projection"].(map[string]any); ok {
		if cov, ok := proj["coverage"].(map[string]any); ok {
			if asInt64(cov["projectedAssetCount"]) < asInt64(cov["eligibleAssetCount"]) {
				return true
			}
		}
	}
	if sem, ok := res["semantic"].(map[string]any); ok {
		if qVer, ok := sem["queryModelVersion"].(*string); ok && qVer != nil && *qVer != "" {
			if cov, ok := sem["coverage"].(map[string]any); ok {
				if asInt64(cov["indexedEntryCount"]) < asInt64(cov["eligibleEntryCount"]) {
					return true
				}
			}
		}
	}
	return false
}

func asInt64(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case int:
		return int64(x)
	case float64:
		return int64(x)
	default:
		return 0
	}
}
