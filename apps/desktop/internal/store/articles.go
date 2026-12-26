package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

type AnnotationDistillationConflictError struct {
	AnnotationID      string
	ExpectedUpdatedAt *string
	StoredUpdatedAt   *string
}

func (e *AnnotationDistillationConflictError) Error() string {
	return "ANNOTATION_DISTILLATION_CONFLICT"
}

type CommentParentNotFoundError struct {
	ReplyTo string
}

func (e *CommentParentNotFoundError) Error() string {
	return "COMMENT_PARENT_NOT_FOUND"
}

func (s *Store) FindArticleByURLOrCanonical(ctx context.Context, rawURL string) (*ArticleRecord, error) {
	db, err := s.conn()
	if err != nil || !s.objectExists(ctx, "articles") {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		SELECT id FROM articles
		WHERE source_type = 'web' AND (canonical_url = ? OR url = ?)
		ORDER BY created_at ASC LIMIT 2
	`, rawURL, rawURL)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	return s.GetArticle(ctx, asString(rows.Values[0][0]))
}

func (s *Store) FindArticleByContentHash(ctx context.Context, sourceType, contentHash string) (*ArticleRecord, error) {
	db, err := s.conn()
	if err != nil || !s.objectExists(ctx, "articles") {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		SELECT id FROM articles WHERE source_type = ? AND content_hash = ? LIMIT 1
	`, sourceType, contentHash)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	return s.GetArticle(ctx, asString(rows.Values[0][0]))
}

func (s *Store) SaveArticleSiteIcon(ctx context.Context, articleID, iconURL string) error {
	if s.readOnly {
		return nil
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	_, err = db.Execute(ctx, `UPDATE articles SET site_icon_url = ? WHERE id = ?`, iconURL, articleID)
	return err
}

func (s *Store) UpdateArticleEbookFormat(ctx context.Context, articleID, format string) (*ArticleSummaryRecord, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `SELECT ebook_metadata FROM articles WHERE id = ?`, articleID)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	meta := map[string]any{}
	if raw := asRawJSON(rows.Values[0][0]); len(raw) > 0 {
		_ = json.Unmarshal(raw, &meta)
	}
	meta["format"] = format
	b, _ := json.Marshal(meta)
	now := NowISO()
	if _, err := db.Execute(ctx, `UPDATE articles SET ebook_metadata = ?, updated_at = ? WHERE id = ?`, string(b), now, articleID); err != nil {
		return nil, err
	}
	return s.GetArticleSummary(ctx, articleID)
}

func (s *Store) ListAllArticleSummaries(ctx context.Context) ([]ArticleSummaryRecord, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	if !s.objectExists(ctx, "articles") {
		return []ArticleSummaryRecord{}, nil
	}
	countsByArticle, err := s.readAllArticleCounts(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		SELECT a.id, a.url, a.canonical_url, a.source_type, a.title,
		       a.byline, a.excerpt, a.site_name, a.site_icon_url, b.lead_image_url,
		       a.theme_color, a.content_hash, a.reading_progress,
		       a.ebook_metadata, a.pdf_metadata, a.text_metadata,
		       a.created_at, a.updated_at
		FROM articles a
		LEFT JOIN article_bodies b ON b.article_id = a.id
		ORDER BY a.updated_at DESC
	`)
	if err != nil {
		return nil, err
	}
	out := make([]ArticleSummaryRecord, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, rowToArticleSummary(r, countsByArticle[asString(r[0])]))
	}
	return out, nil
}

func (s *Store) GetArticleSummary(ctx context.Context, articleID string) (*ArticleSummaryRecord, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		SELECT a.id, a.url, a.canonical_url, a.source_type, a.title,
		       a.byline, a.excerpt, a.site_name, a.site_icon_url, b.lead_image_url,
		       a.theme_color, a.content_hash, a.reading_progress,
		       a.ebook_metadata, a.pdf_metadata, a.text_metadata,
		       a.created_at, a.updated_at
		FROM articles a
		LEFT JOIN article_bodies b ON b.article_id = a.id
		WHERE a.id = ?
	`, articleID)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	counts, _ := s.readArticleCounts(ctx, articleID)
	rec := rowToArticleSummary(rows.Values[0], counts)
	return &rec, nil
}

