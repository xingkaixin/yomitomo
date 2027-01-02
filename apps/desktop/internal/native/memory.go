package native

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/memory"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (a *App) memory() {
	t := a.theme
	ui.Row().Style(s.Align(s.Center), s.Gap(16), s.Padding(28, 34, 20, 34), s.NoShrink(true)).Children(func() {
		a.title(a.t("readingMemory.title"))
		ui.Spacer()
		a.tabs([]string{"distillations", "library", "review"}, a.memoryTab.Get, func(k string) string { return a.t("readingMemory.tabs." + k) }, func(k string) {
			prev := a.memoryTab.Peek()
			a.memoryTab.Set(k)
			if k != prev && k != "distillations" {
				a.recordMemoryUsage("feature_opened")
			}
		})
	})
	ui.Dynamic(func() {
		tab := a.memoryTab.Get()
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(6, 34, 44, 34), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(720), s.NoShrink(true), s.Gap(16), s.TextColor(t.Ink.Color)).Children(func() {
				switch tab {
				case "distillations":
					a.distillations()
				case "library":
					a.askLibrary()
				case "review":
					a.reconsider()
				}
			})
		})
	})
}

func (a *App) pageButtons(page, count, size int, change func(int)) {
	if count <= size || size < 1 {
		return
	}
	total := (count + size - 1) / size
	ui.Row().Style(s.Gap(14), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
		a.iconButton("back", a.t("distillationLibrary.previousPage"), func() { change(page - 1) }).Disabled(page <= 1)
		a.hint(a.t("distillationLibrary.pageCount", "page", page, "total", total))
		a.iconButton("reply", a.t("distillationLibrary.nextPage"), func() { change(page + 1) }).Disabled(page >= total)
	})
}

func (a *App) memoryScope(scope *ui.Signal[*store.LibraryScope], compact bool) {
	w := func(key string, args ...any) string { return a.t("readingMemory.library."+key, args...) }
	picker := ui.NewSignal(false)
	cols := a.data.Peek().Collections
	choices := []string{"library", "sources"}
	for _, c := range cols {
		choices = append(choices, c.ID)
	}
	title := func(k string) string {
		if k == "library" {
			if compact {
				return a.t("distillationLibrary.allSources")
			}
			return w("scopeLibrary")
		}
		if k == "sources" {
			if n := len(scope.Get().Sources); n > 0 {
				return w("selectedSources", "count", n)
			}
			return w("chooseSources")
		}
		for _, c := range cols {
			if c.ID == k {
				return c.Name
			}
		}
		return ""
	}
	width := float32(282)
	if compact {
		width = 170
	}
	a.choice(w("scope"), width, choices, func() string {
		sc := scope.Get()
		if sc.Kind == "collection" {
			return sc.CollectionID
		}
		return sc.Kind
	}, title, func(k string) {
		switch k {
		case "library":
			scope.Set(&store.LibraryScope{Kind: k})
		case "sources":
			picker.Set(true)
		default:
			scope.Set(&store.LibraryScope{Kind: "collection", CollectionID: k})
		}
	})
	ui.Dialog(picker, func(panel ui.Element) {
		panel.Style(a.panel(), s.Width(650), s.MaxWidth(s.Percent(90)), s.MaxHeight(s.Percent(88)), s.Padding(22), s.Gap(12))
		a.title(w("sourcePicker.title"))
		a.hint(w("sourcePicker.description"))
		query := ui.NewSignal("")
		debouncedQuery := a.debouncedSignal(query, searchDebounceDelay)
		page := ui.NewSignal(1)
		selected := ui.NewSignalFunc(slices.Clone(scope.Peek().Sources), slices.Equal[[]store.ContentRef])
		a.input(query, w("sourcePicker.searchLabel"), w("sourcePicker.searchPlaceholder"), nil).Focus()
		ui.Watch(debouncedQuery.Get, func(q, prev string) {
			if q != prev && page.Peek() != 1 {
				page.Set(1)
			}
		})
		type sourcePickerReq struct {
			query string
			page  int
		}
		type sourcePickerState struct {
			result store.LibraryCatalogListResult
			loaded bool
			err    error
		}
		pickerState := ui.NewSignalFunc(sourcePickerState{}, nil)
		pickerReq := ui.NewMemo(func() sourcePickerReq {
			return sourcePickerReq{query: debouncedQuery.Get(), page: page.Get()}
		})
		pickerAsync := ui.NewAsync(pickerReq.Get, func(ctx context.Context, r sourcePickerReq) (*sourcePickerState, error) {
			out, err := a.opts.Invoke(ctx, "library-catalog:list", store.LibraryCatalogListInput{Query: r.query, Page: r.page, PageSize: 12, Scope: store.LibraryCatalogScope{Kind: "picker"}})
			items, _ := out.(store.LibraryCatalogListResult)
			return &sourcePickerState{result: items, loaded: true, err: err}, nil
		})
		ui.Watch(pickerAsync.Get, func(next, _ *sourcePickerState) {
			if next != nil {
				pickerState.Set(*next)
			}
		})
		ui.Dynamic(func() {
			st := pickerState.Get()
			if !st.loaded {
				a.hint(a.t("library.catalog.loading"))
				return
			}
			items := st.result
			if st.err != nil || len(items.Entities) == 0 {
				a.hint(w("sourcePicker.noResults"))
				return
			}
			ui.ScrollView().Style(s.MaxHeight(350), s.MinHeight(0)).Children(func() {
				for _, item := range items.Entities {
					id := ref(item)
					on := func() bool { return slices.Contains(selected.Get(), id) }
					ui.Button("").Label(item.Title()).Style(a.tab(on), s.Height(38), s.NoShrink(true), s.Justify(s.SpaceBetween)).Disabled(func() bool { return !on() && len(selected.Get()) >= 500 }).OnClick(func() {
						next := slices.Clone(selected.Peek())
						if i := slices.Index(next, id); i >= 0 {
							next = slices.Delete(next, i, i+1)
						} else {
							next = append(next, id)
						}
						selected.Set(next)
					}).Children(func() {
						ui.Text(item.Title()).Style(s.MaxLines(1))
						ui.Show(on, func() { a.icon("tick", 16) })
					})
				}
			})
			a.pageButtons(items.Page, items.TotalCount, items.PageSize, func(i int) { page.Set(i) })
		})
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Text(func() string { return w("sourcePicker.selectedCount", "count", len(selected.Get())) })
			ui.Spacer()
			ui.Button(a.t("common.cancel")).Style(a.flat()).OnClick(func() { picker.Set(false) })
			ui.Button(w("sourcePicker.confirm")).Style(a.primary()).Disabled(func() bool { return len(selected.Get()) == 0 }).OnClick(func() { picker.Set(false); scope.Set(&store.LibraryScope{Kind: "sources", Sources: selected.Peek()}) })
		})
	})
}

