package assistant

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	SoftBlockChars = 600
	MaxBlockChars  = 1200
	textLRUCap     = 8
)

type ArticleTextSection struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Depth int    `json:"depth,omitempty"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

type ArticleTextSnapshot struct {
	Text     string               `json:"text"`
	Sections []ArticleTextSection `json:"sections"`
}

type TextRange struct {
	Start int `json:"textStart"`
	End   int `json:"textEnd"`
}

type TextBlock struct {
	ID        string
	Index     int
	Start     int // UTF-16 offset, shared with the readers and persisted passage links.
	End       int
	Text      string
	SectionID string
}

type BlockIndex struct {
	Snapshot *ArticleTextSnapshot
	units    []uint16
	Blocks   []TextBlock
	ByID     map[string]int
}

type textCacheEntry struct {
	hash     string
	snapshot *ArticleTextSnapshot
}

type TextStore struct {
	dir   string
	mu    sync.Mutex
	order []string
	cache map[string]textCacheEntry
}

func NewTextStore(userDataDir string) *TextStore {
	return &TextStore{
		dir:   filepath.Join(userDataDir, "assistant-sessions"),
		cache: map[string]textCacheEntry{},
	}
}

var safeArticleIDRe = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

func SafeArticleID(articleID string) (string, error) {
	safe := safeArticleIDRe.ReplaceAllString(articleID, "")
	if safe == "" {
		return "", fmt.Errorf("ASSISTANT_SESSION_INVALID_ID")
	}
	return safe, nil
}

func (ts *TextStore) filePath(articleID string) (string, error) {
	safe, err := SafeArticleID(articleID)
	if err != nil {
		return "", err
	}
	return filepath.Join(ts.dir, safe+".text.json"), nil
}

func (ts *TextStore) Save(articleID string, snap ArticleTextSnapshot) error {
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])

	ts.mu.Lock()
	defer ts.mu.Unlock()
	if cur, ok := ts.cache[articleID]; ok && cur.hash == hash {
		ts.touchLocked(articleID)
		return nil
	}

	p, err := ts.filePath(articleID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	envelope, err := json.Marshal(struct {
		Hash     string              `json:"hash"`
		Snapshot ArticleTextSnapshot `json:"snapshot"`
	}{Hash: hash, Snapshot: snap})
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, envelope, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		return err
	}
	ts.putLocked(articleID, textCacheEntry{hash: hash, snapshot: &snap})
	return nil
}

func (ts *TextStore) Has(articleID string) bool {
	ts.mu.Lock()
	_, ok := ts.cache[articleID]
	ts.mu.Unlock()
	if ok {
		return true
	}
	p, err := ts.filePath(articleID)
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

func (ts *TextStore) Load(articleID string) *ArticleTextSnapshot {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if cur, ok := ts.cache[articleID]; ok {
		ts.touchLocked(articleID)
		return cur.snapshot
	}

	p, err := ts.filePath(articleID)
	if err != nil {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var env struct {
		Hash     string              `json:"hash"`
		Snapshot ArticleTextSnapshot `json:"snapshot"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return nil
	}
	snap := env.Snapshot
	ts.putLocked(articleID, textCacheEntry{hash: env.Hash, snapshot: &snap})
	return &snap
}

func (ts *TextStore) putLocked(id string, entry textCacheEntry) {
	ts.cache[id] = entry
	ts.touchLocked(id)
	for len(ts.order) > textLRUCap {
		evict := ts.order[0]
		ts.order = ts.order[1:]
		delete(ts.cache, evict)
	}
}

func (ts *TextStore) touchLocked(id string) {
	for i, k := range ts.order {
		if k == id {
			ts.order = append(ts.order[:i], ts.order[i+1:]...)
			break
		}
	}
	ts.order = append(ts.order, id)
}

var htmlTagRe = regexp.MustCompile(`<[^>]+>`)

