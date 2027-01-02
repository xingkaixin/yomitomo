package assistant

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf16"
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
	Start     int // UTF-16 offset, shared with the readers and persisted passage links.
	End       int
	Text      string
	SectionID string

	rawStart  int
	rawEnd    int
	byteStart int
	byteEnd   int
}

type BlockIndex struct {
	Snapshot *ArticleTextSnapshot
	utf16Len int
	Blocks   []TextBlock
	ByID     map[string]int
}

type textCacheEntry struct {
	hash       string
	snapshot   *ArticleTextSnapshot
	blocksOnce sync.Once
	blocks     *BlockIndex
}

type TextStore struct {
	dir   string
	mu    sync.Mutex
	order []string
	cache map[string]*textCacheEntry
}

func NewTextStore(userDataDir string) *TextStore {
	return &TextStore{
		dir:   filepath.Join(userDataDir, "assistant-sessions"),
		cache: map[string]*textCacheEntry{},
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
	envelope := make([]byte, 0, len(raw)+len(hash)+len(`{"hash":"","snapshot":}`))
	envelope = append(envelope, `{"hash":"`...)
	envelope = append(envelope, hash...)
	envelope = append(envelope, `","snapshot":`...)
	envelope = append(envelope, raw...)
	envelope = append(envelope, '}')
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, envelope, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		return err
	}
	ts.putLocked(articleID, &textCacheEntry{hash: hash, snapshot: &snap})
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
	entry := ts.loadEntry(articleID)
	if entry == nil {
		return nil
	}
	return entry.snapshot
}

func (ts *TextStore) LoadWithBlocks(articleID string) (*ArticleTextSnapshot, *BlockIndex) {
	entry := ts.loadEntry(articleID)
	if entry == nil {
		return nil, nil
	}
	entry.blocksOnce.Do(func() {
		entry.blocks = BuildBlockIndex(entry.snapshot, nil)
	})
	return entry.snapshot, entry.blocks
}

func (ts *TextStore) loadEntry(articleID string) *textCacheEntry {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if cur, ok := ts.cache[articleID]; ok {
		ts.touchLocked(articleID)
		return cur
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
	entry := &textCacheEntry{hash: env.Hash, snapshot: &snap}
	ts.putLocked(articleID, entry)
	return entry
}

func (ts *TextStore) putLocked(id string, entry *textCacheEntry) {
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

type ebookChapterMeta struct {
	ID          string `json:"id"`
	IndexInBook int    `json:"indexInBook"`
	TextStart   int    `json:"textStart"`
	TextEnd     int    `json:"textEnd"`
}

type ebookChapterIndex struct {
	chapters []ebookChapterMeta
	byID     map[string]int
}

// parseEbookChapterIndex reads only the top-level "chapters" array so large
// trailing "segments" and "paragraphs" payloads are skipped on desktop EPUBs.
func parseEbookChapterIndex(raw json.RawMessage) *ebookChapterIndex {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return &ebookChapterIndex{}
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return &ebookChapterIndex{}
	}
	var chapters []ebookChapterMeta
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return &ebookChapterIndex{}
		}
		key, ok := keyTok.(string)
		if !ok {
			return &ebookChapterIndex{}
		}
		if strings.EqualFold(key, "chapters") {
			if err := dec.Decode(&chapters); err != nil {
				return &ebookChapterIndex{}
			}
			break
		}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return &ebookChapterIndex{}
		}
	}
	byID := make(map[string]int, len(chapters))
	for i, ch := range chapters {
		if ch.ID != "" {
			if _, exists := byID[ch.ID]; !exists {
				byID[ch.ID] = i
			}
		}
	}
	return &ebookChapterIndex{chapters: chapters, byID: byID}
}

type ebookProgress struct {
	Kind            string
	ChapterIndex    int
	ChapterProgress float64
}

func parseEbookProgress(raw json.RawMessage) (ebookProgress, bool) {
	if len(raw) == 0 {
		return ebookProgress{}, false
	}
	var progress ebookProgress
	if json.Unmarshal(raw, &progress) != nil || progress.Kind != "chapter" {
		return ebookProgress{}, false
	}
	return progress, true
}

func visibleRangesForAnchor(idx *ebookChapterIndex, progress *ebookProgress, a *readingAnchor) []TextRange {
	if idx == nil {
		return nil
	}
	if len(idx.chapters) == 0 {
		return []TextRange{}
	}
	if a != nil {
		start, end := a.offsets()
		if a.ChapterID != "" {
			if ci, ok := idx.byID[a.ChapterID]; ok {
				return []TextRange{{End: idx.chapters[ci].TextEnd}}
			}
		} else if end > start {
			for _, ch := range idx.chapters {
				if ch.TextStart <= start && start < ch.TextEnd {
					return []TextRange{{End: ch.TextEnd}}
				}
			}
		}
		if end > start && start >= 0 {
			return []TextRange{{Start: start, End: end}}
		}
		return []TextRange{}
	}
	if progress != nil && progress.Kind == "chapter" {
		for _, ch := range idx.chapters {
			if ch.IndexInBook == progress.ChapterIndex {
				part := min(1, max(0, progress.ChapterProgress))
				end := ch.TextStart + int(math.Round(part*float64(ch.TextEnd-ch.TextStart)))
				return []TextRange{{End: end}}
			}
		}
	}
	return []TextRange{}
}

