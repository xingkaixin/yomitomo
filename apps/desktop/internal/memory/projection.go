package memory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	ProjectorVersion        = "reading-memory-evidence:v2"
	projectionBackfillBatch = 50
)

type ProjectedEntry struct {
	ID              string
	ArticleID       string
	TargetID        string // annotationId
	AssetType       string // annotation | comment | distillation
	SourceCommentID string
	SourceVersion   string
	IsJudgment      bool
	IsUserAuthored  bool
	SearchText      string
	SourceCreatedAt string
	SourceUpdatedAt string
}

type ReviewFold struct {
	Content    string
	AuthorKind string
	LatestID   string
	LatestDec  string
	LatestAt   string
}

type threadTarget struct {
	articleID    string
	annotationID string
}

type preparedThread struct {
	articleID     string
	annotationID  string
	exists        bool
	sourceVersion string
	entries       []ProjectedEntry
}

// ProjectAnnotationThread computes and persists the v2 evidence entries for a single annotation thread.
func ProjectAnnotationThread(ctx context.Context, st *store.Store, articleID, annotationID string) error {
	if st.ReadOnly() {
		return nil
	}
	db, err := st.DB()
	if err != nil {
		return err
	}
	caps := loadSchemaCapabilities(ctx, db)
	_, err = projectAnnotationThreadsWithCaps(ctx, db, caps, []threadTarget{{articleID: articleID, annotationID: annotationID}})
	return err
}

// BackfillMissingProjections projects any annotations whose receipt is missing or stale.
func BackfillMissingProjections(ctx context.Context, st *store.Store) (projected int, total int) {
	if st.ReadOnly() {
		return 0, 0
	}
	db, err := st.DB()
	if err != nil {
		return 0, 0
	}
	caps := loadSchemaCapabilities(ctx, db)
	return backfillMissingProjectionsWithCaps(ctx, db, caps)
}

func backfillMissingProjectionsWithCaps(ctx context.Context, db *sqlite.DB, caps schemaCapabilities) (projected int, total int) {
	if !caps.hasAnnotations || !caps.hasReceipts || !caps.hasEntries {
		return 0, 0
	}
	rows, err := db.Query(ctx, `
		SELECT a.id, a.article_id
		FROM annotations a
		LEFT JOIN reading_memory_evidence_receipts r
		  ON r.target_type = 'annotation_thread' AND r.target_id = a.id
		WHERE r.target_id IS NULL OR r.projector_version != ?
		ORDER BY a.article_id ASC, a.id ASC
	`, ProjectorVersion)
	if err != nil {
		return 0, 0
	}
	total = len(rows.Values)
	if total == 0 {
		return 0, 0
	}

	targets := make([]threadTarget, 0, total)
	for _, r := range rows.Values {
		targets = append(targets, threadTarget{
			annotationID: strAny(r[0]),
			articleID:    strAny(r[1]),
		})
	}

	for start := 0; start < len(targets); start += projectionBackfillBatch {
		if ctx.Err() != nil {
			break
		}
		end := start + projectionBackfillBatch
		if end > len(targets) {
			end = len(targets)
		}
		batch := targets[start:end]
		if _, err := projectAnnotationThreadsWithCaps(ctx, db, caps, batch); err == nil {
			projected += len(batch)
		}
	}
	return projected, total
}