func (a *App) distillations() {
	t := a.theme
	w := func(k string, args ...any) string { return a.t("distillationLibrary."+k, args...) }
	a.hint(w("description"))
	query, page := ui.NewSignal(""), ui.NewSignal(1)
	debouncedQuery := a.debouncedSignal(query, searchDebounceDelay)
	scope := ui.NewSignal(&store.LibraryScope{Kind: "library"})
	ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
		a.input(query, w("searchLabel"), w("searchPlaceholder"), nil).Style(s.Grow(1), s.MinWidth(0))
		ui.Show(func() bool { return query.Get() != "" }, func() { a.iconButton("close", w("clearSearch"), func() { query.Set("") }) })
		a.memoryScope(scope, true)
	})
	type request struct {
		q     string
		scope *store.LibraryScope
		page  int
	}
	ui.Watch(debouncedQuery.Get, func(next, prev string) {
		if next != prev && page.Peek() != 1 {
			page.Set(1)
		}
	})
	ui.Watch(scope.Get, func(_, _ *store.LibraryScope) { page.Set(1) })
	results := ui.NewAsync(func() request { return request{debouncedQuery.Get(), scope.Get(), page.Get()} }, func(ctx context.Context, r request) (store.DistillationLibraryListResult, error) {
		out, err := a.opts.Invoke(ctx, "distillation-library:list", store.DistillationLibraryInput{Query: r.q, Page: r.page, PageSize: 12, Scope: *r.scope})
		items, _ := out.(store.DistillationLibraryListResult)
		return items, err
	})
	ui.Errored(func(_ error, retry func()) { ui.Button(w("retry")).Style(a.raised()).OnClick(retry) }, func() {
		ui.Dynamic(func() {
			items := results.Get()
			if len(items.Items) == 0 {
				title, detail := "emptyTitle", "emptyDescription"
				if strings.TrimSpace(query.Get()) != "" {
					title, detail = "noResultsTitle", "noResultsDescription"
				} else if scope.Get().Kind != "library" {
					title = "emptyScope"
				}
				ui.Column().Style(s.Height(276), s.Gap(14), s.Align(s.Center), s.Justify(s.Center), s.Background(t.Well.Color), s.Radius(12)).Children(func() {
					a.icon("edit", 22)
					ui.Text(w(title)).Style(s.Font(t.Serif), s.FontSize(17), s.FontWeight(s.Semibold))
					a.hint(w(detail))
				})
				return
			}
			a.hint(w("resultCount", "count", items.TotalCount))
			for _, item := range items.Items {
				a.group("", func() {
					ui.Text(item.ArticleTitle).Style(s.Font(t.Serif), s.FontWeight(s.Semibold), s.FontSize(17), s.MarginY(8))
					a.hint(item.AnchorText)
					ui.Text(item.Content).Style(s.LineHeight(1.65), s.MarginY(10))
					a.menuItem("reply", w("openOriginal"), func() { a.open(item.ArticleID, item.AnnotationID) })
				})
			}
			a.pageButtons(items.Page, items.TotalCount, items.PageSize, func(n int) { page.Set(n) })
		})
	})
}