// A nil scope allows the whole article. An empty scope is a book that
// has no reading progress yet, so it must not unlock the last chapter.
func ComputeVisibleRanges(art *store.ArticleRecord, anchor json.RawMessage) []TextRange {
	if art == nil || art.SourceType != "ebook" || art.Ebook == nil || len(art.Ebook.Index) == 0 {
		return nil
	}
	idx := parseEbookChapterIndex(art.Ebook.Index)
	if len(idx.chapters) == 0 {
		return []TextRange{}
	}
	var a *readingAnchor
	_ = json.Unmarshal(anchor, &a)
	if a != nil {
		return visibleRangesForAnchor(idx, nil, a)
	}
	if prog, ok := parseEbookProgress(art.ReadingProgress); ok {
		return visibleRangesForAnchor(idx, &prog, nil)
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
	return rangeVisibleMerged(start, end, MergeRanges(visible))
}

func rangeVisibleMerged(start, end int, merged []TextRange) (int, int, bool) {
	if merged == nil {
		return start, end, end > start
	}
	for _, r := range merged {
		s := maxInt(start, r.Start)
		e := minInt(end, r.End)
		if e > s {
			return s, e, true
		}
	}
	return 0, 0, false
}

func isBlockSpace(r rune) bool {
	return r == 0xfeff || unicode.IsSpace(r)
}

func isLongSplitPunct(r rune) bool {
	switch r {
	case '。', '！', '？', '!', '?', '.', '…':
		return true
	default:
		return false
	}
}

func runeUTF16Len(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

func utf16LenString(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] < utf8.RuneSelf {
			n++
			i++
			continue
		}
		r, sz := utf8.DecodeRuneInString(s[i:])
		n += runeUTF16Len(r)
		i += sz
	}
	return n
}

func trimBlockSpanUTF8(raw string, sU16, eU16, sByte, eByte int) (int, int, int, int) {
	for sByte < eByte {
		if raw[sByte] < utf8.RuneSelf {
			c := raw[sByte]
			if c != ' ' && c != '\t' && c != '\n' && c != '\v' && c != '\f' && c != '\r' {
				break
			}
			sByte++
			sU16++
			continue
		}
		r, sz := utf8.DecodeRuneInString(raw[sByte:eByte])
		if !isBlockSpace(r) {
			break
		}
		sByte += sz
		sU16 += runeUTF16Len(r)
	}
	for sByte < eByte {
		if raw[eByte-1] < utf8.RuneSelf {
			c := raw[eByte-1]
			if c != ' ' && c != '\t' && c != '\n' && c != '\v' && c != '\f' && c != '\r' {
				break
			}
			eByte--
			eU16--
			continue
		}
		r, sz := utf8.DecodeLastRuneInString(raw[sByte:eByte])
		if !isBlockSpace(r) {
			break
		}
		eByte -= sz
		eU16 -= runeUTF16Len(r)
	}
	return sU16, eU16, sByte, eByte
}

// clipSpanUTF16 extracts and trims the UTF-16 subrange [cs, ce) from rawSpan
// (which starts at baseU16), falling back to UTF-16 units only if a boundary
// cuts through a non-BMP surrogate pair.
func clipSpanUTF16(rawSpan string, baseU16, cs, ce int) (int, int, string, bool) {
	relS := cs - baseU16
	relE := ce - baseU16
	if relS < 0 || relE <= relS {
		return 0, 0, "", false
	}
	u16 := 0
	sByte, eByte := -1, -1
	midSurrogate := false
	for i := 0; i < len(rawSpan); {
		if u16 == relS {
			sByte = i
		}
		if u16 == relE {
			eByte = i
			break
		}
		var r rune
		var sz int
		if rawSpan[i] < utf8.RuneSelf {
			r, sz = rune(rawSpan[i]), 1
		} else {
			r, sz = utf8.DecodeRuneInString(rawSpan[i:])
		}
		uLen := runeUTF16Len(r)
		if (relS > u16 && relS < u16+uLen) || (relE > u16 && relE < u16+uLen) {
			midSurrogate = true
			break
		}
		u16 += uLen
		i += sz
	}
	if !midSurrogate {
		if u16 == relE && eByte < 0 {
			eByte = len(rawSpan)
		}
		if sByte >= 0 && eByte >= sByte {
			ts, te, sb, eb := trimBlockSpanUTF8(rawSpan, cs, ce, sByte, eByte)
			if ts >= te {
				return 0, 0, "", false
			}
			return ts, te, rawSpan[sb:eb], true
		}
	}
	units := utf16.Encode([]rune(rawSpan))
	if relE > len(units) {
		relE = len(units)
	}
	if relS >= relE {
		return 0, 0, "", false
	}
	l, r := relS, relE
	for l < r && isBlockSpace(rune(units[l])) {
		l++
	}
	for l < r && isBlockSpace(rune(units[r-1])) {
		r--
	}
	if l >= r {
		return 0, 0, "", false
	}
	return baseU16 + l, baseU16 + r, string(utf16.Decode(units[l:r])), true
}

