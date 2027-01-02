package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

type blockingQueryEmbedder struct {
	fakeEmbedder
	onDocEncode func(text string)
	mu          sync.Mutex
	events      []string
}

func (b *blockingQueryEmbedder) Encode(ctx context.Context, dir, text string, maxTokens int) ([]float32, error) {
	if strings.HasPrefix(text, ModelQueryPrefix) {
		b.mu.Lock()
		b.events = append(b.events, "query")
		b.mu.Unlock()
	} else {
		b.mu.Lock()
		b.events = append(b.events, "doc")
		b.mu.Unlock()
		if b.onDocEncode != nil {
			b.onDocEncode(text)
		}
	}
	return b.fakeEmbedder.Encode(ctx, dir, text, maxTokens)
}

func TestIndexingKeysetCursorWriteErrorAndInteractiveYield(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmp, "idx.sqlite"), tmp, false)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	db, err := st.DB()
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	_, _ = st.UpsertArticle(ctx, store.ArticleRecord{
		ID: "art_idx", URL: "https://idx.test", CanonicalURL: "https://idx.test",
		SourceType: "web", Title: "Idx", ContentHash: "h1", ContentHTML: "<p>body</p>",
	})
	for i := 0; i < 75; i++ {
		_, _ = st.SaveAnnotation(ctx, "art_idx", store.AnnotationRecord{
			ID:     fmt.Sprintf("ann_%03d", i),
			Anchor: json.RawMessage(fmt.Sprintf(`{"exact":"quote number %03d"}`, i)),
			Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"},
			Color:  "#f5c26b",
		})
	}
	if p, tot := BackfillMissingProjections(ctx, st); p != 75 || tot != 75 {
		t.Fatalf("backfill expected 75/75, got %d/%d", p, tot)
	}

	eng := NewEngine(st, llm.NewClient(), nil)
	defer eng.Close()
	eng.model.mu.Lock()
	eng.model.supported = true
	eng.model.status = "available"
	eng.model.mu.Unlock()

	// 1. Keyset cursor indexes all 75 entries across multiple batches and yields to interactive EmbedQuery.
	queryTriggered := make(chan struct{})
	queryDone := make(chan struct{})
	var triggerOnce sync.Once
	emb := &blockingQueryEmbedder{
		onDocEncode: func(_ string) {
			triggerOnce.Do(func() {
				close(queryTriggered)
				<-queryDone
			})
		},
	}
	eng.embedder = emb

	passDone := make(chan struct{})
	go func() {
		defer close(passDone)
		eng.runIndexingPass()
	}()

	<-queryTriggered
	if _, err := eng.EmbedQuery(ctx, "interactive search"); err != nil {
		t.Fatalf("EmbedQuery: %v", err)
	}
	close(queryDone)

	select {
	case <-passDone:
	case <-time.After(10 * time.Second):
		t.Fatal("runIndexingPass timed out")
	}

	entries, vectors, _ := st.CountReadingMemoryEntries(ctx)
	if entries != 75 || vectors != 75 {
		t.Fatalf("expected 75/75 indexed vectors, got %d/%d", vectors, entries)
	}
	if eng.activeQueryModelVersion(ctx) == nil {
		t.Fatalf("expected active semantic model after full pass")
	}

	// 2. Write error aborts pass cleanly without spinning and surfaces failed state.
	_, _ = st.SaveAnnotation(ctx, "art_idx", store.AnnotationRecord{
		ID:     "ann_999",
		Anchor: json.RawMessage(`{"exact":"extra entry triggering write failure"}`),
		Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"},
		Color:  "#f5c26b",
	})
	_ = ProjectAnnotationThread(ctx, st, "art_idx", "ann_999")
	if _, err := db.Execute(ctx, `CREATE TRIGGER test_fail_vec_insert BEFORE INSERT ON reading_memory_evidence_vectors BEGIN SELECT RAISE(ABORT, 'simulated disk full'); END;`); err != nil {
		t.Fatalf("create fail trigger: %v", err)
	}
	eng.embedder = fakeEmbedder{}

	errDone := make(chan struct{})
	go func() {
		defer close(errDone)
		eng.runIndexingPass()
	}()
	select {
	case <-errDone:
	case <-time.After(3 * time.Second):
		t.Fatal("runIndexingPass spun infinitely on DB write error")
	}
	semStatus := eng.SemanticStatus(ctx)
	if semStatus["state"] != "failed" {
		t.Fatalf("expected semantic state failed after DB write error, got %v", semStatus)
	}
}

