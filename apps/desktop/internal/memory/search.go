package memory

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/sqlite"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type Scope = store.LibraryScope

type EvidenceSource struct {
	Ref        store.ContentRef `json:"ref"`
	SourceType string           `json:"sourceType"`
	Title      string           `json:"title"`
	Byline     string           `json:"byline,omitempty"`
}

type EvidenceLocation struct {
	AnnotationID string          `json:"annotationId"`
	CommentID    string          `json:"commentId,omitempty"`
	Anchor       json.RawMessage `json:"anchor"`
}

type EvidenceReview struct {
	Decision   string `json:"decision"`
	ReviewedAt string `json:"reviewedAt"`
}

type Evidence struct {
	ID            string           `json:"id"`
	AssetType     string           `json:"assetType"`            // annotation | comment | distillation
	Role          string           `json:"role"`                 // judgment | source
	AuthorKind    string           `json:"authorKind,omitempty"` // user | ai
	Review        *EvidenceReview  `json:"review,omitempty"`
	Content       string           `json:"content"`
	SourceVersion string           `json:"sourceVersion"`
	Source        EvidenceSource   `json:"source"`
	Location      EvidenceLocation `json:"location"`
	CreatedAt     string           `json:"createdAt"`
	UpdatedAt     string           `json:"updatedAt"`
}

type SearchOptions struct {
	Query               string
	Scope               Scope
	ExcludeArticleID    string
	ExcludeAnnotationID string
	AfterCreatedAt      string
	Limit               int
}

type SearchResult struct {
	Evidence []Evidence
	Mode     string // keyword | hybrid
}

// SearchEvidence runs hybrid FTS5 trigram + float32 cosine semantic search with RRF fusion,
// single-pass live DB materialization, 3-bucket priority partitioning, and per-article diversity capping.
func (e *Engine) SearchEvidence(ctx context.Context, opts SearchOptions) SearchResult {
	limit := opts.Limit
	if limit <= 0 {
		limit = 12
	}
	if limit > 24 {
		limit = 24
	}
	allowedArticles := e.resolveScopeArticleIDs(ctx, opts.Scope)
	kwIDs := e.keywordCandidateIDs(ctx, opts.Query, allowedArticles, opts.ExcludeArticleID, opts.ExcludeAnnotationID, opts.AfterCreatedAt, 40)

	var semIDs []string
	if qVec, err := e.EmbedQuery(ctx, opts.Query); err == nil && len(qVec) == ModelVectorDimension {
		semIDs = e.semanticCandidateIDs(ctx, qVec, allowedArticles, opts.ExcludeArticleID, opts.ExcludeAnnotationID, opts.AfterCreatedAt, 40)
	}

	if len(kwIDs) == 0 && len(semIDs) == 0 {
		return SearchResult{Evidence: []Evidence{}, Mode: "keyword"}
	}

	unionIDs := make([]string, 0, len(kwIDs)+len(semIDs))
	seen := make(map[string]bool, len(kwIDs)+len(semIDs))
	for _, id := range kwIDs {
		if !seen[id] {
			seen[id] = true
			unionIDs = append(unionIDs, id)
		}
	}
	for _, id := range semIDs {
		if !seen[id] {
			seen[id] = true
			unionIDs = append(unionIDs, id)
		}
	}

	byID := e.materializeEvidenceMap(ctx, unionIDs, allowedArticles, opts.ExcludeArticleID, opts.ExcludeAnnotationID, opts.AfterCreatedAt)
	kwEvidence := collectOrderedEvidence(kwIDs, byID)
	semEvidence := collectOrderedEvidence(semIDs, byID)

	if len(semEvidence) == 0 {
		ranked := applyBucketsAndDiversity(kwEvidence, limit)
		return SearchResult{Evidence: ranked, Mode: "keyword"}
	}
	merged := mergeRRF(kwEvidence, semEvidence, limit)
	return SearchResult{Evidence: merged, Mode: "hybrid"}
}

func collectOrderedEvidence(ids []string, byID map[string]Evidence) []Evidence {
	if len(ids) == 0 || len(byID) == 0 {
		return nil
	}
	out := make([]Evidence, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if ev, ok := byID[id]; ok {
			out = append(out, ev)
		}
	}
	return out
}

