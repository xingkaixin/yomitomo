package store

import (
	"context"
	"fmt"

	"github.com/egoist/mygo/plugins/sqlite"
)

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
		WHERE article_id = ? AND source_id = ?
	`
	args := []any{articleID, sourceID}
	if targetLanguage != "" {
		sqlStr += ` AND target_language = ?`
		args = append(args, targetLanguage)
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
	if err == nil {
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
		for _, seg := range tr.Segments {
			if _, err := tx.Execute(`
				INSERT INTO article_translation_segments (
					id, translation_id, source_block_id, source_text_hash, source_text,
					translated_text, status, error, order_index, created_at, updated_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(translation_id, source_block_id) DO UPDATE SET
					source_text_hash = excluded.source_text_hash,
					source_text = excluded.source_text,
					translated_text = excluded.translated_text,
					status = excluded.status,
					error = excluded.error,
					order_index = excluded.order_index,
					updated_at = excluded.updated_at
			`, seg.ID, tr.ID, seg.SourceBlockID, seg.SourceTextHash, seg.SourceText,
				nullString(seg.TranslatedText), seg.Status, nullString(seg.Error), seg.Order,
				seg.CreatedAt, seg.UpdatedAt); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) DeleteCurrentTranslation(ctx context.Context, articleID, sourceID, targetLanguage string) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	if sourceID == "" {
		sourceID = "article"
	}
	if targetLanguage != "" {
		_, err = db.Execute(ctx, `DELETE FROM article_translations WHERE article_id = ? AND source_id = ? AND target_language = ?`, articleID, sourceID, targetLanguage)
	} else {
		_, err = db.Execute(ctx, `DELETE FROM article_translations WHERE article_id = ? AND source_id = ?`, articleID, sourceID)
	}
	return err
}
