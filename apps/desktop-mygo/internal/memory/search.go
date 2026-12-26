package memory

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/store"
)

type Scope struct {
	Kind         string             `json:"kind"` // library | collection | sources
	CollectionID string             `json:"collectionId,omitempty"`
	Sources      []store.ContentRef `json:"sources,omitempty"`
}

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
// live DB re-materialization, 3-bucket priority partitioning, and per-article diversity capping.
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
	kwEvidence := e.materializeEvidenceIDs(ctx, kwIDs, allowedArticles, opts.ExcludeArticleID, opts.ExcludeAnnotationID, opts.AfterCreatedAt)

	var semEvidence []Evidence
	if qVec, err := e.EmbedQuery(ctx, opts.Query); err == nil && len(qVec) == ModelVectorDimension {
		semIDs := e.semanticCandidateIDs(ctx, qVec, allowedArticles, opts.ExcludeArticleID, opts.ExcludeAnnotationID, opts.AfterCreatedAt, 40)
		semEvidence = e.materializeEvidenceIDs(ctx, semIDs, allowedArticles, opts.ExcludeArticleID, opts.ExcludeAnnotationID, opts.AfterCreatedAt)
	}

	if len(semEvidence) == 0 {
		ranked := applyBucketsAndDiversity(kwEvidence, limit)
		return SearchResult{Evidence: ranked, Mode: "keyword"}
	}
	merged := mergeRRF(kwEvidence, semEvidence, limit)
	return SearchResult{Evidence: merged, Mode: "hybrid"}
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

func (e *Engine) keywordCandidateIDs(ctx context.Context, query string, allowed map[string]bool, exclArt, exclAnn, afterAt string, limit int) []string {
	db, err := e.store.DB()
	if err != nil || !e.store.ObjectExists(ctx, "reading_memory_evidence_entries") {
		return nil
	}
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	var ids []string
	// Use FTS5 trigram MATCH for queries >= 3 codepoints, LIKE fallback for shorter queries.
	if utf8.RuneCountInString(q) >= 3 && e.store.ObjectExists(ctx, "reading_memory_evidence_fts") {
		ftsQ := `"` + strings.ReplaceAll(q, `"`, `""`) + `"`
		rows, qErr := db.Query(ctx, `
			SELECT e.id, e.article_id, e.target_id, e.source_created_at
			FROM reading_memory_evidence_fts f
			INNER JOIN reading_memory_evidence_entries e ON e.id = f.entry_id
			WHERE reading_memory_evidence_fts MATCH ?
			ORDER BY (e.projector_version = ?) DESC, e.is_judgment DESC, e.is_user_authored DESC, bm25(reading_memory_evidence_fts) ASC, e.source_updated_at DESC, e.article_id ASC, e.id ASC
			LIMIT ?
		`, ftsQ, ProjectorVersion, limit*2)
		if qErr == nil {
			for _, r := range rows.Values {
				id, artID, annID, created := strAny(r[0]), strAny(r[1]), strAny(r[2]), strAny(r[3])
				if passesFilter(artID, annID, created, allowed, exclArt, exclAnn, afterAt) {
					ids = append(ids, id)
					if len(ids) >= limit {
						return ids
					}
				}
			}
		}
	}
	if len(ids) == 0 {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
		like := "%" + escaped + "%"
		rows, qErr := db.Query(ctx, `
			SELECT id, article_id, target_id, source_created_at
			FROM reading_memory_evidence_entries
			WHERE search_text LIKE ? ESCAPE '\'
			ORDER BY (projector_version = ?) DESC, is_judgment DESC, is_user_authored DESC, source_updated_at DESC, article_id ASC, id ASC
			LIMIT ?
		`, like, ProjectorVersion, limit*2)
		if qErr == nil {
			for _, r := range rows.Values {
				id, artID, annID, created := strAny(r[0]), strAny(r[1]), strAny(r[2]), strAny(r[3])
				if passesFilter(artID, annID, created, allowed, exclArt, exclAnn, afterAt) {
					ids = append(ids, id)
					if len(ids) >= limit {
						return ids
					}
				}
			}
		}
	}
	return ids
}