func (e *Engine) resolveScopeArticleIDs(ctx context.Context, sc Scope) map[string]bool {
	switch sc.Kind {
	case "collection":
		db, err := e.store.DB()
		if err != nil || sc.CollectionID == "" {
			return map[string]bool{}
		}
		out := map[string]bool{}
		if rows, qErr := db.Query(ctx, `SELECT member_id FROM collection_members WHERE collection_id = ? AND member_kind = 'article'`, sc.CollectionID); qErr == nil {
			for _, r := range rows.Values {
				out[strAny(r[0])] = true
			}
		}
		return out
	case "sources":
		out := map[string]bool{}
		for _, ref := range sc.Sources {
			if ref.Kind == "article" && ref.ID != "" {
				out[ref.ID] = true
			}
		}
		return out
	default:
		return nil // nil means all articles
	}
}

const (
	maxFTSTerms             = 32
	smallScopeMaxArticles   = 200
	smallScopeMaxEntries    = 1000
	sqlInlineArticleIDLimit = 500
)

func (e *Engine) keywordCandidateIDs(ctx context.Context, query string, allowed map[string]bool, exclArt, exclAnn, afterAt string, limit int) []string {
	if limit <= 0 {
		return nil
	}
	if allowed != nil && len(allowed) == 0 {
		return nil
	}
	db, err := e.store.DB()
	if err != nil {
		return nil
	}
	caps := e.schemaCaps(ctx, db)
	if !caps.hasEntries {
		return nil
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}

	rawFields := strings.Fields(q)
	longTerms := make([]string, 0, len(rawFields))
	shortTerms := make([]string, 0, len(rawFields))
	seenTok := make(map[string]bool, len(rawFields))
	for _, tok := range rawFields {
		lower := strings.ToLower(tok)
		if seenTok[lower] {
			continue
		}
		seenTok[lower] = true
		if utf8.RuneCountInString(tok) >= 3 {
			if len(longTerms) < maxFTSTerms {
				longTerms = append(longTerms, tok)
			}
		} else {
			if len(shortTerms) < maxFTSTerms {
				shortTerms = append(shortTerms, tok)
			}
		}
	}

	// For narrow article scopes, scanning only those articles' indexed entries avoids
	// huge FTS5 posting-list scans on common terms and guarantees 100% scoped recall.
	if allowed != nil && len(allowed) <= smallScopeMaxArticles {
		if ids, handled := keywordCandidatesSmallScope(ctx, db, q, longTerms, shortTerms, allowed, exclArt, exclAnn, afterAt, limit); handled {
			return ids
		}
	}

	if caps.hasFTS && (len(longTerms) > 0 || utf8.RuneCountInString(q) >= 3) {
		var ftsQ string
		var extraLikes []string
		if len(longTerms) > 0 {
			quoted := make([]string, len(longTerms))
			for i, tok := range longTerms {
				quoted[i] = ftsPhrase(tok)
			}
			ftsQ = strings.Join(quoted, " AND ")
			extraLikes = shortTerms
		} else {
			ftsQ = ftsPhrase(q)
		}

		var where []string
		args := make([]any, 0, 12)
		where = append(where, `reading_memory_evidence_fts MATCH ?`)
		args = append(args, ftsQ)
		where, args = appendArticleScopeFilter(where, args, "f.article_id", allowed)
		if exclArt != "" {
			where = append(where, `f.article_id != ?`)
			args = append(args, exclArt)
		}
		if exclAnn != "" {
			where = append(where, `e.target_id != ?`)
			args = append(args, exclAnn)
		}
		if afterAt != "" {
			where = append(where, `e.source_created_at > ?`)
			args = append(args, afterAt)
		}
		for _, tok := range extraLikes {
			where = append(where, `e.search_text LIKE ? ESCAPE '\'`)
			args = append(args, likePattern(tok))
		}
		args = append(args, ProjectorVersion, limit)

		sqlStr := `
			SELECT e.id
			FROM reading_memory_evidence_fts f
			INNER JOIN reading_memory_evidence_entries e ON e.id = f.entry_id
			WHERE ` + strings.Join(where, " AND ") + `
			ORDER BY (e.projector_version = ?) DESC, e.is_judgment DESC, e.is_user_authored DESC, bm25(reading_memory_evidence_fts) ASC, e.source_updated_at DESC, e.article_id ASC, e.id ASC
			LIMIT ?
		`
		if rows, qErr := db.Query(ctx, sqlStr, args...); qErr == nil {
			ids := make([]string, 0, len(rows.Values))
			for _, r := range rows.Values {
				ids = append(ids, strAny(r[0]))
			}
			return ids
		}
	}

	// Short (<3 rune) queries or databases without FTS5 use filtered LIKE directly.
	var where []string
	args := make([]any, 0, 12)
	likeTerms := rawFields
	if len(likeTerms) == 0 {
		likeTerms = []string{q}
	}
	if len(likeTerms) > maxFTSTerms {
		likeTerms = likeTerms[:maxFTSTerms]
	}
	for _, tok := range likeTerms {
		where = append(where, `search_text LIKE ? ESCAPE '\'`)
		args = append(args, likePattern(tok))
	}
	where, args = appendArticleScopeFilter(where, args, "article_id", allowed)
	if exclArt != "" {
		where = append(where, `article_id != ?`)
		args = append(args, exclArt)
	}
	if exclAnn != "" {
		where = append(where, `target_id != ?`)
		args = append(args, exclAnn)
	}
	if afterAt != "" {
		where = append(where, `source_created_at > ?`)
		args = append(args, afterAt)
	}
	args = append(args, ProjectorVersion, limit)

	sqlStr := `
		SELECT id
		FROM reading_memory_evidence_entries
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY (projector_version = ?) DESC, is_judgment DESC, is_user_authored DESC, source_updated_at DESC, article_id ASC, id ASC
		LIMIT ?
	`
	rows, qErr := db.Query(ctx, sqlStr, args...)
	if qErr != nil {
		return nil
	}
	ids := make([]string, 0, len(rows.Values))
	for _, r := range rows.Values {
		ids = append(ids, strAny(r[0]))
	}
	return ids
}

