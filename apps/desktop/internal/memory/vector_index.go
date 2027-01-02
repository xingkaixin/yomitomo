package memory

import (
	"context"
	"encoding/binary"
	"math"
	"sort"
	"sync"

	"github.com/egoist/mygo/plugins/sqlite"
)

type vectorEntryMeta struct {
	id              string
	articleID       string
	annotationID    string
	sourceCreatedAt string
	deleted         bool
}

type vectorUpsert struct {
	id              string
	articleID       string
	annotationID    string
	sourceCreatedAt string
	vec             []float32
}

type scoredHit struct {
	id    string
	score float32
}

type vectorIndex struct {
	syncMu sync.Mutex

	mu               sync.RWMutex
	loaded           bool
	db               *sqlite.DB
	modelVersion     string
	lastDataVersion  int64
	lastTotalChanges int64
	lastRowCount     int64
	lastMaxRowID     int64

	vecs         []float32
	meta         []vectorEntryMeta
	idToSlot     map[string]int
	articleSlots map[string][]int
	freeSlots    []int
}

func newVectorIndex() *vectorIndex {
	return &vectorIndex{}
}

func (v *vectorIndex) IsLoaded() bool {
	v.mu.RLock()
	loaded := v.loaded
	v.mu.RUnlock()
	return loaded
}

func (v *vectorIndex) Invalidate() {
	v.syncMu.Lock()
	defer v.syncMu.Unlock()
	v.mu.Lock()
	v.loaded = false
	v.db = nil
	v.modelVersion = ""
	v.lastDataVersion = 0
	v.lastTotalChanges = 0
	v.lastRowCount = 0
	v.lastMaxRowID = 0
	v.vecs = nil
	v.meta = nil
	v.idToSlot = nil
	v.articleSlots = nil
	v.freeSlots = nil
	v.mu.Unlock()
}

func (v *vectorIndex) RemoveByAnnotation(articleID, annotationID string) {
	if !v.IsLoaded() {
		return
	}
	v.syncMu.Lock()
	defer v.syncMu.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.loaded {
		return
	}
	slots := v.articleSlots[articleID]
	if len(slots) == 0 {
		return
	}
	kept := slots[:0]
	for _, slot := range slots {
		if v.meta[slot].annotationID == annotationID {
			if !v.meta[slot].deleted {
				delete(v.idToSlot, v.meta[slot].id)
				v.meta[slot] = vectorEntryMeta{deleted: true}
				v.freeSlots = append(v.freeSlots, slot)
				if v.lastRowCount > 0 {
					v.lastRowCount--
				}
			}
			continue
		}
		kept = append(kept, slot)
	}
	if len(kept) == 0 {
		delete(v.articleSlots, articleID)
	} else {
		v.articleSlots[articleID] = kept
	}
	// Force signature re-check on next query to keep maxRowID/totalChanges exact after cascade deletes.
	v.lastTotalChanges = -1
}

func (v *vectorIndex) UpsertBatch(db *sqlite.DB, modelVersion string, items []vectorUpsert, maxInsertID, dv, tc int64) {
	if len(items) == 0 || !v.IsLoaded() {
		return
	}
	v.syncMu.Lock()
	defer v.syncMu.Unlock()
	v.mu.Lock()
	defer v.mu.Unlock()
	if !v.loaded || v.db != db || v.modelVersion != modelVersion {
		return
	}
	for _, item := range items {
		if len(item.vec) != ModelVectorDimension {
			continue
		}
		if v.upsertLocked(item) {
			v.lastRowCount++
		}
	}
	if maxInsertID > v.lastMaxRowID {
		v.lastMaxRowID = maxInsertID
	}
	if dv >= 0 && tc >= 0 {
		v.lastDataVersion = dv
		v.lastTotalChanges = tc
	}
}

