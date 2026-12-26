package assistant

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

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
	Start     int // rune/UTF-16-approx char offset into snapshot.Text
	End       int
	Text      string
	SectionID string
}

type BlockIndex struct {
	Snapshot *ArticleTextSnapshot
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
				offset += utf8.RuneCountInString(plain)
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

// ComputeVisibleRanges enforces EPUB spoiler protection so the assistant cannot read
// beyond the reader's progress or highlighted chapter. Returns nil when the full article is readable.
func ComputeVisibleRanges(art *store.ArticleRecord, anchor json.RawMessage) []TextRange {
	if art == nil || art.SourceType != "ebook" || art.Ebook == nil || len(art.Ebook.Index) == 0 {
		return nil
	}
	var idx struct {
		TextLength int `json:"textLength"`
		Chapters   []struct {
			ID         string `json:"id"`
			TextStart  int    `json:"textStart"`
			TextEnd    int    `json:"textEnd"`
			TextLength int    `json:"textLength"`
		} `json:"chapters"`
	}
	if json.Unmarshal(art.Ebook.Index, &idx) != nil || len(idx.Chapters) == 0 {
		return nil
	}
	maxEnd := 0
	if len(art.ReadingProgress) > 0 {
		var prog struct {
			ChapterIndex    int     `json:"chapterIndex"`
			ChapterProgress float64 `json:"chapterProgress"`
			Progress        float64 `json:"progress"`
		}
		if json.Unmarshal(art.ReadingProgress, &prog) == nil {
			if prog.ChapterIndex >= 0 && prog.ChapterIndex < len(idx.Chapters) {
				ch := idx.Chapters[prog.ChapterIndex]
				part := ch.TextStart + int(float64(ch.TextEnd-ch.TextStart)*clamp01(prog.ChapterProgress))
				if part < ch.TextStart+500 && ch.TextEnd > ch.TextStart {
					part = minInt(ch.TextEnd, ch.TextStart+1200)
				}
				if part > maxEnd {
					maxEnd = part
				}
			} else if prog.Progress > 0 && idx.TextLength > 0 {
				maxEnd = int(float64(idx.TextLength) * clamp01(prog.Progress))
			}
		}
	}
	if len(anchor) > 0 {
		var anc struct {
			ChapterID     string `json:"chapterId"`
			TextEndInBook int    `json:"textEndInBook"`
		}
		if json.Unmarshal(anchor, &anc) == nil {
			if anc.TextEndInBook > maxEnd {
				maxEnd = anc.TextEndInBook
			}
			if anc.ChapterID != "" {
				for _, ch := range idx.Chapters {
					if ch.ID == anc.ChapterID && ch.TextEnd > maxEnd {
						maxEnd = ch.TextEnd
					}
				}
			}
		}
	}
	if maxEnd <= 0 || (idx.TextLength > 0 && maxEnd >= idx.TextLength) {
		return nil
	}
	return []TextRange{{Start: 0, End: maxEnd}}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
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
	if len(visible) == 0 {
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

// BuildBlockIndex splits ArticleTextSnapshot.Text into numbered b1..bN blocks
// matching packages/core/src/articles/article-text-index.ts and clips to visibleRanges.
func BuildBlockIndex(snap *ArticleTextSnapshot, visible []TextRange) *BlockIndex {
	if snap == nil || snap.Text == "" {
		return &BlockIndex{Snapshot: snap, ByID: map[string]int{}}
	}
	runes := []rune(snap.Text)
	n := len(runes)

	// Split into raw non-empty paragraphs with rune offsets.
	type rawPara struct {
		start int
		end   int
		text  string
	}
	var paras []rawPara
	i := 0
	for i < n {
		for i < n && (runes[i] == '\n' || runes[i] == '\r') {
			i++
		}
		if i >= n {
			break
		}
		pStart := i
		for i < n {
			if runes[i] == '\n' {
				if i+1 < n && runes[i+1] == '\n' {
					break
				}
			}
			i++
		}
		pEnd := i
		txt := strings.TrimSpace(string(runes[pStart:pEnd]))
		if txt != "" {
			paras = append(paras, rawPara{start: pStart, end: pEnd, text: txt})
		}
	}

	// Subdivide long paragraphs at sentence boundaries respecting SoftBlockChars / MaxBlockChars.
	var blocks []TextBlock
	for _, p := range paras {
		pr := []rune(p.text)
		if len(pr) <= MaxBlockChars {
			blocks = append(blocks, TextBlock{Start: p.start, End: p.end, Text: p.text})
			continue
		}
		cur := 0
		for cur < len(pr) {
			rem := len(pr) - cur
			if rem <= MaxBlockChars {
				seg := strings.TrimSpace(string(pr[cur:]))
				if seg != "" {
					blocks = append(blocks, TextBlock{Start: p.start + cur, End: p.end, Text: seg})
				}
				break
			}
			cut := cur + MaxBlockChars
			best := -1
			for k := cur + SoftBlockChars; k < cut; k++ {
				if isSentenceEnd(pr[k]) {
					best = k + 1
					break
				}
			}
			if best < 0 {
				for k := cut - 1; k >= cur+SoftBlockChars/2; k-- {
					if isSentenceEnd(pr[k]) || unicode.IsSpace(pr[k]) {
						best = k + 1
						break
					}
				}
			}
			if best <= cur {
				best = cut
			}
			seg := strings.TrimSpace(string(pr[cur:best]))
			if seg != "" {
				blocks = append(blocks, TextBlock{Start: p.start + cur, End: p.start + best, Text: seg})
			}
			cur = best
		}
	}

	// Assign IDs and apply visibleRanges filter.
	visibleMerged := MergeRanges(visible)
	out := make([]TextBlock, 0, len(blocks))
	byID := make(map[string]int, len(blocks))
	for idx, b := range blocks {
		id := fmt.Sprintf("b%d", idx+1)
		if len(visibleMerged) > 0 {
			cs, ce, ok := RangeVisible(b.Start, b.End, visibleMerged)
			if !ok {
				continue
			}
			if cs != b.Start || ce != b.End {
				if cs >= 0 && ce <= n && ce > cs {
					clipped := strings.TrimSpace(string(runes[cs:ce]))
					if clipped == "" {
						continue
					}
					b.Start = cs
					b.End = ce
					b.Text = clipped
				}
			}
		}
		b.ID = id
		b.Index = len(out)
		for _, sec := range snap.Sections {
			if b.Start >= sec.Start && b.Start < sec.End {
				b.SectionID = sec.ID
				break
			}
		}
		byID[id] = len(out)
		out = append(out, b)
	}
	return &BlockIndex{Snapshot: snap, Blocks: out, ByID: byID}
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
