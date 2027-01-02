package memory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/llm"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

type schemaCapabilities struct {
	db               *sqlite.DB
	hasArticles      bool
	hasAnnotations   bool
	hasReceipts      bool
	hasEntries       bool
	hasFTS           bool
	hasFTSRows       bool
	hasFTSTriggers   bool
	hasVectors       bool
	hasSemanticState bool
	hasReviews       bool
	hasCollections   bool
}

func loadSchemaCapabilities(ctx context.Context, db *sqlite.DB) schemaCapabilities {
	caps := schemaCapabilities{db: db}
	rows, err := db.Query(ctx, `
		SELECT type, name, tbl_name
		FROM sqlite_master
		WHERE name IN (
			'articles',
			'annotations',
			'reading_memory_evidence_receipts',
			'reading_memory_evidence_entries',
			'reading_memory_evidence_fts',
			'reading_memory_evidence_fts_rows',
			'reading_memory_evidence_vectors',
			'reading_memory_semantic_state',
			'reading_memory_reviews',
			'collections'
		)
		OR (type = 'trigger' AND tbl_name = 'reading_memory_evidence_entries')
	`)
	if err != nil {
		return caps
	}
	for _, r := range rows.Values {
		typ, name, tbl := strAny(r[0]), strAny(r[1]), strAny(r[2])
		if typ == "trigger" && tbl == "reading_memory_evidence_entries" {
			caps.hasFTSTriggers = true
			continue
		}
		switch name {
		case "articles":
			caps.hasArticles = true
		case "annotations":
			caps.hasAnnotations = true
		case "reading_memory_evidence_receipts":
			caps.hasReceipts = true
		case "reading_memory_evidence_entries":
			caps.hasEntries = true
		case "reading_memory_evidence_fts":
			caps.hasFTS = true
		case "reading_memory_evidence_fts_rows":
			caps.hasFTSRows = true
		case "reading_memory_evidence_vectors":
			caps.hasVectors = true
		case "reading_memory_semantic_state":
			caps.hasSemanticState = true
		case "reading_memory_reviews":
			caps.hasReviews = true
		case "collections":
			caps.hasCollections = true
		}
	}
	return caps
}

type ProviderResolver func(ctx context.Context, providerID string) (*store.LlmProvider, string, bool, error)

type Embedder interface {
	Available() bool
	Encode(ctx context.Context, modelDir, text string, maxTokens int) ([]float32, error)
	Close()
}

type librarySession struct {
	RequestID       string
	Scope           Scope
	Question        string
	Evidence        []Evidence
	Mode            string
	RouteRevision   string
	ProviderChanged bool
}

type relationsSession struct {
	RequestID     string
	ArticleID     string
	Selection     string
	Paragraph     string
	Question      string
	Evidence      []Evidence
	Mode          string
	RouteRevision string
}

type Engine struct {
	store           *store.Store
	llm             *llm.Client
	resolveProvider ProviderResolver
	embedder        Embedder
	model           *ModelManager
	vectors         *vectorIndex

	ctx    context.Context
	cancel context.CancelFunc

	mu               sync.Mutex
	indexingPaused   bool
	indexingRunning  bool
	rebuilding       bool
	indexErr         string
	indexWake        chan struct{}
	librarySessions  map[string]*librarySession
	relationSessions map[string]*relationsSession
	reviewSessions   map[string]*reviewSessionState
	schemaMu         sync.Mutex
	schema           schemaCapabilities
	queryGateMu      sync.Mutex
	activeQueries    int
	queryDoneCh      chan struct{}
	indexGen         atomic.Uint64
}

const indexingBatchSize = 32