func keywordCandidatesSmallScope(ctx context.Context, db *sqlite.DB, q string, longTerms, shortTerms []string, allowed map[string]bool, exclArt, exclAnn, afterAt string, limit int) ([]string, bool) {
	artIDs := make([]string, 0, len(allowed))
	for id := range allowed {
		if exclArt != "" && id == exclArt {
			continue
		}
		artIDs = append(artIDs, id)
	}
	if len(artIDs) == 0 {
		return nil, true
	}
	sort.Strings(artIDs)

	countArgs := make([]any, len(artIDs))
	for i, id := range artIDs {
		countArgs[i] = id
	}
	cRows, err := db.Query(ctx, `SELECT count(*) FROM reading_memory_evidence_entries WHERE article_id IN (`+sqlPlaceholders(len(artIDs))+`)`, countArgs...)
	if err != nil || len(cRows.Values) == 0 {
		return nil, false
	}
	scopedCount := int64FromAny(cRows.Values[0][0])
	if scopedCount == 0 {
		return nil, true
	}
	if scopedCount > smallScopeMaxEntries {
		return nil, false
	}

	var where []string
	args := make([]any, 0, len(artIDs)+3)
	where = append(where, `article_id IN (`+sqlPlaceholders(len(artIDs))+`)`)
	for _, id := range artIDs {
		args = append(args, id)
	}
	if exclAnn != "" {
		where = append(where, `target_id != ?`)
		args = append(args, exclAnn)
	}
	if afterAt != "" {
		where = append(where, `source_created_at > ?`)
		args = append(args, afterAt)
	}

	rows, err := db.Query(ctx, `
		SELECT id, article_id, projector_version, is_judgment, is_user_authored, source_updated_at, search_text
		FROM reading_memory_evidence_entries
		WHERE `+strings.Join(where, " AND "), args...)
	if err != nil {
		return nil, false
	}

	var requiredLower []string
	if len(longTerms) > 0 {
		requiredLower = make([]string, 0, len(longTerms)+len(shortTerms))
		for _, t := range longTerms {
			requiredLower = append(requiredLower, strings.ToLower(t))
		}
		for _, t := range shortTerms {
			requiredLower = append(requiredLower, strings.ToLower(t))
		}
	} else {
		requiredLower = []string{strings.ToLower(q)}
	}

	type scopedHit struct {
		id         string
		articleID  string
		isCurrent  bool
		isJudgment bool
		isUser     bool
		updatedAt  string
		termCount  int
	}
	hits := make([]scopedHit, 0, min(len(rows.Values), limit))
	for _, r := range rows.Values {
		lowerText := strings.ToLower(strAny(r[6]))
		matched := true
		totalOcc := 0
		for _, needle := range requiredLower {
			cnt := strings.Count(lowerText, needle)
			if cnt == 0 {
				matched = false
				break
			}
			totalOcc += cnt
		}
		if !matched {
			continue
		}
		hits = append(hits, scopedHit{
			id:         strAny(r[0]),
			articleID:  strAny(r[1]),
			isCurrent:  strAny(r[2]) == ProjectorVersion,
			isJudgment: int64FromAny(r[3]) != 0,
			isUser:     int64FromAny(r[4]) != 0,
			updatedAt:  strAny(r[5]),
			termCount:  totalOcc,
		})
	}
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.isCurrent != b.isCurrent {
			return a.isCurrent
		}
		if a.isJudgment != b.isJudgment {
			return a.isJudgment
		}
		if a.isUser != b.isUser {
			return a.isUser
		}
		if a.termCount != b.termCount {
			return a.termCount > b.termCount
		}
		if a.updatedAt != b.updatedAt {
			return a.updatedAt > b.updatedAt
		}
		if a.articleID != b.articleID {
			return a.articleID < b.articleID
		}
		return a.id < b.id
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = h.id
	}
	return ids, true
}

