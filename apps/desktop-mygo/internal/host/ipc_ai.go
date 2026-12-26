package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo"

	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/assistant"
	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/llm"
	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/memory"
	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/store"
)

func (h *Host) resolveProviderCredentials(ctx context.Context, providerID string) (*store.LlmProvider, string, bool, error) {
	prov, err := h.store.GetProvider(ctx, providerID)
	if err != nil || prov == nil {
		return nil, "", false, &IPCError{Code: "PROVIDER_ROUTE_REQUIRED", Message: "PROVIDER_ROUTE_REQUIRED"}
	}
	if prov.PresetID == "chatgpt" {
		tok, err := h.chatgpt.GetValidAccessToken(ctx)
		if err != nil {
			return nil, "", true, mapChatGptAuthError(err)
		}
		return prov, tok, true, nil
	}
	if prov.APIKeyRef == "" {
		return prov, "", false, nil
	}
	key, _, _ := h.vault.Get(prov.APIKeyRef)
	return prov, key, false, nil
}

func mapChatGptAuthError(err error) error {
	if errors.Is(err, llm.ErrChatGptReauthRequired) {
		return &IPCError{Code: "CHATGPT_REAUTH_REQUIRED", Message: "CHATGPT_REAUTH_REQUIRED"}
	}
	if errors.Is(err, llm.ErrChatGptAuthRequired) {
		return &IPCError{Code: "CHATGPT_AUTH_REQUIRED", Message: "CHATGPT_AUTH_REQUIRED"}
	}
	return err
}