func NewEngine(st *store.Store, client *llm.Client, resolveProvider ProviderResolver) *Engine {
	emb := newNativeEmbedder()
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		store:            st,
		llm:              client,
		resolveProvider:  resolveProvider,
		embedder:         emb,
		vectors:          newVectorIndex(),
		ctx:              ctx,
		cancel:           cancel,
		indexWake:        make(chan struct{}, 1),
		librarySessions:  map[string]*librarySession{},
		relationSessions: map[string]*relationsSession{},
		reviewSessions:   map[string]*reviewSessionState{},
	}
	e.model = NewModelManager(st.UserDataDir(), emb.Available(), func() {
		e.WakeIndexer()
	})
	go e.backgroundLoop()
	return e
}

func (e *Engine) schemaCaps(ctx context.Context, db *sqlite.DB) schemaCapabilities {
	e.schemaMu.Lock()
	if e.schema.db == db {
		caps := e.schema
		e.schemaMu.Unlock()
		return caps
	}
	e.schemaMu.Unlock()

	caps := loadSchemaCapabilities(ctx, db)
	e.schemaMu.Lock()
	e.schema = caps
	e.schemaMu.Unlock()
	return caps
}

func (e *Engine) ClearSessions() {
	e.mu.Lock()
	clear(e.librarySessions)
	clear(e.relationSessions)
	clear(e.reviewSessions)
	e.mu.Unlock()

	e.schemaMu.Lock()
	e.schema = schemaCapabilities{}
	e.schemaMu.Unlock()
	e.vectors.Invalidate()
}

func (e *Engine) Close() {
	e.cancel()
	if e.embedder != nil {
		e.embedder.Close()
	}
}

func (e *Engine) WakeIndexer() {
	select {
	case e.indexWake <- struct{}{}:
	default:
	}
}

func (e *Engine) OnAnnotationMutated(articleID, annotationID string) {
	if e.store.ReadOnly() || e.ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(e.ctx, 15*time.Second)
	defer cancel()
	if db, err := e.store.DB(); err == nil {
		caps := e.schemaCaps(ctx, db)
		mutated, err := projectAnnotationThreadsWithCaps(ctx, db, caps, []threadTarget{{articleID: articleID, annotationID: annotationID}})
		if err == nil && mutated {
			e.vectors.RemoveByAnnotation(articleID, annotationID)
		}
	}
	e.WakeIndexer()
}

func (e *Engine) backgroundLoop() {
	// Wait 2s after startup before backfilling projections & vectors so startup stays instant.
	select {
	case <-time.After(2 * time.Second):
	case <-e.ctx.Done():
		return
	}
	if db, err := e.store.DB(); err == nil && !e.store.ReadOnly() {
		caps := e.schemaCaps(e.ctx, db)
		backfillMissingProjectionsWithCaps(e.ctx, db, caps)
	}
	if e.ctx.Err() != nil {
		return
	}
	e.runIndexingPass()

	for {
		select {
		case <-e.ctx.Done():
			return
		case <-e.indexWake:
			e.runIndexingPass()
		}
	}
}

func (e *Engine) beginInteractiveQuery() {
	e.queryGateMu.Lock()
	if e.activeQueries == 0 {
		e.queryDoneCh = make(chan struct{})
	}
	e.activeQueries++
	e.queryGateMu.Unlock()
}

func (e *Engine) endInteractiveQuery() {
	e.queryGateMu.Lock()
	e.activeQueries--
	if e.activeQueries == 0 && e.queryDoneCh != nil {
		close(e.queryDoneCh)
		e.queryDoneCh = nil
	}
	e.queryGateMu.Unlock()
}