func (e *Engine) semanticCandidateIDs(ctx context.Context, queryVec []float32, allowed map[string]bool, exclArt, exclAnn, afterAt string, limit int) []string {
	db, err := e.store.DB()
	if err != nil || !e.store.ObjectExists(ctx, "reading_memory_evidence_vectors") {
		return nil
	}
	type scored struct {
		id    string
		score float32
	}
	var hits []scored
	cursor := ""
	const chunkSize = 256
	for {
		rows, qErr := db.Query(ctx, `
			SELECT v.evidence_id, v.vector, e.article_id, e.target_id, e.source_created_at
			FROM reading_memory_evidence_vectors v
			INNER JOIN reading_memory_evidence_entries e ON e.id = v.evidence_id
			WHERE v.model_version = ? AND v.evidence_id > ?
			ORDER BY v.evidence_id ASC
			LIMIT ?
		`, ModelInternalID, cursor, chunkSize)
		if qErr != nil || len(rows.Values) == 0 {
			break
		}
		for _, r := range rows.Values {
			evID := strAny(r[0])
			cursor = evID
			artID, annID, created := strAny(r[2]), strAny(r[3]), strAny(r[4])
			if !passesFilter(artID, annID, created, allowed, exclArt, exclAnn, afterAt) {
				continue
			}
			blob, ok := r[1].([]byte)
			if !ok || len(blob) != ModelVectorDimension*4 {
				continue
			}
			sim := dotProductBlob(blob, queryVec)
			if sim > 0.15 {
				hits = append(hits, scored{id: evID, score: sim})
			}
		}
		if len(rows.Values) < chunkSize {
			break
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].id < hits[j].id
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]string, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.id)
	}
	return out
}

func (e *Engine) materializeEvidenceIDs(ctx context.Context, ids []string, allowed map[string]bool, exclArt, exclAnn, afterAt string) []Evidence {
	if len(ids) == 0 {
		return []Evidence{}
	}
	db, err := e.store.DB()
	if err != nil {
		return []Evidence{}
	}
	// Cache loaded articles & thread reviews during materialization.
	artCache := map[string]*store.ArticleRecord{}
	revCache := map[string]map[string]ReviewFold{}
	out := make([]Evidence, 0, len(ids))
	seen := map[string]bool{}

	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		rows, qErr := db.Query(ctx, `
			SELECT article_id, target_id, asset_type, coalesce(source_comment_id,''), source_version
			FROM reading_memory_evidence_entries WHERE id = ? LIMIT 1
		`, id)
		if qErr != nil || len(rows.Values) == 0 {
			continue
		}
		r := rows.Values[0]
		artID, annID, assetType, cmtID, srcVer := strAny(r[0]), strAny(r[1]), strAny(r[2]), strAny(r[3]), strAny(r[4])
		if allowed != nil && !allowed[artID] {
			continue
		}
		if exclArt != "" && artID == exclArt {
			continue
		}
		if exclAnn != "" && annID == exclAnn {
			continue
		}

		art, ok := artCache[artID]
		if !ok {
			art, _ = e.store.GetArticle(ctx, artID)
			artCache[artID] = art
		}
		if art == nil {
			continue
		}
		var ann *store.AnnotationRecord
		for i := range art.Annotations {
			if art.Annotations[i].ID == annID {
				ann = &art.Annotations[i]
				break
			}
		}
		if ann == nil {
			continue
		}
		revs, ok := revCache[annID]
		if !ok {
			revs = loadThreadReviews(ctx, db, annID)
			revCache[annID] = revs
		}

		src := EvidenceSource{
			Ref:        store.ContentRef{Kind: "article", ID: art.ID},
			SourceType: art.SourceType,
			Title:      art.Title,
			Byline:     art.Byline,
		}
		ev := materializeOne(id, assetType, cmtID, srcVer, src, *ann, revs)
		if ev == nil {
			continue
		}
		if afterAt != "" && ev.CreatedAt <= afterAt {
			continue
		}
		out = append(out, *ev)
	}
	return out
}