// BuildFallbackSnapshot derives an ArticleTextSnapshot from the stored ArticleRecord
// when the renderer has not pushed an explicit snapshot yet.
func BuildFallbackSnapshot(art *store.ArticleRecord) *ArticleTextSnapshot {
	if art == nil {
		return nil
	}
	if art.SourceType == "ebook" && art.Ebook != nil && len(art.Ebook.Chapters) > 0 {
		var chaps []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			HTML  string `json:"html"`
		}
		if json.Unmarshal(art.Ebook.Chapters, &chaps) == nil && len(chaps) > 0 {
			var sb strings.Builder
			var sections []ArticleTextSection
			offset := 0
			for i, ch := range chaps {
				plain := normalizePlainText(htmlTagRe.ReplaceAllString(ch.HTML, "\n"))
				if plain == "" {
					continue
				}
				if sb.Len() > 0 {
					sb.WriteString("\n\n")
					offset += 2
				}
				start := offset
				sb.WriteString(plain)
				offset += len(utf16.Encode([]rune(plain)))
				id := ch.ID
				if id == "" {
					id = fmt.Sprintf("chapter-%d", i+1)
				}
				title := ch.Title
				if title == "" {
					title = fmt.Sprintf("Chapter %d", i+1)
				}
				sections = append(sections, ArticleTextSection{
					ID:    id,
					Title: title,
					Start: start,
					End:   offset,
				})
			}
			if sb.Len() > 0 {
				return &ArticleTextSnapshot{Text: sb.String(), Sections: sections}
			}
		}
	}
	if art.ContentHTML != "" {
		plain := normalizePlainText(htmlTagRe.ReplaceAllString(art.ContentHTML, "\n"))
		if plain != "" {
			return &ArticleTextSnapshot{Text: plain}
		}
	}
	return nil
}