func (v *vectorIndex) upsertLocked(item vectorUpsert) (inserted bool) {
	if slot, exists := v.idToSlot[item.id]; exists {
		oldArt := v.meta[slot].articleID
		if oldArt != item.articleID {
			v.removeSlotFromArticleLocked(oldArt, slot)
			v.articleSlots[item.articleID] = append(v.articleSlots[item.articleID], slot)
		}
		v.meta[slot] = vectorEntryMeta{
			id:              item.id,
			articleID:       item.articleID,
			annotationID:    item.annotationID,
			sourceCreatedAt: item.sourceCreatedAt,
		}
		copy(v.vecs[slot*ModelVectorDimension:(slot+1)*ModelVectorDimension], item.vec)
		return false
	}

	var slot int
	if n := len(v.freeSlots); n > 0 {
		slot = v.freeSlots[n-1]
		v.freeSlots = v.freeSlots[:n-1]
		v.meta[slot] = vectorEntryMeta{
			id:              item.id,
			articleID:       item.articleID,
			annotationID:    item.annotationID,
			sourceCreatedAt: item.sourceCreatedAt,
		}
		copy(v.vecs[slot*ModelVectorDimension:(slot+1)*ModelVectorDimension], item.vec)
	} else {
		slot = len(v.meta)
		v.meta = append(v.meta, vectorEntryMeta{
			id:              item.id,
			articleID:       item.articleID,
			annotationID:    item.annotationID,
			sourceCreatedAt: item.sourceCreatedAt,
		})
		v.vecs = append(v.vecs, item.vec...)
	}
	v.idToSlot[item.id] = slot
	v.articleSlots[item.articleID] = append(v.articleSlots[item.articleID], slot)
	return true
}

func (v *vectorIndex) upsertBlobLocked(id, artID, annID, created string, blob []byte) (inserted bool) {
	if len(blob) != ModelVectorDimension*4 {
		return false
	}
	if slot, exists := v.idToSlot[id]; exists {
		oldArt := v.meta[slot].articleID
		if oldArt != artID {
			v.removeSlotFromArticleLocked(oldArt, slot)
			v.articleSlots[artID] = append(v.articleSlots[artID], slot)
		}
		v.meta[slot] = vectorEntryMeta{
			id:              id,
			articleID:       artID,
			annotationID:    annID,
			sourceCreatedAt: created,
		}
		decodeVectorInto(v.vecs[slot*ModelVectorDimension:(slot+1)*ModelVectorDimension], blob)
		return false
	}

	var slot int
	if n := len(v.freeSlots); n > 0 {
		slot = v.freeSlots[n-1]
		v.freeSlots = v.freeSlots[:n-1]
		v.meta[slot] = vectorEntryMeta{
			id:              id,
			articleID:       artID,
			annotationID:    annID,
			sourceCreatedAt: created,
		}
	} else {
		slot = len(v.meta)
		v.meta = append(v.meta, vectorEntryMeta{
			id:              id,
			articleID:       artID,
			annotationID:    annID,
			sourceCreatedAt: created,
		})
		base := len(v.vecs)
		v.vecs = append(v.vecs, make([]float32, ModelVectorDimension)...)
		decodeVectorInto(v.vecs[base:base+ModelVectorDimension], blob)
		v.idToSlot[id] = slot
		v.articleSlots[artID] = append(v.articleSlots[artID], slot)
		return true
	}
	decodeVectorInto(v.vecs[slot*ModelVectorDimension:(slot+1)*ModelVectorDimension], blob)
	v.idToSlot[id] = slot
	v.articleSlots[artID] = append(v.articleSlots[artID], slot)
	return true
}

func (v *vectorIndex) removeSlotFromArticleLocked(artID string, targetSlot int) {
	slots := v.articleSlots[artID]
	for i, s := range slots {
		if s == targetSlot {
			last := len(slots) - 1
			slots[i] = slots[last]
			slots = slots[:last]
			if len(slots) == 0 {
				delete(v.articleSlots, artID)
			} else {
				v.articleSlots[artID] = slots
			}
			return
		}
	}
}

func (v *vectorIndex) removeIDLocked(id string) {
	slot, ok := v.idToSlot[id]
	if !ok {
		return
	}
	artID := v.meta[slot].articleID
	delete(v.idToSlot, id)
	v.removeSlotFromArticleLocked(artID, slot)
	v.meta[slot] = vectorEntryMeta{deleted: true}
	v.freeSlots = append(v.freeSlots, slot)
}

func readDBWriteSignature(ctx context.Context, db *sqlite.DB) (dataVersion, totalChanges int64, ok bool) {
	rows, err := db.Query(ctx, `SELECT (SELECT data_version FROM pragma_data_version), total_changes()`)
	if err != nil || len(rows.Values) == 0 {
		return 0, 0, false
	}
	return int64FromAny(rows.Values[0][0]), int64FromAny(rows.Values[0][1]), true
}

func readDBWriteSignatureTx(tx *sqlite.Tx) (dataVersion, totalChanges int64, ok bool) {
	rows, err := tx.Query(`SELECT (SELECT data_version FROM pragma_data_version), total_changes()`)
	if err != nil || len(rows.Values) == 0 {
		return 0, 0, false
	}
	return int64FromAny(rows.Values[0][0]), int64FromAny(rows.Values[0][1]), true
}