func appendArticleScopeFilter(where []string, args []any, column string, allowed map[string]bool) ([]string, []any) {
	if allowed == nil {
		return where, args
	}
	ids := make([]string, 0, len(allowed))
	for id := range allowed {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) <= sqlInlineArticleIDLimit {
		where = append(where, column+` IN (`+sqlPlaceholders(len(ids))+`)`)
		for _, id := range ids {
			args = append(args, id)
		}
		return where, args
	}
	raw, _ := json.Marshal(ids)
	where = append(where, column+` IN (SELECT value FROM json_each(?))`)
	args = append(args, string(raw))
	return where, args
}

func ftsPhrase(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func likePattern(s string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
	return "%" + escaped + "%"
}

func (e *Engine) semanticCandidateIDs(ctx context.Context, queryVec []float32, allowed map[string]bool, exclArt, exclAnn, afterAt string, limit int) []string {
	db, err := e.store.DB()
	if err != nil {
		return nil
	}
	if !e.schemaCaps(ctx, db).hasVectors {
		return nil
	}
	return e.vectors.search(ctx, db, ModelInternalID, queryVec, allowed, exclArt, exclAnn, afterAt, limit)
}

func (e *Engine) materializeEvidenceIDs(ctx context.Context, ids []string, allowed map[string]bool, exclArt, exclAnn, afterAt string) []Evidence {
	if len(ids) == 0 {
		return []Evidence{}
	}
	byID := e.materializeEvidenceMap(ctx, ids, allowed, exclArt, exclAnn, afterAt)
	out := collectOrderedEvidence(ids, byID)
	if out == nil {
		return []Evidence{}
	}
	return out
}

func (e *Engine) materializeEvidenceMap(ctx context.Context, ids []string, allowed map[string]bool, exclArt, exclAnn, afterAt string) map[string]Evidence {
	out := make(map[string]Evidence, len(ids))
	if len(ids) == 0 {
		return out
	}
	db, err := e.store.DB()
	if err != nil {
		return out
	}
	caps := e.schemaCaps(ctx, db)
	if !caps.hasEntries || !caps.hasArticles || !caps.hasAnnotations {
		return out
	}

	uniqueIDs := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			uniqueIDs = append(uniqueIDs, id)
		}
	}
	if len(uniqueIDs) == 0 {
		return out
	}

	type rawEvidenceRow struct {
		id         string
		artID      string
		annID      string
		assetType  string
		cmtID      string
		srcVer     string
		srcType    string
		title      string
		byline     string
		anchor     json.RawMessage
		annAuthor  string
		distStatus string
		distText   string
		distPubAt  string
		distUpdAt  string
		annCreated string
		annUpdated string
	}

	rawRows := make([]rawEvidenceRow, 0, len(uniqueIDs))
	commentIDSet := make(map[string]bool)
	distillIDSet := make(map[string]bool)

	const chunkSize = 256
	for start := 0; start < len(uniqueIDs); start += chunkSize {
		end := start + chunkSize
		if end > len(uniqueIDs) {
			end = len(uniqueIDs)
		}
		chunk := uniqueIDs[start:end]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		rows, qErr := db.Query(ctx, `
			SELECT e.id, e.article_id, e.target_id, e.asset_type, coalesce(e.source_comment_id,''), e.source_version,
			       a.source_type, a.title, coalesce(a.byline,''),
			       an.anchor, an.author,
			       coalesce(an.distillation_status,''), coalesce(an.distillation_content,''),
			       coalesce(an.distillation_published_at,''), coalesce(an.distillation_updated_at,''),
			       an.created_at, an.updated_at
			FROM reading_memory_evidence_entries e
			INNER JOIN articles a ON a.id = e.article_id
			INNER JOIN annotations an ON an.id = e.target_id AND an.article_id = e.article_id
			WHERE e.id IN (`+sqlPlaceholders(len(chunk))+`)
		`, args...)
		if qErr != nil {
			continue
		}
		for _, r := range rows.Values {
			artID, annID := strAny(r[1]), strAny(r[2])
			if allowed != nil && !allowed[artID] {
				continue
			}
			if exclArt != "" && artID == exclArt {
				continue
			}
			if exclAnn != "" && annID == exclAnn {
				continue
			}
			srcType := strAny(r[6])
			if srcType == "" {
				srcType = "web"
			}
			anchor := rawJSONAny(r[9])
			if len(anchor) == 0 {
				anchor = json.RawMessage(`{"exact":"","prefix":"","suffix":"","start":0,"end":0}`)
			}
			assetType := strAny(r[3])
			cmtID := strAny(r[4])
			rawRows = append(rawRows, rawEvidenceRow{
				id:         strAny(r[0]),
				artID:      artID,
				annID:      annID,
				assetType:  assetType,
				cmtID:      cmtID,
				srcVer:     strAny(r[5]),
				srcType:    srcType,
				title:      strAny(r[7]),
				byline:     strAny(r[8]),
				anchor:     anchor,
				annAuthor:  strAny(r[10]),
				distStatus: strAny(r[11]),
				distText:   strAny(r[12]),
				distPubAt:  strAny(r[13]),
				distUpdAt:  strAny(r[14]),
				annCreated: strAny(r[15]),
				annUpdated: strAny(r[16]),
			})
			if assetType == "comment" && cmtID != "" {
				commentIDSet[cmtID] = true
			} else if assetType == "distillation" {
				distillIDSet[annID] = true
			}
		}
	}
	if len(rawRows) == 0 {
		return out
	}

	type lightComment struct {
		annotationID string
		author       string
		content      string
		createdAt    string
		pending      bool
	}
	commentsByID := make(map[string]lightComment, len(commentIDSet))
	if len(commentIDSet) > 0 {
		cmtIDs := sortedMapKeys(commentIDSet)
		for start := 0; start < len(cmtIDs); start += chunkSize {
			end := min(start+chunkSize, len(cmtIDs))
			chunk := cmtIDs[start:end]
			args := make([]any, len(chunk))
			for i, id := range chunk {
				args[i] = id
			}
			if rows, qErr := db.Query(ctx, `
				SELECT id, annotation_id, author, content, created_at, coalesce(pending, 0)
				FROM comments
				WHERE id IN (`+sqlPlaceholders(len(chunk))+`)
			`, args...); qErr == nil {
				for _, r := range rows.Values {
					commentsByID[strAny(r[0])] = lightComment{
						annotationID: strAny(r[1]),
						author:       strAny(r[2]),
						content:      strAny(r[3]),
						createdAt:    strAny(r[4]),
						pending:      int64FromAny(r[5]) != 0,
					}
				}
			}
		}
	}

	revsByAsset := map[string]ReviewFold{}
	if caps.hasReviews {
		if len(commentIDSet) > 0 {
			loadReviewsByAssetIDs(ctx, db, "comment", sortedMapKeys(commentIDSet), revsByAsset)
		}
		if len(distillIDSet) > 0 {
			loadReviewsByAssetIDs(ctx, db, "distillation", sortedMapKeys(distillIDSet), revsByAsset)
		}
	}

	for _, row := range rawRows {
		src := EvidenceSource{
			Ref:        store.ContentRef{Kind: "article", ID: row.artID},
			SourceType: row.srcType,
			Title:      row.title,
			Byline:     row.byline,
		}
		var ev *Evidence
		switch row.assetType {
		case "annotation":
			content := anchorExactFromJSON(string(row.anchor))
			if content == "" {
				continue
			}
			ak := "user"
			if row.annAuthor == "ai" {
				ak = "ai"
			}
			ev = &Evidence{
				ID:            row.id,
				AssetType:     "annotation",
				Role:          "source",
				AuthorKind:    ak,
				Content:       content,
				SourceVersion: row.srcVer,
				Source:        src,
				Location:      EvidenceLocation{AnnotationID: row.annID, Anchor: row.anchor},
				CreatedAt:     row.annCreated,
				UpdatedAt:     row.annUpdated,
			}

		case "comment":
			c, ok := commentsByID[row.cmtID]
			if !ok || c.annotationID != row.annID || c.pending || strings.TrimSpace(c.content) == "" {
				continue
			}
			content := strings.TrimSpace(c.content)
			ak := "user"
			if c.author == "ai" {
				ak = "ai"
			}
			var rev *EvidenceReview
			upd := c.createdAt
			if rf, ok := revsByAsset["comment:"+row.cmtID]; ok && rf.LatestDec != "" {
				rev = &EvidenceReview{Decision: rf.LatestDec, ReviewedAt: rf.LatestAt}
				if rf.LatestDec == "changed" && rf.Content != "" {
					content = rf.Content
					ak = "user"
				}
				if rf.LatestAt > upd {
					upd = rf.LatestAt
				}
			}
			ev = &Evidence{
				ID:            row.id,
				AssetType:     "comment",
				Role:          "judgment",
				AuthorKind:    ak,
				Review:        rev,
				Content:       content,
				SourceVersion: row.srcVer,
				Source:        src,
				Location:      EvidenceLocation{AnnotationID: row.annID, CommentID: row.cmtID, Anchor: row.anchor},
				CreatedAt:     c.createdAt,
				UpdatedAt:     upd,
			}

		case "distillation":
			if row.distStatus != "published" || strings.TrimSpace(row.distText) == "" {
				continue
			}
			content := strings.TrimSpace(row.distText)
			createdAt := row.distPubAt
			if createdAt == "" {
				createdAt = row.annUpdated
			}
			upd := row.distUpdAt
			if upd == "" {
				upd = createdAt
			}
			var rev *EvidenceReview
			if rf, ok := revsByAsset["distillation:"+row.annID]; ok && rf.LatestDec != "" {
				rev = &EvidenceReview{Decision: rf.LatestDec, ReviewedAt: rf.LatestAt}
				if rf.LatestDec == "changed" && rf.Content != "" {
					content = rf.Content
				}
				if rf.LatestAt > upd {
					upd = rf.LatestAt
				}
			}
			ev = &Evidence{
				ID:            row.id,
				AssetType:     "distillation",
				Role:          "judgment",
				AuthorKind:    "user",
				Review:        rev,
				Content:       content,
				SourceVersion: row.srcVer,
				Source:        src,
				Location:      EvidenceLocation{AnnotationID: row.annID, Anchor: row.anchor},
				CreatedAt:     createdAt,
				UpdatedAt:     upd,
			}
		}

		if ev == nil {
			continue
		}
		if afterAt != "" && ev.CreatedAt <= afterAt {
			continue
		}
		out[row.id] = *ev
	}
	return out
}

