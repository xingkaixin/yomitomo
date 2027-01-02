package memory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type ReviewAssetRef struct {
	ArticleID    string `json:"articleId"`
	AnnotationID string `json:"annotationId"`
	AssetType    string `json:"assetType"` // comment | distillation
	AssetID      string `json:"assetId"`
}

type ReviewQueueItem struct {
	Asset          ReviewAssetRef `json:"asset"`
	Source         EvidenceSource `json:"source"`
	Quote          string         `json:"quote"`
	FormedAt       string         `json:"formedAt"`
	LastReviewedAt *string        `json:"lastReviewedAt"`
}

type ReviewEvent struct {
	ReviewAssetRef
	ID               string  `json:"id"`
	AssetVersion     string  `json:"assetVersion"`
	JudgmentSnapshot string  `json:"judgmentSnapshot"`
	JudgmentDigest   string  `json:"judgmentDigest"`
	PreviousReviewID *string `json:"previousReviewId"`
	Decision         string  `json:"decision"` // still_agree | changed | need_evidence
	Answer           string  `json:"answer"`
	CreatedAt        string  `json:"createdAt"`
}

type ReviewHistoryCursor struct {
	CreatedAt string `json:"createdAt"`
	ID        string `json:"id"`
}

type ReviewHistoryPage struct {
	Events     []ReviewEvent        `json:"events"`
	NextCursor *ReviewHistoryCursor `json:"nextCursor"`
}

type reviewSessionState struct {
	RequestID      string
	Item           ReviewQueueItem
	BaseContent    string
	CurrentContent string
	AssetVersion   string
	JudgmentDigest string
	HeadReviewID   *string
	Answer         string
	Revealed       bool
	RouteRevision  string
	Comparisons    map[string]*reviewComparisonState
}

type reviewComparisonState struct {
	ComparisonID    string
	Evidence        []Evidence
	Mode            string
	RouteRevision   string
	ProviderChanged bool
}