func readVectorTableWatermark(ctx context.Context, db *sqlite.DB, modelVersion string) (count, maxRowID int64, err error) {
	rows, err := db.Query(ctx, `
		SELECT count(*), coalesce(max(rowid), 0)
		FROM reading_memory_evidence_vectors
		WHERE model_version = ?
	`, modelVersion)
	if err != nil {
		return 0, 0, err
	}
	if len(rows.Values) == 0 {
		return 0, 0, nil
	}
	return int64FromAny(rows.Values[0][0]), int64FromAny(rows.Values[0][1]), nil
}

func (v *vectorIndex) ensureSynced(ctx context.Context, db *sqlite.DB, modelVersion string) error {
	// Fast path: O(1) SQLite signature check avoids full index scans when no DB writes occurred.
	v.mu.RLock()
	fastCandidate := v.loaded && v.db == db && v.modelVersion == modelVersion
	lastDV, lastTC := v.lastDataVersion, v.lastTotalChanges
	v.mu.RUnlock()

	if fastCandidate && lastTC >= 0 {
		if dv, tc, ok := readDBWriteSignature(ctx, db); ok && dv == lastDV && tc == lastTC {
			return nil
		}
	}

	v.syncMu.Lock()
	defer v.syncMu.Unlock()

	v.mu.RLock()
	loaded := v.loaded && v.db == db && v.modelVersion == modelVersion
	lastDV, lastTC = v.lastDataVersion, v.lastTotalChanges
	lastCount, lastMax := v.lastRowCount, v.lastMaxRowID
	v.mu.RUnlock()

	dv, tc, sigOK := readDBWriteSignature(ctx, db)
	if loaded && sigOK && lastTC >= 0 && dv == lastDV && tc == lastTC {
		return nil
	}

	if !loaded {
		return v.fullLoadLocked(ctx, db, modelVersion, dv, tc, sigOK)
	}

	cnt, maxRID, err := readVectorTableWatermark(ctx, db, modelVersion)
	if err != nil {
		return err
	}
	if cnt == lastCount && maxRID == lastMax {
		if sigOK {
			v.mu.Lock()
			v.lastDataVersion = dv
			v.lastTotalChanges = tc
			v.mu.Unlock()
		}
		return nil
	}
	if cnt == 0 {
		v.mu.Lock()
		v.vecs = v.vecs[:0]
		v.meta = v.meta[:0]
		v.idToSlot = map[string]int{}
		v.articleSlots = map[string][]int{}
		v.freeSlots = nil
		v.lastRowCount = 0
		v.lastMaxRowID = 0
		if sigOK {
			v.lastDataVersion = dv
			v.lastTotalChanges = tc
		}
		v.mu.Unlock()
		return nil
	}

	// Pure append delta: fetch only newly inserted rows above lastMax.
	if cnt > lastCount && maxRID > lastMax {
		delta, dErr := loadVectorRowsAfterRowID(ctx, db, modelVersion, lastMax)
		if dErr == nil && int64(len(delta)) == cnt-lastCount {
			v.mu.Lock()
			for _, row := range delta {
				v.upsertBlobLocked(row.id, row.articleID, row.annotationID, row.sourceCreatedAt, row.blob)
			}
			v.lastRowCount = cnt
			v.lastMaxRowID = maxRID
			if sigOK {
				v.lastDataVersion = dv
				v.lastTotalChanges = tc
			}
			v.mu.Unlock()
			return nil
		}
	}

	// External deletes or mixed changes (e.g. store.DeleteArticle cascade):
	// diff via covering index so unchanged 3 KiB vector blobs are never re-read.
	if err := v.diffSyncLocked(ctx, db, modelVersion, cnt, maxRID, dv, tc, sigOK); err == nil {
		return nil
	}
	return v.fullLoadLocked(ctx, db, modelVersion, dv, tc, sigOK)
}

type rawVectorRow struct {
	id              string
	articleID       string
	annotationID    string
	sourceCreatedAt string
	blob            []byte
}