func normalizePlainText(raw string) string {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var out []string
	for _, l := range lines {
		l = strings.Join(strings.Fields(l), " ")
		if l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n\n")
}

type readingAnchor struct {
	ChapterID                      string
	Start, End                     int
	TextStartInBook, TextEndInBook *int
}

func (a readingAnchor) offsets() (int, int) {
	if a.TextStartInBook != nil {
		a.Start = *a.TextStartInBook
	}
	if a.TextEndInBook != nil {
		a.End = *a.TextEndInBook
	}
	return a.Start, a.End
}

// A nil scope allows the whole article. An empty scope is a book that
// has no reading progress yet, so it must not unlock the last chapter.
func ComputeVisibleRanges(art *store.ArticleRecord, anchor json.RawMessage) []TextRange {
	if art == nil || art.SourceType != "ebook" || art.Ebook == nil || len(art.Ebook.Index) == 0 {
		return nil
	}
	var idx struct {
		Chapters []struct {
			ID                              string
			IndexInBook, TextStart, TextEnd int
		}
	}
	if json.Unmarshal(art.Ebook.Index, &idx) != nil || len(idx.Chapters) == 0 {
		return []TextRange{}
	}
	var a *readingAnchor
	_ = json.Unmarshal(anchor, &a)
	if a != nil {
		start, end := a.offsets()
		for _, ch := range idx.Chapters {
			byID := a.ChapterID != "" && ch.ID == a.ChapterID
			byOffset := a.ChapterID == "" && end > start && ch.TextStart <= start && start < ch.TextEnd
			if byID || byOffset {
				return []TextRange{{End: ch.TextEnd}}
			}
		}
		if end > start && start >= 0 {
			return []TextRange{{Start: start, End: end}}
		}
		return []TextRange{}
	}
	var progress struct {
		Kind            string
		ChapterIndex    int
		ChapterProgress float64
	}
	if json.Unmarshal(art.ReadingProgress, &progress) == nil && progress.Kind == "chapter" {
		for _, ch := range idx.Chapters {
			if ch.IndexInBook == progress.ChapterIndex {
				part := min(1, max(0, progress.ChapterProgress))
				end := ch.TextStart + int(math.Round(part*float64(ch.TextEnd-ch.TextStart)))
				return []TextRange{{End: end}}
			}
		}
	}
	return []TextRange{}
}

func readableAnnotation(raw json.RawMessage, visible []TextRange) bool {
	if visible == nil {
		return true
	}
	var a readingAnchor
	if json.Unmarshal(raw, &a) != nil {
		return false
	}
	start, end := a.offsets()
	left, right, ok := RangeVisible(start, end, visible)
	return ok && left == start && right == end
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func MergeRanges(ranges []TextRange) []TextRange {
	if len(ranges) <= 1 {
		return ranges
	}
	cp := append([]TextRange(nil), ranges...)
	sort.Slice(cp, func(i, j int) bool { return cp[i].Start < cp[j].Start })
	out := []TextRange{cp[0]}
	for _, r := range cp[1:] {
		last := &out[len(out)-1]
		if r.Start <= last.End {
			if r.End > last.End {
				last.End = r.End
			}
		} else {
			out = append(out, r)
		}
	}
	return out
}

func RangeVisible(start, end int, visible []TextRange) (int, int, bool) {
	if visible == nil {
		return start, end, end > start
	}
	for _, r := range MergeRanges(visible) {
		s := maxInt(start, r.Start)
		e := minInt(end, r.End)
		if e > s {
			return s, e, true
		}
	}
	return 0, 0, false
}

// Line and sentence boundaries must match splitArticleTextBlocks in core:
// the same bN identifiers are used by both readers and by saved conversations.
func BuildBlockIndex(snap *ArticleTextSnapshot, visible []TextRange) *BlockIndex {
	bi := &BlockIndex{Snapshot: snap, ByID: map[string]int{}}
	if snap == nil || snap.Text == "" {
		return bi
	}
	text := utf16.Encode([]rune(snap.Text))
	bi.units = text
	visible = MergeRanges(visible)
	space := func(c uint16) bool { return c == 0xfeff || unicode.IsSpace(rune(c)) }
	ordinal := 0
	add := func(start, end int) {
		ordinal++
		start, end, ok := RangeVisible(start, end, visible)
		if !ok {
			return
		}
		for start < end && space(text[start]) {
			start++
		}
		for start < end && space(text[end-1]) {
			end--
		}
		if start >= end {
			return
		}
		b := TextBlock{ID: fmt.Sprintf("b%d", ordinal), Index: len(bi.Blocks), Start: start, End: end, Text: string(utf16.Decode(text[start:end]))}
		for _, sec := range snap.Sections {
			if start >= sec.Start && start < sec.End {
				b.SectionID = sec.ID
				break
			}
		}
		bi.ByID[b.ID] = b.Index
		bi.Blocks = append(bi.Blocks, b)
	}
	start, end := -1, 0
	flush := func() {
		if start < 0 {
			return
		}
		for end-start > MaxBlockChars {
			limit := start + MaxBlockChars
			cut := limit
			for j := limit - 1; j >= start+SoftBlockChars; j-- {
				if !strings.ContainsRune("。！？!?.…", rune(text[j])) {
					continue
				}
				if j+1 < limit && (text[j+1] == '.' || (text[j+1] >= '0' && text[j+1] <= '9')) {
					continue
				}
				cut = j + 1
				break
			}
			if text[cut-1] >= 0xd800 && text[cut-1] <= 0xdbff {
				cut--
			}
			add(start, cut)
			start = cut
		}
		add(start, end)
		start = -1
	}
	for line := 0; line < len(text); {
		next := line
		for next < len(text) && text[next] != '\n' {
			next++
		}
		last := next
		for last > line && space(text[last-1]) {
			last--
		}
		if last == line {
			flush()
		} else {
			if start < 0 {
				start = line
			}
			end = next
			if isSentenceEnd(rune(text[last-1])) || end-start >= SoftBlockChars {
				flush()
			}
		}
		line = next + 1
	}
	flush()
	return bi
}

func isSentenceEnd(r rune) bool {
	switch r {
	case '。', '！', '？', '!', '?', '.', '…', ';', '；', '"', '”', '’', '」', '』', ')', '）':
		return true
	default:
		return false
	}
}

func (bi *BlockIndex) SectionTitle(sectionID string) string {
	if bi == nil || bi.Snapshot == nil || sectionID == "" {
		return ""
	}
	for _, s := range bi.Snapshot.Sections {
		if s.ID == sectionID {
			return s.Title
		}
	}
	return ""
}

func (bi *BlockIndex) SearchBlocks(query string, limit int) []TextBlock {
	if bi == nil || len(bi.Blocks) == 0 {
		return nil
	}
	if limit <= 0 {
		limit = 6
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	tokens := tokenizeLexical(q)
	type scored struct {
		blk   TextBlock
		score float64
	}
	var hits []scored
	for _, b := range bi.Blocks {
		lower := strings.ToLower(b.Text)
		score := 0.0
		if strings.Contains(lower, q) {
			score += 10.0
		}
		for _, tok := range tokens {
			if tok == "" {
				continue
			}
			cnt := strings.Count(lower, tok)
			if cnt > 0 {
				score += 1.5 + 0.5*float64(minInt(cnt, 4))
			}
		}
		if score > 0 {
			hits = append(hits, scored{blk: b, score: score})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].blk.Start < hits[j].blk.Start
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]TextBlock, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.blk)
	}
	return out
}

func tokenizeLexical(q string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, f := range strings.Fields(q) {
		add(f)
		// Add CJK bigrams so Chinese queries match accurately without an external segmenter.
		rs := []rune(f)
		if len(rs) >= 2 {
			for i := 0; i < len(rs)-1; i++ {
				if isCJK(rs[i]) || isCJK(rs[i+1]) {
					add(string(rs[i : i+2]))
				}
			}
		}
	}
	return out
}

func isCJK(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF) || (r >= 0x3040 && r <= 0x30FF)
}

func (ts *TextStore) ClearCache() {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.order = nil
	clear(ts.cache)
}
