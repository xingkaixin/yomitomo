package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"
)

func TranslationLanguage(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "en", "english":
		return "English"
	case "ja", "japanese", "日本語":
		return "日本語"
	default:
		return "简体中文"
	}
}

func (s *Store) GetCurrentTranslation(ctx context.Context, articleID, sourceID, targetLanguage string) (*ArticleTranslation, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	if !s.objectExists(ctx, "article_translations") {
		return nil, nil
	}
	if sourceID == "" {
		sourceID = "article"
	}
	sqlStr := `
		SELECT id, article_id, source_id, source_content_hash, target_language, prompt_version,
		       coalesce(provider_id,''), coalesce(provider_name,''), coalesce(model_name,''),
		       status, coalesce(error,''), created_at, updated_at
		FROM article_translations
		WHERE article_id = ? AND source_id = ? AND prompt_version = 1
      AND source_content_hash = (SELECT content_hash FROM articles WHERE id = ?)
	`
	args := []any{articleID, sourceID, articleID}
	if targetLanguage != "" {
		sqlStr += ` AND target_language = ?`
		args = append(args, TranslationLanguage(targetLanguage))
	}
	sqlStr += ` ORDER BY updated_at DESC LIMIT 1`
	rows, err := db.Query(ctx, sqlStr, args...)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	r := rows.Values[0]
	tr := &ArticleTranslation{
		ID:                asString(r[0]),
		ArticleID:         asString(r[1]),
		SourceID:          asString(r[2]),
		SourceContentHash: asString(r[3]),
		TargetLanguage:    asString(r[4]),
		PromptVersion:     int(asInt64(r[5])),
		ProviderID:        asString(r[6]),
		ProviderName:      asString(r[7]),
		ModelName:         asString(r[8]),
		Status:            asString(r[9]),
		Error:             asString(r[10]),
		Segments:          []ArticleTranslationSegment{},
		CreatedAt:         asString(r[11]),
		UpdatedAt:         asString(r[12]),
	}
	segRows, err := db.Query(ctx, `
		SELECT id, translation_id, source_block_id, source_text_hash, source_text,
		       coalesce(translated_text,''), status, coalesce(error,''), order_index, created_at, updated_at
		FROM article_translation_segments
		WHERE translation_id = ?
		ORDER BY order_index ASC
	`, tr.ID)
	if err != nil {
		return nil, err
	}
	for _, sr := range segRows.Values {
		tr.Segments = append(tr.Segments, ArticleTranslationSegment{
			ID:             asString(sr[0]),
			TranslationID:  asString(sr[1]),
			SourceBlockID:  asString(sr[2]),
			SourceTextHash: asString(sr[3]),
			SourceText:     asString(sr[4]),
			TranslatedText: asString(sr[5]),
			Status:         asString(sr[6]),
			Error:          asString(sr[7]),
			Order:          int(asInt64(sr[8])),
			CreatedAt:      asString(sr[9]),
			UpdatedAt:      asString(sr[10]),
		})
	}
	return tr, nil
}

func (s *Store) UpsertTranslation(ctx context.Context, tr ArticleTranslation) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if _, err := tx.Execute(`
			INSERT INTO article_translations (
				id, article_id, source_id, source_content_hash, target_language, prompt_version,
				provider_id, provider_name, model_name, status, error, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				provider_id = excluded.provider_id,
				provider_name = excluded.provider_name,
				model_name = excluded.model_name,
				status = excluded.status,
				error = excluded.error,
				updated_at = excluded.updated_at
		`, tr.ID, tr.ArticleID, tr.SourceID, tr.SourceContentHash, tr.TargetLanguage, tr.PromptVersion,
			nullString(tr.ProviderID), nullString(tr.ProviderName), nullString(tr.ModelName),
			tr.Status, nullString(tr.Error), tr.CreatedAt, tr.UpdatedAt); err != nil {
			return err
		}
		if _, err := tx.Execute("DELETE FROM article_translation_segments WHERE translation_id = ?", tr.ID); err != nil {
			return err
		}
		for _, seg := range tr.Segments {
			if _, err := tx.Execute(`
				INSERT INTO article_translation_segments (
					id, translation_id, source_block_id, source_text_hash, source_text,
					translated_text, status, error, order_index, created_at, updated_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			`, seg.ID, tr.ID, seg.SourceBlockID, seg.SourceTextHash, seg.SourceText,
				nullString(seg.TranslatedText), seg.Status, nullString(seg.Error), seg.Order,
				seg.CreatedAt, seg.UpdatedAt); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) SaveTranslationSegment(ctx context.Context, seg ArticleTranslationSegment) error {
	db, err := s.conn()
	if err != nil {
		return err
	}
	result, err := db.Execute(ctx, `UPDATE article_translation_segments SET status=?, translated_text=?,error=?,updated_at=? WHERE id=? AND translation_id=?`, seg.Status, nullString(seg.TranslatedText), nullString(seg.Error), seg.UpdatedAt, seg.ID, seg.TranslationID)
	if err == nil && result.Changes == 0 {
		return fmt.Errorf("TRANSLATION_INTERRUPTED")
	}
	return err
}

func (s *Store) FinishTranslation(ctx context.Context, tr *ArticleTranslation) error {
	db, err := s.conn()
	if err != nil {
		return err
	}
	tr.Status = "failed"
	tr.Error = ""
	for _, seg := range tr.Segments {
		if seg.Status == "ready" {
			tr.Status = "ready"
		} else {
			tr.Error = "TRANSLATION_INCOMPLETE"
		}
	}
	tr.UpdatedAt = NowISO()
	_, err = db.Execute(ctx, "UPDATE article_translations SET status=?, error=?, updated_at=? WHERE id=?", tr.Status, nullString(tr.Error), tr.UpdatedAt, tr.ID)
	return err
}

func (s *Store) DeleteTranslation(ctx context.Context, id string) error {
	db, err := s.conn()
	if err != nil {
		return err
	}
	_, err = db.Execute(ctx, "DELETE FROM article_translations WHERE id = ?", id)
	return err
}
