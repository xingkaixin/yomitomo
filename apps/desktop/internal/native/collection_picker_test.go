package native

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/reader"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func pickerTestResources() *reader.Resources {
	return &reader.Resources{
		Words: map[string]reader.Words{
			"zh": {
				"nav.library":                                "阅读库",
				"nav.readingMemory":                          "阅读记忆",
				"nav.agents":                                 "助手",
				"nav.stats":                                  "统计",
				"nav.settings":                               "设置",
				"nav.profile":                                "个人资料",
				"quickSearch.title":                          "快速搜索",
				"common.cancel":                              "取消",
				"library.title":                              "阅读库",
				"library.searchLabel":                        "搜索",
				"library.searchPlaceholder":                  "搜索阅读库",
				"library.clearSearch":                        "清除搜索",
				"library.typeFilter.label":                   "筛选内容类型",
				"library.typeFilter.all":                     "全部类型",
				"library.typeFilter.allShort":                "全部",
				"library.sources.web":                        "网页文章",
				"library.sources.webShort":                   "文章",
				"library.sources.ebook":                      "电子书",
				"library.sources.ebookShort":                 "电子书",
				"library.sources.pdf":                        "PDF",
				"library.sources.pdfShort":                   "PDF",
				"library.sources.text":                       "文本",
				"library.sources.textShort":                  "文本",
				"library.sources.weread":                     "微信读书",
				"library.sources.wereadShort":                "微信读书",
				"library.catalog.loading":                    "加载中…",
				"library.catalog.loadFailed":                 "加载失败",
				"library.catalog.loadFailedStale":            "刷新失败",
				"library.pagination.label":                   "分页",
				"library.pagination.previous":                "上一页",
				"library.pagination.next":                    "下一页",
				"library.collection.pickerTitle":             "从阅读库选择",
				"library.collection.pickerDescription":       "添加到「{{name}}」",
				"library.collection.pickerSearchPlaceholder": "搜索文章、电子书、PDF 或微信读书…",
				"library.collection.pickerSearchLabel":       "搜索可加入合集的内容",
				"library.collection.pickerNoItems":           "没有可加入的内容",
				"library.collection.pendingMembers":          "待加入 {{count}} 项",
				"library.collection.dropHintTitle":           "把内容放到这里",
				"library.collection.dropHint":                "点按左侧加号，或直接拖入这里。",
				"library.collection.dragItem":                "拖动「{{title}}」",
				"library.collection.addMembers":              "添加内容",
				"library.collection.removeMember":            "移出合集",
				"library.collection.addSelected":             "加入 {{count}} 项",
				"library.collection.membersAddedToast":       "已加入 {{count}} 项",
				"library.collection.saveFailed":              "保存失败",
			},
		},
	}
}