func loadVectorRowsAfterRowID(ctx context.Context, db *sqlite.DB, modelVersion string, afterRowID int64) ([]rawVectorRow, error) {
	var out []rawVectorRow
	cursor := afterRowID
	const chunkSize = 512
	for {
		// Unary + on model_version prevents SQLite from picking model_idx and temp-sorting by rowid.
		rows, err := db.Query(ctx, `
			SELECT v.rowid, v.evidence_id, v.vector, e.article_id, e.target_id, e.source_created_at
			FROM reading_memory_evidence_vectors v
			INNER JOIN reading_memory_evidence_entries e ON e.id = v.evidence_id
			WHERE v.rowid > ? AND +v.model_version = ?
			ORDER BY v.rowid ASC
			LIMIT ?
		`, cursor, modelVersion, chunkSize)
		if err != nil {
			return nil, err
		}
		if len(rows.Values) == 0 {
			break
		}
		for _, r := range rows.Values {
			cursor = int64FromAny(r[0])
			blob, ok := r[2].([]byte)
			if !ok || len(blob) != ModelVectorDimension*4 {
				continue
			}
			out = append(out, rawVectorRow{
				id:              strAny(r[1]),
				articleID:       strAny(r[3]),
				annotationID:    strAny(r[4]),
				sourceCreatedAt: strAny(r[5]),
				blob:            blob,
			})
		}
		if len(rows.Values) < chunkSize {
			break
		}
	}
	return out, nil
}

func (v *vectorIndex) fullLoadLocked(ctx context.Context, db *sqlite.DB, modelVersion string, dv, tc int64, sigOK bool) error {
	cnt, maxRID, err := readVectorTableWatermark(ctx, db, modelVersion)
	if err != nil {
		return err
	}

	capHint := int(cnt)
	if capHint < 0 {
		capHint = 0
	}
	vecs := make([]float32, 0, capHint*ModelVectorDimension)
	meta := make([]vectorEntryMeta, 0, capHint)
	idToSlot := make(map[string]int, capHint)
	articleSlots := make(map[string][]int)

	var cursor int64
	const chunkSize = 512
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Unary + on model_version streams the table B-tree sequentially by rowid with zero temp sort.
		rows, qErr := db.Query(ctx, `
			SELECT v.rowid, v.evidence_id, v.vector, e.article_id, e.target_id, e.source_created_at
			FROM reading_memory_evidence_vectors v
			INNER JOIN reading_memory_evidence_entries e ON e.id = v.evidence_id
			WHERE v.rowid > ? AND +v.model_version = ?
			ORDER BY v.rowid ASC
			LIMIT ?
		`, cursor, modelVersion, chunkSize)
		if qErr != nil {
			return qErr
		}
		if len(rows.Values) == 0 {
			break
		}
		for _, r := range rows.Values {
			cursor = int64FromAny(r[0])
			blob, ok := r[2].([]byte)
			if !ok || len(blob) != ModelVectorDimension*4 {
				continue
			}
			evID := strAny(r[1])
			artID := strAny(r[3])
			slot := len(meta)
			meta = append(meta, vectorEntryMeta{
				id:              evID,
				articleID:       artID,
				annotationID:    strAny(r[4]),
				sourceCreatedAt: strAny(r[5]),
			})
			base := len(vecs)
			if base+ModelVectorDimension <= cap(vecs) {
				vecs = vecs[:base+ModelVectorDimension]
			} else {
				vecs = append(vecs, make([]float32, ModelVectorDimension)...)
			}
			decodeVectorInto(vecs[base:base+ModelVectorDimension], blob)
			idToSlot[evID] = slot
			articleSlots[artID] = append(articleSlots[artID], slot)
		}
		if len(rows.Values) < chunkSize {
			break
		}
	}

	v.mu.Lock()
	v.loaded = true
	v.db = db
	v.modelVersion = modelVersion
	v.lastRowCount = cnt
	v.lastMaxRowID = maxRID
	if sigOK {
		v.lastDataVersion = dv
		v.lastTotalChanges = tc
	} else {
		v.lastTotalChanges = -1
	}
	v.vecs = vecs
	v.meta = meta
	v.idToSlot = idToSlot
	v.articleSlots = articleSlots
	v.freeSlots = nil
	v.mu.Unlock()
	return nil
}