func projectAnnotationThreadsWithCaps(ctx context.Context, db *sqlite.DB, caps schemaCapabilities, targets []threadTarget) (bool, error) {
	if len(targets) == 0 || !caps.hasReceipts || !caps.hasEntries {
		return false, nil
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}

	annIDs := make([]string, 0, len(targets))
	seenAnn := make(map[string]bool, len(targets))
	byArticle := make(map[string][]string)
	for _, t := range targets {
		if seenAnn[t.annotationID] {
			continue
		}
		seenAnn[t.annotationID] = true
		annIDs = append(annIDs, t.annotationID)
		byArticle[t.articleID] = append(byArticle[t.articleID], t.annotationID)
	}

	annsByKey, err := loadAnnotationsForProjection(ctx, db, annIDs)
	if err != nil {
		return false, err
	}

	var existingAnnIDs []string
	for _, t := range targets {
		if _, ok := annsByKey[t]; ok {
			existingAnnIDs = append(existingAnnIDs, t.annotationID)
		}
	}
	if len(existingAnnIDs) > 0 {
		cmtsByAnn, err := loadCommentsForProjection(ctx, db, existingAnnIDs)
		if err != nil {
			return false, err
		}
		for _, t := range targets {
			if ann, ok := annsByKey[t]; ok {
				if cmts := cmtsByAnn[t.annotationID]; len(cmts) > 0 {
					ann.Comments = cmts
					annsByKey[t] = ann
				}
			}
		}
	}

	var reviewsByTarget map[threadTarget]map[string]ReviewFold
	if caps.hasReviews && len(existingAnnIDs) > 0 {
		reviewsByTarget = loadBatchThreadReviews(ctx, db, byArticle)
	}

	prepared := make([]preparedThread, 0, len(targets))
	for _, t := range targets {
		ann, ok := annsByKey[t]
		if !ok {
			prepared = append(prepared, preparedThread{
				articleID:    t.articleID,
				annotationID: t.annotationID,
				exists:       false,
			})
			continue
		}
		revs := reviewsByTarget[t]
		if revs == nil {
			revs = map[string]ReviewFold{}
		}
		entries, srcVer := buildThreadEntries(t.articleID, ann, revs)
		prepared = append(prepared, preparedThread{
			articleID:     t.articleID,
			annotationID:  t.annotationID,
			exists:        true,
			sourceVersion: srcVer,
			entries:       entries,
		})
	}

	hasFtsTriggers := caps.hasFTSRows && caps.hasFTSTriggers
	manualFTS := caps.hasFTS && !hasFtsTriggers
	now := store.NowISO()
	mutated := false

	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		existingReceipts := loadExistingReceiptsTx(tx, annIDs)

		for _, p := range prepared {
			if !p.exists {
				if _, existed := existingReceipts[p.annotationID]; existed {
					mutated = true
				}
				if manualFTS {
					cleanupManualFTSTx(tx, p.annotationID)
				}
				_, _ = tx.Execute(`DELETE FROM reading_memory_evidence_entries WHERE target_type = 'annotation_thread' AND target_id = ?`, p.annotationID)
				_, _ = tx.Execute(`DELETE FROM reading_memory_evidence_receipts WHERE target_type = 'annotation_thread' AND target_id = ?`, p.annotationID)
				continue
			}

			if rec, ok := existingReceipts[p.annotationID]; ok && rec.sourceVersion == p.sourceVersion && rec.projectorVersion == ProjectorVersion {
				continue
			}
			mutated = true

			// Persist the receipt even when len(entries) == 0 (e.g. agent-only threads) so startup backfill
			// does not re-project them on every launch and ProjectionStatus stays accurate.
			if _, err := tx.Execute(`
				INSERT INTO reading_memory_evidence_receipts (target_type, target_id, article_id, source_version, projector_version, projected_at)
				VALUES ('annotation_thread', ?, ?, ?, ?, ?)
				ON CONFLICT(target_type, target_id) DO UPDATE SET
					article_id = excluded.article_id,
					source_version = excluded.source_version,
					projector_version = excluded.projector_version,
					projected_at = excluded.projected_at
			`, p.annotationID, p.articleID, p.sourceVersion, ProjectorVersion, now); err != nil {
				return err
			}

			if manualFTS {
				cleanupManualFTSTx(tx, p.annotationID)
			}
			_, _ = tx.Execute(`DELETE FROM reading_memory_evidence_entries WHERE target_type = 'annotation_thread' AND target_id = ?`, p.annotationID)

			for _, e := range p.entries {
				isJ := 0
				if e.IsJudgment {
					isJ = 1
				}
				isU := 0
				if e.IsUserAuthored {
					isU = 1
				}
				var srcCmt any
				if e.SourceCommentID != "" {
					srcCmt = e.SourceCommentID
				}
				if _, err := tx.Execute(`
					INSERT INTO reading_memory_evidence_entries (
						id, article_id, target_type, target_id, asset_type, source_comment_id,
						source_version, projector_version, is_judgment, is_user_authored,
						search_text, source_created_at, source_updated_at
					) VALUES (?, ?, 'annotation_thread', ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				`, e.ID, e.ArticleID, e.TargetID, e.AssetType, srcCmt, e.SourceVersion, ProjectorVersion, isJ, isU, e.SearchText, e.SourceCreatedAt, e.SourceUpdatedAt); err != nil {
					return err
				}
				if manualFTS {
					_, _ = tx.Execute(`INSERT INTO reading_memory_evidence_fts (entry_id, article_id, asset_type, search_text) VALUES (?, ?, ?, ?)`, e.ID, e.ArticleID, e.AssetType, e.SearchText)
				}
			}
		}
		return nil
	})
	return mutated, err
}