func (e *Engine) ReviewQueue(ctx context.Context) (map[string]any, error) {
	db, err := e.store.DB()
	if err != nil {
		return nil, err
	}
	caps := e.schemaCaps(ctx, db)

	const (
		candidateLimit = 64
		evidenceLimit  = 128
	)

	type candidate struct {
		asset       ReviewAssetRef
		formedAt    string
		lastRev     *string
		dueAt       string
		evidenceID  string
		effectiveAt time.Time
		item        ReviewQueueItem
	}

	var eligibleCount int64
	all := make([]candidate, 0, candidateLimit*3)

	// 1. Published distillations: count + top 64 due without joining articles or reading anchors.
	if caps.hasAnnotations {
		if rows, qErr := db.Query(ctx, `
			SELECT count(*)
			FROM annotations an
			WHERE an.distillation_status = 'published'
			  AND coalesce(an.distillation_content,'') != ''
			  AND coalesce(an.distillation_revision,'') != ''
		`); qErr == nil && len(rows.Values) > 0 {
			eligibleCount += int64FromAny(rows.Values[0][0])
		}

		distSQL := `
			SELECT an.id, an.article_id,
			       coalesce(an.distillation_published_at, an.updated_at) AS formed_at,
			       '' AS last_rev
			FROM annotations an
			WHERE an.distillation_status = 'published'
			  AND coalesce(an.distillation_content,'') != ''
			  AND coalesce(an.distillation_revision,'') != ''
			ORDER BY coalesce(an.distillation_published_at, an.updated_at) ASC
			LIMIT ?
		`
		if caps.hasReviews {
			distSQL = `
				WITH rev AS (
					SELECT asset_id, max(created_at) AS last_rev
					FROM reading_memory_reviews
					WHERE asset_type = 'distillation' AND created_at != ''
					GROUP BY asset_id
				)
				SELECT an.id, an.article_id,
				       coalesce(an.distillation_published_at, an.updated_at) AS formed_at,
				       coalesce(rev.last_rev, '') AS last_rev
				FROM annotations an
				LEFT JOIN rev ON rev.asset_id = an.id
				WHERE an.distillation_status = 'published'
				  AND coalesce(an.distillation_content,'') != ''
				  AND coalesce(an.distillation_revision,'') != ''
				ORDER BY coalesce(nullif(rev.last_rev, ''), coalesce(an.distillation_published_at, an.updated_at)) ASC
				LIMIT ?
			`
		}
		if rows, qErr := db.Query(ctx, distSQL, candidateLimit); qErr == nil {
			for _, r := range rows.Values {
				annID, artID := strAny(r[0]), strAny(r[1])
				formed := strAny(r[2])
				var lastRev *string
				due := formed
				if lr := strAny(r[3]); lr != "" {
					lastRev = &lr
					due = lr
				}
				all = append(all, candidate{
					asset:      ReviewAssetRef{ArticleID: artID, AnnotationID: annID, AssetType: "distillation", AssetID: annID},
					formedAt:   formed,
					lastRev:    lastRev,
					dueAt:      due,
					evidenceID: "reading_evidence_distillation:" + annID,
				})
			}
		}

		// 2. Non-pending comments: single-pass grouped count (avoids per-row EXISTS probes on AI comments)
		//    plus disjoint split (unreviewed via comments_created_at_idx, reviewed via reading_memory_reviews_history_idx).
		if rows, qErr := db.Query(ctx, `
			SELECT coalesce(sum(CASE WHEN has_user > 0 THEN eligible_cnt ELSE 0 END), 0)
			FROM (
				SELECT
					sum(CASE WHEN coalesce(pending, 0) = 0 AND trim(content) != '' AND coalesce(asset_revision, '') != '' THEN 1 ELSE 0 END) AS eligible_cnt,
					max(CASE WHEN author != 'ai' AND coalesce(pending, 0) = 0 AND trim(content) != '' THEN 1 ELSE 0 END) AS has_user
				FROM comments
				GROUP BY annotation_id
			)
		`); qErr == nil && len(rows.Values) > 0 {
			eligibleCount += int64FromAny(rows.Values[0][0])
		}

		unreviewedSQL := `
			SELECT c.id, c.annotation_id, c.created_at
			FROM comments c
			WHERE coalesce(c.pending, 0) = 0
			  AND trim(c.content) != ''
			  AND coalesce(c.asset_revision,'') != ''
			  AND (c.author != 'ai' OR EXISTS (
				SELECT 1 FROM comments uc
				WHERE uc.annotation_id = c.annotation_id
				  AND uc.author != 'ai'
				  AND coalesce(uc.pending,0) = 0
				  AND trim(uc.content) != ''
			  ))
			ORDER BY c.created_at ASC
			LIMIT ?
		`
		if caps.hasReviews {
			unreviewedSQL = `
				SELECT c.id, c.annotation_id, c.created_at
				FROM comments c
				WHERE coalesce(c.pending, 0) = 0
				  AND trim(c.content) != ''
				  AND coalesce(c.asset_revision,'') != ''
				  AND (c.author != 'ai' OR EXISTS (
					SELECT 1 FROM comments uc
					WHERE uc.annotation_id = c.annotation_id
					  AND uc.author != 'ai'
					  AND coalesce(uc.pending,0) = 0
					  AND trim(uc.content) != ''
				  ))
				  AND NOT EXISTS (
					SELECT 1 FROM reading_memory_reviews rv
					WHERE rv.asset_type = 'comment' AND rv.asset_id = c.id AND rv.created_at != ''
				  )
				ORDER BY c.created_at ASC
				LIMIT ?
			`
		}
		if rows, qErr := db.Query(ctx, unreviewedSQL, candidateLimit); qErr == nil {
			for _, r := range rows.Values {
				cmtID, annID, formed := strAny(r[0]), strAny(r[1]), strAny(r[2])
				all = append(all, candidate{
					asset:      ReviewAssetRef{AnnotationID: annID, AssetType: "comment", AssetID: cmtID},
					formedAt:   formed,
					dueAt:      formed,
					evidenceID: "reading_evidence_comment:" + cmtID,
				})
			}
		}

		if caps.hasReviews {
			if rows, qErr := db.Query(ctx, `
				WITH rev AS (
					SELECT asset_id, max(created_at) AS last_rev
					FROM reading_memory_reviews
					WHERE asset_type = 'comment' AND created_at != ''
					GROUP BY asset_id
				)
				SELECT c.id, c.annotation_id, c.created_at, rev.last_rev
				FROM rev
				INNER JOIN comments c ON c.id = rev.asset_id
				WHERE coalesce(c.pending, 0) = 0
				  AND trim(c.content) != ''
				  AND coalesce(c.asset_revision,'') != ''
				  AND (c.author != 'ai' OR EXISTS (
					SELECT 1 FROM comments uc
					WHERE uc.annotation_id = c.annotation_id
					  AND uc.author != 'ai'
					  AND coalesce(uc.pending,0) = 0
					  AND trim(uc.content) != ''
				  ))
				ORDER BY rev.last_rev ASC
				LIMIT ?
			`, candidateLimit); qErr == nil {
				for _, r := range rows.Values {
					cmtID, annID, formed, lr := strAny(r[0]), strAny(r[1]), strAny(r[2]), strAny(r[3])
					lastRev := lr
					all = append(all, candidate{
						asset:      ReviewAssetRef{AnnotationID: annID, AssetType: "comment", AssetID: cmtID},
						formedAt:   formed,
						lastRev:    &lastRev,
						dueAt:      lr,
						evidenceID: "reading_evidence_comment:" + cmtID,
					})
				}
			}
		}
	}

	sort.Slice(all, func(i, j int) bool { return all[i].dueAt < all[j].dueAt })
	if len(all) > candidateLimit {
		all = all[:candidateLimit]
	}

	// 3. Hydrate article metadata and quotes ONLY for the <=64 winning candidates.
	if len(all) > 0 {
		annSet := make(map[string]bool, len(all))
		for i := range all {
			annSet[all[i].asset.AnnotationID] = true
		}
		annIDs := sortedMapKeys(annSet)
		args := make([]any, len(annIDs))
		for i, id := range annIDs {
			args[i] = id
		}
		type annMeta struct {
			articleID  string
			title      string
			byline     string
			sourceType string
			quote      string
		}
		metaByAnn := make(map[string]annMeta, len(annIDs))
		if rows, qErr := db.Query(ctx, `
			SELECT an.id, an.article_id, a.title, coalesce(a.byline,''), a.source_type, an.anchor
			FROM annotations an
			INNER JOIN articles a ON a.id = an.article_id
			WHERE an.id IN (`+sqlPlaceholders(len(annIDs))+`)
		`, args...); qErr == nil {
			for _, r := range rows.Values {
				metaByAnn[strAny(r[0])] = annMeta{
					articleID:  strAny(r[1]),
					title:      strAny(r[2]),
					byline:     strAny(r[3]),
					sourceType: strAny(r[4]),
					quote:      anchorExactFromJSON(strAny(r[5])),
				}
			}
		}

		hydrated := all[:0]
		for i := range all {
			m, ok := metaByAnn[all[i].asset.AnnotationID]
			if !ok {
				continue
			}
			all[i].asset.ArticleID = m.articleID
			t, _ := time.Parse(time.RFC3339Nano, all[i].dueAt)
			all[i].effectiveAt = t
			all[i].item = ReviewQueueItem{
				Asset: all[i].asset,
				Source: EvidenceSource{
					Ref:        store.ContentRef{Kind: "article", ID: m.articleID},
					SourceType: m.sourceType,
					Title:      m.title,
					Byline:     m.byline,
				},
				Quote:          m.quote,
				FormedAt:       all[i].formedAt,
				LastReviewedAt: all[i].lastRev,
			}
			hydrated = append(hydrated, all[i])
		}
		all = hydrated
	}
	timeCount := len(all)

	// 4. Apply 30-day semantic boost when semantic index is available.
	mode := "time"
	semCandCount := 0
	recentEvCount := 0
	if e.activeQueryModelVersion(ctx) != nil && len(all) > 0 && caps.hasVectors {
		cutoff30 := time.Now().UTC().AddDate(0, 0, -30).Format("2006-01-02T15:04:05.000Z")
		cutoff7 := time.Now().UTC().AddDate(0, 0, -7).Format("2006-01-02T15:04:05.000Z")

		evIDs := make([]string, len(all))
		dueAts := make([]string, len(all))
		for i := range all {
			evIDs[i] = all[i].evidenceID
			dueAts[i] = all[i].dueAt
		}

		boosts, sCount, rCount, handled := e.vectors.reviewBoostIfLoaded(ctx, db, ModelInternalID, cutoff30, cutoff7, evIDs, dueAts, evidenceLimit)
		if handled {
			semCandCount = sCount
			recentEvCount = rCount
			for i, boostDays := range boosts {
				if boostDays != 0 {
					all[i].effectiveAt = all[i].effectiveAt.Add(-time.Duration(boostDays * float64(24*time.Hour)))
				}
			}
		} else {
			type recentVec struct {
				created string
				vec     []float32
			}
			var recent []recentVec
			// Select top 128 recent IDs before reading 3 KiB vector blobs so SQLite never sorts blobs.
			if rows, qErr := db.Query(ctx, `
				SELECT sub.source_created_at, v.vector
				FROM (
					SELECT e.id, e.source_created_at
					FROM reading_memory_evidence_entries e
					INNER JOIN reading_memory_evidence_vectors v2
					  ON v2.evidence_id = e.id AND v2.model_version = ?
					WHERE e.source_created_at >= ?
					ORDER BY e.source_created_at DESC
					LIMIT ?
				) sub
				INNER JOIN reading_memory_evidence_vectors v
				  ON v.evidence_id = sub.id AND v.model_version = ?
				ORDER BY sub.source_created_at DESC
			`, ModelInternalID, cutoff30, evidenceLimit, ModelInternalID); qErr == nil {
				recent = make([]recentVec, 0, len(rows.Values))
				for _, r := range rows.Values {
					if blob, ok := r[1].([]byte); ok && len(blob) == ModelVectorDimension*4 {
						recent = append(recent, recentVec{created: strAny(r[0]), vec: decodeVectorLE(blob)})
					}
				}
			}
			recentEvCount = len(recent)
			if len(recent) > 0 {
				args := make([]any, 0, len(evIDs)+1)
				args = append(args, ModelInternalID)
				for _, id := range evIDs {
					args = append(args, id)
				}
				candVecs := make(map[string][]float32, len(evIDs))
				if rows, qErr := db.Query(ctx, `
					SELECT evidence_id, vector
					FROM reading_memory_evidence_vectors
					WHERE model_version = ? AND evidence_id IN (`+sqlPlaceholders(len(evIDs))+`)
				`, args...); qErr == nil {
					for _, r := range rows.Values {
						if blob, ok := r[1].([]byte); ok && len(blob) == ModelVectorDimension*4 {
							candVecs[strAny(r[0])] = decodeVectorLE(blob)
						}
					}
				}
				for i := range all {
					cVec, ok := candVecs[all[i].evidenceID]
					if !ok {
						continue
					}
					semCandCount++
					var maxRecent, maxNewer float32
					for _, rv := range recent {
						sim := dotProduct768(cVec, rv.vec)
						if rv.created >= cutoff7 && sim > maxRecent {
							maxRecent = sim
						}
						if rv.created > all[i].dueAt && sim > maxNewer {
							maxNewer = sim
						}
					}
					boostDays := float64(maxRecent+maxNewer) / 2.0 * 7.0
					all[i].effectiveAt = all[i].effectiveAt.Add(-time.Duration(boostDays * float64(24*time.Hour)))
				}
			}
		}
		if semCandCount > 0 {
			mode = "semantic"
			sort.Slice(all, func(i, j int) bool { return all[i].effectiveAt.Before(all[j].effectiveAt) })
		}
	}

	items := make([]ReviewQueueItem, 0, len(all))
	for _, c := range all {
		items = append(items, c.item)
	}
	return map[string]any{
		"items":      items,
		"mode":       mode,
		"projection": e.ProjectionStatus(ctx),
		"semantic":   e.SemanticStatus(ctx),
		"coverage": map[string]any{
			"eligibleAssetCount":     int(eligibleCount),
			"timeCandidateCount":     timeCount,
			"semanticCandidateCount": semCandCount,
			"recentEvidenceCount":    recentEvCount,
		},
		"semanticWindow": map[string]any{"candidateLimit": candidateLimit, "evidenceLimit": evidenceLimit, "lookbackDays": 30},
	}, nil
}