func (s *Store) GetArticle(ctx context.Context, articleID string) (*ArticleRecord, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		SELECT a.id, a.url, a.canonical_url, a.source_type, a.title,
		       a.byline, a.excerpt, a.site_name, a.site_icon_url, b.lead_image_url,
		       a.theme_color, b.content_html, a.content_hash, a.reading_progress,
		       b.focus_co_reading_plan, a.reader_chat_state,
		       a.ebook_metadata, b.ebook_chapters, b.ebook_index,
		       a.pdf_metadata, a.text_metadata, a.created_at, a.updated_at
		FROM articles a
		LEFT JOIN article_bodies b ON b.article_id = a.id
		WHERE a.id = ?
	`, articleID)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	r := rows.Values[0]
	anns, err := s.readArticleAnnotations(ctx, articleID)
	if err != nil {
		return nil, err
	}
	sourceType := asString(r[3])
	if sourceType == "" {
		sourceType = "web"
	}
	rec := &ArticleRecord{
		ID:                 asString(r[0]),
		URL:                asString(r[1]),
		CanonicalURL:       asString(r[2]),
		SourceType:         sourceType,
		Title:              asString(r[4]),
		Byline:             asString(r[5]),
		Excerpt:            asString(r[6]),
		SiteName:           asString(r[7]),
		SiteIconURL:        asString(r[8]),
		LeadImageURL:       asString(r[9]),
		ThemeColor:         asString(r[10]),
		ContentHTML:        asString(r[11]),
		ContentHash:        asString(r[12]),
		ReadingProgress:    asRawJSON(r[13]),
		FocusCoReadingPlan: asRawJSON(r[14]),
		ReaderChatState:    sanitizeReaderChatState(asRawJSON(r[15])),
		Annotations:        anns,
		CreatedAt:          asString(r[21]),
		UpdatedAt:          asString(r[22]),
	}
	switch sourceType {
	case "ebook":
		meta := asRawJSON(r[16])
		chaps := asRawJSON(r[17])
		if len(chaps) == 0 {
			chaps = json.RawMessage(`[]`)
		}
		if len(meta) > 0 {
			rec.Ebook = &EbookFull{Metadata: meta, Chapters: chaps, Index: asRawJSON(r[18])}
		}
	case "pdf":
		if meta := asRawJSON(r[19]); len(meta) > 0 {
			rec.Pdf = &PdfPayload{Metadata: meta}
		}
	case "text":
		if meta := asRawJSON(r[20]); len(meta) > 0 {
			rec.Text = meta
		} else {
			rec.Text = json.RawMessage(`{"format":"plain"}`)
		}
	}
	return rec, nil
}

func (s *Store) GetArticleCover(ctx context.Context, articleID string) (string, error) {
	db, err := s.conn()
	if err != nil {
		return "", err
	}
	rows, err := db.Query(ctx, `SELECT coalesce(lead_image_url,'') FROM article_bodies WHERE article_id = ?`, articleID)
	if err != nil || len(rows.Values) == 0 {
		return "", err
	}
	return asString(rows.Values[0][0]), nil
}

func (s *Store) GetArticleSiteIcon(ctx context.Context, articleID string) (string, error) {
	db, err := s.conn()
	if err != nil {
		return "", err
	}
	rows, err := db.Query(ctx, `SELECT coalesce(site_icon_url,'') FROM articles WHERE id = ?`, articleID)
	if err != nil || len(rows.Values) == 0 {
		return "", err
	}
	return asString(rows.Values[0][0]), nil
}

func (s *Store) DeleteArticle(ctx context.Context, articleID string) error {
	if s.readOnly {
		return fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return err
	}
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		_, _ = tx.Execute(`DELETE FROM collection_members WHERE member_kind = 'article' AND member_id = ?`, articleID)
		_, _ = tx.Execute(`DELETE FROM library_pins WHERE target_kind = 'article' AND target_id = ?`, articleID)
		_, err := tx.Execute(`DELETE FROM articles WHERE id = ?`, articleID)
		return err
	})
	if err == nil {
		s.DeleteSourceAssets(articleID)
	}
	return err
}

func (s *Store) UpsertArticle(ctx context.Context, rec ArticleRecord) (*ArticleSummaryRecord, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	if rec.CreatedAt == "" {
		rec.CreatedAt = now
	}
	if rec.UpdatedAt == "" {
		rec.UpdatedAt = now
	}
	var ebookMeta, ebookChapters, ebookIndex, pdfMeta, textMeta any
	if rec.Ebook != nil {
		ebookMeta = nullRawJSON(rec.Ebook.Metadata)
		ebookChapters = nullRawJSON(rec.Ebook.Chapters)
		ebookIndex = nullRawJSON(rec.Ebook.Index)
	}
	if rec.Pdf != nil {
		pdfMeta = nullRawJSON(rec.Pdf.Metadata)
	}
	if len(rec.Text) > 0 {
		textMeta = string(rec.Text)
	}
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if _, err := tx.Execute(`
			INSERT INTO articles (
				id, url, canonical_url, source_type, title, byline, excerpt, site_name,
				site_icon_url, theme_color, content_hash, ebook_metadata, pdf_metadata,
				text_metadata, reading_progress, reader_chat_state, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				url = excluded.url, canonical_url = excluded.canonical_url,
				source_type = excluded.source_type, title = excluded.title,
				byline = excluded.byline, excerpt = excluded.excerpt,
				site_name = excluded.site_name, site_icon_url = excluded.site_icon_url,
				theme_color = excluded.theme_color, content_hash = excluded.content_hash,
				ebook_metadata = excluded.ebook_metadata, pdf_metadata = excluded.pdf_metadata,
				text_metadata = excluded.text_metadata, updated_at = excluded.updated_at
		`, rec.ID, rec.URL, rec.CanonicalURL, rec.SourceType, rec.Title,
			nullString(rec.Byline), nullString(rec.Excerpt), nullString(rec.SiteName),
			nullString(rec.SiteIconURL), nullString(rec.ThemeColor), rec.ContentHash,
			ebookMeta, pdfMeta, textMeta, nullRawJSON(rec.ReadingProgress),
			nullRawJSON(rec.ReaderChatState), rec.CreatedAt, rec.UpdatedAt); err != nil {
			return err
		}
		_, err := tx.Execute(`
			INSERT INTO article_bodies (article_id, lead_image_url, content_html, ebook_chapters, ebook_index, focus_co_reading_plan)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(article_id) DO UPDATE SET
				lead_image_url = excluded.lead_image_url,
				content_html = excluded.content_html,
				ebook_chapters = excluded.ebook_chapters,
				ebook_index = excluded.ebook_index
		`, rec.ID, nullString(rec.LeadImageURL), nullString(rec.ContentHTML), ebookChapters, ebookIndex, nullRawJSON(rec.FocusCoReadingPlan))
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetArticleSummary(ctx, rec.ID)
}

func (s *Store) SaveReadingProgress(ctx context.Context, articleID string, progress json.RawMessage) (string, error) {
	if s.readOnly {
		return "", fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return "", err
	}
	var position struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(progress, &position) != nil || (position.Kind != "scroll" && position.Kind != "page" && position.Kind != "chapter") {
		return "", fmt.Errorf("invalid reading progress")
	}
	now := NowISO()
	_, err = db.Execute(ctx, `UPDATE articles SET reading_progress = ?, updated_at = ? WHERE id = ?`, string(progress), now, articleID)
	return now, err
}

func (s *Store) SaveReaderChatState(ctx context.Context, articleID string, state json.RawMessage) (string, error) {
	if s.readOnly {
		return "", fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return "", err
	}
	now := NowISO()
	_, err = db.Execute(ctx, `UPDATE articles SET reader_chat_state = ?, updated_at = ? WHERE id = ?`, nullRawJSON(state), now, articleID)
	return now, err
}

func (s *Store) MergeReaderChatState(ctx context.Context, articleID string, incoming json.RawMessage) (json.RawMessage, string, error) {
	if len(incoming) == 0 || string(incoming) == "null" {
		upd, err := s.SaveReaderChatState(ctx, articleID, nil)
		return nil, upd, err
	}
	existingArt, _ := s.GetArticle(ctx, articleID)
	if existingArt == nil || len(existingArt.ReaderChatState) == 0 {
		upd, err := s.SaveReaderChatState(ctx, articleID, incoming)
		return incoming, upd, err
	}
	type chatMsg struct {
		ID                string          `json:"id"`
		Role              string          `json:"role"`
		Content           string          `json:"content"`
		AssistantID       string          `json:"assistantId,omitempty"`
		AssistantProgress json.RawMessage `json:"assistantProgress,omitempty"`
		Context           json.RawMessage `json:"context,omitempty"`
		CreatedAt         string          `json:"createdAt"`
	}
	type chatSession struct {
		ID        string    `json:"id"`
		ArticleID string    `json:"articleId"`
		Title     string    `json:"title,omitempty"`
		CreatedAt string    `json:"createdAt"`
		UpdatedAt string    `json:"updatedAt"`
		Messages  []chatMsg `json:"messages"`
	}
	type chatState struct {
		ArticleID           string        `json:"articleId"`
		ActiveSessionID     string        `json:"activeSessionId"`
		SelectedAssistantID string        `json:"selectedAssistantId,omitempty"`
		Sessions            []chatSession `json:"sessions"`
		CreatedAt           string        `json:"createdAt"`
		UpdatedAt           string        `json:"updatedAt"`
	}
	var prev, next chatState
	if json.Unmarshal(existingArt.ReaderChatState, &prev) != nil || json.Unmarshal(incoming, &next) != nil {
		upd, err := s.SaveReaderChatState(ctx, articleID, incoming)
		return incoming, upd, err
	}
	// Preserve any server-published assistant messages that the renderer didn't have in memory yet.
	prevBySess := make(map[string]chatSession, len(prev.Sessions))
	for _, s0 := range prev.Sessions {
		prevBySess[s0.ID] = s0
	}
	for i := range next.Sessions {
		ns := &next.Sessions[i]
		ps, ok := prevBySess[ns.ID]
		if !ok {
			continue
		}
		seen := make(map[string]bool, len(ns.Messages))
		for _, m := range ns.Messages {
			seen[m.ID] = true
		}
		for _, pm := range ps.Messages {
			if pm.Role == "assistant" && !seen[pm.ID] {
				ns.Messages = append(ns.Messages, pm)
			}
		}
	}
	mergedBytes, _ := json.Marshal(next)
	upd, err := s.SaveReaderChatState(ctx, articleID, mergedBytes)
	return mergedBytes, upd, err
}

func (s *Store) SelectReaderChatAssistant(ctx context.Context, articleID, selectedAssistantID, initialSessionID string) (json.RawMessage, string, error) {
	art, err := s.GetArticle(ctx, articleID)
	if err != nil {
		return nil, "", err
	}
	now := NowISO()
	var state map[string]any
	if art != nil && len(art.ReaderChatState) > 0 {
		_ = json.Unmarshal(art.ReaderChatState, &state)
	}
	if state == nil {
		sessID := initialSessionID
		if sessID == "" {
			sessID = RandomID("chat_session")
		}
		state = map[string]any{
			"articleId":       articleID,
			"activeSessionId": sessID,
			"sessions": []map[string]any{{
				"id":        sessID,
				"articleId": articleID,
				"createdAt": now,
				"updatedAt": now,
				"messages":  []any{},
			}},
			"createdAt": now,
			"updatedAt": now,
		}
	}
	if selectedAssistantID == "" {
		delete(state, "selectedAssistantId")
	} else {
		state["selectedAssistantId"] = selectedAssistantID
	}
	state["updatedAt"] = now
	b, _ := json.Marshal(state)
	upd, err := s.SaveReaderChatState(ctx, articleID, b)
	return b, upd, err
}

func (s *Store) UpdateArticleMetadata(ctx context.Context, articleID string, title *string, byline *string) (*ArticleSummaryRecord, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	rows, err := db.Query(ctx, `SELECT source_type, ebook_metadata, pdf_metadata FROM articles WHERE id = ?`, articleID)
	if err != nil || len(rows.Values) == 0 {
		return nil, err
	}
	srcType := asString(rows.Values[0][0])
	ebookMeta := asRawJSON(rows.Values[0][1])
	pdfMeta := asRawJSON(rows.Values[0][2])

	if srcType == "ebook" && title != nil && len(ebookMeta) > 0 {
		var m map[string]any
		if json.Unmarshal(ebookMeta, &m) == nil {
			m["displayTitle"] = strings.TrimSpace(*title)
			if b, err := json.Marshal(m); err == nil {
				ebookMeta = b
			}
		}
	}
	if srcType == "pdf" && byline != nil && len(pdfMeta) > 0 {
		var m map[string]any
		if json.Unmarshal(pdfMeta, &m) == nil {
			trimmed := strings.TrimSpace(*byline)
			if trimmed == "" {
				delete(m, "author")
			} else {
				m["author"] = trimmed
			}
			if b, err := json.Marshal(m); err == nil {
				pdfMeta = b
			}
		}
	}

	if title != nil && byline != nil {
		_, err = db.Execute(ctx, `UPDATE articles SET title = ?, byline = ?, ebook_metadata = ?, pdf_metadata = ?, updated_at = ? WHERE id = ?`,
			strings.TrimSpace(*title), nullString(strings.TrimSpace(*byline)), nullRawJSON(ebookMeta), nullRawJSON(pdfMeta), now, articleID)
	} else if title != nil {
		_, err = db.Execute(ctx, `UPDATE articles SET title = ?, ebook_metadata = ?, updated_at = ? WHERE id = ?`,
			strings.TrimSpace(*title), nullRawJSON(ebookMeta), now, articleID)
	} else if byline != nil {
		_, err = db.Execute(ctx, `UPDATE articles SET byline = ?, pdf_metadata = ?, updated_at = ? WHERE id = ?`,
			nullString(strings.TrimSpace(*byline)), nullRawJSON(pdfMeta), now, articleID)
	}
	if err != nil {
		return nil, err
	}
	return s.GetArticleSummary(ctx, articleID)
}

func (s *Store) SaveAnnotation(ctx context.Context, articleID string, ann AnnotationRecord) (*ArticleSummaryRecord, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	if ann.CreatedAt == "" {
		ann.CreatedAt = now
	}
	if ann.UpdatedAt == "" {
		ann.UpdatedAt = now
	}
	authorKind := "user"
	var agentID, agentUser, agentNick, agentColor any
	var userID, userUser, userNick, userColor any
	if ann.Author.Kind == "agent" {
		authorKind = "ai"
		agentID = nullString(ann.Author.AgentID)
		agentUser = nullString(ann.Author.Username)
		agentNick = nullString(ann.Author.Nickname)
		agentColor = nullString(ann.Author.AnnotationColor)
	} else {
		userID = nullString(ann.Author.UserID)
		userUser = nullString(ann.Author.Username)
		userNick = nullString(ann.Author.Nickname)
		userColor = nullString(ann.Author.AnnotationColor)
	}
	var distStatus, distContent, distPub, distUpd, distSessions any
	if ann.Distillation != nil {
		distStatus = nullString(ann.Distillation.Status)
		distContent = nullString(ann.Distillation.Content)
		distPub = nullString(ann.Distillation.PublishedAt)
		distUpd = nullString(ann.Distillation.UpdatedAt)
		distSessions = nullRawJSON(ann.Distillation.ReviewSessions)
	}
	var shouldShow any
	if ann.ShouldShow != nil {
		shouldShow = boolToInt(*ann.ShouldShow)
	}
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if existingRows, qErr := tx.Query(`SELECT article_id FROM annotations WHERE id = ?`, ann.ID); qErr == nil && len(existingRows.Values) > 0 {
			if asString(existingRows.Values[0][0]) != articleID {
				return errAnnotationWrongArticle
			}
		}
		distRev := RandomHex(16)
		if _, err := tx.Execute(`
			INSERT INTO annotations (
				id, article_id, anchor, author, annotation_type, reading_intent, move_type, why_here,
				evidence_used, confidence, should_show, color,
				agent_id, agent_username, agent_nickname, agent_avatar, agent_annotation_color,
				user_id, user_username, user_nickname, user_avatar, user_annotation_color,
				distillation_status, distillation_content, distillation_published_at,
				distillation_updated_at, distillation_revision, distillation_review_sessions,
				created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				anchor = excluded.anchor,
				color = excluded.color,
				distillation_status = excluded.distillation_status,
				distillation_content = excluded.distillation_content,
				distillation_published_at = excluded.distillation_published_at,
				distillation_updated_at = excluded.distillation_updated_at,
				distillation_revision = CASE
					WHEN coalesce(annotations.distillation_content,'') != coalesce(excluded.distillation_content,'') THEN excluded.distillation_revision
					ELSE annotations.distillation_revision
				END,
				distillation_review_sessions = excluded.distillation_review_sessions,
				updated_at = excluded.updated_at
		`, ann.ID, articleID, string(ann.Anchor), authorKind,
			nullString(ann.AnnotationType), nullString(ann.ReadingIntent), nullString(ann.MoveType), nullString(ann.WhyHere),
			nullRawJSON(ann.EvidenceUsed), nullString(ann.Confidence), shouldShow, ann.Color,
			agentID, agentUser, agentNick, nil, agentColor,
			userID, userUser, userNick, nil, userColor,
			distStatus, distContent, distPub, distUpd, distRev, distSessions, ann.CreatedAt, ann.UpdatedAt); err != nil {
			return err
		}
		existingCmtRev := map[string]struct {
			content string
			rev     string
		}{}
		if cRows, qErr := tx.Query(`SELECT id, content, coalesce(asset_revision,'') FROM comments WHERE annotation_id = ?`, ann.ID); qErr == nil {
			for _, cr := range cRows.Values {
				existingCmtRev[asString(cr[0])] = struct {
					content string
					rev     string
				}{content: asString(cr[1]), rev: asString(cr[2])}
			}
		}
		_, _ = tx.Execute(`DELETE FROM comments WHERE annotation_id = ?`, ann.ID)
		keepIDs := map[string]bool{}
		for _, cmt := range ann.Comments {
			keepIDs[cmt.ID] = true
			rev := RandomHex(16)
			if prev, ok := existingCmtRev[cmt.ID]; ok && prev.content == cmt.Content && prev.rev != "" {
				rev = prev.rev
			}
			if err := upsertCommentTx(tx, ann.ID, cmt, rev); err != nil {
				return err
			}
		}
		for oldID := range existingCmtRev {
			if !keepIDs[oldID] {
				_, _ = tx.Execute(`DELETE FROM reading_memory_reviews WHERE asset_type = 'comment' AND asset_id = ?`, oldID)
			}
		}
		if ann.Distillation == nil || ann.Distillation.Status != "published" {
			_, _ = tx.Execute(`DELETE FROM reading_memory_reviews WHERE asset_type = 'distillation' AND asset_id = ?`, ann.ID)
		}
		_, err := tx.Execute(`UPDATE articles SET updated_at = ? WHERE id = ?`, now, articleID)
		return err
	})
	if err == errAnnotationWrongArticle {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.GetArticleSummary(ctx, articleID)
}

var errAnnotationWrongArticle = fmt.Errorf("annotation belongs to different article")

func (s *Store) SaveAnnotationColor(ctx context.Context, articleID, annotationID, color string) (*ArticleSummaryRecord, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if _, err := tx.Execute(`
			UPDATE annotations
			SET color = ?, user_annotation_color = NULL, agent_annotation_color = NULL, updated_at = ?
			WHERE id = ? AND article_id = ?
		`, color, now, annotationID, articleID); err != nil {
			return err
		}
		_, err := tx.Execute(`UPDATE articles SET updated_at = ? WHERE id = ?`, now, articleID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetArticleSummary(ctx, articleID)
}

func (s *Store) SaveAnnotationDistillation(ctx context.Context, articleID, annotationID string, dist *AnnotationDistillation, checkExpected bool, expectedUpdatedAt *string) (*ArticleSummaryRecord, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	var status, content, pubAt, updAt, sessions any
	newContent := ""
	if dist != nil {
		status = nullString(dist.Status)
		content = nullString(dist.Content)
		newContent = dist.Content
		pubAt = nullString(dist.PublishedAt)
		updAt = dist.UpdatedAt
		if dist.UpdatedAt == "" {
			updAt = now
		}
		sessions = nullRawJSON(dist.ReviewSessions)
	}
	var conflictErr error
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		rows, qErr := tx.Query(`SELECT distillation_updated_at, coalesce(distillation_content,''), coalesce(distillation_revision,'') FROM annotations WHERE id = ? AND article_id = ?`, annotationID, articleID)
		if qErr != nil || len(rows.Values) == 0 {
			return qErr
		}
		storedUpd := asStringPtr(rows.Values[0][0])
		storedContent := asString(rows.Values[0][1])
		storedRev := asString(rows.Values[0][2])
		if checkExpected {
			expVal := ""
			if expectedUpdatedAt != nil {
				expVal = *expectedUpdatedAt
			}
			curVal := ""
			if storedUpd != nil {
				curVal = *storedUpd
			}
			if expVal != curVal {
				conflictErr = &AnnotationDistillationConflictError{
					AnnotationID:      annotationID,
					ExpectedUpdatedAt: expectedUpdatedAt,
					StoredUpdatedAt:   storedUpd,
				}
				return conflictErr
			}
		}
		rev := storedRev
		if rev == "" || storedContent != newContent {
			rev = RandomHex(16)
		}
		if _, err := tx.Execute(`
			UPDATE annotations SET
				distillation_status = ?, distillation_content = ?, distillation_published_at = ?,
				distillation_updated_at = ?, distillation_revision = ?, distillation_review_sessions = ?, updated_at = ?
			WHERE id = ? AND article_id = ?
		`, status, content, pubAt, updAt, rev, sessions, now, annotationID, articleID); err != nil {
			return err
		}
		if dist == nil || dist.Status != "published" {
			_, _ = tx.Execute(`DELETE FROM reading_memory_reviews WHERE asset_type = 'distillation' AND asset_id = ?`, annotationID)
		}
		_, err := tx.Execute(`UPDATE articles SET updated_at = ? WHERE id = ?`, now, articleID)
		return err
	})
	if conflictErr != nil {
		return nil, conflictErr
	}
	if err != nil {
		return nil, err
	}
	return s.GetArticleSummary(ctx, articleID)
}

func (s *Store) DeleteAnnotation(ctx context.Context, articleID, annotationID string) (*ArticleSummaryRecord, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		_, _ = tx.Execute(`DELETE FROM reading_memory_reviews WHERE annotation_id = ?`, annotationID)
		if _, err := tx.Execute(`DELETE FROM annotations WHERE id = ? AND article_id = ?`, annotationID, articleID); err != nil {
			return err
		}
		_, err := tx.Execute(`UPDATE articles SET updated_at = ? WHERE id = ?`, now, articleID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetArticleSummary(ctx, articleID)
}

func (s *Store) SaveComment(ctx context.Context, articleID, annotationID string, cmt CommentRecord) (*ArticleSummaryRecord, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	if cmt.CreatedAt == "" {
		cmt.CreatedAt = now
	}
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		if cmt.ReplyTo != "" {
			pRows, pErr := tx.Query(`SELECT 1 FROM comments WHERE id = ? AND annotation_id = ? LIMIT 1`, cmt.ReplyTo, annotationID)
			if pErr != nil {
				return pErr
			}
			if len(pRows.Values) == 0 {
				return &CommentParentNotFoundError{ReplyTo: cmt.ReplyTo}
			}
		}
		rev := RandomHex(16)
		if existing, qErr := tx.Query(`SELECT annotation_id, content, coalesce(asset_revision,'') FROM comments WHERE id = ? LIMIT 1`, cmt.ID); qErr == nil && len(existing.Values) > 0 {
			if asString(existing.Values[0][0]) != annotationID {
				return fmt.Errorf("IPC_INVALID_ARGS: comment id belongs to another annotation")
			}
			if asString(existing.Values[0][1]) == cmt.Content && asString(existing.Values[0][2]) != "" {
				rev = asString(existing.Values[0][2])
			}
		}
		if err := upsertCommentTx(tx, annotationID, cmt, rev); err != nil {
			return err
		}
		_, _ = tx.Execute(`UPDATE annotations SET updated_at = ? WHERE id = ?`, now, annotationID)
		_, err := tx.Execute(`UPDATE articles SET updated_at = ? WHERE id = ?`, now, articleID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetArticleSummary(ctx, articleID)
}

func (s *Store) DeleteComment(ctx context.Context, articleID, annotationID, commentID string) (*ArticleSummaryRecord, error) {
	if s.readOnly {
		return nil, fmt.Errorf("database is read-only")
	}
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	now := NowISO()
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		// BFS to recursively remove the comment and all its reply_to descendants.
		rows, qErr := tx.Query(`SELECT id, coalesce(reply_to,'') FROM comments WHERE annotation_id = ?`, annotationID)
		if qErr != nil {
			return qErr
		}
		children := map[string][]string{}
		for _, r := range rows.Values {
			cid := asString(r[0])
			parent := asString(r[1])
			if parent != "" {
				children[parent] = append(children[parent], cid)
			}
		}
		toDelete := []string{commentID}
		seen := map[string]bool{commentID: true}
		for i := 0; i < len(toDelete); i++ {
			for _, child := range children[toDelete[i]] {
				if !seen[child] {
					seen[child] = true
					toDelete = append(toDelete, child)
				}
			}
		}
		for _, id := range toDelete {
			_, _ = tx.Execute(`DELETE FROM reading_memory_reviews WHERE asset_type = 'comment' AND asset_id = ?`, id)
			if _, err := tx.Execute(`DELETE FROM comments WHERE id = ? AND annotation_id = ?`, id, annotationID); err != nil {
				return err
			}
		}
		_, _ = tx.Execute(`UPDATE annotations SET updated_at = ? WHERE id = ?`, now, annotationID)
		_, err := tx.Execute(`UPDATE articles SET updated_at = ? WHERE id = ?`, now, articleID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetArticleSummary(ctx, articleID)
}

func upsertCommentTx(tx *sqlite.Tx, annotationID string, cmt CommentRecord, assetRevision string) error {
	authorKind := "user"
	var agentID, agentUser, agentNick, agentColor any
	var userID, userUser, userNick, userColor any
	if cmt.Author.Kind == "agent" {
		authorKind = "ai"
		agentID = nullString(cmt.Author.AgentID)
		agentUser = nullString(cmt.Author.Username)
		agentNick = nullString(cmt.Author.Nickname)
		agentColor = nullString(cmt.Author.AnnotationColor)
	} else {
		userID = nullString(cmt.Author.UserID)
		userUser = nullString(cmt.Author.Username)
		userNick = nullString(cmt.Author.Nickname)
		userColor = nullString(cmt.Author.AnnotationColor)
	}
	if assetRevision == "" {
		assetRevision = RandomHex(16)
	}
	var pending any
	if cmt.Pending {
		pending = 1
	}
	_, err := tx.Execute(`
		INSERT INTO comments (
			id, annotation_id, author, content, asset_revision, created_at, reply_to,
			agent_id, agent_username, agent_nickname, agent_avatar, agent_annotation_color,
			reading_intent, review_label, assistant_progress,
			user_id, user_username, user_nickname, user_avatar, user_annotation_color, pending
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			content = excluded.content,
			asset_revision = excluded.asset_revision,
			reading_intent = excluded.reading_intent,
			review_label = excluded.review_label,
			assistant_progress = excluded.assistant_progress,
			pending = excluded.pending
	`, cmt.ID, annotationID, authorKind, cmt.Content, assetRevision, cmt.CreatedAt, nullString(cmt.ReplyTo),
		agentID, agentUser, agentNick, agentColor,
		nullString(cmt.ReadingIntent), nullString(cmt.ReviewLabel), nullRawJSON(cmt.AssistantProgress),
		userID, userUser, userNick, userColor, pending)
	return err
}

func (s *Store) readArticleAnnotations(ctx context.Context, articleID string) ([]AnnotationRecord, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	annRows, err := db.Query(ctx, `
		SELECT id, anchor, author, annotation_type, reading_intent, move_type, why_here,
		       evidence_used, confidence, should_show, color,
		       agent_id, agent_username, agent_nickname, agent_avatar, agent_annotation_color,
		       user_id, user_username, user_nickname, user_avatar, user_annotation_color,
		       distillation_status, distillation_content, distillation_published_at,
		       distillation_updated_at, distillation_review_sessions, created_at, updated_at
		FROM annotations WHERE article_id = ? ORDER BY created_at ASC
	`, articleID)
	if err != nil {
		return nil, err
	}
	out := make([]AnnotationRecord, 0, len(annRows.Values))
	byID := make(map[string]int, len(annRows.Values))
	for _, r := range annRows.Values {
		id := asString(r[0])
		anchor := asRawJSON(r[1])
		if len(anchor) == 0 {
			anchor = json.RawMessage(`{"exact":"","prefix":"","suffix":"","start":0,"end":0}`)
		}
		ann := AnnotationRecord{
			ID:             id,
			Anchor:         anchor,
			Author:         rowToAuthorRef(id, r[2], r[11], r[12], r[13], r[14], r[15], r[16], r[17], r[18], r[19], r[20]),
			AnnotationType: asString(r[3]),
			ReadingIntent:  asString(r[4]),
			MoveType:       asString(r[5]),
			WhyHere:        asString(r[6]),
			EvidenceUsed:   asRawJSON(r[7]),
			Confidence:     asString(r[8]),
			ShouldShow:     asBoolPtr(r[9]),
			Color:          asString(r[10]),
			Comments:       []CommentRecord{},
			CreatedAt:      asString(r[26]),
			UpdatedAt:      asString(r[27]),
		}
		dStatus := asString(r[21])
		dContent := asString(r[22])
		if dStatus == "published" || dStatus == "unpublished" || dContent != "" {
			if dStatus == "" {
				dStatus = "unpublished"
			}
			ann.Distillation = &AnnotationDistillation{
				Status:         dStatus,
				Content:        dContent,
				PublishedAt:    asString(r[23]),
				UpdatedAt:      asString(r[24]),
				ReviewSessions: asRawJSON(r[25]),
			}
		}
		byID[id] = len(out)
		out = append(out, ann)
	}
	if len(out) == 0 {
		return out, nil
	}
	cmtRows, err := db.Query(ctx, `
		SELECT c.id, c.annotation_id, c.author, c.content, c.created_at, c.reply_to,
		       c.agent_id, c.agent_username, c.agent_nickname, c.agent_avatar, c.agent_annotation_color,
		       c.reading_intent, c.review_label, c.assistant_progress,
		       c.user_id, c.user_username, c.user_nickname, c.user_avatar, c.user_annotation_color, c.pending
		FROM comments c
		INNER JOIN annotations a ON a.id = c.annotation_id
		WHERE a.article_id = ?
		ORDER BY c.created_at ASC
	`, articleID)
	if err != nil {
		return nil, err
	}
	for _, r := range cmtRows.Values {
		annID := asString(r[1])
		idx, ok := byID[annID]
		if !ok {
			continue
		}
		id := asString(r[0])
		out[idx].Comments = append(out[idx].Comments, CommentRecord{
			ID:                id,
			Author:            rowToAuthorRef(id, r[2], r[6], r[7], r[8], r[9], r[10], r[14], r[15], r[16], r[17], r[18]),
			Content:           asString(r[3]),
			CreatedAt:         asString(r[4]),
			ReplyTo:           asString(r[5]),
			ReadingIntent:     asString(r[11]),
			ReviewLabel:       asString(r[12]),
			AssistantProgress: sanitizeAssistantProgress(asRawJSON(r[13])),
			Pending:           asBool(r[19]),
		})
	}
	return out, nil
}

func rowToAuthorRef(id string, author, agentID, agentUser, agentNick, agentAvatar, agentColor, userID, userUser, userNick, userAvatar, userColor any) AnnotationAuthorRef {
	if asString(author) == "ai" {
		aid := asString(agentID)
		if aid == "" {
			aid = "legacy-agent:" + id
		}
		uname := asString(agentUser)
		if uname == "" {
			uname = "assistant"
		}
		return AnnotationAuthorRef{
			Kind:            "agent",
			AgentID:         aid,
			Username:        uname,
			Nickname:        asString(agentNick),
			Avatar:          asString(agentAvatar),
			AnnotationColor: asString(agentColor),
		}
	}
	uname := asString(userUser)
	if uname == "" {
		uname = "reader"
	}
	return AnnotationAuthorRef{
		Kind:            "user",
		UserID:          asString(userID),
		Username:        uname,
		Nickname:        asString(userNick),
		Avatar:          asString(userAvatar),
		AnnotationColor: asString(userColor),
	}
}

func rowToArticleSummary(r []any, counts ArticleCounts) ArticleSummaryRecord {
	sourceType := asString(r[3])
	if sourceType == "" {
		sourceType = "web"
	}
	rec := ArticleSummaryRecord{
		ID:              asString(r[0]),
		URL:             asString(r[1]),
		CanonicalURL:    asString(r[2]),
		SourceType:      sourceType,
		Title:           asString(r[4]),
		Byline:          asString(r[5]),
		Excerpt:         asString(r[6]),
		SiteName:        asString(r[7]),
		SiteIconURL:     asString(r[8]),
		LeadImageURL:    asString(r[9]),
		ThemeColor:      asString(r[10]),
		ContentHash:     asString(r[11]),
		ReadingProgress: asRawJSON(r[12]),
		Counts:          counts,
		CreatedAt:       asString(r[16]),
		UpdatedAt:       asString(r[17]),
	}
	switch sourceType {
	case "ebook":
		if meta := asRawJSON(r[13]); len(meta) > 0 {
			rec.Ebook = &EbookSummary{Metadata: meta}
		}
	case "pdf":
		if meta := asRawJSON(r[14]); len(meta) > 0 {
			rec.Pdf = &PdfPayload{Metadata: meta}
		}
	case "text":
		if meta := asRawJSON(r[15]); len(meta) > 0 {
			rec.Text = meta
		} else {
			rec.Text = json.RawMessage(`{"format":"plain"}`)
		}
	}
	return rec
}

func (s *Store) readAllArticleCounts(ctx context.Context) (map[string]ArticleCounts, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	out := map[string]ArticleCounts{}
	if !s.objectExists(ctx, "annotations") {
		return out, nil
	}
	rows, err := db.Query(ctx, `
		SELECT article_id,
		       count(*) AS ann_cnt,
		       sum(CASE WHEN distillation_status = 'published' THEN 1 ELSE 0 END) AS dist_cnt
		FROM annotations GROUP BY article_id
	`)
	if err == nil {
		for _, r := range rows.Values {
			id := asString(r[0])
			c := out[id]
			c.AnnotationCount = int(asInt64(r[1]))
			c.DistillationCount = int(asInt64(r[2]))
			out[id] = c
		}
	}
	if s.objectExists(ctx, "comments") {
		cRows, err := db.Query(ctx, `
			SELECT a.article_id,
			       sum(CASE WHEN c.author != 'ai' AND (c.reply_to IS NULL OR c.reply_to = '') THEN 1 ELSE 0 END) AS thought_cnt,
			       sum(CASE WHEN c.author != 'ai' AND c.reply_to IS NOT NULL AND c.reply_to != '' THEN 1 ELSE 0 END) AS reply_cnt,
			       sum(CASE WHEN c.author = 'ai' THEN 1 ELSE 0 END) AS ai_cnt
			FROM comments c
			INNER JOIN annotations a ON a.id = c.annotation_id
			GROUP BY a.article_id
		`)
		if err == nil {
			for _, r := range cRows.Values {
				id := asString(r[0])
				c := out[id]
				c.ThoughtCount = int(asInt64(r[1]))
				c.DiscussionCommentCount = int(asInt64(r[2]))
				c.AICommentCount = int(asInt64(r[3]))
				out[id] = c
			}
		}
	}
	return out, nil
}

func (s *Store) readArticleCounts(ctx context.Context, articleID string) (ArticleCounts, error) {
	all, err := s.readAllArticleCounts(ctx)
	if err != nil {
		return ArticleCounts{}, err
	}
	return all[articleID], nil
}

func (s *Store) ReadStatsSummaries(ctx context.Context) ([]ArticleStatsRecord, error) {
	summaries, err := s.ListAllArticleSummaries(ctx)
	if err != nil {
		return nil, err
	}
	datesByArticle := make(map[string]*ArticleActivityDates, len(summaries))
	getDates := func(id string) *ArticleActivityDates {
		d, ok := datesByArticle[id]
		if !ok {
			d = &ArticleActivityDates{
				Annotations:        []string{},
				Thoughts:           []string{},
				DiscussionComments: []string{},
				AIComments:         []string{},
				Distillations:      []string{},
			}
			datesByArticle[id] = d
		}
		return d
	}
	if db, dbErr := s.conn(); dbErr == nil && s.objectExists(ctx, "annotations") {
		if rows, qErr := db.Query(ctx, `SELECT article_id, created_at, distillation_status, coalesce(distillation_published_at, updated_at) FROM annotations`); qErr == nil {
			for _, r := range rows.Values {
				d := getDates(asString(r[0]))
				if ts := asString(r[1]); ts != "" {
					d.Annotations = append(d.Annotations, ts)
				}
				if asString(r[2]) == "published" {
					if ts := asString(r[3]); ts != "" {
						d.Distillations = append(d.Distillations, ts)
					}
				}
			}
		}
		if s.objectExists(ctx, "comments") {
			if rows, qErr := db.Query(ctx, `SELECT a.article_id, c.author, coalesce(c.reply_to,''), c.created_at FROM comments c INNER JOIN annotations a ON a.id = c.annotation_id`); qErr == nil {
				for _, r := range rows.Values {
					d := getDates(asString(r[0]))
					ts := asString(r[3])
					if ts == "" {
						continue
					}
					switch {
					case asString(r[1]) == "ai":
						d.AIComments = append(d.AIComments, ts)
					case asString(r[2]) == "":
						d.Thoughts = append(d.Thoughts, ts)
					default:
						d.DiscussionComments = append(d.DiscussionComments, ts)
					}
				}
			}
		}
	}
	out := make([]ArticleStatsRecord, 0, len(summaries))
	for _, sm := range summaries {
		out = append(out, ArticleStatsRecord{
			ArticleSummaryRecord: sm,
			ActivityDates:        *getDates(sm.ID),
		})
	}
	return out, nil
}

func (s *Store) ReadStatsSnapshot(ctx context.Context) (ReadingStatsSnapshot, error) {
	db, err := s.conn()
	if err != nil {
		return ReadingStatsSnapshot{}, err
	}
	now := time.Now()
	todayStr := now.Format("2006-01-02")
	weekAgo := now.AddDate(0, 0, -6).Format("2006-01-02")
	startDate := now.AddDate(0, 0, -83)
	dayMap := make(map[string]*ReadingActivityDay, 84)
	days := make([]ReadingActivityDay, 0, 84)
	for i := 0; i < 84; i++ {
		d := startDate.AddDate(0, 0, i)
		ds := d.Format("2006-01-02")
		days = append(days, ReadingActivityDay{Date: ds, Label: d.Format("01/02")})
		dayMap[ds] = &days[len(days)-1]
	}

	var snap ReadingStatsSnapshot
	snap.ActivityStartDate = startDate.Format("2006-01-02")

	apply := func(iso string, fn func(p *ReadingStatsPeriod)) {
		if len(iso) < 10 {
			return
		}
		day := iso[:10]
		fn(&snap.Stats.Total)
		if day >= weekAgo {
			fn(&snap.Stats.Week)
		}
		if day == todayStr {
			fn(&snap.Stats.Today)
		}
		if cell, ok := dayMap[day]; ok {
			fn(&cell.ReadingStatsPeriod)
		}
	}

	if rows, err := db.Query(ctx, `SELECT created_at FROM articles`); err == nil {
		for _, r := range rows.Values {
			apply(asString(r[0]), func(p *ReadingStatsPeriod) { p.Articles++ })
		}
	}
	if rows, err := db.Query(ctx, `SELECT created_at, distillation_status, coalesce(distillation_published_at, updated_at) FROM annotations`); err == nil {
		for _, r := range rows.Values {
			apply(asString(r[0]), func(p *ReadingStatsPeriod) { p.Annotations++ })
			if asString(r[1]) == "published" {
				apply(asString(r[2]), func(p *ReadingStatsPeriod) { p.Distillations++ })
			}
		}
	}
	if rows, err := db.Query(ctx, `SELECT author, reply_to, created_at FROM comments`); err == nil {
		for _, r := range rows.Values {
			author := asString(r[0])
			replyTo := asString(r[1])
			created := asString(r[2])
			apply(created, func(p *ReadingStatsPeriod) {
				if author == "ai" {
					p.AIComments++
				} else if replyTo == "" {
					p.Thoughts++
				} else {
					p.Comments++
				}
			})
		}
	}

	for i := range days {
		score := days[i].Articles*2 + days[i].Annotations + days[i].Thoughts*2 + days[i].Comments + days[i].Distillations*3
		days[i].Score = score
		switch {
		case score == 0:
			days[i].Level = 0
		case score <= 2:
			days[i].Level = 1
		case score <= 5:
			days[i].Level = 2
		case score <= 10:
			days[i].Level = 3
		default:
			days[i].Level = 4
		}
	}
	snap.ActivityDays = days
	return snap, nil
}

// sanitizeAssistantProgress drops empty or malformed progress payloads (such as {"steps":null})
// because the renderer assumes assistantProgress.steps is a non-null array whenever present.
func sanitizeAssistantProgress(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var parsed struct {
		Steps []json.RawMessage `json:"steps"`
	}
	if json.Unmarshal(raw, &parsed) != nil || len(parsed.Steps) == 0 {
		return nil
	}
	return raw
}

func sanitizeReaderChatState(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var state map[string]any
	if json.Unmarshal(raw, &state) != nil {
		return raw
	}
	sessions, ok := state["sessions"].([]any)
	if !ok {
		return raw
	}
	changed := false
	for _, sItem := range sessions {
		sm, ok := sItem.(map[string]any)
		if !ok {
			continue
		}
		msgs, ok := sm["messages"].([]any)
		if !ok {
			continue
		}
		for _, mItem := range msgs {
			mm, ok := mItem.(map[string]any)
			if !ok {
				continue
			}
			prog, exists := mm["assistantProgress"]
			if !exists {
				continue
			}
			pm, ok := prog.(map[string]any)
			if !ok {
				delete(mm, "assistantProgress")
				changed = true
				continue
			}
			steps, ok := pm["steps"].([]any)
			if !ok || len(steps) == 0 {
				delete(mm, "assistantProgress")
				changed = true
			}
		}
	}
	if !changed {
		return raw
	}
	b, err := json.Marshal(state)
	if err != nil {
		return raw
	}
	return json.RawMessage(b)
}