type receiptVersion struct {
	sourceVersion    string
	projectorVersion string
}

func loadExistingReceiptsTx(tx *sqlite.Tx, annIDs []string) map[string]receiptVersion {
	out := make(map[string]receiptVersion, len(annIDs))
	if len(annIDs) == 0 {
		return out
	}
	args := make([]any, len(annIDs))
	for i, id := range annIDs {
		args[i] = id
	}
	q := `SELECT target_id, source_version, projector_version FROM reading_memory_evidence_receipts WHERE target_type = 'annotation_thread' AND target_id IN (` + sqlPlaceholders(len(annIDs)) + `)`
	rows, err := tx.Query(q, args...)
	if err != nil {
		return out
	}
	for _, r := range rows.Values {
		out[strAny(r[0])] = receiptVersion{
			sourceVersion:    strAny(r[1]),
			projectorVersion: strAny(r[2]),
		}
	}
	return out
}

func loadAnnotationsForProjection(ctx context.Context, db *sqlite.DB, annIDs []string) (map[threadTarget]store.AnnotationRecord, error) {
	out := make(map[threadTarget]store.AnnotationRecord, len(annIDs))
	if len(annIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(annIDs))
	for i, id := range annIDs {
		args[i] = id
	}
	rows, err := db.Query(ctx, `
		SELECT id, article_id, anchor, author,
		       agent_id, agent_username, agent_nickname, agent_avatar, agent_annotation_color,
		       user_id, user_username, user_nickname, user_avatar, user_annotation_color,
		       distillation_status, distillation_content, distillation_published_at,
		       distillation_updated_at, distillation_review_sessions, created_at, updated_at
		FROM annotations
		WHERE id IN (`+sqlPlaceholders(len(annIDs))+`)
	`, args...)
	if err != nil {
		return nil, err
	}
	for _, r := range rows.Values {
		id := strAny(r[0])
		artID := strAny(r[1])
		anchor := rawJSONAny(r[2])
		if len(anchor) == 0 {
			anchor = json.RawMessage(`{"exact":"","prefix":"","suffix":"","start":0,"end":0}`)
		}
		ann := store.AnnotationRecord{
			ID:        id,
			Anchor:    anchor,
			Author:    rowToAuthorRef(id, r[3], r[4], r[5], r[6], r[7], r[8], r[9], r[10], r[11], r[12], r[13]),
			Comments:  []store.CommentRecord{},
			CreatedAt: strAny(r[19]),
			UpdatedAt: strAny(r[20]),
		}
		dStatus := strAny(r[14])
		dContent := strAny(r[15])
		if dStatus == "published" || dStatus == "unpublished" || dContent != "" {
			if dStatus == "" {
				dStatus = "unpublished"
			}
			ann.Distillation = &store.AnnotationDistillation{
				Status:         dStatus,
				Content:        dContent,
				PublishedAt:    strAny(r[16]),
				UpdatedAt:      strAny(r[17]),
				ReviewSessions: reviewAuthorsFromDisk(rawJSONAny(r[18])),
			}
		}
		out[threadTarget{articleID: artID, annotationID: id}] = ann
	}
	return out, nil
}

