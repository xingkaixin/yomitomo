package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

type EvidenceSearchHit struct {
	EntryID         string `json:"entryId"`
	ArticleID       string `json:"articleId"`
	ArticleTitle    string `json:"articleTitle"`
	SourceType      string `json:"sourceType"`
	AnnotationID    string `json:"annotationId"`
	AssetType       string `json:"assetType"`
	SourceCommentID string `json:"sourceCommentId,omitempty"`
	Quote           string `json:"quote"`
	Text            string `json:"text"`
	CreatedAt       string `json:"createdAt"`
}

func (s *Store) SearchReadingMemoryEvidence(ctx context.Context, query string, excludeArticleID string, limit int) ([]EvidenceSearchHit, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 20
	}
	q := strings.TrimSpace(query)
	out := make([]EvidenceSearchHit, 0, limit)

	// Query FTS5 reading_memory_evidence_fts if populated; otherwise scan annotations/comments.
	if q != "" && s.objectExists(ctx, "reading_memory_evidence_fts") && s.objectExists(ctx, "reading_memory_evidence_entries") {
		rows, err := db.Query(ctx, `
			SELECT e.id, e.article_id, a.title, a.source_type, e.target_id, e.asset_type,
			       coalesce(e.source_comment_id,''), an.anchor, e.search_text, e.source_created_at
			FROM reading_memory_evidence_fts f
			INNER JOIN reading_memory_evidence_entries e ON e.id = f.entry_id
			INNER JOIN articles a ON a.id = e.article_id
			INNER JOIN annotations an ON an.id = e.target_id
			WHERE reading_memory_evidence_fts MATCH ?
			  AND (? = '' OR e.article_id != ?)
			LIMIT ?
		`, buildFTSQuery(q), excludeArticleID, excludeArticleID, limit)
		if err == nil && len(rows.Values) > 0 {
			for _, r := range rows.Values {
				out = append(out, EvidenceSearchHit{
					EntryID:         asString(r[0]),
					ArticleID:       asString(r[1]),
					ArticleTitle:    asString(r[2]),
					SourceType:      asString(r[3]),
					AnnotationID:    asString(r[4]),
					AssetType:       asString(r[5]),
					SourceCommentID: asString(r[6]),
					Quote:           extractAnchorExact(asRawJSON(r[7])),
					Text:            asString(r[8]),
					CreatedAt:       asString(r[9]),
				})
			}
			return out, nil
		}
	}

	like := "%" + q + "%"
	rows, err := db.Query(ctx, `
		SELECT an.id, an.article_id, a.title, a.source_type, an.anchor,
		       coalesce(an.distillation_content,''), an.created_at
		FROM annotations an
		INNER JOIN articles a ON a.id = an.article_id
		WHERE (? = '' OR an.article_id != ?)
		  AND (? = '%%' OR an.anchor LIKE ? OR coalesce(an.distillation_content,'') LIKE ?)
		ORDER BY an.updated_at DESC
		LIMIT ?
	`, excludeArticleID, excludeArticleID, like, like, like, limit)
	if err == nil {
		for _, r := range rows.Values {
			annID := asString(r[0])
			quote := extractAnchorExact(asRawJSON(r[4]))
			dist := asString(r[5])
			assetType := "annotation"
			text := quote
			if dist != "" {
				assetType = "distillation"
				text = dist
			}
			out = append(out, EvidenceSearchHit{
				EntryID:      annID,
				ArticleID:    asString(r[1]),
				ArticleTitle: asString(r[2]),
				SourceType:   asString(r[3]),
				AnnotationID: annID,
				AssetType:    assetType,
				Quote:        quote,
				Text:         text,
				CreatedAt:    asString(r[6]),
			})
		}
	}
	return out, nil
}

func (s *Store) CountReadingMemoryEntries(ctx context.Context) (entries int64, vectors int64, judgments int64) {
	entries = s.countTable(ctx, "reading_memory_evidence_entries")
	vectors = s.countTable(ctx, "reading_memory_evidence_vectors")
	db, err := s.conn()
	if err == nil && s.objectExists(ctx, "annotations") {
		if rows, err := db.Query(ctx, `SELECT count(*) FROM annotations WHERE distillation_status = 'published'`); err == nil && len(rows.Values) > 0 {
			judgments = asInt64(rows.Values[0][0])
		}
	}
	return entries, vectors, judgments
}

type ReviewQueueRow struct {
	AssetType      string
	AssetID        string
	AssetVersion   string
	ArticleID      string
	ArticleTitle   string
	SourceType     string
	AnnotationID   string
	Quote          string
	JudgmentText   string
	FormedAt       string
	LastReviewedAt *string
}

