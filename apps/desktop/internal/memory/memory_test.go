package memory

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/llm"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type fakeEmbedder struct{}

func (fakeEmbedder) Available() bool { return true }
func (fakeEmbedder) Close()          {}
func (fakeEmbedder) Encode(_ context.Context, _, text string, _ int) ([]float32, error) {
	v := make([]float32, ModelVectorDimension)
	// Deterministic unit vector biased by simple keyword buckets so cosine matches semantically.
	for i, r := range []rune(text) {
		v[int(r)%ModelVectorDimension] += float32(1 + (i % 3))
	}
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	norm := float32(math.Sqrt(sum))
	if norm > 0 {
		for i := range v {
			v[i] /= norm
		}
	}
	return v, nil
}

func TestReadingMemoryProjectionHybridSearchJudgeAndReview(t *testing.T) {
	// Mock OpenAI Chat server returning strict JSON library-answer & evidence-comparison.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("reading evidence went to %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte(`data: {"choices":[{"delta":{"content":"{\"judgments\":[{\"text\":\"读者认同本地优先能降低云端依赖\",\"evidenceIds\":[\"e1\"]}],\"supporting\":[{\"text\":\"原文支持数据本地存储\",\"evidenceIds\":[\"e2\"]}],\"opposingOrLimiting\":[],\"gaps\":[]}"}}]}` + "\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmp, "mem.sqlite"), tmp, false)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	prov := store.LlmProvider{
		ID: "prov_1", Name: "Mock", Type: "openai-chat",
		BaseURL: srv.URL + "/v1", ModelName: "mock-model",
	}
	_ = st.SaveProvider(ctx, prov, "")
	review := prov
	review.ID = "review"
	review.BaseURL = srv.URL + "/review/v1"
	if err := st.SaveProvider(ctx, review, ""); err != nil {
		t.Fatal(err)
	}
	_, _ = st.SaveSettings(ctx, map[string]any{
		"defaultProviderId":          prov.ID,
		"reviewAssistantProviderId":  review.ID,
		"readingMemoryRemoteConsent": true,
	})

	_, _ = st.UpsertArticle(ctx, store.ArticleRecord{
		ID: "web_a", URL: "https://a.test", CanonicalURL: "https://a.test",
		SourceType: "web", Title: "本地优先设计", ContentHash: "h1", ContentHTML: "<p>本地优先设计</p>",
	})
	_, _ = st.SaveAnnotation(ctx, "web_a", store.AnnotationRecord{
		ID:     "ann_a1",
		Anchor: json.RawMessage(`{"exact":"本地优先软件将数据保留在用户设备","start":0,"end":16}`),
		Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"},
		Color:  "#f5c26b",
		Comments: []store.CommentRecord{
			{ID: "cmt_a1", Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"}, Content: "本地优先能够显著降低云端依赖和隐私风险"},
		},
		Distillation: &store.AnnotationDistillation{
			Status:      "published",
			Content:     "本地优先是个人知识工具的核心原则",
			PublishedAt: store.NowISO(),
			UpdatedAt:   store.NowISO(),
		},
	})

	if err := ProjectAnnotationThread(ctx, st, "web_a", "ann_a1"); err != nil {
		t.Fatalf("ProjectAnnotationThread: %v", err)
	}
	entries, _, _ := st.CountReadingMemoryEntries(ctx)
	if entries != 3 {
		t.Fatalf("expected 3 projected evidence entries (annotation+comment+distillation), got %d", entries)
	}

	eng := NewEngine(st, llm.NewClient(), func(ctx context.Context, id string) (*store.LlmProvider, string, bool, error) {
		p, err := st.GetProvider(ctx, id)
		return p, "mock-key", false, err
	})
	defer eng.Close()
	eng.embedder = fakeEmbedder{}

	// Keyword search + strict LLM library-answer validation.
	ctxRes, err := eng.LibraryContext(ctx, Scope{Kind: "library"})
	if err != nil {
		t.Fatalf("LibraryContext: %v", err)
	}
	rev, _ := ctxRes["routeRevision"].(string)
	searchRes, err := eng.LibrarySearch(ctx, "req_1", "本地优先", Scope{Kind: "library"}, rev)
	if err != nil {
		t.Fatalf("LibrarySearch: %v", err)
	}
	evList, _ := searchRes["evidence"].([]Evidence)
	if len(evList) < 2 {
		t.Fatalf("expected >= 2 evidence hits, got %d", len(evList))
	}
	ansRes, err := eng.LibraryAnswer(ctx, "req_1")
	if err != nil {
		t.Fatalf("LibraryAnswer: %v", err)
	}
	j, _ := ansRes["judgment"].(JudgmentResult)
	if j.State != "generated" {
		t.Fatalf("expected generated judgment, got %+v", j)
	}

	prov.BaseURL = srv.URL + "/changed/v1"
	if err := st.SaveProvider(ctx, prov, ""); err != nil {
		t.Fatal(err)
	}
	stale, err := eng.LibraryAnswer(ctx, "req_1")
	if err != nil || stale["providerChanged"] != true || stale["sentProvider"] != nil || stale["judgment"].(JudgmentResult).State != "local" {
		t.Fatalf("changed route must keep evidence local: %v %v", stale, err)
	}

	// Review queue -> start -> reveal -> submit -> history lifecycle.
	qRes, err := eng.ReviewQueue(ctx)
	if err != nil {
		t.Fatalf("ReviewQueue: %v", err)
	}
	items, _ := qRes["items"].([]ReviewQueueItem)
	if len(items) < 2 {
		t.Fatalf("expected >= 2 review queue items (comment + distillation), got %d", len(items))
	}
	target := items[0].Asset
	if _, err := eng.ReviewStart(ctx, "rev_req_1", target); err != nil {
		t.Fatalf("ReviewStart: %v", err)
	}
	if _, err := eng.ReviewReveal(ctx, "rev_req_1", "我现在依然认同，但需要补充离线同步边界"); err != nil {
		t.Fatalf("ReviewReveal: %v", err)
	}
	if _, err := eng.ReviewSubmit(ctx, "rev_req_1", "rev_evt_1", "changed"); err != nil {
		t.Fatalf("ReviewSubmit: %v", err)
	}
	// Idempotent resubmit with same eventId must succeed.
	if _, err := eng.ReviewSubmit(ctx, "rev_req_1", "rev_evt_1", "changed"); err != nil {
		t.Fatalf("idempotent ReviewSubmit: %v", err)
	}
	hist, err := eng.ReviewHistory(ctx, "rev_req_1", nil)
	if err != nil || len(hist.Events) != 1 || hist.Events[0].Decision != "changed" {
		t.Fatalf("unexpected review history: %+v err=%v", hist, err)
	}
}