func loadCommentsForProjection(ctx context.Context, db *sqlite.DB, annIDs []string) (map[string][]store.CommentRecord, error) {
	out := make(map[string][]store.CommentRecord, len(annIDs))
	if len(annIDs) == 0 {
		return out, nil
	}
	args := make([]any, len(annIDs))
	for i, id := range annIDs {
		args[i] = id
	}
	rows, err := db.Query(ctx, `
		SELECT id, annotation_id, author, content, created_at, reply_to,
		       agent_id, agent_username, agent_nickname, agent_avatar, agent_annotation_color,
		       reading_intent, review_label, assistant_progress,
		       user_id, user_username, user_nickname, user_avatar, user_annotation_color, pending
		FROM comments
		WHERE annotation_id IN (`+sqlPlaceholders(len(annIDs))+`)
		ORDER BY created_at ASC
	`, args...)
	if err != nil {
		return nil, err
	}
	for _, r := range rows.Values {
		id := strAny(r[0])
		annID := strAny(r[1])
		out[annID] = append(out[annID], store.CommentRecord{
			ID:                id,
			Author:            rowToAuthorRef(id, r[2], r[6], r[7], r[8], r[9], r[10], r[14], r[15], r[16], r[17], r[18]),
			Content:           strAny(r[3]),
			CreatedAt:         strAny(r[4]),
			ReplyTo:           strAny(r[5]),
			ReadingIntent:     strAny(r[11]),
			ReviewLabel:       strAny(r[12]),
			AssistantProgress: sanitizeAssistantProgress(rawJSONAny(r[13])),
			Pending:           int64FromAny(r[19]) != 0,
		})
	}
	return out, nil
}

func buildThreadEntries(articleID string, ann store.AnnotationRecord, reviews map[string]ReviewFold) ([]ProjectedEntry, string) {
	var anc struct {
		Prefix string `json:"prefix"`
		Exact  string `json:"exact"`
		Suffix string `json:"suffix"`
	}
	_ = json.Unmarshal(ann.Anchor, &anc)
	exact := strings.TrimSpace(anc.Exact)

	hasUserComment := false
	sortedComments := append([]store.CommentRecord(nil), ann.Comments...)
	sort.Slice(sortedComments, func(i, j int) bool { return sortedComments[i].ID < sortedComments[j].ID })
	for _, c := range sortedComments {
		if !c.Pending && strings.TrimSpace(c.Content) != "" && c.Author.Kind != "agent" {
			hasUserComment = true
			break
		}
	}
	hasPubDistill := ann.Distillation != nil && ann.Distillation.Status == "published" && strings.TrimSpace(ann.Distillation.Content) != ""

	verPayload, _ := json.Marshal(map[string]any{
		"format":   "reading-memory:annotation-thread:v2",
		"ann":      ann.ID,
		"exact":    exact,
		"distill":  ann.Distillation,
		"comments": sortedComments,
		"reviews":  reviews,
	})
	sum := sha256.Sum256(verPayload)
	sourceVersion := hex.EncodeToString(sum[:])

	var out []ProjectedEntry
	// 1. Source annotation entry
	if exact != "" && (ann.Author.Kind != "agent" || hasUserComment || hasPubDistill) {
		searchText := joinNonEmpty(" ", strings.TrimSpace(anc.Prefix), exact, strings.TrimSpace(anc.Suffix))
		out = append(out, ProjectedEntry{
			ID:              "reading_evidence_annotation:" + ann.ID,
			ArticleID:       articleID,
			TargetID:        ann.ID,
			AssetType:       "annotation",
			SourceVersion:   sourceVersion,
			IsJudgment:      false,
			IsUserAuthored:  ann.Author.Kind != "agent",
			SearchText:      searchText,
			SourceCreatedAt: ann.CreatedAt,
			SourceUpdatedAt: ann.UpdatedAt,
		})
	}
	// 2. Comment entries (only if thread contains >=1 user comment)
	if hasUserComment {
		for _, c := range sortedComments {
			if c.Pending || strings.TrimSpace(c.Content) == "" {
				continue
			}
			effContent := strings.TrimSpace(c.Content)
			isUser := c.Author.Kind != "agent"
			updatedAt := c.CreatedAt
			if rf, ok := reviews["comment:"+c.ID]; ok {
				if rf.LatestDec == "changed" && strings.TrimSpace(rf.Content) != "" {
					effContent = strings.TrimSpace(rf.Content)
					isUser = true
				}
				if rf.LatestAt > updatedAt {
					updatedAt = rf.LatestAt
				}
			}
			out = append(out, ProjectedEntry{
				ID:              "reading_evidence_comment:" + c.ID,
				ArticleID:       articleID,
				TargetID:        ann.ID,
				AssetType:       "comment",
				SourceCommentID: c.ID,
				SourceVersion:   sourceVersion,
				IsJudgment:      true,
				IsUserAuthored:  isUser,
				SearchText:      joinNonEmpty("\n", effContent, exact),
				SourceCreatedAt: c.CreatedAt,
				SourceUpdatedAt: updatedAt,
			})
		}
	}
	// 3. Published distillation entry
	if hasPubDistill {
		effContent := strings.TrimSpace(ann.Distillation.Content)
		createdAt := ann.Distillation.PublishedAt
		if createdAt == "" {
			createdAt = ann.UpdatedAt
		}
		updatedAt := ann.Distillation.UpdatedAt
		if updatedAt == "" {
			updatedAt = createdAt
		}
		if rf, ok := reviews["distillation:"+ann.ID]; ok {
			if rf.LatestDec == "changed" && strings.TrimSpace(rf.Content) != "" {
				effContent = strings.TrimSpace(rf.Content)
			}
			if rf.LatestAt > updatedAt {
				updatedAt = rf.LatestAt
			}
		}
		out = append(out, ProjectedEntry{
			ID:              "reading_evidence_distillation:" + ann.ID,
			ArticleID:       articleID,
			TargetID:        ann.ID,
			AssetType:       "distillation",
			SourceVersion:   sourceVersion,
			IsJudgment:      true,
			IsUserAuthored:  true,
			SearchText:      joinNonEmpty("\n", effContent, exact),
			SourceCreatedAt: createdAt,
			SourceUpdatedAt: updatedAt,
		})
	}
	return out, sourceVersion
}