func (e *Engine) waitForInteractiveQueries(ctx context.Context) bool {
	e.queryGateMu.Lock()
	ch := e.queryDoneCh
	e.queryGateMu.Unlock()
	if ch == nil {
		return ctx.Err() == nil
	}
	select {
	case <-ch:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

func (e *Engine) runIndexingPass() {
	if e.store.ReadOnly() || !e.model.IsAvailable() || !e.embedder.Available() {
		return
	}
	e.mu.Lock()
	if e.indexingPaused || e.indexingRunning {
		e.mu.Unlock()
		return
	}
	e.indexingRunning = true
	e.indexErr = ""
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.indexingRunning = false
		e.mu.Unlock()
	}()

	ctx := e.ctx
	db, err := e.store.DB()
	if err != nil {
		return
	}
	caps := e.schemaCaps(ctx, db)
	if !caps.hasVectors || !caps.hasEntries {
		return
	}

	gen := e.indexGen.Load()
	cursorID := ""

	type encodedVector struct {
		id              string
		articleID       string
		annotationID    string
		sourceCreatedAt string
		srcVer          string
		projVer         string
		vec             []float32
	}

	for {
		e.mu.Lock()
		paused := e.indexingPaused
		e.mu.Unlock()
		if paused || !e.model.IsAvailable() || ctx.Err() != nil || e.indexGen.Load() != gen {
			return
		}

		rows, qErr := db.Query(ctx, `
			SELECT e.id, e.article_id, e.target_id, e.source_created_at, e.source_version, e.projector_version, e.search_text
			FROM reading_memory_evidence_entries e
			LEFT JOIN reading_memory_evidence_vectors v
			  ON v.evidence_id = e.id AND v.model_version = ? AND v.source_version = e.source_version
			WHERE e.id > ? AND v.evidence_id IS NULL
			ORDER BY e.id ASC
			LIMIT ?
		`, ModelInternalID, cursorID, indexingBatchSize)
		if qErr != nil {
			if ctx.Err() == nil {
				e.mu.Lock()
				e.indexErr = qErr.Error()
				e.mu.Unlock()
			}
			return
		}
		if len(rows.Values) == 0 {
			// If a mutation arrived while scanning past an earlier ID, restart once from the beginning.
			if cursorID != "" {
				select {
				case <-e.indexWake:
					cursorID = ""
					continue
				default:
				}
			}
			break
		}

		encoded := make([]encodedVector, 0, len(rows.Values))
		for _, r := range rows.Values {
			e.mu.Lock()
			paused = e.indexingPaused
			e.mu.Unlock()
			if paused || !e.model.IsAvailable() || ctx.Err() != nil || e.indexGen.Load() != gen {
				return
			}
			if !e.waitForInteractiveQueries(ctx) {
				return
			}
			id := strAny(r[0])
			cursorID = id
			text := clipUTF8(strAny(r[6]), 64*1024)
			vec, embErr := e.embedder.Encode(ctx, e.model.FinalDir(), ModelDocumentPrefix+text, ModelMaxTokens)
			if embErr != nil || len(vec) != ModelVectorDimension {
				if ctx.Err() == nil {
					e.mu.Lock()
					if embErr != nil {
						e.indexErr = embErr.Error()
					} else {
						e.indexErr = fmt.Sprintf("unexpected embedding dimension: %d", len(vec))
					}
					e.mu.Unlock()
				}
				return
			}
			encoded = append(encoded, encodedVector{
				id:              id,
				articleID:       strAny(r[1]),
				annotationID:    strAny(r[2]),
				sourceCreatedAt: strAny(r[3]),
				srcVer:          strAny(r[4]),
				projVer:         strAny(r[5]),
				vec:             vec,
			})
		}

		if e.indexGen.Load() != gen || ctx.Err() != nil {
			return
		}

		var written []vectorUpsert
		var maxInsertID int64
		var sigDV, sigTC int64 = -1, -1
		cacheLoaded := e.vectors.IsLoaded()
		if cacheLoaded {
			written = make([]vectorUpsert, 0, len(encoded))
		}

		writeErr := db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
			for _, item := range encoded {
				// Guard with EXISTS so an entry deleted or re-versioned mid-encode does not fail the batch.
				res, err := tx.Execute(`
					INSERT INTO reading_memory_evidence_vectors (evidence_id, model_version, source_version, projector_version, dimension, vector)
					SELECT ?, ?, ?, ?, ?, ?
					WHERE EXISTS (
						SELECT 1 FROM reading_memory_evidence_entries
						WHERE id = ? AND source_version = ?
					)
					ON CONFLICT(evidence_id, model_version) DO UPDATE SET
						source_version = excluded.source_version,
						projector_version = excluded.projector_version,
						dimension = excluded.dimension,
						vector = excluded.vector
				`, item.id, ModelInternalID, item.srcVer, item.projVer, ModelVectorDimension, encodeVectorLE(item.vec), item.id, item.srcVer)
				if err != nil {
					return err
				}
				if cacheLoaded && res.Changes > 0 {
					written = append(written, vectorUpsert{
						id:              item.id,
						articleID:       item.articleID,
						annotationID:    item.annotationID,
						sourceCreatedAt: item.sourceCreatedAt,
						vec:             item.vec,
					})
					if res.LastInsertID > maxInsertID {
						maxInsertID = res.LastInsertID
					}
				}
			}
			if cacheLoaded && len(written) > 0 {
				if dv, tc, ok := readDBWriteSignatureTx(tx); ok {
					sigDV, sigTC = dv, tc
				}
			}
			return nil
		})
		if writeErr != nil {
			if ctx.Err() == nil {
				e.mu.Lock()
				e.indexErr = writeErr.Error()
				e.mu.Unlock()
			}
			return
		}
		if cacheLoaded && len(written) > 0 && e.indexGen.Load() == gen {
			e.vectors.UpsertBatch(db, ModelInternalID, written, maxInsertID, sigDV, sigTC)
		}

		if len(rows.Values) < indexingBatchSize {
			select {
			case <-e.indexWake:
				cursorID = ""
				continue
			default:
			}
			break
		}
	}

	if e.indexGen.Load() != gen || ctx.Err() != nil {
		return
	}
	// Activate semantic state once all entries are indexed.
	if caps.hasSemanticState {
		_, _ = db.Execute(ctx, `
			INSERT INTO reading_memory_semantic_state (id, active_model_version) VALUES (1, ?)
			ON CONFLICT(id) DO UPDATE SET active_model_version = excluded.active_model_version
		`, ModelInternalID)
	}
}