func (bi *BlockIndex) clipBlock(b *TextBlock, mergedVis []TextRange) (int, int, string, bool) {
	if mergedVis == nil {
		return b.Start, b.End, b.Text, true
	}
	cs, ce, ok := rangeVisibleMerged(b.rawStart, b.rawEnd, mergedVis)
	if !ok {
		return 0, 0, "", false
	}
	if cs <= b.Start && ce >= b.End {
		return b.Start, b.End, b.Text, true
	}
	cs = maxInt(cs, b.Start)
	ce = minInt(ce, b.End)
	if cs >= ce {
		return 0, 0, "", false
	}
	return clipSpanUTF16(b.Text, b.Start, cs, ce)
}

func (bi *BlockIndex) sliceUTF16(cs, ce int) string {
	if bi == nil || bi.Snapshot == nil || cs < 0 || ce <= cs || ce > bi.utf16Len {
		return ""
	}
	raw := bi.Snapshot.Text
	baseU16, baseByte := 0, 0
	if len(bi.Blocks) > 0 {
		idx := sort.Search(len(bi.Blocks), func(i int) bool { return bi.Blocks[i].Start > cs }) - 1
		if idx >= 0 && bi.Blocks[idx].byteStart >= 0 {
			baseU16 = bi.Blocks[idx].Start
			baseByte = bi.Blocks[idx].byteStart
		}
	}
	relS := cs - baseU16
	relE := ce - baseU16
	u16 := 0
	sByte, eByte := -1, -1
	midSurrogate := false
	for i := baseByte; i < len(raw); {
		if u16 == relS {
			sByte = i
		}
		if u16 == relE {
			eByte = i
			break
		}
		var r rune
		var sz int
		if raw[i] < utf8.RuneSelf {
			r, sz = rune(raw[i]), 1
		} else {
			r, sz = utf8.DecodeRuneInString(raw[i:])
		}
		uLen := runeUTF16Len(r)
		if (relS > u16 && relS < u16+uLen) || (relE > u16 && relE < u16+uLen) {
			midSurrogate = true
			break
		}
		u16 += uLen
		i += sz
	}
	if !midSurrogate {
		if u16 == relE && eByte < 0 {
			eByte = len(raw)
		}
		if sByte >= 0 && eByte >= sByte {
			return raw[sByte:eByte]
		}
	}
	units := utf16.Encode([]rune(raw[baseByte:]))
	if relE > len(units) {
		relE = len(units)
	}
	if relS >= relE {
		return ""
	}
	return string(utf16.Decode(units[relS:relE]))
}