func (a *App) askLibrary() {
	w := func(k string, args ...any) string { return a.t("readingMemory.library."+k, args...) }
	a.hint(w("description"))
	a.hint(w("scopeHint"))
	scope := ui.NewSignal(&store.LibraryScope{Kind: "library"})
	question := ui.NewSignal("")
	ui.Column().Style(s.Gap(8)).Children(func() {
		ui.Text(w("scope")).Style(s.FontWeight(s.Semibold))
		ui.Row().Children(func() { a.memoryScope(scope, false) })
	})
	type libraryContextState struct {
		scope *store.LibraryScope
		info  map[string]any
		err   error
	}
	contextAsync := ui.NewAsync(scope.Get, func(ctx context.Context, sc *store.LibraryScope) (*libraryContextState, error) {
		result, err := a.opts.Invoke(ctx, "reading-memory:library:context", map[string]any{"scope": sc})
		info, _ := result.(map[string]any)
		return &libraryContextState{scope: sc, info: info, err: err}, nil
	})
	ui.Dynamic(func() {
		st := contextAsync.Get()
		if st == nil {
			return
		}
		if st.err != nil {
			a.hint(w("contextFailed"))
			return
		}
		sc, info := st.scope, st.info
		a.group("", func() {
			ui.Text(w("context")).Style(s.FontWeight(s.Semibold), s.MarginY(8))
			a.hint(w("counts", "sources", info["sourceCount"], "judgments", info["judgmentCount"]))
			if provider, _ := info["provider"].(map[string]any); provider == nil {
				a.settingRow("", a.t("readingMemory.noProvider"), "", func() {
					ui.Button(a.t("readingMemory.onboarding.configureProvider")).Style(a.raised(), s.Height(30), s.FontSize(12)).OnClick(func() { a.Command("open-model-settings") })
				})
			} else {
				a.hint(a.t("readingMemory.privacy.recipient", "provider", provider["name"], "model", provider["modelName"]))
			}
			sources, _ := info["sourceCount"].(int64)
			judgments, _ := info["judgmentCount"].(int64)
			if sources == 0 {
				a.hint(w("emptyScope"))
			} else if sources < 2 || judgments < 5 {
				a.hint(w("sparse"))
			}
			semantic, _ := info["semantic"].(map[string]any)
			if semantic["state"] != "available" {
				a.settingRow("", w("keywordHint"), "", func() {
					ui.Button(a.t("readingMemory.onboarding.downloadLocalModel")).Style(a.raised(), s.Height(30), s.FontSize(12)).OnClick(func() { a.Command("open-model-settings") })
				})
			}
		})
		ui.Text(w("question")).Style(s.FontWeight(s.Semibold))
		field := ui.TextAreaBase(question).Placeholder(w("placeholder")).Lines(4, 8)
		field.Label(w("question")).Style(a.field(), s.LineHeight(1.5), s.FontSize(15), s.MinHeight(106))
		a.evidenceSearch("", info, question, sc)
	})
}