func (e *Engine) EmbedQuery(ctx context.Context, query string) ([]float32, error) {
	if !e.model.IsAvailable() || !e.embedder.Available() {
		return nil, fmt.Errorf("semantic model unavailable")
	}
	e.beginInteractiveQuery()
	defer e.endInteractiveQuery()
	return e.embedder.Encode(ctx, e.model.FinalDir(), ModelQueryPrefix+strings.TrimSpace(query), ModelMaxTokens)
}

// ── Status & Controls ───────────────────────────────────────────────────────

func (e *Engine) Status(ctx context.Context) map[string]any {
	return map[string]any{
		"model":      e.model.Status(),
		"projection": e.ProjectionStatus(ctx),
		"semantic":   e.SemanticStatus(ctx),
	}
}

func (e *Engine) DownloadModel(ctx context.Context, source string) map[string]any {
	e.model.StartDownload(source)
	return e.Status(ctx)
}

func (e *Engine) CancelModelDownload(ctx context.Context) map[string]any {
	e.model.CancelDownload()
	return e.Status(ctx)
}

func (e *Engine) RemoveModel(ctx context.Context) map[string]any {
	e.indexGen.Add(1)
	e.vectors.Invalidate()
	if e.embedder != nil {
		e.embedder.Close()
	}
	e.model.Remove()
	if db, err := e.store.DB(); err == nil && !e.store.ReadOnly() {
		caps := e.schemaCaps(ctx, db)
		if caps.hasVectors {
			_, _ = db.Execute(ctx, `DELETE FROM reading_memory_evidence_vectors WHERE model_version = ?`, ModelInternalID)
		}
		if caps.hasSemanticState {
			_, _ = db.Execute(ctx, `DELETE FROM reading_memory_semantic_state`)
		}
	}
	return e.Status(ctx)
}

func (e *Engine) PauseIndex(ctx context.Context) map[string]any {
	e.mu.Lock()
	e.indexingPaused = true
	e.mu.Unlock()
	return e.Status(ctx)
}