// Line and sentence boundaries must match splitArticleTextBlocks in core:
// the same bN identifiers are used by both readers and by saved conversations.
func BuildBlockIndex(snap *ArticleTextSnapshot, visible []TextRange) *BlockIndex {
	bi := &BlockIndex{Snapshot: snap, ByID: map[string]int{}}
	if snap == nil || snap.Text == "" {
		return bi
	}
	raw := snap.Text
	mergedVis := MergeRanges(visible)

	secs := snap.Sections
	secsSortedByStart := true
	for i := 1; i < len(secs); i++ {
		if secs[i].Start < secs[i-1].Start {
			secsSortedByStart = false
			break
		}
	}
	secCursor := 0
	findSection := func(start int) string {
		for secCursor < len(secs) && secs[secCursor].End <= start {
			secCursor++
		}
		for k := secCursor; k < len(secs); k++ {
			if start >= secs[k].Start && start < secs[k].End {
				return secs[k].ID
			}
			if secsSortedByStart && secs[k].Start > start {
				break
			}
		}
		return ""
	}

	estBlocks := maxInt(8, len(raw)/SoftBlockChars)
	bi.Blocks = make([]TextBlock, 0, estBlocks)
	bi.ByID = make(map[string]int, estBlocks)

	ordinal := 0
	add := func(rawStartU16, rawEndU16, rawStartByte, rawEndByte int) {
		ordinal++
		var (
			sU16, eU16   int
			sByte, eByte int
			text         string
		)
		if mergedVis == nil {
			sU16, eU16, sByte, eByte = trimBlockSpanUTF8(raw, rawStartU16, rawEndU16, rawStartByte, rawEndByte)
			if sU16 >= eU16 {
				return
			}
			text = raw[sByte:eByte]
		} else {
			cs, ce, ok := rangeVisibleMerged(rawStartU16, rawEndU16, mergedVis)
			if !ok {
				return
			}
			if cs == rawStartU16 && ce == rawEndU16 {
				sU16, eU16, sByte, eByte = trimBlockSpanUTF8(raw, rawStartU16, rawEndU16, rawStartByte, rawEndByte)
				if sU16 >= eU16 {
					return
				}
				text = raw[sByte:eByte]
			} else {
				var okClip bool
				sU16, eU16, text, okClip = clipSpanUTF16(raw[rawStartByte:rawEndByte], rawStartU16, cs, ce)
				if !okClip {
					return
				}
				sByte, eByte = -1, -1
			}
		}
		b := TextBlock{
			ID:        "b" + strconv.Itoa(ordinal),
			Index:     len(bi.Blocks),
			Start:     sU16,
			End:       eU16,
			Text:      text,
			SectionID: findSection(sU16),
			rawStart:  rawStartU16,
			rawEnd:    rawEndU16,
			byteStart: sByte,
			byteEnd:   eByte,
		}
		bi.ByID[b.ID] = b.Index
		bi.Blocks = append(bi.Blocks, b)
	}

	startU16, endU16 := -1, 0
	startByte, endByte := 0, 0
	flush := func() {
		if startU16 < 0 {
			return
		}
		for endU16-startU16 > MaxBlockChars {
			limitU16 := startU16 + MaxBlockChars
			softU16 := startU16 + SoftBlockChars
			bestCutU16, bestCutByte := -1, -1
			hardCutU16, hardCutByte := endU16, endByte

			u16 := startU16
			for b := startByte; b < endByte; {
				var r rune
				var sz int
				if raw[b] < utf8.RuneSelf {
					r, sz = rune(raw[b]), 1
				} else {
					r, sz = utf8.DecodeRuneInString(raw[b:endByte])
				}
				uLen := runeUTF16Len(r)
				if u16+uLen > limitU16 {
					hardCutU16, hardCutByte = u16, b
					break
				}
				if u16 >= softU16 && isLongSplitPunct(r) {
					nextU16 := u16 + uLen
					nextB := b + sz
					skip := nextU16 < limitU16 && nextB < endByte && (raw[nextB] == '.' || (raw[nextB] >= '0' && raw[nextB] <= '9'))
					if !skip {
						bestCutU16, bestCutByte = nextU16, nextB
					}
				}
				u16 += uLen
				b += sz
				if u16 == limitU16 {
					hardCutU16, hardCutByte = u16, b
					break
				}
			}
			cutU16, cutByte := hardCutU16, hardCutByte
			if bestCutU16 >= 0 {
				cutU16, cutByte = bestCutU16, bestCutByte
			}
			add(startU16, cutU16, startByte, cutByte)
			startU16, startByte = cutU16, cutByte
		}
		add(startU16, endU16, startByte, endByte)
		startU16 = -1
	}

	lineByte, lineU16 := 0, 0
	for lineByte < len(raw) {
		nl := strings.IndexByte(raw[lineByte:], '\n')
		nextByte := len(raw)
		if nl >= 0 {
			nextByte = lineByte + nl
		}
		lineStr := raw[lineByte:nextByte]
		nextU16 := lineU16 + utf16LenString(lineStr)

		lastByte := len(lineStr)
		for lastByte > 0 {
			if lineStr[lastByte-1] < utf8.RuneSelf {
				c := lineStr[lastByte-1]
				if c != ' ' && c != '\t' && c != '\v' && c != '\f' && c != '\r' {
					break
				}
				lastByte--
				continue
			}
			r, sz := utf8.DecodeLastRuneInString(lineStr[:lastByte])
			if !isBlockSpace(r) {
				break
			}
			lastByte -= sz
		}

		if lastByte == 0 {
			flush()
		} else {
			if startU16 < 0 {
				startU16, startByte = lineU16, lineByte
			}
			endU16, endByte = nextU16, nextByte
			lastRune, _ := utf8.DecodeLastRuneInString(lineStr[:lastByte])
			if isSentenceEnd(lastRune) || endU16-startU16 >= SoftBlockChars {
				flush()
			}
		}

		if nl < 0 {
			lineU16 = nextU16
			break
		}
		lineByte = nextByte + 1
		lineU16 = nextU16 + 1
	}
	bi.utf16Len = lineU16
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