func (a *App) evidenceSearch(reviewID string, info map[string]any, question *ui.Signal[string], scope *store.LibraryScope) {
	review := reviewID != ""
	w := func(k string, args ...any) string { return a.t("readingMemory."+k, args...) }
	label, search, remote, cancelChannel := "library.ask", "library:search", "library:answer", "library:cancel"
	confirm, empty := "library.confirmPrivacy", "library.emptyEvidence"
	if review {
		label, search, remote, cancelChannel = "review.evidence.compare", "review:search-evidence", "review:compare-evidence", "review:cancel"
		confirm, empty = "review.evidence.confirmPrivacy", "review.evidence.empty"
	}
	result := ui.NewSignalFunc[map[string]any](nil, nil)
	pending, privacy, submitted := ui.NewSignal(false), ui.NewSignal(false), ui.NewSignal("")
	window := ui.Current()
	var request map[string]any
	var cancel context.CancelFunc
	clear := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if request != nil {
			_, _ = a.invoke("reading-memory:"+cancelChannel, request)
			request = nil
		}
	}
	ui.OnCleanup(clear)
	run := func(action string, done func(map[string]any)) {
		ctx, stop := context.WithCancel(context.Background())
		cancel = stop
		args := request
		pending.Set(true)
		go func() {
			out, err := a.opts.Invoke(ctx, "reading-memory:"+action, args)
			window.Post(func() {
				if ctx.Err() != nil {
					return
				}
				stop()
				pending.Set(false)
				if err != nil {
					a.notify(noticeError, w("generationFailed"))
					return
				}
				data, _ := out.(map[string]any)
				done(data)
			})
		}()
	}
	answer := func() {
		if pending.Peek() {
			return
		}
		run(remote, func(data map[string]any) {
			result.Set(data)
			if judge, ok := data["judgment"].(memory.JudgmentResult); ok && judge.State == "local" && judge.Reason == "failed" {
				a.recordMemoryUsage("fallback_call_failure")
			}
			a.sound("assistant.reply_ready")
		})
	}
	compare := func() {
		if pending.Peek() {
			return
		}
		clear()
		result.Set(nil)
		request = map[string]any{"expectedRouteRevision": info["routeRevision"], "requestId": store.RandomID("library")}
		if review {
			request["requestId"], request["comparisonId"] = reviewID, store.RandomID("comparison")
		} else {
			submitted.Set(strings.TrimSpace(question.Peek()))
			request["question"], request["scope"] = submitted.Peek(), scope
		}
		run(search, func(data map[string]any) {
			result.Set(data)
			a.recordMemoryQuery(data)
			evidence, _ := data["evidence"].([]memory.Evidence)
			if len(evidence) == 0 || data["provider"] == nil || data["providerChanged"] == true {
				return
			}
			if data["remoteConsentRequired"] == true {
				privacy.Set(true)
			} else {
				answer()
			}
		})
	}
	ui.Row().Style(s.Justify(s.End)).Children(func() {
		ui.Dynamic(func() {
			if pending.Get() {
				ui.Button(a.t("common.cancel")).Style(a.flat()).OnClick(func() { clear(); pending.Set(false); result.Set(nil) })
				return
			}
			ui.Button(w(label)).Style(a.primary(), s.Radius(20)).Disabled(func() bool { return !review && strings.TrimSpace(question.Get()) == "" }).OnClick(compare)
		})
	})
	ui.Dialog(privacy, func(panel ui.Element) {
		panel.Style(a.panel(), s.Width(540), s.MaxWidth(s.Percent(94)), s.Padding(22), s.Gap(12))
		a.title(w("privacy.title"))
		provider, _ := result.Peek()["provider"].(map[string]any)
		ui.Text(w("privacy.recipient", "provider", provider["name"], "model", provider["modelName"])).Style(s.FontWeight(s.Semibold))
		for _, key := range []string{"content", "excluded", "control"} {
			a.hint(w("privacy." + key))
		}
		ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
			ui.Button(w("privacy.stayLocal")).Style(a.flat()).OnClick(func() { privacy.Set(false) })
			ui.Button(w(confirm)).Style(a.primary()).OnClick(func() {
				privacy.Set(false)
				if _, err := a.invoke("reading-memory:confirm-privacy"); err != nil {
					a.notify(noticeError, a.t("common.saveFailed"))
					return
				}
				answer()
			})
		})
	})
	ui.Dynamic(func() {
		data := result.Get()
		if data == nil {
			return
		}
		if !review {
			a.hint(w("library.submittedQuestion") + " · " + submitted.Get())
		}
		items, _ := data["evidence"].([]memory.Evidence)
		if data["providerChanged"] == true {
			a.hint(w("providerChanged"))
		}
		if len(items) == 0 {
			a.hint(w(empty))
			return
		}
		judge, answered := data["judgment"].(memory.JudgmentResult)
		if answered {
			if judge.State == "generated" {
				a.memoryAnswer(judge, items)
			} else if judge.Reason == "input_too_large" {
				a.hint(w("inputTooLarge"))
			} else {
				a.hint(w("generationFailed"))
			}
			if judge.SentEvidenceCount > 0 {
				a.hint(w("sentEvidence", "count", judge.SentEvidenceCount))
			}
		} else if provider, _ := data["provider"].(map[string]any); provider != nil && !pending.Get() && data["providerChanged"] != true {
			ui.Button(w("library.answerWith", "provider", provider["name"], "model", provider["modelName"])).Style(a.raised()).OnClick(func() {
				if data["remoteConsentRequired"] == true {
					privacy.Set(true)
				} else {
					answer()
				}
			})
		}
		a.hint(w("library.evidenceCount", "count", len(items)))
		for i, item := range items {
			a.group("", func() {
				ui.Text(item.Content).Style(s.LineHeight(1.6), s.MarginY(7))
				a.menuItem("reply", strconv.Itoa(i+1)+" · "+item.Source.Title, func() {
					a.recordMemoryUsage("source_jump")
					a.open(item.Source.Ref.ID, item.Location.AnnotationID)
				})
			})
		}
	})
}

