package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/llm"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type translationBlock struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Context string `json:"context,omitempty"`
}

type translationRequest struct {
	ArticleID      string             `json:"articleId"`
	SourceID       string             `json:"sourceId"`
	TargetLanguage string             `json:"targetLanguage"`
	Blocks         []translationBlock `json:"sourceBlocks"`
	BlockIDs       []string           `json:"sourceBlockIds"`
	Force          bool               `json:"force"`
}

func (h *Host) handleTranslation(ctx context.Context, channel string, args []json.RawMessage) (any, error) {
	input, err := decodeArg[translationRequest](args, 0)
	if err != nil {
		return nil, err
	}
	cfg, err := h.store.ReadSettings(ctx)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(input.TargetLanguage) == "" {
		input.TargetLanguage = cfg.BilingualTranslationTargetLanguage
	}
	input.TargetLanguage = store.TranslationLanguage(input.TargetLanguage)
	input.SourceID = strings.TrimSpace(input.SourceID)
	if input.SourceID == "" {
		article, err := h.store.GetArticleSummary(ctx, input.ArticleID)
		if err != nil || article == nil {
			return nil, err
		}
		if article.SourceType == "pdf" {
			input.SourceID = "pdf"
		} else {
			input.SourceID = "article"
		}
	}
	key := [3]string{input.ArticleID, input.SourceID, input.TargetLanguage}
	current, err := h.store.GetCurrentTranslation(ctx, input.ArticleID, input.SourceID, input.TargetLanguage)
	if err != nil {
		return nil, err
	}
	if channel == "article-translation:delete-current" {
		if cancel, ok := h.translations.Load(key); ok {
			cancel.(context.CancelFunc)()
		}
		if current == nil {
			return nil, nil
		}
		return nil, h.store.DeleteTranslation(ctx, current.ID)
	}
	if current != nil && current.Status == "translating" {
		if _, active := h.translations.Load(key); !active {
			for i := range current.Segments {
				seg := &current.Segments[i]
				if seg.Status != "translating" {
					continue
				}
				seg.Status, seg.Error, seg.UpdatedAt = "failed", "TRANSLATION_INTERRUPTED", store.NowISO()
				if err := h.store.SaveTranslationSegment(ctx, *seg); err != nil {
					return nil, err
				}
			}
			if err := h.store.FinishTranslation(ctx, current); err != nil {
				return nil, err
			}
		}
	}
	if channel == "article-translation:get-current" || current != nil && current.Status == "ready" && !input.Force && len(input.BlockIDs) == 0 {
		return current, nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if _, loaded := h.translations.LoadOrStore(key, cancel); loaded {
		return current, nil
	}
	defer h.translations.Delete(key)
	article, err := h.store.GetArticle(ctx, input.ArticleID)
	if err != nil {
		return nil, err
	}
	if article == nil {
		return nil, errors.New("ARTICLE_NOT_FOUND")
	}
	title, summary, err := translationDocument(article, input.SourceID)
	if err != nil {
		return nil, err
	}
	tr, err := input.prepare(article.ContentHash, current)
	if err != nil {
		return nil, err
	}
	prov, keyValue, oauth, err := h.resolveProviderCredentials(ctx, cfg.TaskProviderID(cfg.BilingualTranslationProviderID))
	if err != nil {
		return nil, err
	}
	tr.ProviderID, tr.ProviderName, tr.ModelName = prov.ID, prov.Name, prov.ModelName
	if err := h.store.UpsertTranslation(ctx, tr); err != nil {
		return nil, err
	}
	h.broadcastAll(evArticleTranslation, map[string]any{"type": "snapshot", "translation": tr})
	h.translationChanged(&tr)
	request := llm.Request{ProviderType: prov.Type, PresetID: prov.PresetID, BaseURL: prov.BaseURL, APIKey: keyValue, IsChatGPTOAuth: oauth, Model: prov.ModelName, ReasoningEffort: prov.ReasoningEffort, MaxTokens: 4096, Temperature: 0.2,
		System: fmt.Sprintf(`Translate reading passages into %s. Return only a JSON array of {"id":string,"translation":string} preserving the input ids. Preserve proper nouns, code, URLs, formulas and inline emphasis. Use context only to resolve meaning. Never translate the context or add commentary.
Document context:
Title: %s
Summary: %s`, tr.TargetLanguage, title, summary)}
	if err := h.translateSegments(ctx, &tr, input.Blocks, request, cfg.BilingualTranslationAiContextAware); err != nil {
		return nil, err
	}
	if err := h.store.FinishTranslation(ctx, &tr); err != nil {
		return nil, err
	}
	h.broadcastAll(evArticleTranslation, map[string]any{"type": "snapshot", "translation": tr})
	h.translationChanged(&tr)
	return tr, nil
}

func (h *Host) translationChanged(tr *store.ArticleTranslation) {
	h.mu.Lock()
	notify := h.nativeTranslation
	h.mu.Unlock()
	if notify != nil {
		notify(tr.ArticleID, tr.SourceID)
	}
}

func translationDocument(article *store.ArticleRecord, sourceID string) (string, string, error) {
	title, summary := article.Title, article.Excerpt
	switch article.SourceType {
	case "web":
	case "pdf":
		var metadata struct {
			Title     string
			PageCount int
		}
		if article.Pdf != nil {
			_ = json.Unmarshal(article.Pdf.Metadata, &metadata)
		}
		if metadata.Title != "" {
			title = metadata.Title
		}
		if sourceID != "pdf" {
			page, err := strconv.Atoi(strings.TrimPrefix(sourceID, "pdf-page-"))
			if !strings.HasPrefix(sourceID, "pdf-page-") || err != nil || page < 0 || metadata.PageCount > 0 && page >= metadata.PageCount {
				return "", "", errors.New("PDF_TRANSLATION_PAGE_INVALID")
			}
		}
	case "ebook":
		var meta struct{ Format, Description string }
		if article.Ebook == nil || json.Unmarshal(article.Ebook.Metadata, &meta) != nil || meta.Format != "epub" {
			return "", "", errors.New("EBOOK_TRANSLATION_EPUB_ONLY")
		}
		if meta.Description != "" {
			summary = meta.Description
		}
		type chapter struct{ ID, Title string }
		var index struct{ Chapters []chapter }
		_ = json.Unmarshal(article.Ebook.Index, &index)
		if len(index.Chapters) == 0 {
			_ = json.Unmarshal(article.Ebook.Chapters, &index.Chapters)
		}
		for _, ch := range index.Chapters {
			if ch.ID == sourceID {
				if ch.Title != "" {
					title += " — " + ch.Title
				}
				return title, summary, nil
			}
		}
		return "", "", errors.New("EBOOK_TRANSLATION_CHAPTER_NOT_FOUND")
	default:
		return "", "", errors.New("ARTICLE_TRANSLATION_SOURCE_UNSUPPORTED")
	}
	return title, summary, nil
}

func (input translationRequest) prepare(hash string, current *store.ArticleTranslation) (store.ArticleTranslation, error) {
	now := store.NowISO()
	tr := store.ArticleTranslation{ID: store.RandomID("tr"), ArticleID: input.ArticleID, SourceID: input.SourceID, SourceContentHash: hash, TargetLanguage: input.TargetLanguage, PromptVersion: 1, Status: "translating", CreatedAt: now, UpdatedAt: now}
	old := map[string]store.ArticleTranslationSegment{}
	if current != nil {
		tr.ID, tr.CreatedAt = current.ID, current.CreatedAt
		for _, seg := range current.Segments {
			old[seg.SourceBlockID] = seg
		}
	}
	selected := map[string]bool{}
	for _, id := range input.BlockIDs {
		selected[id] = true
	}
	seen := map[string]bool{}
	scheduled := 0
	for i := range input.Blocks {
		block := &input.Blocks[i]
		block.ID = strings.TrimSpace(block.ID)
		block.Text = strings.Join(strings.Fields(block.Text), " ")
		block.Context = ""
		if block.ID == "" || block.Text == "" {
			return tr, errors.New("ARTICLE_TRANSLATION_INVALID_BLOCK")
		}
		if seen[block.ID] {
			return tr, errors.New("ARTICLE_TRANSLATION_DUPLICATE_BLOCK")
		}
		seen[block.ID] = true
		seg, exists := old[block.ID]
		if !exists {
			seg = store.ArticleTranslationSegment{ID: store.RandomID("seg"), TranslationID: tr.ID, SourceBlockID: block.ID, CreatedAt: now}
		}
		seg.Order = i
		if len(selected) == 0 || selected[block.ID] {
			scheduled++
			seg.Status, seg.TranslatedText, seg.Error = "translating", "", ""
			seg.SourceText, seg.SourceTextHash, seg.UpdatedAt = block.Text, importer.HashText(block.Text), now
		} else if !exists || seg.SourceText != block.Text {
			return tr, errors.New("ARTICLE_TRANSLATION_INVALID_BLOCK")
		}
		tr.Segments = append(tr.Segments, seg)
	}
	if scheduled == 0 {
		if len(input.Blocks) == 0 && strings.HasPrefix(input.SourceID, "pdf") {
			return tr, errors.New("PDF_TRANSLATION_NO_TEXT_LAYER")
		}
		return tr, errors.New("ARTICLE_TRANSLATION_NO_TEXT")
	}
	return tr, nil
}

func (h *Host) translateSegments(ctx context.Context, tr *store.ArticleTranslation, blocks []translationBlock, request llm.Request, contextAware bool) error {
	jobs := make(chan store.ArticleTranslationSegment, len(blocks))
	for _, seg := range tr.Segments {
		if seg.Status == "translating" {
			jobs <- seg
		}
	}
	count := len(jobs)
	close(jobs)
	results := make(chan store.ArticleTranslationSegment, count)
	for range min(count, 3) {
		go func() {
			for seg := range jobs {
				if ctx.Err() != nil {
					return
				}
				block := blocks[seg.Order]
				if contextAware {
					var nearby []string
					for _, b := range blocks[max(0, seg.Order-2):min(len(blocks), seg.Order+3)] {
						nearby = append(nearby, b.Text)
					}
					block.Context = strings.Join(nearby, "\n")
				}
				text, err := h.translateBlock(ctx, request, block)
				seg.UpdatedAt = store.NowISO()
				if err != nil {
					seg.Status, seg.Error = "failed", err.Error()
				} else {
					seg.Status, seg.TranslatedText = "ready", text
				}
				results <- seg
			}
		}()
	}
	for range count {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case seg := <-results:
			if err := h.store.SaveTranslationSegment(ctx, seg); err != nil {
				return err
			}
			tr.Segments[seg.Order] = seg
			h.translationChanged(tr)
			h.broadcastAll(evArticleTranslation, map[string]any{"type": "segment", "translationId": tr.ID, "articleId": tr.ArticleID, "sourceId": tr.SourceID, "targetLanguage": tr.TargetLanguage, "status": "translating", "updatedAt": seg.UpdatedAt, "segment": seg})
		}
	}
	return nil
}

func (h *Host) translateBlock(ctx context.Context, request llm.Request, block translationBlock) (string, error) {
	raw, err := json.Marshal([]translationBlock{block})
	if err != nil {
		return "", err
	}
	request.Messages = []llm.Message{{Role: "user", Content: string(raw)}}
	result, err := h.llm.Complete(ctx, request)
	if err != nil {
		return "", err
	}
	var translations []struct{ ID, Translation string }
	start, end := strings.IndexByte(result, '['), strings.LastIndexByte(result, ']')
	if start >= 0 && end > start && json.Unmarshal([]byte(result[start:end+1]), &translations) == nil {
		for _, item := range translations {
			if item.ID == block.ID && strings.TrimSpace(item.Translation) != "" {
				return strings.TrimSpace(item.Translation), nil
			}
		}
	}
	return "", errors.New("TRANSLATION_MISSING")
}
