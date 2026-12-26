package memory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/llm"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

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

	mu               sync.Mutex
	indexingPaused   bool
	indexingRunning  bool
	indexErr         string
	indexWake        chan struct{}
	librarySessions  map[string]*librarySession
	relationSessions map[string]*relationsSession
	reviewSessions   map[string]*reviewSessionState
	stopCh           chan struct{}
}

func NewEngine(st *store.Store, client *llm.Client, resolveProvider ProviderResolver) *Engine {
	emb := newNativeEmbedder()
	e := &Engine{
		store:            st,
		llm:              client,
		resolveProvider:  resolveProvider,
		embedder:         emb,
		indexWake:        make(chan struct{}, 1),
		librarySessions:  map[string]*librarySession{},
		relationSessions: map[string]*relationsSession{},
		reviewSessions:   map[string]*reviewSessionState{},
		stopCh:           make(chan struct{}),
	}
	e.model = NewModelManager(st.UserDataDir(), emb.Available(), func() {
		e.WakeIndexer()
	})
	go e.backgroundLoop()
	return e
}

func (e *Engine) ClearSessions() {
	e.mu.Lock()
	defer e.mu.Unlock()
	clear(e.librarySessions)
	clear(e.relationSessions)
	clear(e.reviewSessions)
}

func (e *Engine) Close() {
	select {
	case <-e.stopCh:
	default:
		close(e.stopCh)
	}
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
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = ProjectAnnotationThread(ctx, e.store, articleID, annotationID)
	e.WakeIndexer()
}

func (e *Engine) backgroundLoop() {
	// Wait 2s after startup before backfilling projections & vectors so startup stays instant.
	select {
	case <-time.After(2 * time.Second):
	case <-e.stopCh:
		return
	}
	BackfillMissingProjections(context.Background(), e.store)
	e.runIndexingPass()

	for {
		select {
		case <-e.stopCh:
			return
		case <-e.indexWake:
			e.runIndexingPass()
		}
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

	ctx := context.Background()
	db, err := e.store.DB()
	if err != nil || !e.store.ObjectExists(ctx, "reading_memory_evidence_vectors") {
		return
	}

	for {
		e.mu.Lock()
		paused := e.indexingPaused
		e.mu.Unlock()
		if paused || !e.model.IsAvailable() {
			return
		}
		select {
		case <-e.stopCh:
			return
		default:
		}
		rows, qErr := db.Query(ctx, `
			SELECT e.id, e.source_version, e.projector_version, e.search_text
			FROM reading_memory_evidence_entries e
			LEFT JOIN reading_memory_evidence_vectors v
			  ON v.evidence_id = e.id AND v.model_version = ? AND v.source_version = e.source_version
			WHERE v.evidence_id IS NULL
			ORDER BY e.id ASC LIMIT 4
		`, ModelInternalID)
		if qErr != nil || len(rows.Values) == 0 {
			break
		}
		for _, r := range rows.Values {
			id := strAny(r[0])
			srcVer := strAny(r[1])
			projVer := strAny(r[2])
			text := clipUTF8(strAny(r[3]), 64*1024)
			vec, embErr := e.embedder.Encode(ctx, e.model.FinalDir(), ModelDocumentPrefix+text, ModelMaxTokens)
			if embErr != nil || len(vec) != ModelVectorDimension {
				e.mu.Lock()
				if embErr != nil {
					e.indexErr = embErr.Error()
				}
				e.mu.Unlock()
				return
			}
			_, _ = db.Execute(ctx, `
				INSERT INTO reading_memory_evidence_vectors (evidence_id, model_version, source_version, projector_version, dimension, vector)
				VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT(evidence_id, model_version) DO UPDATE SET
					source_version = excluded.source_version,
					projector_version = excluded.projector_version,
					dimension = excluded.dimension,
					vector = excluded.vector
			`, id, ModelInternalID, srcVer, projVer, ModelVectorDimension, encodeVectorLE(vec))
		}
	}

	// Activate semantic state once all entries are indexed.
	if e.store.ObjectExists(ctx, "reading_memory_semantic_state") {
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
	if e.embedder != nil {
		e.embedder.Close()
	}
	e.model.Remove()
	if db, err := e.store.DB(); err == nil && !e.store.ReadOnly() {
		if e.store.ObjectExists(ctx, "reading_memory_evidence_vectors") {
			_, _ = db.Execute(ctx, `DELETE FROM reading_memory_evidence_vectors WHERE model_version = ?`, ModelInternalID)
		}
		if e.store.ObjectExists(ctx, "reading_memory_semantic_state") {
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
	if !e.store.ReadOnly() {
		if db, err := e.store.DB(); err == nil {
			if e.store.ObjectExists(ctx, "reading_memory_evidence_vectors") {
				_, _ = db.Execute(ctx, `DELETE FROM reading_memory_evidence_vectors WHERE model_version = ?`, ModelInternalID)
			}
			if e.store.ObjectExists(ctx, "reading_memory_semantic_state") {
				_, _ = db.Execute(ctx, `DELETE FROM reading_memory_semantic_state`)
			}
		}
	}
	e.mu.Lock()
	e.indexingPaused = false
	e.mu.Unlock()
	go func() {
		BackfillMissingProjections(context.Background(), e.store)
		e.WakeIndexer()
	}()
	return e.Status(ctx)
}

func (e *Engine) ProjectionStatus(ctx context.Context) map[string]any {
	db, err := e.store.DB()
	if err != nil {
		return map[string]any{"state": "not_built", "coverage": map[string]any{"projectedAssetCount": 0, "eligibleAssetCount": 0}}
	}
	var eligible, projected int64
	if e.store.ObjectExists(ctx, "annotations") {
		if rows, qErr := db.Query(ctx, `SELECT count(*) FROM annotations`); qErr == nil && len(rows.Values) > 0 {
			eligible = int64FromAny(rows.Values[0][0])
		}
	}
	if e.store.ObjectExists(ctx, "reading_memory_evidence_receipts") {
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
	entries, vectors, _ := e.store.CountReadingMemoryEntries(ctx)
	ms := e.model.Status()
	e.mu.Lock()
	paused := e.indexingPaused
	running := e.indexingRunning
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
	if err != nil || !e.store.ObjectExists(ctx, "reading_memory_semantic_state") {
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
	allowed := e.resolveScopeArticleIDs(ctx, sc)
	if sc.Kind == "collection" && sc.CollectionID != "" && e.store.ObjectExists(ctx, "collections") {
		if rows, qErr := db.Query(ctx, `SELECT name FROM collections WHERE id = ? LIMIT 1`, sc.CollectionID); qErr == nil && len(rows.Values) > 0 {
			colName = strAny(rows.Values[0][0])
		}
	}
	if allowed == nil {
		st, _ := e.store.Stats(ctx)
		sources = st.Articles
		if e.store.ObjectExists(ctx, "reading_memory_evidence_entries") {
			if rows, qErr := db.Query(ctx, `SELECT count(*) FROM reading_memory_evidence_entries WHERE is_judgment = 1`); qErr == nil && len(rows.Values) > 0 {
				judgments = int64FromAny(rows.Values[0][0])
			}
		}
		return sources, judgments, colName
	}
	sources = int64(len(allowed))
	if e.store.ObjectExists(ctx, "reading_memory_evidence_entries") {
		if rows, qErr := db.Query(ctx, `SELECT article_id FROM reading_memory_evidence_entries WHERE is_judgment = 1`); qErr == nil {
			for _, r := range rows.Values {
				if allowed[strAny(r[0])] {
					judgments++
				}
			}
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
