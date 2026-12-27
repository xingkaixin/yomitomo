package host

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func TestModelPriceSyncAndExecutionCostBackfill(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	if err := st.SaveProvider(ctx, store.LlmProvider{
		ID:        "prov_dashscope",
		Name:      "阿里云百炼",
		Type:      "openai-chat",
		PresetID:  "dashscope",
		BaseURL:   "https://dashscope.aliyuncs.com/compatible-mode/v1",
		ModelName: "qwen3.7-plus",
	}, ""); err != nil {
		t.Fatalf("save dashscope provider: %v", err)
	}
	if err := st.SaveProvider(ctx, store.LlmProvider{
		ID:        "prov_chatgpt",
		Name:      "ChatGPT",
		Type:      "openai-responses",
		PresetID:  "chatgpt",
		BaseURL:   "https://api.openai.com/v1",
		ModelName: "gpt-5.4",
	}, ""); err != nil {
		t.Fatalf("save chatgpt provider: %v", err)
	}

	// Insert historical runs before pricing is fetched to verify backfill and ChatGPT exclusion.
	if err := st.InsertAssistantExecutionRun(ctx, store.AssistantExecutionInsert{
		ID:           "run_dash",
		AgentID:      "agent_1",
		TaskType:     "annotation_discussion",
		ProviderID:   "prov_dashscope",
		ProviderName: "阿里云百炼",
		ModelName:    "qwen3.7-plus",
		Status:       "success",
		Usage: &store.ExecutionUsage{
			InputTokens:       1000,
			CachedInputTokens: 200,
			OutputTokens:      500,
			TotalTokens:       1500,
		},
	}); err != nil {
		t.Fatalf("insert dashscope run: %v", err)
	}
	if err := st.InsertAssistantExecutionRun(ctx, store.AssistantExecutionInsert{
		ID:           "run_oauth",
		AgentID:      "agent_1",
		TaskType:     "annotation_discussion",
		ProviderID:   "prov_chatgpt",
		ProviderName: "ChatGPT",
		ModelName:    "gpt-5.4",
		Status:       "success",
		Usage: &store.ExecutionUsage{
			InputTokens:  1000,
			OutputTokens: 500,
			TotalTokens:  1500,
		},
	}); err != nil {
		t.Fatalf("insert chatgpt run: %v", err)
	}

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"alibaba-cn": {
				"id": "alibaba-cn",
				"models": {
					"qwen3.7-plus": {
						"id": "qwen3.7-plus",
						"cost": { "input": 2, "output": 6, "cache_read": 0.5 }
					}
				}
			},
			"openai": {
				"id": "openai",
				"models": {
					"gpt-5.4": {
						"id": "gpt-5.4",
						"cost": { "input": 5, "output": 15 }
					}
				}
			}
		}`))
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	syncer := &modelPriceSyncer{
		store:      st,
		httpClient: srv.Client(),
		endpoint:   srv.URL,
		now:        func() time.Time { return now },
		timeout:    5 * time.Second,
	}

	refreshed, count, err := syncer.Refresh(ctx)
	if err != nil || !refreshed || count != 2 {
		t.Fatalf("first Refresh = (%v, %d, %v), want (true, 2, nil)", refreshed, count, err)
	}

	// Second call within 24h must reuse fresh cache without fetching again.
	refreshed, _, err = syncer.Refresh(ctx)
	if err != nil || refreshed || hits.Load() != 1 {
		t.Fatalf("cached Refresh = (%v, hits=%d, %v), want (false, hits=1, nil)", refreshed, hits.Load(), err)
	}

	runs, err := st.ListAssistantExecutions(ctx, store.AssistantExecutionQuery{Limit: 10})
	if err != nil {
		t.Fatalf("ListAssistantExecutions: %v", err)
	}
	byID := map[string]store.AssistantExecutionRunListItem{}
	for _, r := range runs {
		byID[r.ID] = r
	}

	// Expected micros for dashscope: (1000-200)*2 + 200*0.5 + 500*6 = 1600 + 100 + 3000 = 4700
	dashRun := byID["run_dash"]
	if dashRun.EstimatedCostMicros == nil || *dashRun.EstimatedCostMicros != 4700 || dashRun.Currency != "USD" {
		t.Fatalf("unexpected backfilled dashscope cost: %+v", dashRun)
	}
	if byID["run_oauth"].EstimatedCostMicros != nil {
		t.Fatalf("expected ChatGPT OAuth run to have nil cost, got %d", *byID["run_oauth"].EstimatedCostMicros)
	}
}