func TestVectorIndexSyncOnInsertDeleteExternalCascadeAndRebuild(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmp, "vec_sync.sqlite"), tmp, false)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	for _, aid := range []string{"art_1", "art_2"} {
		_, _ = st.UpsertArticle(ctx, store.ArticleRecord{
			ID: aid, URL: "https://t.test/" + aid, CanonicalURL: "https://t.test/" + aid,
			SourceType: "web", Title: aid, ContentHash: aid, ContentHTML: "<p>x</p>",
		})
	}
	_, _ = st.SaveAnnotation(ctx, "art_1", store.AnnotationRecord{
		ID: "ann_1", Anchor: json.RawMessage(`{"exact":"distributed systems consensus"}`),
		Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"}, Color: "#f5c26b",
	})
	_, _ = st.SaveAnnotation(ctx, "art_2", store.AnnotationRecord{
		ID: "ann_2", Anchor: json.RawMessage(`{"exact":"distributed systems storage"}`),
		Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"}, Color: "#f5c26b",
	})
	BackfillMissingProjections(ctx, st)

	eng := NewEngine(st, llm.NewClient(), nil)
	defer eng.Close()
	eng.embedder = fakeEmbedder{}
	eng.model.mu.Lock()
	eng.model.supported = true
	eng.model.status = "available"
	eng.model.mu.Unlock()
	eng.runIndexingPass()

	qVec, err := eng.EmbedQuery(ctx, "distributed systems")
	if err != nil {
		t.Fatalf("EmbedQuery: %v", err)
	}

	// 1. Cold load + scoped search hits only allowed article.
	hits := eng.semanticCandidateIDs(ctx, qVec, nil, "", "", "", 10)
	if len(hits) != 2 {
		t.Fatalf("expected 2 full hits, got %v", hits)
	}
	scoped := eng.semanticCandidateIDs(ctx, qVec, map[string]bool{"art_1": true}, "", "", "", 10)
	if len(scoped) != 1 || scoped[0] != "reading_evidence_annotation:ann_1" {
		t.Fatalf("expected scoped hit ann_1 only, got %v", scoped)
	}

	// 2. Insert new annotation & index -> loaded cache picks up new vector without full reload.
	_, _ = st.SaveAnnotation(ctx, "art_1", store.AnnotationRecord{
		ID: "ann_3", Anchor: json.RawMessage(`{"exact":"distributed systems replication"}`),
		Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"}, Color: "#f5c26b",
	})
	eng.OnAnnotationMutated("art_1", "ann_3")
	eng.runIndexingPass()
	hits = eng.semanticCandidateIDs(ctx, qVec, nil, "", "", "", 10)
	if len(hits) != 3 {
		t.Fatalf("expected 3 hits after insert+index, got %v", hits)
	}

	// 3. External store.DeleteArticle (FK cascade without Engine notification) must not leave stale hits.
	if err := st.DeleteArticle(ctx, "art_2"); err != nil {
		t.Fatalf("DeleteArticle: %v", err)
	}
	hits = eng.semanticCandidateIDs(ctx, qVec, nil, "", "", "", 10)
	if len(hits) != 2 {
		t.Fatalf("expected 2 hits after external DeleteArticle cascade, got %v", hits)
	}
	for _, id := range hits {
		if id == "reading_evidence_annotation:ann_2" {
			t.Fatalf("stale hit remained after DeleteArticle: %v", hits)
		}
	}

	// 4. Deleting an annotation via OnAnnotationMutated removes its vector from cache.
	if _, err := st.DeleteAnnotation(ctx, "art_1", "ann_3"); err != nil {
		t.Fatalf("DeleteAnnotation: %v", err)
	}
	eng.OnAnnotationMutated("art_1", "ann_3")
	hits = eng.semanticCandidateIDs(ctx, qVec, nil, "", "", "", 10)
	if len(hits) != 1 || hits[0] != "reading_evidence_annotation:ann_1" {
		t.Fatalf("expected only ann_1 after DeleteAnnotation, got %v", hits)
	}

	// 5. RebuildIndex invalidates cache cleanly and repopulates after indexing.
	eng.RebuildIndex(ctx)
	if eng.vectors.IsLoaded() {
		t.Fatalf("expected vector cache invalidated immediately on RebuildIndex")
	}
	// Wait for rebuild goroutine to finish backfill, then run indexing pass.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		eng.mu.Lock()
		rb := eng.rebuilding
		eng.mu.Unlock()
		if !rb {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	eng.runIndexingPass()
	hits = eng.semanticCandidateIDs(ctx, qVec, nil, "", "", "", 10)
	if len(hits) != 1 || hits[0] != "reading_evidence_annotation:ann_1" {
		t.Fatalf("expected ann_1 after rebuild+reindex, got %v", hits)
	}
}