func loadReviewsByAssetIDs(ctx context.Context, db *sqlite.DB, assetType string, assetIDs []string, out map[string]ReviewFold) {
	const chunkSize = 256
	for start := 0; start < len(assetIDs); start += chunkSize {
		end := min(start+chunkSize, len(assetIDs))
		chunk := assetIDs[start:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, assetType)
		for _, id := range chunk {
			args = append(args, id)
		}
		rows, err := db.Query(ctx, `
			SELECT id, asset_type, asset_id, decision, answer, created_at
			FROM reading_memory_reviews
			WHERE asset_type = ? AND asset_id IN (`+sqlPlaceholders(len(chunk))+`)
			ORDER BY created_at ASC, id ASC
		`, args...)
		if err != nil {
			continue
		}
		foldReviewRows(out, rows.Values)
	}
}

func sortedMapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func mergeRRF(kw, sem []Evidence, limit int) []Evidence {
	scores := map[string]float64{}
	byID := map[string]Evidence{}
	for idx, ev := range kw {
		scores[ev.ID] += 1.0 / float64(40+idx+1)
		byID[ev.ID] = ev
	}
	for idx, ev := range sem {
		scores[ev.ID] += 1.0 / float64(40+idx+1)
		if _, ok := byID[ev.ID]; !ok {
			byID[ev.ID] = ev
		}
	}
	list := make([]Evidence, 0, len(byID))
	for _, ev := range byID {
		list = append(list, ev)
	}
	sort.SliceStable(list, func(i, j int) bool {
		si, sj := scores[list[i].ID], scores[list[j].ID]
		if si != sj {
			return si > sj
		}
		return list[i].UpdatedAt > list[j].UpdatedAt
	})
	return applyBucketsAndDiversity(list, limit)
}