func (e *Engine) ReviewStart(ctx context.Context, requestID string, asset ReviewAssetRef) (map[string]any, error) {
	sess, err := e.loadReviewAssetSession(ctx, requestID, asset)
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	e.reviewSessions[requestID] = sess
	e.mu.Unlock()

	cfg, _ := e.store.ReadSettings(ctx)
	return map[string]any{
		"requestId":             requestID,
		"asset":                 sess.Item.Asset,
		"source":                sess.Item.Source,
		"quote":                 sess.Item.Quote,
		"formedAt":              sess.Item.FormedAt,
		"lastReviewedAt":        sess.Item.LastReviewedAt,
		"provider":              e.providerDescriptor(ctx, cfg),
		"routeRevision":         sess.RouteRevision,
		"remoteConsentRequired": !cfg.ReadingMemoryRemoteConsent,
	}, nil
}

func (e *Engine) ReviewReveal(ctx context.Context, requestID, answer string) (map[string]any, error) {
	e.mu.Lock()
	sess, ok := e.reviewSessions[requestID]
	e.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("review session not found: %s", requestID)
	}
	sess.Answer = strings.TrimSpace(answer)
	sess.Revealed = true

	hist, err := e.listReviewHistoryPage(ctx, sess.Item.Asset.AssetType, sess.Item.Asset.AssetID, nil, 50)
	if err != nil {
		return nil, err
	}
	cfg, _ := e.store.ReadSettings(ctx)
	return map[string]any{
		"requestId":             requestID,
		"asset":                 sess.Item.Asset,
		"source":                sess.Item.Source,
		"quote":                 sess.Item.Quote,
		"formedAt":              sess.Item.FormedAt,
		"lastReviewedAt":        sess.Item.LastReviewedAt,
		"provider":              e.providerDescriptor(ctx, cfg),
		"routeRevision":         sess.RouteRevision,
		"remoteConsentRequired": !cfg.ReadingMemoryRemoteConsent,
		"answer":                sess.Answer,
		"currentJudgment":       sess.CurrentContent,
		"baseJudgment":          sess.BaseContent,
		"history":               hist,
		"sourceTarget": map[string]any{
			"articleId":    sess.Item.Asset.ArticleID,
			"annotationId": sess.Item.Asset.AnnotationID,
		},
	}, nil
}