func (e *Engine) ResumeIndex(ctx context.Context) map[string]any {
	e.mu.Lock()
	e.indexingPaused = false
	e.mu.Unlock()
	e.WakeIndexer()
	return e.Status(ctx)
}

func (e *Engine) RebuildIndex(ctx context.Context) map[string]any {
	e.mu.Lock()
	if e.rebuilding {
		e.mu.Unlock()
		return e.Status(ctx)
	}
	e.rebuilding = true
	e.indexingPaused = false
	e.indexErr = ""
	e.mu.Unlock()
	e.indexGen.Add(1)
	e.vectors.Invalidate()

	if !e.store.ReadOnly() {
		if db, err := e.store.DB(); err == nil {
			caps := e.schemaCaps(ctx, db)
			if caps.hasVectors {
				_, _ = db.Execute(ctx, `DELETE FROM reading_memory_evidence_vectors WHERE model_version = ?`, ModelInternalID)
			}
			if caps.hasSemanticState {
				_, _ = db.Execute(ctx, `DELETE FROM reading_memory_semantic_state`)
			}
		}
	}
	go func() {
		defer func() {
			e.mu.Lock()
			e.rebuilding = false
			e.mu.Unlock()
		}()
		if e.ctx.Err() != nil {
			return
		}
		if db, err := e.store.DB(); err == nil && !e.store.ReadOnly() {
			caps := e.schemaCaps(e.ctx, db)
			backfillMissingProjectionsWithCaps(e.ctx, db, caps)
		}
		if e.ctx.Err() == nil {
			e.WakeIndexer()
		}
	}()
	return e.Status(ctx)
}

func (e *Engine) ProjectionStatus(ctx context.Context) map[string]any {
	db, err := e.store.DB()
	if err != nil {
		return map[string]any{"state": "not_built", "coverage": map[string]any{"projectedAssetCount": 0, "eligibleAssetCount": 0}}
	}
	caps := e.schemaCaps(ctx, db)
	var eligible, projected int64
	if caps.hasAnnotations {
		if rows, qErr := db.Query(ctx, `SELECT count(*) FROM annotations`); qErr == nil && len(rows.Values) > 0 {
			eligible = int64FromAny(rows.Values[0][0])
		}
	}
	if caps.hasReceipts {
		if rows, qErr := db.Query(ctx, `SELECT count(*) FROM reading_memory_evidence_receipts WHERE projector_version = ?`, ProjectorVersion); qErr == nil && len(rows.Values) > 0 {
			projected = int64FromAny(rows.Values[0][0])
		}
	}
	state := "available"
	if eligible > 0 && projected == 0 {
		state = "not_built"
	} else if projected < eligible {
		state = "stale"
	}
	return map[string]any{
		"state": state,
		"coverage": map[string]any{
			"projectedAssetCount": projected,
			"eligibleAssetCount":  eligible,
		},
	}
}

func (e *Engine) SemanticStatus(ctx context.Context) map[string]any {
	var entries, vectors int64
	if db, err := e.store.DB(); err == nil {
		caps := e.schemaCaps(ctx, db)
		if caps.hasEntries {
			if rows, qErr := db.Query(ctx, `SELECT count(*) FROM reading_memory_evidence_entries`); qErr == nil && len(rows.Values) > 0 {
				entries = int64FromAny(rows.Values[0][0])
			}
		}
		if caps.hasVectors {
			if rows, qErr := db.Query(ctx, `SELECT count(*) FROM reading_memory_evidence_vectors WHERE model_version = ?`, ModelInternalID); qErr == nil && len(rows.Values) > 0 {
				vectors = int64FromAny(rows.Values[0][0])
			}
		}
	}
	ms := e.model.Status()
	e.mu.Lock()
	paused := e.indexingPaused
	running := e.indexingRunning
	rebuilding := e.rebuilding
	idxErr := e.indexErr
	e.mu.Unlock()

	qVer := e.activeQueryModelVersion(ctx)
	state := "not_installed"
	switch ms.Status {
	case "checking":
		state = "checking"
	case "downloading":
		state = "downloading"
	case "failed":
		state = "failed"
	case "available":
		if idxErr != "" {
			state = "failed"
		} else if rebuilding {
			state = "rebuilding"
		} else if running || (entries > 0 && vectors < entries) {
			state = "building"
		} else {
			state = "available"
		}
	}
	return map[string]any{
		"state":             state,
		"modelVersion":      ModelInternalID,
		"queryModelVersion": qVer,
		"coverage": map[string]any{
			"indexedEntryCount":  vectors,
			"eligibleEntryCount": entries,
		},
		"indexingPaused": paused,
	}
}