func TestKeywordSearchScopedRecallMultiWordAndMaterialization(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmp, "kw_recall.sqlite"), tmp, false)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	// Seed 120 earlier articles + 2 tail articles that all match "architecture".
	// With limit=10, tail articles sit past the old LIMIT 80 cutoff unless scope is pushed into SQL.
	for i := 0; i < 122; i++ {
		aid := fmt.Sprintf("art_%03d", i)
		_, _ = st.UpsertArticle(ctx, store.ArticleRecord{
			ID: aid, URL: "https://t.test/" + aid, CanonicalURL: "https://t.test/" + aid,
			SourceType: "web", Title: "Title " + aid, Byline: "Author " + aid, ContentHash: aid, ContentHTML: "<p>body</p>",
		})
		exact := fmt.Sprintf("architecture note %03d", i)
		if i == 121 {
			exact = "distributed systems achieve consensus via local logs with AI review"
		}
		_, _ = st.SaveAnnotation(ctx, aid, store.AnnotationRecord{
			ID:     fmt.Sprintf("ann_%03d", i),
			Anchor: json.RawMessage(fmt.Sprintf(`{"exact":%q}`, exact)),
			Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"},
			Color:  "#f5c26b",
			Comments: []store.CommentRecord{
				{ID: fmt.Sprintf("cmt_%03d", i), Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"}, Content: fmt.Sprintf("architecture thought %03d", i)},
			},
		})
	}
	BackfillMissingProjections(ctx, st)

	eng := NewEngine(st, llm.NewClient(), nil)
	defer eng.Close()

	// 1. Scoped search on tail articles art_120..121 must achieve 100% recall.
	tailScope := map[string]bool{"art_120": true, "art_121": true}
	scopedIDs := eng.keywordCandidateIDs(ctx, "architecture", tailScope, "", "", "", 10)
	if len(scopedIDs) != 3 {
		t.Fatalf("expected 3 scoped hits in art_120..121 (2 in art_120 + comment in art_121), got %d: %v", len(scopedIDs), scopedIDs)
	}

	// 2. Multi-word non-adjacent query + mixed long/short token query must match via FTS5 AND.
	// Comment entries embed exact quote in search_text and rank ahead of source annotation via is_judgment DESC.
	multiIDs := eng.keywordCandidateIDs(ctx, "distributed consensus local", nil, "", "", "", 10)
	if len(multiIDs) != 2 || multiIDs[0] != "reading_evidence_comment:cmt_121" || multiIDs[1] != "reading_evidence_annotation:ann_121" {
		t.Fatalf("expected multi-word hits [cmt_121 ann_121], got %v", multiIDs)
	}
	mixedIDs := eng.keywordCandidateIDs(ctx, "distributed AI", nil, "", "", "", 10)
	if len(mixedIDs) != 2 || mixedIDs[0] != "reading_evidence_comment:cmt_121" || mixedIDs[1] != "reading_evidence_annotation:ann_121" {
		t.Fatalf("expected mixed long+short hits [cmt_121 ann_121], got %v", mixedIDs)
	}

	// 3. Exclusion filters and materialization preserve source metadata and comment locations.
	exclIDs := eng.keywordCandidateIDs(ctx, "architecture", tailScope, "art_120", "", "", 10)
	if len(exclIDs) != 1 || exclIDs[0] != "reading_evidence_comment:cmt_121" {
		t.Fatalf("expected only cmt_121 when art_120 excluded, got %v", exclIDs)
	}
	ev := eng.materializeEvidenceIDs(ctx, exclIDs, tailScope, "art_120", "", "")
	if len(ev) != 1 || ev[0].Source.Title != "Title art_121" || ev[0].Source.Byline != "Author art_121" || ev[0].Location.CommentID != "cmt_121" {
		t.Fatalf("unexpected materialized evidence: %+v", ev)
	}
}