func (e *Engine) ReviewHistory(ctx context.Context, requestID string, cursor *ReviewHistoryCursor) (ReviewHistoryPage, error) {
	e.mu.Lock()
	sess, ok := e.reviewSessions[requestID]
	e.mu.Unlock()
	if !ok {
		return ReviewHistoryPage{Events: []ReviewEvent{}}, fmt.Errorf("review session not found")
	}
	return e.listReviewHistoryPage(ctx, sess.Item.Asset.AssetType, sess.Item.Asset.AssetID, cursor, 50)
}

func (e *Engine) ReviewSubmit(ctx context.Context, requestID, eventID, decision string) (map[string]any, error) {
	e.mu.Lock()
	sess, ok := e.reviewSessions[requestID]
	e.mu.Unlock()
	if !ok || !sess.Revealed {
		return nil, fmt.Errorf("review session not revealed")
	}
	if decision != "still_agree" && decision != "changed" && decision != "need_evidence" {
		return nil, fmt.Errorf("invalid review decision")
	}
	if decision != "need_evidence" && strings.TrimSpace(sess.Answer) == "" {
		return nil, fmt.Errorf("answer is required")
	}

	db, err := e.store.DB()
	if err != nil {
		return nil, err
	}
	// Idempotency check on eventId.
	if rows, qErr := db.Query(ctx, `
		SELECT id, article_id, annotation_id, asset_type, asset_id, asset_version,
		       judgment_snapshot, judgment_digest, previous_review_id, decision, answer, created_at
		FROM reading_memory_reviews WHERE id = ? LIMIT 1
	`, eventID); qErr == nil && len(rows.Values) > 0 {
		ev := rowToReviewEvent(rows.Values[0])
		return map[string]any{"requestId": requestID, "event": ev}, nil
	}

	// Re-verify live asset version & head review for optimistic concurrency.
	fresh, err := e.loadReviewAssetSession(ctx, requestID, sess.Item.Asset)
	if err != nil {
		return nil, err
	}
	if fresh.AssetVersion != sess.AssetVersion || fresh.JudgmentDigest != sess.JudgmentDigest {
		return nil, fmt.Errorf("review asset changed concurrently")
	}
	if (fresh.HeadReviewID == nil) != (sess.HeadReviewID == nil) || (fresh.HeadReviewID != nil && *fresh.HeadReviewID != *sess.HeadReviewID) {
		return nil, fmt.Errorf("review chain advanced concurrently")
	}

	now := store.NowISO()
	var prevID any
	if sess.HeadReviewID != nil {
		prevID = *sess.HeadReviewID
	}
	err = db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		_, err := tx.Execute(`
			INSERT INTO reading_memory_reviews (
				id, article_id, annotation_id, asset_type, asset_id, asset_version,
				judgment_snapshot, judgment_digest, previous_review_id, decision, answer, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, eventID, sess.Item.Asset.ArticleID, sess.Item.Asset.AnnotationID, sess.Item.Asset.AssetType,
			sess.Item.Asset.AssetID, sess.AssetVersion, sess.CurrentContent, sess.JudgmentDigest,
			prevID, decision, sess.Answer, now)
		return err
	})
	if err != nil {
		return nil, err
	}

	go e.OnAnnotationMutated(sess.Item.Asset.ArticleID, sess.Item.Asset.AnnotationID)

	ev := ReviewEvent{
		ReviewAssetRef:   sess.Item.Asset,
		ID:               eventID,
		AssetVersion:     sess.AssetVersion,
		JudgmentSnapshot: sess.CurrentContent,
		JudgmentDigest:   sess.JudgmentDigest,
		PreviousReviewID: sess.HeadReviewID,
		Decision:         decision,
		Answer:           sess.Answer,
		CreatedAt:        now,
	}
	return map[string]any{"requestId": requestID, "event": ev}, nil
}

func (e *Engine) ReviewSearchEvidence(ctx context.Context, requestID, comparisonID, expectedRouteRevision string) (map[string]any, error) {
	e.mu.Lock()
	sess, ok := e.reviewSessions[requestID]
	e.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("review session not found")
	}
	afterAt := sess.Item.FormedAt
	if sess.Item.LastReviewedAt != nil && *sess.Item.LastReviewedAt != "" {
		afterAt = *sess.Item.LastReviewedAt
	}
	res := e.SearchEvidence(ctx, SearchOptions{
		Query:               sess.CurrentContent + " " + sess.Item.Quote,
		Scope:               Scope{Kind: "library"},
		ExcludeAnnotationID: sess.Item.Asset.AnnotationID,
		AfterCreatedAt:      afterAt,
		Limit:               6,
	})
	cfg, _ := e.store.ReadSettings(ctx)
	curRev := e.computeRouteRevision(ctx, cfg)
	e.mu.Lock()
	if sess.Comparisons == nil {
		sess.Comparisons = map[string]*reviewComparisonState{}
	}
	sess.Comparisons[comparisonID] = &reviewComparisonState{
		ComparisonID:    comparisonID,
		Evidence:        res.Evidence,
		Mode:            res.Mode,
		RouteRevision:   curRev,
		ProviderChanged: expectedRouteRevision != "" && expectedRouteRevision != curRev,
	}
	e.mu.Unlock()

	out := map[string]any{
		"requestId":             requestID,
		"comparisonId":          comparisonID,
		"evidence":              res.Evidence,
		"mode":                  res.Mode,
		"projection":            e.ProjectionStatus(ctx),
		"semantic":              e.SemanticStatus(ctx),
		"provider":              e.providerDescriptor(ctx, cfg),
		"remoteConsentRequired": !cfg.ReadingMemoryRemoteConsent,
	}
	if expectedRouteRevision != "" && expectedRouteRevision != curRev {
		out["providerChanged"] = true
	}
	return out, nil
}

func (e *Engine) ReviewCompareEvidence(ctx context.Context, requestID, comparisonID string) (map[string]any, error) {
	e.mu.Lock()
	sess, ok := e.reviewSessions[requestID]
	var cmp *reviewComparisonState
	if ok && sess.Comparisons != nil {
		cmp = sess.Comparisons[comparisonID]
	}
	e.mu.Unlock()
	if !ok || cmp == nil {
		return nil, fmt.Errorf("review comparison session not found")
	}
	cfg, _ := e.store.ReadSettings(ctx)
	prov, apiKey, isOAuth, changed := e.judgmentProvider(ctx, cfg, cmp.RouteRevision, cmp.ProviderChanged)
	judgment := e.runJudgment(ctx, "evidence-comparison", map[string]any{
		"kind":     "evidence-comparison",
		"judgment": sess.CurrentContent,
	}, cmp.Evidence, prov, apiKey, isOAuth)

	out := map[string]any{
		"requestId":             requestID,
		"comparisonId":          comparisonID,
		"evidence":              cmp.Evidence,
		"mode":                  cmp.Mode,
		"projection":            e.ProjectionStatus(ctx),
		"semantic":              e.SemanticStatus(ctx),
		"provider":              e.providerDescriptor(ctx, cfg),
		"remoteConsentRequired": !cfg.ReadingMemoryRemoteConsent,
		"judgment":              judgment,
	}
	if changed {
		judgment.Reason = "failed"
		out["judgment"] = judgment
		out["providerChanged"] = true
	}
	if prov != nil {
		out["sentProvider"] = providerToDesc(prov)
	}
	return out, nil
}

func (e *Engine) ReviewCancel(requestID, comparisonID string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if comparisonID != "" {
		if sess, ok := e.reviewSessions[requestID]; ok && sess.Comparisons != nil {
			delete(sess.Comparisons, comparisonID)
		}
		return
	}
	delete(e.reviewSessions, requestID)
}

func (e *Engine) loadReviewAssetSession(ctx context.Context, requestID string, asset ReviewAssetRef) (*reviewSessionState, error) {
	db, err := e.store.DB()
	if err != nil {
		return nil, err
	}
	artRows, err := db.Query(ctx, `SELECT id, source_type, title, coalesce(byline,'') FROM articles WHERE id = ? LIMIT 1`, asset.ArticleID)
	if err != nil || len(artRows.Values) == 0 {
		return nil, fmt.Errorf("article not found")
	}
	artRow := artRows.Values[0]
	srcType := strAny(artRow[1])
	if srcType == "" {
		srcType = "web"
	}
	src := EvidenceSource{
		Ref:        store.ContentRef{Kind: "article", ID: strAny(artRow[0])},
		SourceType: srcType,
		Title:      strAny(artRow[2]),
		Byline:     strAny(artRow[3]),
	}

	annRows, err := db.Query(ctx, `
		SELECT id, anchor, coalesce(distillation_status,''), coalesce(distillation_content,''),
		       coalesce(distillation_published_at,''), coalesce(distillation_revision,'initial'), updated_at
		FROM annotations
		WHERE id = ? AND article_id = ?
		LIMIT 1
	`, asset.AnnotationID, asset.ArticleID)
	if err != nil || len(annRows.Values) == 0 {
		return nil, fmt.Errorf("annotation not found")
	}
	annRow := annRows.Values[0]
	annID := strAny(annRow[0])
	anchorRaw := strAny(annRow[1])

	var baseContent, formedAt, assetVersion string
	if asset.AssetType == "distillation" {
		if strAny(annRow[2]) != "published" {
			return nil, fmt.Errorf("distillation not published")
		}
		baseContent = strings.TrimSpace(strAny(annRow[3]))
		formedAt = strAny(annRow[4])
		if formedAt == "" {
			formedAt = strAny(annRow[6])
		}
		assetVersion = strAny(annRow[5])
	} else {
		cmtRows, qErr := db.Query(ctx, `
			SELECT content, created_at, coalesce(asset_revision,'initial')
			FROM comments
			WHERE id = ? AND annotation_id = ?
			LIMIT 1
		`, asset.AssetID, annID)
		if qErr != nil || len(cmtRows.Values) == 0 {
			return nil, fmt.Errorf("comment not found")
		}
		baseContent = strings.TrimSpace(strAny(cmtRows.Values[0][0]))
		formedAt = strAny(cmtRows.Values[0][1])
		assetVersion = strAny(cmtRows.Values[0][2])
	}
	if assetVersion == "" {
		assetVersion = "initial"
	}

	revs := loadThreadReviews(ctx, db, asset.ArticleID, annID)
	curContent := baseContent
	var lastReviewedAt *string
	var headID *string
	if rf, ok := revs[asset.AssetType+":"+asset.AssetID]; ok && rf.LatestID != "" {
		hid := rf.LatestID
		headID = &hid
		la := rf.LatestAt
		lastReviewedAt = &la
		if rf.LatestDec == "changed" && rf.Content != "" {
			curContent = rf.Content
		}
	}

	sum := sha256.Sum256([]byte(curContent))
	cfg, _ := e.store.ReadSettings(ctx)
	return &reviewSessionState{
		RequestID: requestID,
		Item: ReviewQueueItem{
			Asset:          asset,
			Source:         src,
			Quote:          anchorExactFromJSON(anchorRaw),
			FormedAt:       formedAt,
			LastReviewedAt: lastReviewedAt,
		},
		BaseContent:    baseContent,
		CurrentContent: curContent,
		AssetVersion:   assetVersion,
		JudgmentDigest: hex.EncodeToString(sum[:]),
		HeadReviewID:   headID,
		RouteRevision:  e.computeRouteRevision(ctx, cfg),
	}, nil
}

func (e *Engine) listReviewHistoryPage(ctx context.Context, assetType, assetID string, cursor *ReviewHistoryCursor, pageSize int) (ReviewHistoryPage, error) {
	db, err := e.store.DB()
	if err != nil {
		return ReviewHistoryPage{Events: []ReviewEvent{}}, err
	}
	if !e.schemaCaps(ctx, db).hasReviews {
		return ReviewHistoryPage{Events: []ReviewEvent{}}, nil
	}
	var rows sqlite.Rows
	if cursor != nil && cursor.CreatedAt != "" && cursor.ID != "" {
		rows, err = db.Query(ctx, `
			SELECT id, article_id, annotation_id, asset_type, asset_id, asset_version,
			       judgment_snapshot, judgment_digest, previous_review_id, decision, answer, created_at
			FROM reading_memory_reviews
			WHERE asset_type = ? AND asset_id = ?
			  AND (created_at < ? OR (created_at = ? AND id < ?))
			ORDER BY created_at DESC, id DESC
			LIMIT ?
		`, assetType, assetID, cursor.CreatedAt, cursor.CreatedAt, cursor.ID, pageSize+1)
	} else {
		rows, err = db.Query(ctx, `
			SELECT id, article_id, annotation_id, asset_type, asset_id, asset_version,
			       judgment_snapshot, judgment_digest, previous_review_id, decision, answer, created_at
			FROM reading_memory_reviews
			WHERE asset_type = ? AND asset_id = ?
			ORDER BY created_at DESC, id DESC
			LIMIT ?
		`, assetType, assetID, pageSize+1)
	}
	if err != nil {
		return ReviewHistoryPage{Events: []ReviewEvent{}}, nil
	}
	events := make([]ReviewEvent, 0, len(rows.Values))
	for _, r := range rows.Values {
		events = append(events, rowToReviewEvent(r))
	}
	var next *ReviewHistoryCursor
	if len(events) > pageSize {
		events = events[:pageSize]
		last := events[len(events)-1]
		next = &ReviewHistoryCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return ReviewHistoryPage{Events: events, NextCursor: next}, nil
}

func rowToReviewEvent(r []any) ReviewEvent {
	var prev *string
	if p := strAny(r[8]); p != "" {
		prev = &p
	}
	return ReviewEvent{
		ReviewAssetRef: ReviewAssetRef{
			ArticleID:    strAny(r[1]),
			AnnotationID: strAny(r[2]),
			AssetType:    strAny(r[3]),
			AssetID:      strAny(r[4]),
		},
		ID:               strAny(r[0]),
		AssetVersion:     strAny(r[5]),
		JudgmentSnapshot: strAny(r[6]),
		JudgmentDigest:   strAny(r[7]),
		PreviousReviewID: prev,
		Decision:         strAny(r[9]),
		Answer:           strAny(r[10]),
		CreatedAt:        strAny(r[11]),
	}
}

func anchorExactFromJSON(raw string) string {
	var a struct {
		Exact string `json:"exact"`
	}
	_ = json.Unmarshal([]byte(raw), &a)
	return strings.TrimSpace(a.Exact)
}
