package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/llm"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func TestReplyLinkResolutionAndSpoilerGuard(t *testing.T) {
	snap := &ArticleTextSnapshot{
		Text: "第一章引言内容，这是读者已经看到的段落。\n\n第二章秘密剧透，读者尚未阅读到这里。",
		Sections: []ArticleTextSection{
			{ID: "ch1", Title: "第一章", Start: 0, End: 20},
			{ID: "ch2", Title: "第二章", Start: 22, End: 42},
		},
	}
	art := &store.ArticleRecord{
		ID: "art_1",
		Annotations: []store.AnnotationRecord{
			{
				ID:     "annotation_abc",
				Anchor: json.RawMessage(`{"exact":"第一章引言内容","start":0,"end":7}`),
				Comments: []store.CommentRecord{
					{ID: "comment_xyz", Content: "读者的思考"},
				},
			},
		},
	}

	// Visible range restricts to chapter 1 (0..20)
	vis := []TextRange{{Start: 0, End: 20}}
	bi := BuildBlockIndex(snap, vis)
	if len(bi.Blocks) != 1 || bi.Blocks[0].ID != "b1" {
		t.Fatalf("expected only visible block b1, got %+v", bi.Blocks)
	}

	reply := "见 [引言段落](#b1)、b1 以及之前的讨论 comment_xyz，还有未读的 [剧透](#b2)。"
	resolved := ResolveReplyLinks(reply, art, bi, vis)
	if !strings.Contains(resolved, "[引言段落](#passage:0-20)") {
		t.Fatalf("expected resolved passage link for b1, got: %s", resolved)
	}
	if !strings.Contains(resolved, "#discussion:annotation_abc") {
		t.Fatalf("expected resolved discussion link for comment_xyz, got: %s", resolved)
	}
	if strings.Contains(resolved, "#b2") || strings.Contains(resolved, "passage:22") {
		t.Fatalf("invisible block b2 must not resolve to a link, got: %s", resolved)
	}
}