func (a *App) memoryAnswer(j memory.JudgmentResult, items []memory.Evidence) {
	output, _ := j.Output.(map[string]any)
	citations := map[string]int{}
	for n, item := range items {
		citations[item.ID] = n + 1
	}
	var markdown strings.Builder
	claim := func(text string, ids []string) {
		ui.Text(text).Style(s.LineHeight(1.6))
		markdown.WriteString(text)
		for _, id := range ids {
			n := citations[id]
			if n == 0 {
				continue
			}
			item := items[n-1]
			name := a.t("readingMemory.library.answer.citation", "number", n, "title", item.Source.Title)
			a.menuItem("quote", name, func() { a.open(item.Source.Ref.ID, item.Location.AnnotationID) })
			fmt.Fprintf(&markdown, " [%d]", n)
		}
		markdown.WriteString("\n\n")
	}
	if relations, ok := output["relations"].([]memory.EvidenceRelation); ok {
		for _, r := range relations {
			claim(r.Explanation, []string{r.EvidenceID})
		}
		return
	}
	for _, key := range []string{"judgments", "supporting", "opposingOrLimiting", "gaps"} {
		title := a.t("readingMemory.library.answer." + key)
		ui.Text(title).Style(s.FontWeight(s.Semibold))
		fmt.Fprintf(&markdown, "## %s\n\n", title)
		claims, _ := output[key].([]memory.JudgmentClaim)
		if len(claims) == 0 {
			a.hint(a.t("readingMemory.library.answer.emptySection"))
		}
		for _, c := range claims {
			claim(c.Text, c.EvidenceIDs)
		}
	}
	for i, item := range items {
		fmt.Fprintf(&markdown, "[%d] %s — %s\n", i+1, item.Source.Title, item.Content)
	}
	a.menuItem("copy", a.t("readingMemory.library.answer.copyMarkdown"), func() {
		a.ctx.WriteClipboard(markdown.String())
		a.sound("action.copy_success")
		a.notify(noticeSuccess, a.t("readingMemory.library.answer.copiedMarkdown"))
	})
}

func (a *App) recordMemoryUsage(key string) {
	_, _ = a.invoke("reading-memory:record-usage", key)
}

func (a *App) recordMemoryQuery(res map[string]any) {
	if res == nil {
		return
	}
	a.recordMemoryUsage("query_completed")
	if mode, _ := res["mode"].(string); mode == "keyword" {
		a.recordMemoryUsage("fallback_keyword")
	}
	if isPartialMemoryIndex(res) {
		a.recordMemoryUsage("fallback_partial_index")
	}
	if res["provider"] == nil {
		a.recordMemoryUsage("fallback_no_provider")
	}
}

func isPartialMemoryIndex(res map[string]any) bool {
	if proj, ok := res["projection"].(map[string]any); ok {
		if cov, ok := proj["coverage"].(map[string]any); ok {
			if memoryInt64(cov["projectedAssetCount"]) < memoryInt64(cov["eligibleAssetCount"]) {
				return true
			}
		}
	}
	if sem, ok := res["semantic"].(map[string]any); ok {
		if qVer, ok := sem["queryModelVersion"].(*string); ok && qVer != nil && *qVer != "" {
			if cov, ok := sem["coverage"].(map[string]any); ok {
				if memoryInt64(cov["indexedEntryCount"]) < memoryInt64(cov["eligibleEntryCount"]) {
					return true
				}
			}
		}
	}
	return false
}

func memoryInt64(v any) int64 {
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