func (v *vectorIndex) diffSyncLocked(ctx context.Context, db *sqlite.DB, modelVersion string, cnt, maxRID, dv, tc int64, sigOK bool) error {
	rows, err := db.Query(ctx, `SELECT evidence_id FROM reading_memory_evidence_vectors WHERE model_version = ?`, modelVersion)
	if err != nil {
		return err
	}
	live := make(map[string]struct{}, len(rows.Values))
	for _, r := range rows.Values {
		live[strAny(r[0])] = struct{}{}
	}

	var toRemove, toLoad []string
	v.mu.RLock()
	for id := range v.idToSlot {
		if _, ok := live[id]; !ok {
			toRemove = append(toRemove, id)
		}
	}
	for id := range live {
		if _, ok := v.idToSlot[id]; !ok {
			toLoad = append(toLoad, id)
		}
	}
	v.mu.RUnlock()

	var loadedRows []rawVectorRow
	const batchSize = 256
	for start := 0; start < len(toLoad); start += batchSize {
		end := start + batchSize
		if end > len(toLoad) {
			end = len(toLoad)
		}
		chunk := toLoad[start:end]
		args := make([]any, 0, len(chunk)+1)
		args = append(args, modelVersion)
		for _, id := range chunk {
			args = append(args, id)
		}
		r, qErr := db.Query(ctx, `
			SELECT v.evidence_id, v.vector, e.article_id, e.target_id, e.source_created_at
			FROM reading_memory_evidence_vectors v
			INNER JOIN reading_memory_evidence_entries e ON e.id = v.evidence_id
			WHERE v.model_version = ? AND v.evidence_id IN (`+sqlPlaceholders(len(chunk))+`)
		`, args...)
		if qErr != nil {
			return qErr
		}
		for _, row := range r.Values {
			blob, ok := row[1].([]byte)
			if !ok || len(blob) != ModelVectorDimension*4 {
				continue
			}
			loadedRows = append(loadedRows, rawVectorRow{
				id:              strAny(row[0]),
				articleID:       strAny(row[2]),
				annotationID:    strAny(row[3]),
				sourceCreatedAt: strAny(row[4]),
				blob:            blob,
			})
		}
	}

	v.mu.Lock()
	for _, id := range toRemove {
		v.removeIDLocked(id)
	}
	for _, row := range loadedRows {
		v.upsertBlobLocked(row.id, row.articleID, row.annotationID, row.sourceCreatedAt, row.blob)
	}
	v.lastRowCount = cnt
	v.lastMaxRowID = maxRID
	if sigOK {
		v.lastDataVersion = dv
		v.lastTotalChanges = tc
	} else {
		v.lastTotalChanges = -1
	}
	v.mu.Unlock()
	return nil
}

func (v *vectorIndex) search(ctx context.Context, db *sqlite.DB, modelVersion string, queryVec []float32, allowed map[string]bool, exclArt, exclAnn, afterAt string, limit int) []string {
	if limit <= 0 || len(queryVec) != ModelVectorDimension {
		return nil
	}
	if allowed != nil && len(allowed) == 0 {
		return nil
	}
	if err := v.ensureSynced(ctx, db, modelVersion); err != nil {
		return nil
	}

	v.mu.RLock()
	defer v.mu.RUnlock()

	if len(v.meta) == 0 {
		return nil
	}

	h := make([]scoredHit, 0, limit)
	consider := func(slot int) {
		m := &v.meta[slot]
		if m.deleted {
			return
		}
		if exclArt != "" && m.articleID == exclArt {
			return
		}
		if exclAnn != "" && m.annotationID == exclAnn {
			return
		}
		if afterAt != "" && m.sourceCreatedAt <= afterAt {
			return
		}
		base := slot * ModelVectorDimension
		sim := dotProduct768(v.vecs[base:base+ModelVectorDimension], queryVec)
		if sim <= 0.15 {
			return
		}
		cand := scoredHit{id: m.id, score: sim}
		if len(h) < limit {
			h = append(h, cand)
			heapSiftUp(h, len(h)-1)
		} else if hitWorse(h[0], cand) {
			h[0] = cand
			heapSiftDown(h, 0)
		}
	}

	if allowed != nil {
		for artID := range allowed {
			if exclArt != "" && artID == exclArt {
				continue
			}
			for _, slot := range v.articleSlots[artID] {
				consider(slot)
			}
		}
	} else {
		for slot := range v.meta {
			consider(slot)
		}
	}

	if len(h) == 0 {
		return nil
	}
	sort.Slice(h, func(i, j int) bool {
		if h[i].score != h[j].score {
			return h[i].score > h[j].score
		}
		return h[i].id < h[j].id
	})
	out := make([]string, len(h))
	for i, item := range h {
		out[i] = item.id
	}
	return out
}

func dotProduct768(a, b []float32) float32 {
	_ = a[ModelVectorDimension-1]
	_ = b[ModelVectorDimension-1]
	var s0, s1, s2, s3 float32
	for i := 0; i < ModelVectorDimension; i += 4 {
		s0 += a[i] * b[i]
		s1 += a[i+1] * b[i+1]
		s2 += a[i+2] * b[i+2]
		s3 += a[i+3] * b[i+3]
	}
	return (s0 + s1) + (s2 + s3)
}

