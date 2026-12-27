package host

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func TestRetryTranslationKeepsSuccessfulParagraphs(t *testing.T) {
	var requests, retries atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var input struct{ Messages []struct{ Content string } }
		var blocks []translationBlock
		if json.NewDecoder(r.Body).Decode(&input) != nil || len(input.Messages) < 2 || json.Unmarshal([]byte(input.Messages[len(input.Messages)-1].Content), &blocks) != nil || len(blocks) != 1 {
			t.Error("expected one source paragraph")
			http.Error(w, "bad request", 400)
			return
		}
		b := blocks[0]
		if !strings.Contains(input.Messages[0].Content, "Book title") || b.Context != "one\ntwo\nthree" {
			t.Error("missing context", b)
		}
		if b.ID == "b2" && retries.Add(1) == 1 {
			http.Error(w, "failed once", 503)
			return
		}
		data, _ := json.Marshal([]map[string]string{{"id": b.ID, "translation": "translated " + b.Text}})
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
	if first.Segments[1].Status != "failed" || first.Segments[0].Status != "ready" {
		t.Fatalf("partial failure not visible: %+v", first.Segments)
	}
	input["sourceBlockIds"] = []string{"b2"}
	retry := translate()
	if retry.ID != first.ID || retry.Segments[1].TranslatedText != "translated two" || retry.Segments[0] != first.Segments[0] || retry.Segments[2] != first.Segments[2] || retry.Error != "" {
		t.Fatalf("retry lost results: %+v", retry)
	}
	delete(input, "sourceBlockIds")
	translate()
	if requests.Load() != 4 {
		t.Errorf("retry and reopening sent %d extra requests, want one", requests.Load()-3)
	}
	input["force"] = true
	translate()
	if requests.Load() != 7 {
		t.Error("explicit retranslation did not replace all three paragraphs")
	}
}