func loadThreadReviews(ctx context.Context, db *sqlite.DB, articleID, annotationID string) map[string]ReviewFold {
	out := map[string]ReviewFold{}
	rows, err := db.Query(ctx, `
		SELECT id, asset_type, asset_id, decision, answer, created_at
		FROM reading_memory_reviews
		WHERE article_id = ? AND annotation_id = ?
		ORDER BY created_at ASC, id ASC
	`, articleID, annotationID)
	if err != nil {
		return out
	}
	foldReviewRows(out, rows.Values)
	return out
}

func loadBatchThreadReviews(ctx context.Context, db *sqlite.DB, byArticle map[string][]string) map[threadTarget]map[string]ReviewFold {
	out := make(map[threadTarget]map[string]ReviewFold)
	for artID, annIDs := range byArticle {
		if len(annIDs) == 0 {
			continue
		}
		args := make([]any, 0, len(annIDs)+1)
		args = append(args, artID)
		for _, id := range annIDs {
			args = append(args, id)
		}
		rows, err := db.Query(ctx, `
			SELECT id, annotation_id, asset_type, asset_id, decision, answer, created_at
			FROM reading_memory_reviews
			WHERE article_id = ? AND annotation_id IN (`+sqlPlaceholders(len(annIDs))+`)
			ORDER BY created_at ASC, id ASC
		`, args...)
		if err != nil {
			continue
		}
		for _, r := range rows.Values {
			key := threadTarget{articleID: artID, annotationID: strAny(r[1])}
			m := out[key]
			if m == nil {
				m = map[string]ReviewFold{}
				out[key] = m
			}
			applyReviewFoldRow(m, strAny(r[0]), strAny(r[2]), strAny(r[3]), strAny(r[4]), strAny(r[5]), strAny(r[6]))
		}
	}
	return out
}