func TestAssistantMultiTurnToolCallingAndDistillationReview(t *testing.T) {
	// Mock OpenAI Chat SSE server that issues a tool call on turn 1 and final answer on turn 2.
	var mu sync.Mutex
	chatCalls := 0
	reviewCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct{ Content string } `json:"messages"`
			Tools    []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		isReview := false
		for _, tool := range body.Tools {
			if tool.Function.Name == "add_review_item" {
				isReview = true
			}
		}

		if (isReview && r.URL.Path != "/review/v1/chat/completions") || (!isReview && r.URL.Path != "/reading/v1/chat/completions") {
			t.Errorf("request went to wrong provider: review=%t path=%s", isReview, r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)

		if isReview {
			mu.Lock()
			reviewCalls++
			call := reviewCalls
			mu.Unlock()
			if call == 1 {
				var text strings.Builder
				for _, m := range body.Messages {
					text.WriteString(m.Content)
				}
				if !strings.Contains(text.String(), "只保留本地副本") || !strings.Contains(text.String(), "自然な日本語") {
					t.Error("review is missing the reader's thought or requested language")
				}
				writeSSE(w, `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_rev_1","function":{"name":"add_review_item","arguments":"{\"type\":\"overview\",\"stance\":\"solid\",\"content\":\"结构清楚，可结合 [b1] 补充证据。\"}"}}]}}]}`)
				writeSSE(w, `{"choices":[{"delta":{"tool_calls":[{"index":1,"id":"call_rev_2","function":{"name":"add_review_item","arguments":"{\"type\":\"proposal\",\"kind\":\"replace\",\"title\":\"收紧措辞\",\"targetText\":\"草稿原句\",\"replacementText\":\"更凝练的表述\"}"}}]}}]}`)
			} else {
				writeSSE(w, `{"choices":[{"delta":{"content":"审阅完成。"}}],"usage":{"prompt_tokens":100,"completion_tokens":40,"total_tokens":140}}`)
			}
			writeSSE(w, "[DONE]")
			if flusher != nil {
				flusher.Flush()
			}
			return
		}

		mu.Lock()
		chatCalls++
		call := chatCalls
		mu.Unlock()
		if call == 1 {
			writeSSE(w, `{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_read_1","function":{"name":"search_article","arguments":"{\"query\":\"核心观点\"}"}}]}}]}`)
		} else {
			writeSSE(w, `{"choices":[{"delta":{"content":"根据 [核心观点](#b1)，作者认为本地优先能保护隐私。"}}],"usage":{"prompt_tokens":80,"completion_tokens":30,"total_tokens":110}}`)
		}
		writeSSE(w, "[DONE]")
		if flusher != nil {
			flusher.Flush()
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmp, "test.sqlite"), tmp, false)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	prov := store.LlmProvider{
		ID: "prov_mock", Name: "Mock", Type: "openai-chat",
		BaseURL: srv.URL + "/old/v1", ModelName: "mock-model",
	}
	if err := st.SaveProvider(ctx, prov, ""); err != nil {
		t.Fatalf("save provider: %v", err)
	}
	for _, id := range []string{"reading", "review"} {
		route := prov
		route.ID = id
		route.BaseURL = srv.URL + "/" + id + "/v1"
		if err := st.SaveProvider(ctx, route, ""); err != nil {
			t.Fatal(err)
		}
	}
	ag := store.Agent{
		ID: "agent_1", Kind: "annotation", Enabled: true, ProviderID: prov.ID,
		Nickname: "小伴", Username: "companion",
	}
	revAg := store.Agent{
		ID: "agent_rev", Kind: "review", Enabled: true, ProviderID: prov.ID,
		Nickname: "审阅官", Username: "reviewer",
	}
	_ = st.SaveAgent(ctx, ag)
	_ = st.SaveAgent(ctx, revAg)
	_, _ = st.SaveSettings(ctx, map[string]any{
		"defaultProviderId":          prov.ID,
		"readingAssistantProviderId": "reading",
		"reviewAssistantProviderId":  "review",
	})

	art := store.ArticleRecord{
		ID: "web_test1", URL: "https://example.com/1", CanonicalURL: "https://example.com/1",
		SourceType: "web", Title: "本地优先架构", ContentHash: "h1",
		ContentHTML: "<p>这是核心观点：本地优先软件让数据归用户所有。</p>",
	}
	_, _ = st.UpsertArticle(ctx, art)
	_, _ = st.SaveAnnotation(ctx, art.ID, store.AnnotationRecord{
		ID:     "ann_1",
		Anchor: json.RawMessage(`{"exact":"本地优先软件","start":7,"end":13}`),
		Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"},
		Color:  "#f5c26b",
		Comments: []store.CommentRecord{
			{ID: "cmt_root", Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"}, Content: "@companion 怎么理解这里？"},
		},
	})

	doneCh := make(chan RunEvent, 4)
	rt := NewRuntime(
		st,
		llm.NewClient(),
		func(ctx context.Context, providerID string) (*store.LlmProvider, string, bool, error) {
			p, err := st.GetProvider(ctx, providerID)
			return p, "mock-key", false, err
		},
		func(ev RunEvent) {
			if ev.Status == "done" || ev.Status == "failed" {
				doneCh <- ev
			}
		},
		func(map[string]any) {},
	)
	_ = rt.TextStore().Save(art.ID, ArticleTextSnapshot{
		Text: "这是核心观点：本地优先软件让数据归用户所有。",
	})

	res, err := rt.Deliver(ctx, DeliveryRequest{
		ArticleID: art.ID,
		Channel:   Channel{Kind: "thread", AnnotationID: "ann_1", ThreadID: "cmt_root"},
		AgentID:   ag.ID,
		TriggerID: "trig_1",
	})
	if err != nil || res["runKey"] == nil {
		t.Fatalf("Deliver failed: res=%v err=%v", res, err)
	}

	select {
	case ev := <-doneCh:
		if ev.Status != "done" {
			t.Fatalf("expected done, got %+v", ev)
		}
		if len(ev.Steps) != 1 || ev.Steps[0].Label != "search_article" || ev.Steps[0].Status != "done" {
			t.Fatalf("expected search_article tool step, got %+v", ev.Steps)
		}
		if !strings.Contains(ev.Text, "#passage:0-22") {
			t.Fatalf("expected link-resolved passage in reply, got: %s", ev.Text)
		}
		if ev.CommentID == "" {
			t.Fatalf("expected persisted commentId")
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for assistant delivery")
	}

	// Verify distillation review emits structured start -> item -> done events.
	var revEvents []map[string]any
	revPayload, _ := json.Marshal(map[string]any{
		"uiLanguage":        "ja",
		"agentId":           revAg.ID,
		"distillationDraft": "草稿原句",
		"article":           map[string]any{"id": art.ID, "title": art.Title},
		"annotation": map[string]any{"id": "ann_1", "anchor": map[string]any{"exact": "本地优先软件"},
			"comments": []store.CommentRecord{{ID: "comment_1", Content: "只保留本地副本"}}},
	})
	rt.RunDistillationReview(ctx, revPayload, func(ev map[string]any) {
		revEvents = append(revEvents, ev)
	})
	var types []string
	for _, e := range revEvents {
		types = append(types, fmt.Sprint(e["type"]))
	}
	if strings.Join(types, ",") != "start,item,item,done" {
		t.Fatalf("expected start,item,item,done events, got %v", types)
	}
}

func writeSSE(w http.ResponseWriter, data string) {
	_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
}

func TestReplyLinksUseReaderOffsetsAfterEmojiAndWrappedLines(t *testing.T) {
	snap := &ArticleTextSnapshot{Text: "📚 开始。\nThe river\nwas quiet.\n  风停了。  "}
	bi := BuildBlockIndex(snap, nil)
	got := ResolveReplyLinks("[河流](#b2) [风](#b3)", nil, bi, nil)
	if got != "[河流](#passage:7-27) [风](#passage:30-34)" {
		t.Fatalf("links no longer point to the displayed text: %s", got)
	}
}

func TestEbookReadingToolsRespectProgressAndSelectedChapter(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmp, "book.sqlite"), tmp, false)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rt := NewRuntime(st, nil, nil, nil, nil)
	art := &store.ArticleRecord{ID: "book", SourceType: "ebook", Ebook: &store.EbookFull{Index: json.RawMessage(`{"textLength":15,"chapters":[{"id":"a","indexInBook":0,"textStart":0,"textEnd":9,"textLength":9},{"id":"b","indexInBook":1,"textStart":11,"textEnd":15,"textLength":4}]}`)},
		Annotations: []store.AnnotationRecord{{ID: "annotation_later", Anchor: json.RawMessage(`{"chapterId":"b","start":11,"end":15,"exact":"隐藏结局"}`), Comments: []store.CommentRecord{{ID: "comment_later", Content: "这就是结局。"}}}}}
	snap := &ArticleTextSnapshot{Text: "📖abcde末尾\n\n隐藏结局"}
	if blocks := BuildBlockIndex(snap, ComputeVisibleRanges(art, nil)).Blocks; len(blocks) != 0 {
		t.Errorf("no progress, but the agent can read %v", blocks)
	}
	art.ReadingProgress = json.RawMessage(`{"kind":"chapter","chapterIndex":0,"chapterProgress":0.55}`)
	if b := BuildBlockIndex(snap, ComputeVisibleRanges(art, nil)).Blocks; len(b) != 1 || b[0].Text != "📖abc" {
		t.Errorf("read beyond the current page: %v", b)
	}
	art.ReadingProgress = json.RawMessage(`{"kind":"chapter","chapterIndex":1,"chapterProgress":1}`)
	visible := ComputeVisibleRanges(art, json.RawMessage(`{"chapterId":"a","start":2,"end":3}`))
	bi := BuildBlockIndex(snap, visible)
	if len(bi.Blocks) != 1 || bi.Blocks[0].Text != "📖abcde末尾" {
		t.Errorf("wrong selection scope: %v", bi.Blocks)
	}
	for tool, args := range map[string]string{"search_reading_memory": `{"query":"结局"}`, "read_thread": `{"annotationId":"annotation_later"}`} {
		answer, _ := rt.executeReadingTool(ctx, tool, args, art, "helper", bi, visible)
		if strings.Contains(answer, "这就是结局") {
			t.Errorf("%s returned a later discussion", tool)
		}
	}
	got := ResolveReplyLinks("[讨论](#comment_later) [选段](#passage:8-15)", art, bi, visible)
	if strings.Contains(got, "(#") {
		t.Errorf("linked to unread text or discussion: %s", got)
	}
}