func TestReviewQueueEligibilityOrderingAndWarmColdSemanticParity(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(tmp, "review_parity.sqlite"), tmp, false)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	db, err := st.DB()
	if err != nil {
		t.Fatalf("db: %v", err)
	}

	tOld := time.Now().UTC().AddDate(0, -3, 0)
	tRecent := time.Now().UTC().AddDate(0, 0, -2)
	fmtTS := func(tm time.Time) string { return tm.Format("2006-01-02T15:04:05.000Z") }

	_, _ = st.UpsertArticle(ctx, store.ArticleRecord{
		ID: "art_r", URL: "https://r.test", CanonicalURL: "https://r.test",
		SourceType: "web", Title: "Review Book", Byline: "Author R", ContentHash: "hr", ContentHTML: "<p>body</p>",
	})
	// Thread 1: user comment (oldest, reviewed recently -> pushed back) + AI reply (eligible because thread has user comment) + published distillation.
	_, _ = st.SaveAnnotation(ctx, "art_r", store.AnnotationRecord{
		ID:        "ann_r1",
		Anchor:    json.RawMessage(`{"exact":"quote one"}`),
		Author:    store.AnnotationAuthorRef{Kind: "user", Username: "reader"},
		Color:     "#f5c26b",
		CreatedAt: fmtTS(tOld),
		UpdatedAt: fmtTS(tOld.Add(2 * time.Hour)),
		Comments: []store.CommentRecord{
			{ID: "cmt_u1", Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"}, Content: "user judgment one", CreatedAt: fmtTS(tOld)},
			{ID: "cmt_ai_elig", Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: "ag", Username: "ai"}, Content: "ai reply in user thread", CreatedAt: fmtTS(tOld.Add(1 * time.Hour))},
			{ID: "cmt_pending", Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"}, Content: "pending comment", CreatedAt: fmtTS(tOld.Add(-time.Hour)), Pending: true},
		},
		Distillation: &store.AnnotationDistillation{
			Status:      "published",
			Content:     "distillation one",
			PublishedAt: fmtTS(tOld.Add(30 * time.Minute)),
			UpdatedAt:   fmtTS(tOld.Add(30 * time.Minute)),
		},
	})
	// Thread 2: AI-only comment (NOT eligible) + unpublished distillation (NOT eligible).
	_, _ = st.SaveAnnotation(ctx, "art_r", store.AnnotationRecord{
		ID:        "ann_r2",
		Anchor:    json.RawMessage(`{"exact":"quote two"}`),
		Author:    store.AnnotationAuthorRef{Kind: "agent", AgentID: "ag", Username: "ai"},
		Color:     "#f5c26b",
		CreatedAt: fmtTS(tOld),
		UpdatedAt: fmtTS(tOld),
		Comments: []store.CommentRecord{
			{ID: "cmt_ai_only", Author: store.AnnotationAuthorRef{Kind: "agent", AgentID: "ag", Username: "ai"}, Content: "orphan ai comment", CreatedAt: fmtTS(tOld.Add(-2 * time.Hour))},
		},
		Distillation: &store.AnnotationDistillation{
			Status:  "unpublished",
			Content: "draft distillation",
		},
	})
	// Thread 3: recent user comment (for 30-day semantic boost).
	_, _ = st.SaveAnnotation(ctx, "art_r", store.AnnotationRecord{
		ID:        "ann_r3",
		Anchor:    json.RawMessage(`{"exact":"quote three"}`),
		Author:    store.AnnotationAuthorRef{Kind: "user", Username: "reader"},
		Color:     "#f5c26b",
		CreatedAt: fmtTS(tRecent),
		UpdatedAt: fmtTS(tRecent),
		Comments: []store.CommentRecord{
			{ID: "cmt_recent", Author: store.AnnotationAuthorRef{Kind: "user", Username: "reader"}, Content: "user judgment one updated recently", CreatedAt: fmtTS(tRecent)},
		},
	})
	// Mark cmt_u1 as reviewed recently so its dueAt moves behind older unreviewed items.
	if _, err := db.Execute(ctx, `
		INSERT INTO reading_memory_reviews (id, article_id, annotation_id, asset_type, asset_id, asset_version, judgment_snapshot, judgment_digest, decision, answer, created_at)
		VALUES ('rev_u1', 'art_r', 'ann_r1', 'comment', 'cmt_u1', 'v1', 'user judgment one', 'dig', 'still_agree', 'still yes', ?)
	`, fmtTS(tRecent.Add(-time.Hour))); err != nil {
		t.Fatalf("insert review: %v", err)
	}

	BackfillMissingProjections(ctx, st)

	eng := NewEngine(st, llm.NewClient(), nil)
	defer eng.Close()
	eng.embedder = fakeEmbedder{}
	eng.model.mu.Lock()
	eng.model.supported = true
	eng.model.status = "available"
	eng.model.mu.Unlock()
	eng.runIndexingPass()

	// Cold vector cache (SQL fallback path).
	if eng.vectors.IsLoaded() {
		t.Fatalf("expected vector cache cold before first search")
	}
	qCold, err := eng.ReviewQueue(ctx)
	if err != nil {
		t.Fatalf("ReviewQueue cold: %v", err)
	}
	coldItems := qCold["items"].([]ReviewQueueItem)
	coldCov := qCold["coverage"].(map[string]any)
	// Eligible: ann_r1 distillation + cmt_u1 + cmt_ai_elig + cmt_recent = 4 (excludes cmt_pending, cmt_ai_only, unpublished distillation).
	if coldCov["eligibleAssetCount"] != 4 || len(coldItems) != 4 || qCold["mode"] != "semantic" {
		t.Fatalf("unexpected cold ReviewQueue: mode=%v cov=%v items=%d", qCold["mode"], coldCov, len(coldItems))
	}
	// Verify cmt_u1 carries LastReviewedAt and is ordered AFTER older unreviewed items.
	if coldItems[0].Asset.AssetID == "cmt_u1" {
		t.Fatalf("recently reviewed cmt_u1 should not be first in queue: %+v", coldItems)
	}

	// Warm vector cache via semantic query, then verify warm ReviewQueue matches cold ReviewQueue identically.
	qVec, _ := eng.EmbedQuery(ctx, "user judgment")
	_ = eng.semanticCandidateIDs(ctx, qVec, nil, "", "", "", 10)
	if !eng.vectors.IsLoaded() {
		t.Fatalf("expected vector cache loaded after semantic query")
	}
	qWarm, err := eng.ReviewQueue(ctx)
	if err != nil {
		t.Fatalf("ReviewQueue warm: %v", err)
	}
	warmItems := qWarm["items"].([]ReviewQueueItem)
	if len(warmItems) != len(coldItems) || qWarm["mode"] != qCold["mode"] {
		t.Fatalf("warm/cold mismatch: warm=%v cold=%v", qWarm, qCold)
	}
	for i := range coldItems {
		if warmItems[i].Asset != coldItems[i].Asset || warmItems[i].Quote != coldItems[i].Quote {
			t.Fatalf("warm/cold item[%d] mismatch: warm=%+v cold=%+v", i, warmItems[i], coldItems[i])
		}
	}

	// Verify countScopeStats matches expected article & judgment counts.
	srcs, juds, _ := eng.countScopeStats(ctx, Scope{Kind: "library"})
	if srcs != 1 || juds != 4 {
		t.Fatalf("countScopeStats(library) expected 1 source, 4 judgments, got %d, %d", srcs, juds)
	}
	scopedSrcs, scopedJuds, _ := eng.countScopeStats(ctx, Scope{Kind: "sources", Sources: []store.ContentRef{{Kind: "article", ID: "art_r"}}})
	if scopedSrcs != 1 || scopedJuds != 4 {
		t.Fatalf("countScopeStats(sources) expected 1, 4, got %d, %d", scopedSrcs, scopedJuds)
	}
}

