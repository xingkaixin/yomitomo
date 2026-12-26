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

	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/store"
)

const ProjectorVersion = "reading-memory-evidence:v2"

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

// ProjectAnnotationThread computes and persists the v2 evidence entries for a single annotation thread.
func ProjectAnnotationThread(ctx context.Context, st *store.Store, articleID, annotationID string) error {
	if st.ReadOnly() {
		return nil
	}
	db, err := st.DB()
	if err != nil {
		return err
	}
	if !st.ObjectExists(ctx, "reading_memory_evidence_receipts") || !st.ObjectExists(ctx, "reading_memory_evidence_entries") {
		return nil
	}

	art, err := st.GetArticle(ctx, articleID)
	if err != nil {
		return err
	}
	var ann *store.AnnotationRecord
	if art != nil {
		for i := range art.Annotations {
			if art.Annotations[i].ID == annotationID {
				ann = &art.Annotations[i]
				break
			}
		}
	}

	hasFtsTriggers := st.ObjectExists(ctx, "reading_memory_evidence_fts_rows") && hasEvidenceFTSTrigger(ctx, db)
	now := store.NowISO()

	if ann == nil {
		return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
			if !hasFtsTriggers {
				cleanupManualFTSTx(tx, annotationID)
			}
			_, _ = tx.Execute(`DELETE FROM reading_memory_evidence_entries WHERE target_type = 'annotation_thread' AND target_id = ?`, annotationID)
			_, _ = tx.Execute(`DELETE FROM reading_memory_evidence_receipts WHERE target_type = 'annotation_thread' AND target_id = ?`, annotationID)
			return nil
		})
	}

	reviewsByKey := loadThreadReviews(ctx, db, annotationID)
	entries, sourceVersion := buildThreadEntries(articleID, *ann, reviewsByKey)

	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		// Skip rewrite if receipt already matches sourceVersion & projectorVersion.
		if rows, qErr := tx.Query(`SELECT source_version, projector_version FROM reading_memory_evidence_receipts WHERE target_type = 'annotation_thread' AND target_id = ?`, annotationID); qErr == nil && len(rows.Values) > 0 {
			if strAny(rows.Values[0][0]) == sourceVersion && strAny(rows.Values[0][1]) == ProjectorVersion {
				return nil
			}
		}

		if len(entries) == 0 {
			if !hasFtsTriggers {
				cleanupManualFTSTx(tx, annotationID)
			}
			_, _ = tx.Execute(`DELETE FROM reading_memory_evidence_entries WHERE target_type = 'annotation_thread' AND target_id = ?`, annotationID)
			_, _ = tx.Execute(`DELETE FROM reading_memory_evidence_receipts WHERE target_type = 'annotation_thread' AND target_id = ?`, annotationID)
			return nil
		}

		if _, err := tx.Execute(`
			INSERT INTO reading_memory_evidence_receipts (target_type, target_id, article_id, source_version, projector_version, projected_at)
			VALUES ('annotation_thread', ?, ?, ?, ?, ?)
			ON CONFLICT(target_type, target_id) DO UPDATE SET
				article_id = excluded.article_id,
				source_version = excluded.source_version,
				projector_version = excluded.projector_version,
				projected_at = excluded.projected_at
		`, annotationID, articleID, sourceVersion, ProjectorVersion, now); err != nil {
			return err
		}

		if !hasFtsTriggers {
			cleanupManualFTSTx(tx, annotationID)
		}
		_, _ = tx.Execute(`DELETE FROM reading_memory_evidence_entries WHERE target_type = 'annotation_thread' AND target_id = ?`, annotationID)

		for _, e := range entries {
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
			if !hasFtsTriggers {
				_, _ = tx.Execute(`INSERT INTO reading_memory_evidence_fts (entry_id, article_id, asset_type, search_text) VALUES (?, ?, ?, ?)`, e.ID, e.ArticleID, e.AssetType, e.SearchText)
			}
		}
		return nil
	})
}

// BackfillMissingProjections projects any annotations whose receipt is missing or stale.
func BackfillMissingProjections(ctx context.Context, st *store.Store) (projected int, total int) {
	if st.ReadOnly() {
		return 0, 0
	}
	db, err := st.DB()
	if err != nil || !st.ObjectExists(ctx, "annotations") {
		return 0, 0
	}
	rows, err := db.Query(ctx, `
		SELECT a.id, a.article_id
		FROM annotations a
		LEFT JOIN reading_memory_evidence_receipts r
		  ON r.target_type = 'annotation_thread' AND r.target_id = a.id
		WHERE r.target_id IS NULL OR r.projector_version != ?
	`, ProjectorVersion)
	if err != nil {
		return 0, 0
	}
	total = len(rows.Values)
	for _, r := range rows.Values {
		if ctx.Err() != nil {
			break
		}
		if ProjectAnnotationThread(ctx, st, strAny(r[1]), strAny(r[0])) == nil {
			projected++
		}
	}
	return projected, total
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

func loadThreadReviews(ctx context.Context, db *sqlite.DB, annotationID string) map[string]ReviewFold {
	out := map[string]ReviewFold{}
	rows, err := db.Query(ctx, `
		SELECT id, asset_type, asset_id, decision, answer, created_at
		FROM reading_memory_reviews
		WHERE annotation_id = ?
		ORDER BY created_at ASC, id ASC
	`, annotationID)
	if err != nil {
		return out
	}
	for _, r := range rows.Values {
		key := strAny(r[1]) + ":" + strAny(r[2])
		rf := out[key]
		dec := strAny(r[3])
		ans := strings.TrimSpace(strAny(r[4]))
		if dec == "changed" && ans != "" {
			rf.Content = ans
			rf.AuthorKind = "user"
		}
		rf.LatestID = strAny(r[0])
		rf.LatestDec = dec
		rf.LatestAt = strAny(r[5])
		out[key] = rf
	}
	return out
}

func hasEvidenceFTSTrigger(ctx context.Context, db *sqlite.DB) bool {
	rows, err := db.Query(ctx, `SELECT 1 FROM sqlite_master WHERE type = 'trigger' AND tbl_name = 'reading_memory_evidence_entries' LIMIT 1`)
	return err == nil && len(rows.Values) > 0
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
