package host

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func decodeTranslationUserPayload(raw string) ([]translationBlock, []string, []string, error) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "[") {
		var blocks []translationBlock
		err := json.Unmarshal([]byte(trimmed), &blocks)
		return blocks, nil, nil, err
	}
	var payload translationBatchPayload
	err := json.Unmarshal([]byte(trimmed), &payload)
	return payload.Blocks, payload.ContextBefore, payload.ContextAfter, err
}

func TestRetryTranslationKeepsSuccessfulParagraphs(t *testing.T) {
	var requests, b2SingleAttempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var input struct{ Messages []struct{ Content string } }
		if json.NewDecoder(r.Body).Decode(&input) != nil || len(input.Messages) < 2 {
			t.Error("invalid llm request payload")
			http.Error(w, "bad request", 400)
			return
		}
		if !strings.Contains(input.Messages[0].Content, "Book title") {
			t.Error("missing document title in system prompt")
		}
		blocks, before, after, err := decodeTranslationUserPayload(input.Messages[len(input.Messages)-1].Content)
		if err != nil || len(blocks) == 0 {
			t.Errorf("failed to decode translation blocks: %v", err)
			http.Error(w, "bad request", 400)
			return
		}

		// Single-block retry/fallback for b2 must carry preceding ("one") and following ("three") context.
		if len(blocks) == 1 && blocks[0].ID == "b2" {
			if !reflect.DeepEqual(before, []string{"one"}) || !reflect.DeepEqual(after, []string{"three"}) {
				t.Errorf("missing surrounding context for single block b2: before=%v after=%v", before, after)
			}
			if b2SingleAttempts.Add(1) == 1 {
				http.Error(w, "failed once", 503)
				return
			}
		}

		out := make([]map[string]string, 0, len(blocks))
		for _, b := range blocks {
			// On the initial full batch, omit b2 so it falls back to single-block and fails once.
			if len(blocks) == 3 && b.ID == "b2" && b2SingleAttempts.Load() == 0 {
				continue
			}
			out = append(out, map[string]string{"id": b.ID, "translation": "translated " + b.Text})
		}
		data, _ := json.Marshal(out)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", data)
	}))
	defer srv.Close()
	h := newTestHost(t)
	ctx := t.Context()
	if err := h.store.SaveProvider(ctx, store.LlmProvider{ID: "tr", Name: "tr", Type: "openai-chat", BaseURL: srv.URL + "/v1", ModelName: "model"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.SaveSettings(ctx, map[string]any{"bilingualTranslationProviderId": "tr", "bilingualTranslationAiContextAware": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.UpsertArticle(ctx, store.ArticleRecord{ID: "book", Title: "Book", SourceType: "pdf", URL: "pdf:book", ContentHash: "book-v1", Pdf: &store.PdfPayload{Metadata: json.RawMessage(`{"title":"Book title","pageCount":2}`)}}); err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"articleId": "book", "sourceId": "pdf-page-1", "targetLanguage": "ja", "sourceBlocks": []translationBlock{{ID: "b1", Text: "one"}, {ID: "b2", Text: "two"}, {ID: "b3", Text: "three"}}}
	translate := func() *store.ArticleTranslation {
		t.Helper()
		result := h.IPC().Invoke(ctx, "article-translation:translate", []json.RawMessage{mustRaw(t, input)})
		if !result.OK {
			t.Fatal(result.Error)
		}
		tr, err := h.store.GetCurrentTranslation(ctx, "book", "pdf-page-1", "日本語")
		if err != nil || tr == nil || len(tr.Segments) != 3 {
			t.Fatalf("missing translation %v %v", tr, err)
		}
		return tr
	}
	first := translate()
	if first.Segments[1].Status != "failed" || first.Segments[0].Status != "ready" || first.Segments[2].Status != "ready" {
		t.Fatalf("partial failure not visible: %+v", first.Segments)
	}
	// Initial batch (1) + fallback for missing b2 (1) = 2 requests.
	if requests.Load() != 2 {
		t.Fatalf("expected 2 requests for initial batch + single fallback, got %d", requests.Load())
	}
	input["sourceBlockIds"] = []string{"b2"}
	retry := translate()
	if retry.ID != first.ID || retry.Segments[1].TranslatedText != "translated two" || retry.Segments[0] != first.Segments[0] || retry.Segments[2] != first.Segments[2] || retry.Error != "" {
		t.Fatalf("retry lost results: %+v", retry)
	}
	delete(input, "sourceBlockIds")
	translate()
	if requests.Load() != 3 {
		t.Errorf("retry and reopening sent %d requests, want 3", requests.Load())
	}
	input["force"] = true
	translate()
	if requests.Load() != 4 {
		t.Errorf("explicit retranslation sent %d requests, want 4 (1 batched retranslation)", requests.Load())
	}
}

func TestBatchedTranslationContiguousWindowAndContext(t *testing.T) {
	type seenBatch struct {
		firstID string
		count   int
		before  []string
		after   []string
	}
	var (
		mu       sync.Mutex
		seen     []seenBatch
		reqCount atomic.Int32
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqCount.Add(1)
		var input struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			http.Error(w, "bad json", 400)
			return
		}
		sys := input.Messages[0].Content
		if !strings.Contains(sys, "ONLY the requested passage ids") || !strings.Contains(sys, "Never translate context-only passages") {
			t.Errorf("system prompt missing context-only guard: %s", sys)
		}
		blocks, before, after, err := decodeTranslationUserPayload(input.Messages[len(input.Messages)-1].Content)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		for _, b := range blocks {
			if b.Context != "" {
				t.Errorf("unexpected per-block duplicated context on %s", b.ID)
			}
		}
		mu.Lock()
		seen = append(seen, seenBatch{firstID: blocks[0].ID, count: len(blocks), before: before, after: after})
		mu.Unlock()

		out := make([]map[string]string, len(blocks))
		for i, b := range blocks {
			out[i] = map[string]string{"id": b.ID, "translation": "译:" + b.Text}
		}
		data, _ := json.Marshal(out)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", data)
	}))
	defer srv.Close()

	h := newTestHost(t)
	ctx := t.Context()
	if err := h.store.SaveProvider(ctx, store.LlmProvider{ID: "tr", Name: "tr", Type: "openai-chat", BaseURL: srv.URL + "/v1", ModelName: "model"}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.SaveSettings(ctx, map[string]any{"bilingualTranslationProviderId": "tr", "bilingualTranslationAiContextAware": true}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.UpsertArticle(ctx, store.ArticleRecord{ID: "art_batch", Title: "Batch Doc", Excerpt: "Summary", SourceType: "web", URL: "https://example.com/batch", ContentHash: "h1"}); err != nil {
		t.Fatal(err)
	}

	blocks := make([]translationBlock, 30)
	for i := range blocks {
		blocks[i] = translationBlock{ID: fmt.Sprintf("b%02d", i), Text: fmt.Sprintf("Passage %02d text", i)}
	}
	res := h.IPC().Invoke(ctx, "article-translation:translate", []json.RawMessage{mustRaw(t, map[string]any{
		"articleId":      "art_batch",
		"sourceId":       "article",
		"targetLanguage": "zh-CN",
		"sourceBlocks":   blocks,
	})})
	if !res.OK {
		t.Fatalf("translate failed: %+v", res.Error)
	}
	if got := reqCount.Load(); got != 3 {
		t.Fatalf("expected 3 batched requests for 30 blocks (12+12+6), got %d", got)
	}
	byFirst := map[string]seenBatch{}
	for _, s := range seen {
		byFirst[s.firstID] = s
	}
	if b := byFirst["b00"]; b.count != 12 || len(b.before) != 0 || !reflect.DeepEqual(b.after, []string{"Passage 12 text", "Passage 13 text"}) {
		t.Fatalf("unexpected first batch window: %+v", b)
	}
	if b := byFirst["b12"]; b.count != 12 || !reflect.DeepEqual(b.before, []string{"Passage 10 text", "Passage 11 text"}) || !reflect.DeepEqual(b.after, []string{"Passage 24 text", "Passage 25 text"}) {
		t.Fatalf("unexpected middle batch window: %+v", b)
	}
	if b := byFirst["b24"]; b.count != 6 || !reflect.DeepEqual(b.before, []string{"Passage 22 text", "Passage 23 text"}) || len(b.after) != 0 {
		t.Fatalf("unexpected final batch window: %+v", b)
	}
	tr, err := h.store.GetCurrentTranslation(ctx, "art_batch", "article", "简体中文")
	if err != nil || tr == nil || tr.Status != "ready" || len(tr.Segments) != 30 {
		t.Fatalf("unexpected saved translation: %+v %v", tr, err)
	}
	for i, seg := range tr.Segments {
		want := fmt.Sprintf("译:Passage %02d text", i)
		if seg.Status != "ready" || seg.TranslatedText != want {
			t.Fatalf("segment %d = %+v, want %q", i, seg, want)
		}
	}
}

func TestBatchedTranslationPartialAndMalformedFallback(t *testing.T) {
	t.Run("partial batch omits 2 ids and falls back only for missing ids", func(t *testing.T) {
		var mu sync.Mutex
		singleIDs := []string{}
		var reqCount atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqCount.Add(1)
			var input struct{ Messages []struct{ Content string } }
			_ = json.NewDecoder(r.Body).Decode(&input)
			blocks, _, _, _ := decodeTranslationUserPayload(input.Messages[len(input.Messages)-1].Content)
			var out []map[string]string
			if len(blocks) > 1 {
				for _, b := range blocks {
					if b.ID == "b1" || b.ID == "b3" {
						continue
					}
					out = append(out, map[string]string{"id": b.ID, "translation": "batch:" + b.Text})
				}
				// Also include a hallucinated context id that must be ignored.
				out = append(out, map[string]string{"id": "ctx_only", "translation": "ignored"})
			} else {
				mu.Lock()
				singleIDs = append(singleIDs, blocks[0].ID)
				mu.Unlock()
				out = []map[string]string{{"id": blocks[0].ID, "translation": "single:" + blocks[0].Text}}
			}
			data, _ := json.Marshal(out)
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", data)
		}))
		defer srv.Close()

		h := newTestHost(t)
		ctx := t.Context()
		_ = h.store.SaveProvider(ctx, store.LlmProvider{ID: "tr", Name: "tr", Type: "openai-chat", BaseURL: srv.URL + "/v1", ModelName: "m"}, "")
		_, _ = h.store.SaveSettings(ctx, map[string]any{"bilingualTranslationProviderId": "tr", "bilingualTranslationAiContextAware": true})
		_, _ = h.store.UpsertArticle(ctx, store.ArticleRecord{ID: "art_partial", Title: "Partial", SourceType: "web", URL: "https://example.com/p", ContentHash: "h1"})

		blocks := []translationBlock{
			{ID: "b0", Text: "zero"},
			{ID: "b1", Text: "one"},
			{ID: "b2", Text: "two"},
			{ID: "b3", Text: "three"},
			{ID: "b4", Text: "four"},
		}
		res := h.IPC().Invoke(ctx, "article-translation:translate", []json.RawMessage{mustRaw(t, map[string]any{
			"articleId":      "art_partial",
			"sourceId":       "article",
			"targetLanguage": "zh-CN",
			"sourceBlocks":   blocks,
		})})
		if !res.OK {
			t.Fatalf("translate failed: %+v", res.Error)
		}
		if reqCount.Load() != 3 {
			t.Fatalf("expected 3 requests (1 batch + 2 missing fallbacks), got %d", reqCount.Load())
		}
		if !reflect.DeepEqual(singleIDs, []string{"b1", "b3"}) {
			t.Fatalf("unexpected fallback ids: %v", singleIDs)
		}
		tr, _ := h.store.GetCurrentTranslation(ctx, "art_partial", "article", "简体中文")
		if tr == nil || tr.Status != "ready" || tr.Segments[0].TranslatedText != "batch:zero" || tr.Segments[1].TranslatedText != "single:one" || tr.Segments[3].TranslatedText != "single:three" {
			t.Fatalf("unexpected translation result: %+v", tr)
		}
	})

	t.Run("malformed batch JSON falls back to single blocks", func(t *testing.T) {
		var reqCount atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			reqCount.Add(1)
			var input struct{ Messages []struct{ Content string } }
			_ = json.NewDecoder(r.Body).Decode(&input)
			blocks, _, _, _ := decodeTranslationUserPayload(input.Messages[len(input.Messages)-1].Content)
			w.Header().Set("Content-Type", "text/event-stream")
			if len(blocks) > 1 {
				fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"not valid json at all\"}}]}\n\ndata: [DONE]\n\n")
				return
			}
			data, _ := json.Marshal([]map[string]string{{"id": blocks[0].ID, "translation": "ok:" + blocks[0].Text}})
			fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", data)
		}))
		defer srv.Close()

		h := newTestHost(t)
		ctx := t.Context()
		_ = h.store.SaveProvider(ctx, store.LlmProvider{ID: "tr", Name: "tr", Type: "openai-chat", BaseURL: srv.URL + "/v1", ModelName: "m"}, "")
		_, _ = h.store.SaveSettings(ctx, map[string]any{"bilingualTranslationProviderId": "tr", "bilingualTranslationAiContextAware": false})
		_, _ = h.store.UpsertArticle(ctx, store.ArticleRecord{ID: "art_malformed", Title: "Malformed", SourceType: "web", URL: "https://example.com/m", ContentHash: "h1"})

		blocks := []translationBlock{{ID: "b0", Text: "alpha"}, {ID: "b1", Text: "beta"}, {ID: "b2", Text: "gamma"}}
		res := h.IPC().Invoke(ctx, "article-translation:translate", []json.RawMessage{mustRaw(t, map[string]any{
			"articleId":      "art_malformed",
			"sourceId":       "article",
			"targetLanguage": "zh-CN",
			"sourceBlocks":   blocks,
		})})
		if !res.OK {
			t.Fatalf("translate failed: %+v", res.Error)
		}
		if reqCount.Load() != 4 {
			t.Fatalf("expected 4 requests (1 malformed batch + 3 single fallbacks), got %d", reqCount.Load())
		}
		tr, _ := h.store.GetCurrentTranslation(ctx, "art_malformed", "article", "简体中文")
		if tr == nil || tr.Status != "ready" {
			t.Fatalf("malformed fallback did not recover all segments: %+v", tr)
		}
	})
}