func decodeVectorInto(dst []float32, blob []byte) {
	_ = dst[ModelVectorDimension-1]
	_ = blob[ModelVectorDimension*4-1]
	for i := 0; i < ModelVectorDimension; i++ {
		dst[i] = math.Float32frombits(binary.LittleEndian.Uint32(blob[i*4 : i*4+4]))
	}
}

// hitWorse defines the min-heap root invariant: the worst kept candidate sits at h[0].
func hitWorse(a, b scoredHit) bool {
	if a.score != b.score {
		return a.score < b.score
	}
	return a.id > b.id
}

func heapSiftUp(h []scoredHit, i int) {
	for i > 0 {
		parent := (i - 1) / 2
		if !hitWorse(h[i], h[parent]) {
			break
		}
		h[i], h[parent] = h[parent], h[i]
		i = parent
	}
}

func heapSiftDown(h []scoredHit, i int) {
	n := len(h)
	for {
		left := 2*i + 1
		if left >= n {
			break
		}
		worst := left
		if right := left + 1; right < n && hitWorse(h[right], h[left]) {
			worst = right
		}
		if !hitWorse(h[worst], h[i]) {
			break
		}
		h[i], h[worst] = h[worst], h[i]
		i = worst
	}
}

type recentSlot struct {
	created string
	slot    int
}

func (v *vectorIndex) reviewBoostIfLoaded(ctx context.Context, db *sqlite.DB, modelVersion, cutoff30, cutoff7 string, evidenceIDs, dueAts []string, recentLimit int) (boostDays []float64, semCandCount, recentEvCount int, handled bool) {
	if !v.IsLoaded() {
		return nil, 0, 0, false
	}
	if err := v.ensureSynced(ctx, db, modelVersion); err != nil {
		return nil, 0, 0, false
	}

	v.mu.RLock()
	defer v.mu.RUnlock()
	if !v.loaded || v.db != db || v.modelVersion != modelVersion {
		return nil, 0, 0, false
	}

	// Keep the top recentLimit entries with sourceCreatedAt >= cutoff30 using a min-heap
	// whose root is the oldest kept entry.
	recent := make([]recentSlot, 0, recentLimit)
	for slot := range v.meta {
		m := &v.meta[slot]
		if m.deleted || m.sourceCreatedAt < cutoff30 {
			continue
		}
		cand := recentSlot{created: m.sourceCreatedAt, slot: slot}
		if len(recent) < recentLimit {
			recent = append(recent, cand)
			recentSiftUp(recent, len(recent)-1)
		} else if cand.created > recent[0].created {
			recent[0] = cand
			recentSiftDown(recent, 0)
		}
	}
	recentEvCount = len(recent)
	if recentEvCount == 0 {
		return nil, 0, 0, true
	}

	boostDays = make([]float64, len(evidenceIDs))
	for i, evID := range evidenceIDs {
		cSlot, ok := v.idToSlot[evID]
		if !ok || v.meta[cSlot].deleted {
			continue
		}
		semCandCount++
		cBase := cSlot * ModelVectorDimension
		cVec := v.vecs[cBase : cBase+ModelVectorDimension]
		var maxRecent, maxNewer float32
		for _, rv := range recent {
			rBase := rv.slot * ModelVectorDimension
			sim := dotProduct768(cVec, v.vecs[rBase:rBase+ModelVectorDimension])
			if rv.created >= cutoff7 && sim > maxRecent {
				maxRecent = sim
			}
			if rv.created > dueAts[i] && sim > maxNewer {
				maxNewer = sim
			}
		}
		boostDays[i] = float64(maxRecent+maxNewer) / 2.0 * 7.0
	}
	return boostDays, semCandCount, recentEvCount, true
}

func recentSiftUp(h []recentSlot, i int) {
	for i > 0 {
		p := (i - 1) / 2
		if h[i].created >= h[p].created {
			break
		}
		h[i], h[p] = h[p], h[i]
		i = p
	}
}

func recentSiftDown(h []recentSlot, i int) {
	n := len(h)
	for {
		l := 2*i + 1
		if l >= n {
			break
		}
		smallest := l
		if r := l + 1; r < n && h[r].created < h[l].created {
			smallest = r
		}
		if h[smallest].created >= h[i].created {
			break
		}
		h[i], h[smallest] = h[smallest], h[i]
		i = smallest
	}
}