func foldReviewRows(out map[string]ReviewFold, rows [][]any) {
	for _, r := range rows {
		applyReviewFoldRow(out, strAny(r[0]), strAny(r[1]), strAny(r[2]), strAny(r[3]), strAny(r[4]), strAny(r[5]))
	}
}

func applyReviewFoldRow(out map[string]ReviewFold, id, assetType, assetID, dec, answer, createdAt string) {
	key := assetType + ":" + assetID
	rf := out[key]
	ans := strings.TrimSpace(answer)
	if dec == "changed" && ans != "" {
		rf.Content = ans
		rf.AuthorKind = "user"
	}
	rf.LatestID = id
	rf.LatestDec = dec
	rf.LatestAt = createdAt
	out[key] = rf
}

func cleanupManualFTSTx(tx *sqlite.Tx, annotationID string) {
	rows, err := tx.Query(`SELECT id FROM reading_memory_evidence_entries WHERE target_type = 'annotation_thread' AND target_id = ?`, annotationID)
	if err != nil {
		return
	}
	for _, r := range rows.Values {
		_, _ = tx.Execute(`DELETE FROM reading_memory_evidence_fts WHERE entry_id = ?`, strAny(r[0]))
	}
}

func rowToAuthorRef(id string, author, agentID, agentUser, agentNick, agentAvatar, agentColor, userID, userUser, userNick, userAvatar, userColor any) store.AnnotationAuthorRef {
	if strAny(author) == "ai" {
		aid := strAny(agentID)
		if aid == "" {
			aid = "legacy-agent:" + id
		}
		uname := strAny(agentUser)
		if uname == "" {
			uname = "assistant"
		}
		return store.AnnotationAuthorRef{
			Kind:            "agent",
			AgentID:         aid,
			Username:        uname,
			Nickname:        strAny(agentNick),
			Avatar:          strAny(agentAvatar),
			AnnotationColor: strAny(agentColor),
		}
	}
	uname := strAny(userUser)
	if uname == "" {
		uname = "reader"
	}
	return store.AnnotationAuthorRef{
		Kind:            "user",
		UserID:          strAny(userID),
		Username:        uname,
		Nickname:        strAny(userNick),
		Avatar:          strAny(userAvatar),
		AnnotationColor: strAny(userColor),
	}
}

// Mirrors store.reviewAuthors(..., false) so sourceVersion stays byte-for-byte compatible with stored receipts.
func reviewAuthorsFromDisk(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var sessions []map[string]any
	if json.Unmarshal(raw, &sessions) != nil {
		return raw
	}
	fields := map[string]string{"agentId": "agentId", "username": "agentUsername", "nickname": "agentNickname", "avatar": "agentAvatar"}
	for _, session := range sessions {
		messages, _ := session["messages"].([]any)
		for _, value := range messages {
			msg, ok := value.(map[string]any)
			if !ok {
				continue
			}
			if _, nested := msg["author"].(map[string]any); nested {
				continue
			}
			if msg["author"] == "ai" {
				agent := map[string]any{"kind": "agent", "username": "assistant"}
				for key, column := range fields {
					if value := strAny(msg[column]); value != "" {
						agent[key] = value
					} else if value := strAny(session[column]); value != "" {
						agent[key] = value
					}
					delete(msg, column)
				}
				msg["author"] = agent
			} else {
				msg["author"] = store.AnnotationAuthorRef{Kind: "user", Username: "reader"}
			}
		}
	}
	result, err := json.Marshal(sessions)
	if err != nil {
		return raw
	}
	return result
}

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

func rawJSONAny(v any) json.RawMessage {
	s := strings.TrimSpace(strAny(v))
	if s == "" || !json.Valid([]byte(s)) {
		return nil
	}
	return json.RawMessage(s)
}

func sqlPlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	if n == 1 {
		return "?"
	}
	var b strings.Builder
	b.Grow(n*2 - 1)
	b.WriteByte('?')
	for i := 1; i < n; i++ {
		b.WriteString(",?")
	}
	return b.String()
}

func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

func strAny(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	default:
		return fmt.Sprint(x)
	}
}