func (s *Store) ListReviewQueueCandidates(ctx context.Context, limit int) ([]ReviewQueueRow, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 30
	}
	rows, err := db.Query(ctx, `
		SELECT an.id, an.article_id, a.title, a.source_type, an.anchor,
		       coalesce(an.distillation_content,''), coalesce(an.distillation_revision,'initial'),
		       coalesce(an.distillation_published_at, an.updated_at),
		       (SELECT max(rv.created_at) FROM reading_memory_reviews rv WHERE rv.asset_type = 'distillation' AND rv.asset_id = an.id)
		FROM annotations an
		INNER JOIN articles a ON a.id = an.article_id
		WHERE an.distillation_status = 'published' AND coalesce(an.distillation_content,'') != ''
		ORDER BY coalesce(an.distillation_published_at, an.updated_at) ASC
		LIMIT ?
	`, limit)
	if err != nil {
		return []ReviewQueueRow{}, nil
	}
	out := make([]ReviewQueueRow, 0, len(rows.Values))
	for _, r := range rows.Values {
		annID := asString(r[0])
		out = append(out, ReviewQueueRow{
			AssetType:      "distillation",
			AssetID:        annID,
			AssetVersion:   asString(r[6]),
			ArticleID:      asString(r[1]),
			ArticleTitle:   asString(r[2]),
			SourceType:     asString(r[3]),
			AnnotationID:   annID,
			Quote:          extractAnchorExact(asRawJSON(r[4])),
			JudgmentText:   asString(r[5]),
			FormedAt:       asString(r[7]),
			LastReviewedAt: asStringPtr(r[8]),
		})
	}
	return out, nil
}

func (s *Store) InsertReadingReview(ctx context.Context, eventID, articleID, annotationID, assetType, assetID, assetVersion, judgmentSnapshot, decision, answer string) (map[string]any, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	if eventID == "" {
		eventID = RandomID("rev")
	}
	digestBytes := sha256.Sum256([]byte(judgmentSnapshot))
	digest := hex.EncodeToString(digestBytes[:])

	var prevID any
	if rows, err := db.Query(ctx, `SELECT id FROM reading_memory_reviews WHERE asset_type = ? AND asset_id = ? AND asset_version = ? ORDER BY created_at DESC LIMIT 1`, assetType, assetID, assetVersion); err == nil && len(rows.Values) > 0 {
		prevID = asString(rows.Values[0][0])
	}

	_, err = db.Execute(ctx, `
		INSERT INTO reading_memory_reviews (
			id, article_id, annotation_id, asset_type, asset_id, asset_version,
			judgment_snapshot, judgment_digest, previous_review_id, decision, answer, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, eventID, articleID, annotationID, assetType, assetID, assetVersion, judgmentSnapshot, digest, prevID, decision, answer, now)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":               eventID,
		"articleId":        articleID,
		"annotationId":     annotationID,
		"assetType":        assetType,
		"assetId":          assetID,
		"assetVersion":     assetVersion,
		"judgmentSnapshot": judgmentSnapshot,
		"decision":         decision,
		"answer":           answer,
		"createdAt":        now,
	}, nil
}

func (s *Store) ListReadingReviewHistory(ctx context.Context, assetType, assetID string, limit int) ([]map[string]any, error) {
	db, err := s.conn()
	if err != nil {
		return []map[string]any{}, err
	}
	if !s.objectExists(ctx, "reading_memory_reviews") {
		return []map[string]any{}, nil
	}
	if limit <= 0 {
		limit = 20
	}
	rows, err := db.Query(ctx, `
		SELECT id, article_id, annotation_id, asset_type, asset_id, asset_version,
		       judgment_snapshot, decision, answer, created_at
		FROM reading_memory_reviews
		WHERE asset_type = ? AND asset_id = ?
		ORDER BY created_at DESC LIMIT ?
	`, assetType, assetID, limit)
	if err != nil {
		return []map[string]any{}, nil
	}
	out := make([]map[string]any, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, map[string]any{
			"id":               asString(r[0]),
			"articleId":        asString(r[1]),
			"annotationId":     asString(r[2]),
			"assetType":        asString(r[3]),
			"assetId":          asString(r[4]),
			"assetVersion":     asString(r[5]),
			"judgmentSnapshot": asString(r[6]),
			"decision":         asString(r[7]),
			"answer":           asString(r[8]),
			"createdAt":        asString(r[9]),
		})
	}
	return out, nil
}