func TestModelDownloadHeaderStallBodyStallRangeResumeAndSkipRehash(t *testing.T) {
	origSpecs := artifactFileSpecs
	origURL := modelURLBuilder
	origTrust := modelURLTrustChecker
	origHeaderTimeout := modelResponseHeaderTimeout
	origIdleTimeout := modelIdleReadTimeout
	origAttempts := modelMaxDownloadAttempts
	origRetryDelay := modelRetryBaseDelay
	origFullVerify := modelFullVerifyFn
	t.Cleanup(func() {
		artifactFileSpecs = origSpecs
		modelURLBuilder = origURL
		modelURLTrustChecker = origTrust
		modelResponseHeaderTimeout = origHeaderTimeout
		modelIdleReadTimeout = origIdleTimeout
		modelMaxDownloadAttempts = origAttempts
		modelRetryBaseDelay = origRetryDelay
		modelFullVerifyFn = origFullVerify
	})

	payload := []byte(strings.Repeat("embedding-model-chunk-", 8192))
	spec := modelFileSpec{
		Path:      "onnx/test.bin",
		SizeBytes: int64(len(payload)),
		SHA256:    sha256Hex(payload),
	}
	artifactFileSpecs = []modelFileSpec{spec}
	modelResponseHeaderTimeout = 80 * time.Millisecond
	modelIdleReadTimeout = 80 * time.Millisecond
	modelMaxDownloadAttempts = 3
	modelRetryBaseDelay = 10 * time.Millisecond
	modelURLTrustChecker = func(_ *url.URL) bool { return true }

	var fullVerifyCalls atomic.Int32
	modelFullVerifyFn = func(dir string) bool {
		fullVerifyCalls.Add(1)
		return verifyModelDirFull(dir)
	}

	// 1. Header stall must fail promptly with "timeout" rather than hanging indefinitely.
	t.Run("HeaderStallTimeout", func(t *testing.T) {
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-release:
			case <-r.Context().Done():
			}
		}))
		defer func() {
			close(release)
			srv.Close()
		}()
		modelURLBuilder = func(_, relPath string) string { return srv.URL + "/" + relPath }

		mm := &ModelManager{
			modelsRoot: filepath.Join(t.TempDir(), "models"),
			supported:  true,
			status:     "not-installed",
		}
		mm.finalDir = filepath.Join(mm.modelsRoot, ModelInternalID)
		mm.partialDir = filepath.Join(mm.modelsRoot, "."+ModelInternalID+".partial")

		t0 := time.Now()
		mm.runDownload(context.Background(), "modelscope")
		elapsed := time.Since(t0)

		st := mm.Status()
		if st.Status != "failed" || st.Failure == nil || *st.Failure != "timeout" {
			t.Fatalf("expected failed/timeout on header stall, got %+v", st)
		}
		if elapsed > 2*time.Second {
			t.Fatalf("header stall took too long: %v", elapsed)
		}
	})

	// 2. Mid-body stall on attempt 1 + TCP drop on attempt 2 must recover via Range resume on attempt 3
	//    and skip redundant verifyModelDirFull.
	t.Run("BodyStallAndDropRecoverWithRangeResume", func(t *testing.T) {
		fullVerifyCalls.Store(0)
		var attempts atomic.Int32
		var sawRangeHeader atomic.Bool
		releaseStall := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := attempts.Add(1)
			var start int64
			if rh := r.Header.Get("Range"); strings.HasPrefix(rh, "bytes=") {
				sawRangeHeader.Store(true)
				part := strings.TrimPrefix(rh, "bytes=")
				if idx := strings.IndexByte(part, '-'); idx > 0 {
					start, _ = strconv.ParseInt(part[:idx], 10, 64)
				}
			}
			chunk := payload[start:]
			if start > 0 {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(payload)-1, len(payload)))
				w.Header().Set("Content-Length", strconv.Itoa(len(chunk)))
				w.WriteHeader(http.StatusPartialContent)
			} else {
				w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
				w.WriteHeader(http.StatusOK)
			}
			flusher, _ := w.(http.Flusher)

			switch n {
			case 1:
				// Write first third then stall indefinitely until idle watchdog fires.
				cut := len(chunk) / 3
				_, _ = w.Write(chunk[:cut])
				if flusher != nil {
					flusher.Flush()
				}
				select {
				case <-releaseStall:
				case <-r.Context().Done():
				}
			case 2:
				// Write half of remaining bytes then drop connection cleanly/abruptly.
				cut := len(chunk) / 2
				_, _ = w.Write(chunk[:cut])
				if flusher != nil {
					flusher.Flush()
				}
				if hj, ok := w.(http.Hijacker); ok {
					if conn, _, err := hj.Hijack(); err == nil {
						_ = conn.Close()
					}
				}
			default:
				_, _ = w.Write(chunk)
			}
		}))
		defer func() {
			close(releaseStall)
			srv.Close()
		}()
		modelURLBuilder = func(_, relPath string) string { return srv.URL + "/" + relPath }

		mm := &ModelManager{
			modelsRoot: filepath.Join(t.TempDir(), "models"),
			supported:  true,
			status:     "not-installed",
		}
		mm.finalDir = filepath.Join(mm.modelsRoot, ModelInternalID)
		mm.partialDir = filepath.Join(mm.modelsRoot, "."+ModelInternalID+".partial")

		mm.runDownload(context.Background(), "modelscope")
		st := mm.Status()
		if st.Status != "available" || st.Failure != nil {
			t.Fatalf("expected available after stall+drop Range resume, got %+v (attempts=%d)", st, attempts.Load())
		}
		if attempts.Load() != 3 || !sawRangeHeader.Load() {
			t.Fatalf("expected 3 attempts with Range resume, got attempts=%d sawRange=%v", attempts.Load(), sawRangeHeader.Load())
		}
		if fullVerifyCalls.Load() != 0 {
			t.Fatalf("expected redundant verifyModelDirFull to be skipped (0 calls), got %d", fullVerifyCalls.Load())
		}
		if !fileMatchesSpec(filepath.Join(mm.finalDir, filepath.FromSlash(spec.Path)), spec) {
			t.Fatalf("final resumed file failed SHA-256 verification")
		}
	})
}