func (h *Host) dispatchAI(ctx context.Context, channel string, args []json.RawMessage) (any, error) {
	switch channel {
	// ── Providers & ChatGPT OAuth ───────────────────────────────────────────
	case "provider:save":
		input, err := decodeArg[struct {
			store.LlmProvider
			CloneAPIKeyFromProviderID string `json:"cloneApiKeyFromProviderId"`
			RemoveAPIKey              bool   `json:"removeApiKey"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		prov := input.LlmProvider
		if prov.ID == "" {
			prov.ID = store.RandomID("provider")
		}
		existing, _ := h.store.GetProvider(ctx, prov.ID)
		oldKeyRef := ""
		if existing != nil {
			oldKeyRef = existing.APIKeyRef
		}

		newKeyRef := oldKeyRef
		var preparedNewRef string

		if prov.PresetID == "chatgpt" {
			prov.Type = "openai-responses"
			prov.BaseURL = "https://api.openai.com/v1"
			prov.HasAPIKey = false
			newKeyRef = ""
		} else if input.RemoveAPIKey {
			newKeyRef = ""
		} else {
			keyToSave := strings.TrimSpace(prov.APIKey)
			if keyToSave == "" && input.CloneAPIKeyFromProviderID != "" {
				if src, _ := h.store.GetProvider(ctx, input.CloneAPIKeyFromProviderID); src != nil && src.APIKeyRef != "" {
					keyToSave, _, _ = h.vault.Get(src.APIKeyRef)
				}
			}
			if keyToSave != "" {
				preparedNewRef = fmt.Sprintf("provider:%s:apiKey:version:%s", prov.ID, store.RandomUUID())
				if err := h.vault.Set(preparedNewRef, keyToSave); err != nil {
					return nil, err
				}
				newKeyRef = preparedNewRef
			}
		}

		if err := h.store.SaveProvider(ctx, prov, newKeyRef); err != nil {
			if preparedNewRef != "" {
				_ = h.vault.Delete(preparedNewRef)
			}
			return nil, err
		}
		if oldKeyRef != "" && oldKeyRef != newKeyRef {
			_ = h.vault.Delete(oldKeyRef)
		}
		return h.providerStorePatch(ctx)

	case "provider:delete":
		id, _ := decodeArg[string](args, 0)
		if existing, _ := h.store.GetProvider(ctx, id); existing != nil && existing.APIKeyRef != "" {
			_ = h.vault.Delete(existing.APIKeyRef)
		}
		if err := h.store.DeleteProvider(ctx, id); err != nil {
			return nil, err
		}
		return h.providerStorePatch(ctx)

	case "provider:read-api-key":
		id, _ := decodeArg[string](args, 0)
		prov, err := h.store.GetProvider(ctx, id)
		if err != nil || prov == nil || prov.APIKeyRef == "" {
			return "", nil
		}
		key, _, _ := h.vault.Get(prov.APIKeyRef)
		return key, nil

	case "provider:list-models":
		input, err := decodeArg[struct {
			ID                        string `json:"id"`
			Type                      string `json:"type"`
			PresetID                  string `json:"presetId"`
			BaseURL                   string `json:"baseUrl"`
			APIKey                    string `json:"apiKey"`
			CloneAPIKeyFromProviderID string `json:"cloneApiKeyFromProviderId"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		apiKey, err := h.hydrateProviderKey(ctx, input.ID, input.PresetID, input.APIKey, input.CloneAPIKeyFromProviderID)
		if err != nil {
			return nil, err
		}
		models, caps, err := h.llm.ListModels(ctx, input.Type, input.PresetID, input.BaseURL, apiKey)
		if err != nil {
			return nil, err
		}
		if input.PresetID == "chatgpt" && len(caps) > 0 {
			h.chatgpt.SaveModelCapabilities(ctx, caps)
		}
		return models, nil

	case "provider:test":
		input, err := decodeArg[struct {
			ID                        string `json:"id"`
			Type                      string `json:"type"`
			PresetID                  string `json:"presetId"`
			BaseURL                   string `json:"baseUrl"`
			APIKey                    string `json:"apiKey"`
			ModelName                 string `json:"modelName"`
			ReasoningEffort           string `json:"reasoningEffort"`
			CloneAPIKeyFromProviderID string `json:"cloneApiKeyFromProviderId"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		apiKey, authErr := h.hydrateProviderKey(ctx, input.ID, input.PresetID, input.APIKey, input.CloneAPIKeyFromProviderID)
		if authErr != nil {
			var ipcErr *IPCError
			if errors.As(authErr, &ipcErr) {
				return map[string]any{"ok": false, "message": ipcErr.Code}, nil
			}
			return map[string]any{"ok": false, "message": authErr.Error()}, nil
		}
		if apiKey == "" {
			if input.PresetID == "chatgpt" {
				return map[string]any{"ok": false, "message": "CHATGPT_AUTH_REQUIRED"}, nil
			}
			return map[string]any{"ok": false, "message": "PROVIDER_API_KEY_REQUIRED"}, nil
		}
		maxTok := 128
		if input.PresetID == "openrouter" || input.PresetID == "vercel" || (input.ReasoningEffort != "" && input.ReasoningEffort != "none") {
			maxTok = 2048
		}
		text, testErr := h.llm.Complete(ctx, llm.Request{
			ProviderType:    input.Type,
			PresetID:        input.PresetID,
			BaseURL:         input.BaseURL,
			APIKey:          apiKey,
			IsChatGPTOAuth:  input.PresetID == "chatgpt",
			Model:           input.ModelName,
			System:          "You are a connectivity test assistant.",
			Messages:        []llm.Message{{Role: "user", Content: "Reply with OK only."}},
			MaxTokens:       maxTok,
			ReasoningEffort: input.ReasoningEffort,
		})
		if testErr != nil {
			return map[string]any{"ok": false, "message": testErr.Error()}, nil
		}
		msg := strings.TrimSpace(text)
		if msg == "" {
			msg = "OK"
		}
		return map[string]any{"ok": true, "message": msg}, nil

	case "provider:thinking-levels":
		input, _ := decodeArg[struct {
			Type      string `json:"type"`
			PresetID  string `json:"presetId"`
			ModelName string `json:"modelName"`
		}](args, 0)
		var caps map[string][]string
		if input.PresetID == "chatgpt" {
			caps = h.chatgpt.ModelCapabilities(ctx)
		}
		supported, def := llm.ThinkingLevelsForProvider(input.Type, input.PresetID, input.ModelName, caps)
		return map[string]any{
			"supportedEfforts": supported,
			"defaultEffort":    def,
		}, nil

	case "provider:chatgpt-auth-status":
		return h.chatgpt.Status(ctx)

	case "provider:chatgpt-sign-in":
		return h.chatgpt.SignIn(ctx, mygo.Shell.OpenExternal)

	case "provider:chatgpt-cancel-sign-in":
		h.chatgpt.CancelSignIn()
		return nil, nil

	case "provider:chatgpt-disconnect":
		return h.chatgpt.Disconnect(ctx)

	// ── Agents ──────────────────────────────────────────────────────────────
	case "agent:save":
		input, err := decodeArg[store.Agent](args, 0)
		if err != nil {
			return nil, err
		}
		if input.ID == "" {
			input.ID = store.RandomID("agent")
		}
		if err := h.store.SaveAgent(ctx, input); err != nil {
			return nil, err
		}
		agents, err := h.store.ListAgents(ctx)
		if err != nil {
			return nil, err
		}
		if st, err := h.store.ReadShellStore(ctx); err == nil {
			h.broadcastExceptCaller(ctx, evStoreUpdated, st)
		}
		return map[string]any{"agents": agents}, nil

	case "agent:delete":
		id, _ := decodeArg[string](args, 0)
		if err := h.store.DeleteAgent(ctx, id); err != nil {
			return nil, err
		}
		agents, err := h.store.ListAgents(ctx)
		if err != nil {
			return nil, err
		}
		if st, err := h.store.ReadShellStore(ctx); err == nil {
			h.broadcastExceptCaller(ctx, evStoreUpdated, st)
		}
		return map[string]any{"agents": agents}, nil

	// ── Diagnostics & Traces ────────────────────────────────────────────────
	case "agent-trace:list":
		input, _ := decodeArg[struct {
			TaskType    string `json:"taskType"`
			AgentID     string `json:"agentId"`
			ArticleID   string `json:"articleId"`
			FailureOnly bool   `json:"failureOnly"`
			Limit       int    `json:"limit"`
		}](args, 0)
		return h.assistant.ListTraces(input.TaskType, input.AgentID, input.ArticleID, input.FailureOnly, input.Limit), nil

	case "agent-trace:clear":
		return nil, h.assistant.ClearTraces()

	case "agent-trace:path":
		return h.assistant.TracePath(), nil

	case "assistant-executions:list":
		input, _ := decodeArg[store.AssistantExecutionQuery](args, 0)
		return h.store.ListAssistantExecutions(ctx, input)

	case "assistant-executions:detail":
		id, _ := decodeArg[string](args, 0)
		return h.store.GetAssistantExecutionDetail(ctx, id)

	case "assistant-executions:summary":
		input, _ := decodeArg[store.AssistantExecutionQuery](args, 0)
		return h.store.SummarizeAssistantExecutions(ctx, input)

	// ── Assistant Sessions ──────────────────────────────────────────────────
	case "assistant:save-article-text":
		input, err := decodeArg[struct {
			ArticleID string                        `json:"articleId"`
			Snapshot  assistant.ArticleTextSnapshot `json:"snapshot"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		if input.ArticleID != "" {
			if err := h.assistant.TextStore().Save(input.ArticleID, input.Snapshot); err != nil {
				return nil, err
			}
		}
		return nil, nil

	case "assistant:has-article-text":
		articleID, _ := decodeArg[string](args, 0)
		return h.assistant.TextStore().Has(articleID), nil

	case "assistant:deliver":
		req, err := decodeArg[assistant.DeliveryRequest](args, 0)
		if err != nil {
			return nil, err
		}
		res, err := h.assistant.Deliver(ctx, req)
		if err != nil {
			var ipcErr *IPCError
			if errors.As(err, &ipcErr) {
				return nil, ipcErr
			}
			code := "IPC_HANDLER_FAILED"
			switch err.Error() {
			case "AGENT_NOT_FOUND", "PROVIDER_ROUTE_REQUIRED", "CHATGPT_AUTH_REQUIRED", "CHATGPT_REAUTH_REQUIRED":
				code = err.Error()
			}
			return nil, &IPCError{Code: code, Message: err.Error()}
		}
		return res, nil

	case "assistant:cancel":
		req, _ := decodeArg[assistant.CancelRequest](args, 0)
		return h.assistant.Cancel(req), nil

	case "assistant:runs":
		articleID, _ := decodeArg[string](args, 0)
		return h.assistant.ListActiveRuns(articleID), nil

	case "assistant:reveal-passage":
		payload, _ := decodeArg[any](args, 0)
		h.mu.Lock()
		win := h.mainWin
		h.mu.Unlock()
		if win != nil {
			win.Show()
			win.Focus()
		}
		h.emitMain(evAssistantReveal, payload)
		return nil, nil

	case "assistant:open-model-settings":
		h.mu.Lock()
		win := h.mainWin
		h.mu.Unlock()
		if win != nil {
			win.Show()
			win.Focus()
		}
		h.emitMain(evAppMenuCommand, "open-model-settings")
		return nil, nil

	// ── Bilingual Translation ───────────────────────────────────────────────
	case "article-translation:get-current":
		input, _ := decodeArg[struct {
			ArticleID      string `json:"articleId"`
			SourceID       string `json:"sourceId"`
			TargetLanguage string `json:"targetLanguage"`
		}](args, 0)
		return h.store.GetCurrentTranslation(ctx, input.ArticleID, input.SourceID, input.TargetLanguage)

	case "article-translation:translate":
		return h.handleArticleTranslate(ctx, args)

	case "article-translation:delete-current":
		input, _ := decodeArg[struct {
			ArticleID      string `json:"articleId"`
			SourceID       string `json:"sourceId"`
			TargetLanguage string `json:"targetLanguage"`
		}](args, 0)
		if err := h.store.DeleteCurrentTranslation(ctx, input.ArticleID, input.SourceID, input.TargetLanguage); err != nil {
			return nil, err
		}
		return nil, nil

	// ── Reading Memory ──────────────────────────────────────────────────────
	default:
		if strings.HasPrefix(channel, "reading-memory:") {
			return h.dispatchReadingMemory(ctx, channel, args)
		}
		return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "unhandled AI channel: " + channel}
	}
}

func (h *Host) hydrateProviderKey(ctx context.Context, id, presetID, inlineKey, cloneFromID string) (string, error) {
	if presetID == "chatgpt" {
		tok, err := h.chatgpt.GetValidAccessToken(ctx)
		if err != nil {
			return "", mapChatGptAuthError(err)
		}
		return tok, nil
	}
	if k := strings.TrimSpace(inlineKey); k != "" {
		return k, nil
	}
	for _, pid := range []string{id, cloneFromID} {
		if pid == "" {
			continue
		}
		if prov, _ := h.store.GetProvider(ctx, pid); prov != nil && prov.APIKeyRef != "" {
			if k, ok, _ := h.vault.Get(prov.APIKeyRef); ok && k != "" {
				return k, nil
			}
		}
	}
	return "", nil
}

func (h *Host) providerStorePatch(ctx context.Context) (map[string]any, error) {
	st, err := h.store.ReadShellStore(ctx)
	if err != nil {
		return nil, err
	}
	h.broadcastExceptCaller(ctx, evStoreUpdated, st)
	return map[string]any{
		"agents":    st.Agents,
		"providers": st.Providers,
		"settings":  st.Settings,
	}, nil
}

func (h *Host) handleStream(channel, requestID string, payload json.RawMessage) {
	respEvent := mygo.NewEvent[any](fmt.Sprintf("%s:%s", channel, requestID))
	streamCtx, cancel := context.WithCancel(context.Background())
	key := channel + ":" + requestID
	h.mu.Lock()
	h.streamCancels[key] = cancel
	h.mu.Unlock()
	defer func() {
		cancel()
		h.mu.Lock()
		delete(h.streamCancels, key)
		h.mu.Unlock()
	}()

	h.assistant.RunDistillationReview(streamCtx, payload, func(ev map[string]any) {
		if streamCtx.Err() != nil {
			return
		}
		h.broadcastAll(respEvent, ev)
	})
}

func (h *Host) cancelStream(channel, requestID string) {
	key := channel + ":" + requestID
	h.mu.Lock()
	cancel, ok := h.streamCancels[key]
	delete(h.streamCancels, key)
	h.mu.Unlock()
	if ok && cancel != nil {
		cancel()
	}
}

func (h *Host) handleArticleTranslate(ctx context.Context, args []json.RawMessage) (any, error) {
	input, err := decodeArg[struct {
		ArticleID      string `json:"articleId"`
		SourceID       string `json:"sourceId"`
		TargetLanguage string `json:"targetLanguage"`
		SourceBlocks   []struct {
			ID   string `json:"id"`
			Text string `json:"text"`
		} `json:"sourceBlocks"`
	}](args, 0)
	if err != nil {
		return nil, err
	}
	cfg, err := h.store.ReadSettings(ctx)
	if err != nil {
		return nil, err
	}
	provID := ""
	if cfg.BilingualTranslationProviderID != nil && *cfg.BilingualTranslationProviderID != "" {
		provID = *cfg.BilingualTranslationProviderID
	} else if cfg.DefaultProviderID != nil {
		provID = *cfg.DefaultProviderID
	}
	prov, apiKey, isChatGPT, err := h.resolveProviderCredentials(ctx, provID)
	if err != nil {
		return nil, err
	}
	sourceID := input.SourceID
	if sourceID == "" {
		sourceID = "article"
	}
	targetLang := input.TargetLanguage
	if targetLang == "" {
		targetLang = cfg.BilingualTranslationTargetLanguage
	}
	now := store.NowISO()
	tr := store.ArticleTranslation{
		ID:                store.RandomID("tr"),
		ArticleID:         input.ArticleID,
		SourceID:          sourceID,
		SourceContentHash: shortHash(fmt.Sprintf("%s:%d", sourceID, len(input.SourceBlocks))),
		TargetLanguage:    targetLang,
		PromptVersion:     1,
		ProviderID:        prov.ID,
		ProviderName:      prov.Name,
		ModelName:         prov.ModelName,
		Status:            "translating",
		Segments:          make([]store.ArticleTranslationSegment, 0, len(input.SourceBlocks)),
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	for i, blk := range input.SourceBlocks {
		tr.Segments = append(tr.Segments, store.ArticleTranslationSegment{
			ID:             store.RandomID("seg"),
			TranslationID:  tr.ID,
			SourceBlockID:  blk.ID,
			SourceTextHash: shortHash(blk.Text),
			SourceText:     blk.Text,
			Status:         "translating",
			Order:          i,
			CreatedAt:      now,
			UpdatedAt:      now,
		})
	}
	_ = h.store.UpsertTranslation(ctx, tr)
	h.broadcastAll(evArticleTranslation, map[string]any{"type": "snapshot", "translation": tr})

	go func() {
		bgCtx := context.Background()
		for i := range tr.Segments {
			translated, trErr := h.llm.Complete(bgCtx, llm.Request{
				ProviderType:    prov.Type,
				PresetID:        prov.PresetID,
				BaseURL:         prov.BaseURL,
				APIKey:          apiKey,
				IsChatGPTOAuth:  isChatGPT,
				Model:           prov.ModelName,
				System:          fmt.Sprintf("Translate the following text accurately and naturally into %s. Return only the translation.", targetLang),
				Messages:        []llm.Message{{Role: "user", Content: tr.Segments[i].SourceText}},
				Temperature:     0.2,
				ReasoningEffort: prov.ReasoningEffort,
			})
			tr.Segments[i].UpdatedAt = store.NowISO()
			if trErr != nil {
				tr.Segments[i].Status = "failed"
				tr.Segments[i].Error = trErr.Error()
			} else {
				tr.Segments[i].Status = "ready"
				tr.Segments[i].TranslatedText = strings.TrimSpace(translated)
			}
			h.broadcastAll(evArticleTranslation, map[string]any{
				"type":           "segment",
				"translationId":  tr.ID,
				"articleId":      tr.ArticleID,
				"sourceId":       tr.SourceID,
				"targetLanguage": tr.TargetLanguage,
				"status":         "translating",
				"updatedAt":      tr.Segments[i].UpdatedAt,
				"segment":        tr.Segments[i],
			})
		}
		tr.Status = "ready"
		tr.UpdatedAt = store.NowISO()
		_ = h.store.UpsertTranslation(bgCtx, tr)
		h.broadcastAll(evArticleTranslation, map[string]any{"type": "snapshot", "translation": tr})
	}()

	return tr, nil
}

func (h *Host) dispatchReadingMemory(ctx context.Context, channel string, args []json.RawMessage) (any, error) {
	switch channel {
	case "reading-memory:record-usage":
		return nil, nil

	case "reading-memory:confirm-privacy":
		_, err := h.store.SaveSettings(ctx, map[string]any{"readingMemoryRemoteConsent": true})
		return nil, err

	case "reading-memory:model:status":
		return h.memory.Status(ctx), nil

	case "reading-memory:model:download":
		src, _ := decodeArg[string](args, 0)
		return h.memory.DownloadModel(ctx, src), nil

	case "reading-memory:model:cancel":
		return h.memory.CancelModelDownload(ctx), nil

	case "reading-memory:model:remove":
		return h.memory.RemoveModel(ctx), nil

	case "reading-memory:index:pause":
		return h.memory.PauseIndex(ctx), nil

	case "reading-memory:index:resume":
		return h.memory.ResumeIndex(ctx), nil

	case "reading-memory:index:rebuild":
		return h.memory.RebuildIndex(ctx), nil

	case "reading-memory:library:context":
		input, _ := decodeArg[struct {
			Scope memory.Scope `json:"scope"`
		}](args, 0)
		return h.memory.LibraryContext(ctx, input.Scope)

	case "reading-memory:library:search":
		input, err := decodeArg[struct {
			RequestID             string       `json:"requestId"`
			Question              string       `json:"question"`
			Scope                 memory.Scope `json:"scope"`
			ExpectedRouteRevision string       `json:"expectedRouteRevision"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.memory.LibrarySearch(ctx, input.RequestID, input.Question, input.Scope, input.ExpectedRouteRevision)

	case "reading-memory:library:answer":
		input, _ := decodeArg[struct {
			RequestID string `json:"requestId"`
		}](args, 0)
		return h.memory.LibraryAnswer(ctx, input.RequestID)

	case "reading-memory:library:cancel":
		input, _ := decodeArg[struct {
			RequestID string `json:"requestId"`
		}](args, 0)
		h.memory.LibraryCancel(input.RequestID)
		return nil, nil

	case "reading-memory:relations:search":
		input, err := decodeArg[struct {
			RequestID string `json:"requestId"`
			ArticleID string `json:"articleId"`
			Question  string `json:"question"`
			Context   struct {
				Quote      string `json:"quote"`
				NearbyText string `json:"nearbyText"`
			} `json:"context"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.memory.RelationsSearch(ctx, input.RequestID, input.ArticleID, input.Context.Quote, input.Context.NearbyText, input.Question)

	case "reading-memory:relations:judge":
		input, _ := decodeArg[struct {
			RequestID string `json:"requestId"`
		}](args, 0)
		return h.memory.RelationsJudge(ctx, input.RequestID)

	case "reading-memory:relations:cancel":
		input, _ := decodeArg[struct {
			RequestID string `json:"requestId"`
		}](args, 0)
		h.memory.RelationsCancel(input.RequestID)
		return nil, nil

	case "reading-memory:review:queue":
		return h.memory.ReviewQueue(ctx)

	case "reading-memory:review:start":
		input, err := decodeArg[struct {
			RequestID string                `json:"requestId"`
			Asset     memory.ReviewAssetRef `json:"asset"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.memory.ReviewStart(ctx, input.RequestID, input.Asset)

	case "reading-memory:review:reveal":
		input, err := decodeArg[struct {
			RequestID string `json:"requestId"`
			Answer    string `json:"answer"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.memory.ReviewReveal(ctx, input.RequestID, input.Answer)

	case "reading-memory:review:history":
		input, err := decodeArg[struct {
			RequestID string                      `json:"requestId"`
			Cursor    *memory.ReviewHistoryCursor `json:"cursor"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.memory.ReviewHistory(ctx, input.RequestID, input.Cursor)

	case "reading-memory:review:submit":
		input, err := decodeArg[struct {
			RequestID string `json:"requestId"`
			EventID   string `json:"eventId"`
			Decision  string `json:"decision"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.memory.ReviewSubmit(ctx, input.RequestID, input.EventID, input.Decision)

	case "reading-memory:review:search-evidence":
		input, err := decodeArg[struct {
			RequestID             string `json:"requestId"`
			ComparisonID          string `json:"comparisonId"`
			ExpectedRouteRevision string `json:"expectedRouteRevision"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.memory.ReviewSearchEvidence(ctx, input.RequestID, input.ComparisonID, input.ExpectedRouteRevision)

	case "reading-memory:review:compare-evidence":
		input, err := decodeArg[struct {
			RequestID    string `json:"requestId"`
			ComparisonID string `json:"comparisonId"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.memory.ReviewCompareEvidence(ctx, input.RequestID, input.ComparisonID)

	case "reading-memory:review:cancel":
		input, _ := decodeArg[struct {
			RequestID    string `json:"requestId"`
			ComparisonID string `json:"comparisonId"`
		}](args, 0)
		h.memory.ReviewCancel(input.RequestID, input.ComparisonID)
		return nil, nil

	default:
		return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "unhandled reading-memory channel: " + channel}
	}
}

func shortHash(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:12])
}