func TestResolveArticleReplyLinksParityAcrossModesAndBoundaries(t *testing.T) {
	// Reference implementation matching the original per-annotation BuildBlockIndex loop.
	resolveReference := func(art *store.ArticleRecord, snap *ArticleTextSnapshot) {
		for i := range art.Annotations {
			vis := ComputeVisibleRanges(art, art.Annotations[i].Anchor)
			bi := BuildBlockIndex(snap, vis)
			for j := range art.Annotations[i].Comments {
				if art.Annotations[i].Comments[j].Author.Kind == "agent" {
					art.Annotations[i].Comments[j].Content = ResolveReplyLinks(art.Annotations[i].Comments[j].Content, art, bi, vis)
				}
			}
		}
	}
	cloneArt := func(src *store.ArticleRecord) *store.ArticleRecord {
		cp := *src
		cp.Annotations = make([]store.AnnotationRecord, len(src.Annotations))
		for i, a := range src.Annotations {
			a.Comments = append([]store.CommentRecord(nil), a.Comments...)
			cp.Annotations[i] = a
		}
		return &cp
	}

	// 1. EPUB with emojis, trailing whitespace at chapter clip boundary, multi-chapter spoiler guards,
	//    annotations with/without agent comments, null anchor falling back to ReadingProgress, and
	//    already-saved #passage:/#discussion: links.
	epubSnap := ArticleTextSnapshot{
		Text: "📖第一段引言   尾随\n\n第二段正文。\n\n第三章剧透内容。",
		Sections: []ArticleTextSection{
			{ID: "ch1", Title: "第一章", Start: 0, End: 10},
			{ID: "ch2", Title: "第二章", Start: 14, End: 20},
			{ID: "ch3", Title: "第三章", Start: 22, End: 30},
		},
	}
	// ch1 ends at UTF-16 offset 10 ("📖第一段引言   " -> trailing spaces before boundary!)
	epubIndex := json.RawMessage(`{"version":1,"articleId":"epub_1","textLength":30,"chapters":[{"id":"ch1","indexInBook":0,"textStart":0,"textEnd":10},{"id":"ch2","indexInBook":1,"textStart":14,"textEnd":20},{"id":"ch3","indexInBook":2,"textStart":22,"textEnd":30}],"segments":[{"id":"s1"}],"paragraphs":[{"id":"p1"}]}`)
	epubArt := &store.ArticleRecord{
		ID:              "epub_1",
		SourceType:      "ebook",
		ReadingProgress: json.RawMessage(`{"kind":"chapter","chapterIndex":1,"chapterProgress":1}`),
		Ebook:           &store.EbookFull{Index: epubIndex},
		Annotations: []store.AnnotationRecord{
			{
				ID:     "annotation_ch1",
				Anchor: json.RawMessage(`{"chapterId":"ch1","start":2,"end":7,"exact":"第一段引言"}`),
				Comments: []store.CommentRecord{
					{ID: "comment_u1", Author: store.AnnotationAuthorRef{Kind: "user"}, Content: "用户提问 b1 b3 comment_u3"},
					{ID: "comment_a1", Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: "ag1"}, Content: "见 b1、[b1]、[跨章](#b1-b2)、[未来](#b3)、comment_u1、comment_u3、[旧链](#passage:2-7)、[越界旧链](#passage:22-28)、[旧讨论](#discussion:annotation_ch3)。"},
					{ID: "comment_a_plain", Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: "ag1"}, Content: "没有任何引用的普通回复。"},
				},
			},
			{
				ID:     "annotation_user_only",
				Anchor: json.RawMessage(`{"chapterId":"ch2","start":14,"end":19,"exact":"第二段正文"}`),
				Comments: []store.CommentRecord{
					{ID: "comment_u2", Author: store.AnnotationAuthorRef{Kind: "user"}, Content: "仅用户笔记 b2"},
				},
			},
			{
				ID:     "annotation_null_anchor",
				Anchor: json.RawMessage(`null`),
				Comments: []store.CommentRecord{
					{ID: "comment_a_null", Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: "ag1"}, Content: "按阅读进度可见 [第二段](#b2) 与 comment_u2，不可见 [第三章](#b3)。"},
				},
			},
			{
				ID:     "annotation_ch3",
				Anchor: json.RawMessage(`{"chapterId":"ch3","start":22,"end":29,"exact":"第三章剧透内容"}`),
				Comments: []store.CommentRecord{
					{ID: "comment_u3", Author: store.AnnotationAuthorRef{Kind: "user"}, Content: "剧透讨论"},
					{ID: "comment_a3", Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: "ag1"}, Content: "全书可读 [首段](#b1) 到 [末章](#b3) 以及 [前文讨论](#comment_u1)。"},
				},
			},
		},
	}

	rt := &Runtime{texts: NewTextStore(t.TempDir())}
	if err := rt.texts.Save(epubArt.ID, epubSnap); err != nil {
		t.Fatalf("TextStore.Save: %v", err)
	}
	// Reload from disk in a fresh TextStore to verify envelope round-trip after Save optimization.
	rtDisk := &Runtime{texts: NewTextStore(filepath.Dir(rt.texts.dir))}
	loaded := rtDisk.texts.Load(epubArt.ID)
	if loaded == nil || loaded.Text != epubSnap.Text || len(loaded.Sections) != len(epubSnap.Sections) {
		t.Fatalf("TextStore round-trip mismatch: %+v", loaded)
	}

	gotEPUB := cloneArt(epubArt)
	wantEPUB := cloneArt(epubArt)
	rt.ResolveArticleReplyLinks(gotEPUB)
	resolveReference(wantEPUB, &epubSnap)
	for i := range wantEPUB.Annotations {
		for j := range wantEPUB.Annotations[i].Comments {
			g := gotEPUB.Annotations[i].Comments[j].Content
			w := wantEPUB.Annotations[i].Comments[j].Content
			if g != w {
				t.Fatalf("EPUB ann[%d] comment[%d] mismatch:\n got: %s\nwant: %s", i, j, g, w)
			}
		}
	}
	// Ensure user comments were untouched and ch1 clipped block did not leak "尾随" (after offset 10)
	if gotEPUB.Annotations[0].Comments[0].Content != epubArt.Annotations[0].Comments[0].Content {
		t.Fatalf("user comment was mutated: %s", gotEPUB.Annotations[0].Comments[0].Content)
	}
	if strings.Contains(gotEPUB.Annotations[0].Comments[1].Content, "尾随") || strings.Contains(gotEPUB.Annotations[0].Comments[1].Content, "annotation_ch3") {
		t.Fatalf("ch1 agent reply leaked unread content: %s", gotEPUB.Annotations[0].Comments[1].Content)
	}

	// 2. Web article with cached snapshot
	webArt := &store.ArticleRecord{
		ID:         "web_parity",
		SourceType: "web",
		Annotations: []store.AnnotationRecord{
			{
				ID:     "annotation_w1",
				Anchor: json.RawMessage(`{"start":0,"end":6,"exact":"第一段内容"}`),
				Comments: []store.CommentRecord{
					{ID: "comment_wu1", Author: store.AnnotationAuthorRef{Kind: "user"}, Content: "观点"},
					{ID: "comment_wa1", Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: "ag1"}, Content: "回看 [b1] 与 [b1-b2] 和 comment_wu1。"},
				},
			},
		},
	}
	webSnap := ArticleTextSnapshot{Text: "第一段内容。\n\n第二段补充。"}
	_ = rt.texts.Save(webArt.ID, webSnap)
	gotWeb := cloneArt(webArt)
	wantWeb := cloneArt(webArt)
	rt.ResolveArticleReplyLinks(gotWeb)
	resolveReference(wantWeb, &webSnap)
	if gotWeb.Annotations[0].Comments[1].Content != wantWeb.Annotations[0].Comments[1].Content {
		t.Fatalf("Web mismatch:\n got: %s\nwant: %s", gotWeb.Annotations[0].Comments[1].Content, wantWeb.Annotations[0].Comments[1].Content)
	}

	// 3. Fallback snapshot (no saved TextStore entry -> derives from ContentHTML)
	fallbackArt := &store.ArticleRecord{
		ID:          "web_fallback",
		SourceType:  "web",
		ContentHTML: "<p>回退正文第一段。</p><p>回退正文第二段。</p>",
		Annotations: []store.AnnotationRecord{
			{
				ID:     "annotation_f1",
				Anchor: json.RawMessage(`{"start":0,"end":7,"exact":"回退正文第一段"}`),
				Comments: []store.CommentRecord{
					{ID: "comment_fa1", Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: "ag1"}, Content: "引用 [首段](#b1) 和 [次段](#b2)。"},
				},
			},
		},
	}
	gotFB := cloneArt(fallbackArt)
	wantFB := cloneArt(fallbackArt)
	rt.ResolveArticleReplyLinks(gotFB)
	resolveReference(wantFB, BuildFallbackSnapshot(fallbackArt))
	if gotFB.Annotations[0].Comments[0].Content != wantFB.Annotations[0].Comments[0].Content {
		t.Fatalf("Fallback mismatch:\n got: %s\nwant: %s", gotFB.Annotations[0].Comments[0].Content, wantFB.Annotations[0].Comments[0].Content)
	}
	if !strings.Contains(gotFB.Annotations[0].Comments[0].Content, "#passage:0-8") {
		t.Fatalf("Fallback did not resolve passage link: %s", gotFB.Annotations[0].Comments[0].Content)
	}
}