func waitPickerText(t *testing.T, w *ui.Tester, text string) ui.Rect {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		w.Frame()
		if r, ok := w.Find(text); ok {
			return r
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %q", text)
	return ui.Rect{}
}

func TestCollectionPickerMultiSelectDragAndConfirm(t *testing.T) {
	items := []store.LibraryCatalogEntity{
		{
			Kind: "item", Source: "article", SortTime: "2026-04-12T10:00:00Z",
			Article: &store.ArticleSummaryRecord{ID: "art-web", SourceType: "web", Title: "Designing Local First"},
		},
		{
			Kind: "item", Source: "article", SortTime: "2026-04-11T09:00:00Z",
			Article: &store.ArticleSummaryRecord{ID: "art-pdf", SourceType: "pdf", Title: "Systems Paper"},
		},
		{
			Kind: "item", Source: "article", SortTime: "2026-04-10T08:00:00Z",
			Article: &store.ArticleSummaryRecord{ID: "art-ebook", SourceType: "ebook", Title: "Classic Novel"},
		},
	}

	var mu sync.Mutex
	var savedCollection string
	var savedMembers []store.ContentRef
	var lastTypes []string

	settings := store.DefaultSettings()
	settings.UILanguage = "zh-CN"
	now := "2026-04-01T00:00:00Z"
	settings.OnboardingCompletedAt = &now

	col := store.Collection{ID: "col-1", Name: "设计随笔"}
	app := New(Options{
		ReadOnly:  true,
		Resources: pickerTestResources(),
		Store: store.DesktopStore{
			Settings:    settings,
			Collections: []store.Collection{col},
		},
		Invoke: func(_ context.Context, channel string, input ...any) (any, error) {
			switch channel {
			case "library-catalog:list":
				req, _ := input[0].(store.LibraryCatalogListInput)
				mu.Lock()
				if req.Scope.Kind == "picker" {
					lastTypes = slices.Clone(req.Types)
				}
				mu.Unlock()
				if req.Scope.Kind != "picker" {
					return store.LibraryCatalogListResult{Page: 1, PageSize: 12}, nil
				}
				var matched []store.LibraryCatalogEntity
				for _, e := range items {
					if len(req.Types) > 0 && !slices.Contains(req.Types, e.CatalogType()) {
						continue
					}
					if q := strings.ToLower(strings.TrimSpace(req.Query)); q != "" && !strings.Contains(strings.ToLower(e.Title()), q) {
						continue
					}
					matched = append(matched, e)
				}
				return store.LibraryCatalogListResult{
					Entities:   matched,
					Page:       max(1, req.Page),
					PageSize:   req.PageSize,
					TotalCount: len(matched),
				}, nil
			case "library-collection:add-members":
				payload := input[0].(map[string]any)
				mu.Lock()
				savedCollection = payload["collectionId"].(string)
				savedMembers = slices.Clone(payload["members"].([]store.ContentRef))
				mu.Unlock()
				return map[string]any{"type": "collection-members"}, nil
			case "store:get":
				return map[string]any{"store": store.DesktopStore{Settings: settings, Collections: []store.Collection{col}}}, nil
			case "weread:get-settings":
				return store.WeReadSettings{}, nil
			default:
				return map[string]any{}, nil
			}
		},
	})

	w := ui.NewTester(app.Show, 1180, 820)
	app.target = store.LibraryCatalogEntity{Kind: "col", Collection: &col}
	app.dialog.Set("add-members")

	waitPickerText(t, w, "添加到「设计随笔」")
	waitPickerText(t, w, "Designing Local First")
	waitPickerText(t, w, "待加入 0 项")

	// Clicking + selects the first item and hides it from the candidate list.
	w.Click("添加内容：Designing Local First")
	waitPickerText(t, w, "待加入 1 项")
	waitPickerText(t, w, "加入 1 项")
	if _, stillLeft := w.Find("添加内容：Designing Local First"); stillLeft {
		t.Fatal("selected item must leave the candidate list")
	}

	// Dragging the second item onto the right drop zone adds it to pending members.
	dragFrom := waitPickerText(t, w, "拖动「Systems Paper」").Center()
	dropTo := waitPickerText(t, w, "待加入 1 项").Center()
	w.Drag(dragFrom, ui.Point{X: dropTo.X, Y: dropTo.Y + 40})
	waitPickerText(t, w, "待加入 2 项")
	waitPickerText(t, w, "加入 2 项")

	// Removing the first selected item from the right pane returns it to the left list.
	w.Click("移出合集：Designing Local First")
	waitPickerText(t, w, "待加入 1 项")
	waitPickerText(t, w, "添加内容：Designing Local First")

	// Type filter narrows candidate requests to the chosen source type.
	w.Click("筛选内容类型")
	w.Frame()
	w.Click("电子书")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		w.Frame()
		mu.Lock()
		types := slices.Clone(lastTypes)
		mu.Unlock()
		if slices.Equal(types, []string{"ebook"}) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	gotTypes := slices.Clone(lastTypes)
	mu.Unlock()
	if !slices.Equal(gotTypes, []string{"ebook"}) {
		t.Fatalf("expected type filter request [ebook], got %v", gotTypes)
	}

	// Confirm submits only the remaining selected member and closes the dialog.
	w.Click("加入 1 项")
	w.Frame()

	mu.Lock()
	gotCol := savedCollection
	gotMembers := slices.Clone(savedMembers)
	mu.Unlock()

	if gotCol != "col-1" {
		t.Fatalf("expected collectionId col-1, got %q", gotCol)
	}
	want := []store.ContentRef{{Kind: "article", ID: "art-pdf"}}
	if !slices.Equal(gotMembers, want) {
		t.Fatalf("expected saved members %+v, got %+v", want, gotMembers)
	}
	if app.dialog.Peek() != "" {
		t.Fatalf("expected picker dialog to close after confirm, got %q", app.dialog.Peek())
	}
}