func (e *Engine) activeQueryModelVersion(ctx context.Context) *string {
	if !e.model.IsAvailable() || !e.embedder.Available() {
		return nil
	}
	db, err := e.store.DB()
	if err != nil {
		return nil
	}
	if !e.schemaCaps(ctx, db).hasSemanticState {
		return nil
	}
	if rows, qErr := db.Query(ctx, `SELECT active_model_version FROM reading_memory_semantic_state WHERE id = 1 LIMIT 1`); qErr == nil && len(rows.Values) > 0 {
		if v := strAny(rows.Values[0][0]); v == ModelInternalID {
			return &v
		}
	}
	return nil
}

// ── Library & Relations APIs ────────────────────────────────────────────────

func (e *Engine) LibraryContext(ctx context.Context, sc Scope) (map[string]any, error) {
	cfg, _ := e.store.ReadSettings(ctx)
	srcCount, judgeCount, colName := e.countScopeStats(ctx, sc)
	out := map[string]any{
		"scope":                 sc,
		"sourceCount":           srcCount,
		"judgmentCount":         judgeCount,
		"provider":              e.providerDescriptor(ctx, cfg),
		"routeRevision":         e.computeRouteRevision(ctx, cfg),
		"remoteConsentRequired": !cfg.ReadingMemoryRemoteConsent,
		"projection":            e.ProjectionStatus(ctx),
		"semantic":              e.SemanticStatus(ctx),
	}
	if colName != "" {
		out["collectionName"] = colName
	}
	return out, nil
}

func (e *Engine) LibrarySearch(ctx context.Context, requestID, question string, sc Scope, expectedRouteRevision string) (map[string]any, error) {
	res := e.SearchEvidence(ctx, SearchOptions{
		Query: question,
		Scope: sc,
		Limit: 12,
	})
	cfg, _ := e.store.ReadSettings(ctx)
	curRev := e.computeRouteRevision(ctx, cfg)
	e.mu.Lock()
	e.librarySessions[requestID] = &librarySession{
		RequestID:       requestID,
		Scope:           sc,
		Question:        question,
		Evidence:        res.Evidence,
		Mode:            res.Mode,
		RouteRevision:   curRev,
		ProviderChanged: expectedRouteRevision != "" && expectedRouteRevision != curRev,
	}
	e.mu.Unlock()

	srcCount, judgeCount, colName := e.countScopeStats(ctx, sc)
	out := map[string]any{
		"requestId":             requestID,
		"scope":                 sc,
		"sourceCount":           srcCount,
		"judgmentCount":         judgeCount,
		"provider":              e.providerDescriptor(ctx, cfg),
		"routeRevision":         curRev,
		"remoteConsentRequired": !cfg.ReadingMemoryRemoteConsent,
		"projection":            e.ProjectionStatus(ctx),
		"semantic":              e.SemanticStatus(ctx),
		"evidence":              res.Evidence,
		"mode":                  res.Mode,
	}
	if colName != "" {
		out["collectionName"] = colName
	}
	if expectedRouteRevision != "" && expectedRouteRevision != curRev {
		out["providerChanged"] = true
	}
	return out, nil
}