func TestNativeEmbedderFFIRoundTrip(t *testing.T) {
	emb := newNativeEmbedder()
	defer emb.Close()
	if !emb.Available() {
		t.Skip("libyomitomo_embed or libonnxruntime not present on this host")
	}
	// Invoking Encode with an empty dir must cleanly cross purego -> Rust C ABI -> ort::init_from -> error buffer without crashing.
	_, err := emb.Encode(context.Background(), t.TempDir(), "hello world", 128)
	if err == nil {
		t.Fatalf("expected error for missing tokenizer.json, got nil")
	}
	t.Logf("FFI round-trip verified (purego -> Rust -> ORT 1.24.3): %v", err)
}

func TestProjectionEmptyReceiptIdempotencyAndLifecycle(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmp, "empty_receipt.sqlite"), tmp, false)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	_, _ = st.UpsertArticle(ctx, store.ArticleRecord{
		ID: "art_1", URL: "https://a.test", CanonicalURL: "https://a.test",
		SourceType: "web", Title: "Agent Notes", ContentHash: "h1", ContentHTML: "<p>body</p>",
	})
	_, _ = st.SaveAnnotation(ctx, "art_1", store.AnnotationRecord{
		ID:     "ann_user",
		Anchor: json.RawMessage(`{"exact":"user highlight"}`),
		Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"},
		Color:  "#f5c26b",
	})
	_, _ = st.SaveAnnotation(ctx, "art_1", store.AnnotationRecord{
		ID:     "ann_agent_only",
		Anchor: json.RawMessage(`{"exact":"agent highlight"}`),
		Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: "ag_1", Username: "assistant"},
		Color:  "#88aaff",
	})

	eng := NewEngine(st, llm.NewClient(), nil)
	defer eng.Close()

	projected, total := BackfillMissingProjections(ctx, st)
	if projected != 2 || total != 2 {
		t.Fatalf("cold backfill expected 2/2, got %d/%d", projected, total)
	}
	ps := eng.ProjectionStatus(ctx)
	if ps["state"] != "available" {
		t.Fatalf("expected projection state available after cold backfill, got %v", ps)
	}
	entries, _, _ := st.CountReadingMemoryEntries(ctx)
	if entries != 1 {
		t.Fatalf("expected 1 evidence entry (user highlight only), got %d", entries)
	}

	// Second startup backfill must do zero work even with agent-only annotations.
	projected2, total2 := BackfillMissingProjections(ctx, st)
	if projected2 != 0 || total2 != 0 {
		t.Fatalf("2nd backfill expected 0/0, got %d/%d", projected2, total2)
	}

	// Adding a user comment on the agent-only thread must promote it into entries.
	if _, err := st.SaveComment(ctx, "art_1", "ann_agent_only", store.CommentRecord{
		ID:      "cmt_user_1",
		Author:  store.AnnotationAuthorRef{Kind: "user", Username: "reader"},
		Content: "I agree with this observation",
	}); err != nil {
		t.Fatalf("SaveComment: %v", err)
	}
	if err := ProjectAnnotationThread(ctx, st, "art_1", "ann_agent_only"); err != nil {
		t.Fatalf("ProjectAnnotationThread after add comment: %v", err)
	}
	entries, _, _ = st.CountReadingMemoryEntries(ctx)
	if entries != 3 {
		t.Fatalf("expected 3 entries after user comment on agent thread, got %d", entries)
	}

	// Deleting the user comment must delete stale entries while keeping the empty receipt.
	if _, err := st.DeleteComment(ctx, "art_1", "ann_agent_only", "cmt_user_1"); err != nil {
		t.Fatalf("DeleteComment: %v", err)
	}
	if err := ProjectAnnotationThread(ctx, st, "art_1", "ann_agent_only"); err != nil {
		t.Fatalf("ProjectAnnotationThread after delete comment: %v", err)
	}
	entries, _, _ = st.CountReadingMemoryEntries(ctx)
	if entries != 1 {
		t.Fatalf("expected 1 entry after removing user comment, got %d", entries)
	}
	if ps := eng.ProjectionStatus(ctx); ps["state"] != "available" {
		t.Fatalf("expected available after reverting to empty receipt, got %v", ps)
	}
	if p3, t3 := BackfillMissingProjections(ctx, st); p3 != 0 || t3 != 0 {
		t.Fatalf("expected 0/0 backfill after reverting to empty receipt, got %d/%d", p3, t3)
	}

	// Deleting the annotation must remove its receipt too.
	if _, err := st.DeleteAnnotation(ctx, "art_1", "ann_agent_only"); err != nil {
		t.Fatalf("DeleteAnnotation: %v", err)
	}
	if err := ProjectAnnotationThread(ctx, st, "art_1", "ann_agent_only"); err != nil {
		t.Fatalf("ProjectAnnotationThread after delete annotation: %v", err)
	}
	ps = eng.ProjectionStatus(ctx)
	cov := ps["coverage"].(map[string]any)
	if ps["state"] != "available" || cov["projectedAssetCount"] != int64(1) || cov["eligibleAssetCount"] != int64(1) {
		t.Fatalf("expected 1/1 available after deleting annotation, got %v", ps)
	}
}