func applyBucketsAndDiversity(items []Evidence, limit int) []Evidence {
	var b1, b2, b3 []Evidence
	for _, ev := range items {
		if ev.Review != nil && ev.Review.Decision == "need_evidence" {
			b3 = append(b3, ev)
		} else if ev.Role == "judgment" {
			b1 = append(b1, ev)
		} else {
			b2 = append(b2, ev)
		}
	}
	ordered := make([]Evidence, 0, len(items))
	ordered = append(ordered, b1...)
	ordered = append(ordered, b2...)
	ordered = append(ordered, b3...)

	perArticleLimit := int(math.Ceil(float64(limit) / 3.0))
	if perArticleLimit < 2 {
		perArticleLimit = 2
	}
	artCount := map[string]int{}
	primary := make([]Evidence, 0, limit)
	deferred := make([]Evidence, 0)
	for _, ev := range ordered {
		aid := ev.Source.Ref.ID
		if artCount[aid] < perArticleLimit {
			artCount[aid]++
			primary = append(primary, ev)
		} else {
			deferred = append(deferred, ev)
		}
	}
	combined := append(primary, deferred...)
	if len(combined) > limit {
		combined = combined[:limit]
	}
	return combined
}

func dotProductBlob(blob []byte, q []float32) float32 {
	var sum float32
	for i := 0; i < len(q); i++ {
		bits := binary.LittleEndian.Uint32(blob[i*4 : i*4+4])
		sum += math.Float32frombits(bits) * q[i]
	}
	return sum
}

func encodeVectorLE(vec []float32) []byte {
	out := make([]byte, len(vec)*4)
	for i, v := range vec {
		binary.LittleEndian.PutUint32(out[i*4:i*4+4], math.Float32bits(v))
	}
	return out
}

func decodeVectorLE(blob []byte) []float32 {
	n := len(blob) / 4
	out := make([]float32, n)
	for i := 0; i < n; i++ {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4 : i*4+4]))
	}
	return out
}