func (e *Engine) LibraryAnswer(ctx context.Context, requestID string) (map[string]any, error) {
	e.mu.Lock()
	sess, ok := e.librarySessions[requestID]
	e.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("library search session not found: %s", requestID)
	}
	cfg, _ := e.store.ReadSettings(ctx)
	prov, apiKey, isOAuth, changed := e.judgmentProvider(ctx, cfg, sess.RouteRevision, sess.ProviderChanged)
	judgment := e.runJudgment(ctx, "library-answer", map[string]any{
		"kind":     "library-answer",
		"question": sess.Question,
	}, sess.Evidence, prov, apiKey, isOAuth)

	srcCount, judgeCount, colName := e.countScopeStats(ctx, sess.Scope)
	out := map[string]any{
		"requestId":             requestID,
		"scope":                 sess.Scope,
		"sourceCount":           srcCount,
		"judgmentCount":         judgeCount,
		"provider":              e.providerDescriptor(ctx, cfg),
		"routeRevision":         e.computeRouteRevision(ctx, cfg),
		"remoteConsentRequired": !cfg.ReadingMemoryRemoteConsent,
		"projection":            e.ProjectionStatus(ctx),
		"semantic":              e.SemanticStatus(ctx),
		"evidence":              sess.Evidence,
		"mode":                  sess.Mode,
		"judgment":              judgment,
	}
	if colName != "" {
		out["collectionName"] = colName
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

func (e *Engine) LibraryCancel(requestID string) {
	e.mu.Lock()
	delete(e.librarySessions, requestID)
	e.mu.Unlock()
}

func (e *Engine) RelationsSearch(ctx context.Context, requestID, articleID, quote, nearby, question string) (map[string]any, error) {
	q := strings.TrimSpace(question)
	if q == "" {
		q = strings.TrimSpace(quote)
	}
	res := e.SearchEvidence(ctx, SearchOptions{
		Query:            q,
		Scope:            Scope{Kind: "library"},
		ExcludeArticleID: articleID,
		Limit:            3,
	})
	cfg, _ := e.store.ReadSettings(ctx)
	curRev := e.computeRouteRevision(ctx, cfg)
	e.mu.Lock()
	e.relationSessions[requestID] = &relationsSession{
		RequestID:     requestID,
		ArticleID:     articleID,
		Selection:     quote,
		Paragraph:     nearby,
		Question:      question,
		Evidence:      res.Evidence,
		Mode:          res.Mode,
		RouteRevision: curRev,
	}
	e.mu.Unlock()

	return map[string]any{
		"requestId":             requestID,
		"evidence":              res.Evidence,
		"mode":                  res.Mode,
		"projection":            e.ProjectionStatus(ctx),
		"semantic":              e.SemanticStatus(ctx),
		"provider":              e.providerDescriptor(ctx, cfg),
		"remoteConsentRequired": !cfg.ReadingMemoryRemoteConsent,
	}, nil
}

func (e *Engine) RelationsJudge(ctx context.Context, requestID string) (map[string]any, error) {
	e.mu.Lock()
	sess, ok := e.relationSessions[requestID]
	e.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("relations session not found: %s", requestID)
	}
	cfg, _ := e.store.ReadSettings(ctx)
	prov, apiKey, isOAuth, changed := e.judgmentProvider(ctx, cfg, sess.RouteRevision, false)
	inp := map[string]any{
		"kind":      "reading-relations",
		"selection": sess.Selection,
	}
	if sess.Paragraph != "" {
		inp["paragraph"] = clipUTF8(sess.Paragraph, 1200)
	}
	if sess.Question != "" {
		inp["question"] = sess.Question
	}
	judgment := e.runJudgment(ctx, "reading-relations", inp, sess.Evidence, prov, apiKey, isOAuth)

	out := map[string]any{
		"requestId":             requestID,
		"evidence":              sess.Evidence,
		"mode":                  sess.Mode,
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

func (e *Engine) RelationsCancel(requestID string) {
	e.mu.Lock()
	delete(e.relationSessions, requestID)
	e.mu.Unlock()
}

// ── Internal Helpers ────────────────────────────────────────────────────────

func (e *Engine) countScopeStats(ctx context.Context, sc Scope) (sources int64, judgments int64, colName string) {
	db, err := e.store.DB()
	if err != nil {
		return 0, 0, ""
	}
	caps := e.schemaCaps(ctx, db)
	allowed := e.resolveScopeArticleIDs(ctx, sc)
	if sc.Kind == "collection" && sc.CollectionID != "" && caps.hasCollections {
		if rows, qErr := db.Query(ctx, `SELECT name FROM collections WHERE id = ? LIMIT 1`, sc.CollectionID); qErr == nil && len(rows.Values) > 0 {
			colName = strAny(rows.Values[0][0])
		}
	}
	if allowed == nil {
		if caps.hasArticles {
			if rows, qErr := db.Query(ctx, `SELECT count(*) FROM articles`); qErr == nil && len(rows.Values) > 0 {
				sources = int64FromAny(rows.Values[0][0])
			}
		}
		if caps.hasEntries {
			if rows, qErr := db.Query(ctx, `SELECT count(*) FROM reading_memory_evidence_entries WHERE is_judgment = 1`); qErr == nil && len(rows.Values) > 0 {
				judgments = int64FromAny(rows.Values[0][0])
			}
		}
		return sources, judgments, colName
	}
	sources = int64(len(allowed))
	if len(allowed) > 0 && caps.hasEntries {
		where, args := appendArticleScopeFilter([]string{`is_judgment = 1`}, nil, "article_id", allowed)
		if rows, qErr := db.Query(ctx, `SELECT count(*) FROM reading_memory_evidence_entries WHERE `+strings.Join(where, " AND "), args...); qErr == nil && len(rows.Values) > 0 {
			judgments = int64FromAny(rows.Values[0][0])
		}
	}
	return sources, judgments, colName
}

func (e *Engine) readingProvider(ctx context.Context, cfg store.ResolvedAppSettings) *store.LlmProvider {
	id := cfg.TaskProviderID(cfg.ReadingAssistantProviderID)
	if id == "" {
		return nil
	}
	prov, _ := e.store.GetProvider(ctx, id)
	return prov
}

func (e *Engine) judgmentProvider(ctx context.Context, cfg store.ResolvedAppSettings, expected string, changed bool) (*store.LlmProvider, string, bool, bool) {
	route := e.readingProvider(ctx, cfg)
	if changed || providerRevision(route) != expected {
		return nil, "", false, true
	}
	if route == nil || !cfg.ReadingMemoryRemoteConsent {
		return nil, "", false, false
	}
	prov, key, oauth, err := e.resolveProvider(ctx, route.ID)
	if err != nil || prov == nil {
		return nil, "", false, false
	}
	if providerRevision(prov) != expected {
		return nil, "", false, true
	}
	return prov, key, oauth, false
}

func (e *Engine) providerDescriptor(ctx context.Context, cfg store.ResolvedAppSettings) any {
	prov := e.readingProvider(ctx, cfg)
	if prov == nil {
		return nil
	}
	return providerToDesc(prov)
}

func providerToDesc(prov *store.LlmProvider) map[string]any {
	return map[string]any{
		"id":        prov.ID,
		"name":      prov.Name,
		"type":      prov.Type,
		"modelName": prov.ModelName,
	}
}

func (e *Engine) computeRouteRevision(ctx context.Context, cfg store.ResolvedAppSettings) string {
	return providerRevision(e.readingProvider(ctx, cfg))
}

func providerRevision(prov *store.LlmProvider) string {
	var fields []string
	if prov != nil {
		fields = []string{prov.ID, prov.Type, prov.BaseURL, prov.ModelName}
	}
	raw, _ := json.Marshal(fields)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func clipUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	b := []byte(s[:maxBytes])
	for len(b) > 0 && b[len(b)-1]&0xc0 == 0x80 {
		b = b[:len(b)-1]
	}
	return string(b)
}