func materializeOne(id, assetType, cmtID, srcVer string, src EvidenceSource, ann store.AnnotationRecord, revs map[string]ReviewFold) *Evidence {
	switch assetType {
	case "annotation":
		var anc struct {
			Exact string `json:"exact"`
		}
		_ = json.Unmarshal(ann.Anchor, &anc)
		content := strings.TrimSpace(anc.Exact)
		if content == "" {
			return nil
		}
		ak := "user"
		if ann.Author.Kind == "agent" {
			ak = "ai"
		}
		return &Evidence{
			ID:            id,
			AssetType:     "annotation",
			Role:          "source",
			AuthorKind:    ak,
			Content:       content,
			SourceVersion: srcVer,
			Source:        src,
			Location:      EvidenceLocation{AnnotationID: ann.ID, Anchor: ann.Anchor},
			CreatedAt:     ann.CreatedAt,
			UpdatedAt:     ann.UpdatedAt,
		}

	case "comment":
		for _, c := range ann.Comments {
			if c.ID != cmtID || c.Pending || strings.TrimSpace(c.Content) == "" {
				continue
			}
			content := strings.TrimSpace(c.Content)
			ak := "user"
			if c.Author.Kind == "agent" {
				ak = "ai"
			}
			var rev *EvidenceReview
			upd := c.CreatedAt
			if rf, ok := revs["comment:"+c.ID]; ok && rf.LatestDec != "" {
				rev = &EvidenceReview{Decision: rf.LatestDec, ReviewedAt: rf.LatestAt}
				if rf.LatestDec == "changed" && rf.Content != "" {
					content = rf.Content
					ak = "user"
				}
				if rf.LatestAt > upd {
					upd = rf.LatestAt
				}
			}
			return &Evidence{
				ID:            id,
				AssetType:     "comment",
				Role:          "judgment",
				AuthorKind:    ak,
				Review:        rev,
				Content:       content,
				SourceVersion: srcVer,
				Source:        src,
				Location:      EvidenceLocation{AnnotationID: ann.ID, CommentID: c.ID, Anchor: ann.Anchor},
				CreatedAt:     c.CreatedAt,
				UpdatedAt:     upd,
			}
		}
		return nil

	case "distillation":
		if ann.Distillation == nil || ann.Distillation.Status != "published" || strings.TrimSpace(ann.Distillation.Content) == "" {
			return nil
		}
		content := strings.TrimSpace(ann.Distillation.Content)
		createdAt := ann.Distillation.PublishedAt
		if createdAt == "" {
			createdAt = ann.UpdatedAt
		}
		upd := ann.Distillation.UpdatedAt
		if upd == "" {
			upd = createdAt
		}
		var rev *EvidenceReview
		if rf, ok := revs["distillation:"+ann.ID]; ok && rf.LatestDec != "" {
			rev = &EvidenceReview{Decision: rf.LatestDec, ReviewedAt: rf.LatestAt}
			if rf.LatestDec == "changed" && rf.Content != "" {
				content = rf.Content
			}
			if rf.LatestAt > upd {
				upd = rf.LatestAt
			}
		}
		return &Evidence{
			ID:            id,
			AssetType:     "distillation",
			Role:          "judgment",
			AuthorKind:    "user",
			Review:        rev,
			Content:       content,
			SourceVersion: srcVer,
			Source:        src,
			Location:      EvidenceLocation{AnnotationID: ann.ID, Anchor: ann.Anchor},
			CreatedAt:     createdAt,
			UpdatedAt:     upd,
		}
	}
	return nil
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

func passesFilter(artID, annID, created string, allowed map[string]bool, exclArt, exclAnn, afterAt string) bool {
	if allowed != nil && !allowed[artID] {
		return false
	}
	if exclArt != "" && artID == exclArt {
		return false
	}
	if exclAnn != "" && annID == exclAnn {
		return false
	}
	if afterAt != "" && created <= afterAt {
		return false
	}
	return true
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
