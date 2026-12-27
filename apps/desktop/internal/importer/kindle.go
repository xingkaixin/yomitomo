package importer

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/bits"
	"path/filepath"
	"regexp"
	"strings"

	xhtml "golang.org/x/net/html"
	"golang.org/x/text/encoding/charmap"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	maxEbookImportBytes     = 80 * 1024 * 1024
	maxEbookCoverBytes      = 2 * 1024 * 1024
	maxEbookChapterChars    = 1_500_000
	maxEbookTotalChars      = 6_000_000
	maxKindleTextBytes      = 18_000_000
	maxKindleDictEntries    = 65536
	maxKindleDictCodeLength = 16
	maxKindleDictDepth      = 32
	maxKindleDecodeSteps    = 20_000_000
)

type SourceImportError struct {
	Code    string
	Message string
}

func (e *SourceImportError) Error() string {
	if e.Message != "" {
		return e.Code + ": " + e.Message
	}
	return e.Code
}

func IsKindleBuffer(fileName string, data []byte) bool {
	lower := strings.ToLower(fileName)
	if strings.HasSuffix(lower, ".azw3") || strings.HasSuffix(lower, ".mobi") {
		return true
	}
	return len(data) >= 68 && string(data[60:68]) == "BOOKMOBI"
}

// ImportKindle parses unencrypted Kindle MOBI / AZW3 / KF8 files in pure Go,
// supporting None (1), PalmDOC LZ77 (2), and HUFF/CDIC (17480) compression.
func ImportKindle(fileName string, data []byte) (store.ArticleRecord, error) {
	if len(data) == 0 || len(data) > maxEbookImportBytes {
		if len(data) > maxEbookImportBytes {
			return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_FILE_TOO_LARGE"}
		}
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE"}
	}
	if len(data) < 86 || string(data[60:68]) != "BOOKMOBI" {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE", Message: "missing BOOKMOBI magic"}
	}
	recordCount := int(binary.BigEndian.Uint16(data[76:78]))
	if recordCount <= 0 || 78+recordCount*8 > len(data) {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE", Message: "invalid PDB record table"}
	}
	offsets := make([]int, recordCount)
	for i := 0; i < recordCount; i++ {
		offsets[i] = int(binary.BigEndian.Uint32(data[78+i*8 : 78+i*8+4]))
	}
	getRecord := func(idx int) ([]byte, error) {
		if idx < 0 || idx >= recordCount {
			return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE"}
		}
		start := offsets[idx]
		end := len(data)
		if idx+1 < recordCount {
			end = offsets[idx+1]
		}
		if start < 0 || end < start || end > len(data) {
			return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE"}
		}
		return data[start:end], nil
	}

	rec0, err := getRecord(0)
	if err != nil || len(rec0) < 32 {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE"}
	}
	compression := binary.BigEndian.Uint16(rec0[0:2])
	textRecordCount := int(binary.BigEndian.Uint16(rec0[8:10]))
	encryptionType := binary.BigEndian.Uint16(rec0[12:14])
	if encryptionType != 0 {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_DRM_PROTECTED"}
	}

	if len(rec0) < 20 || string(rec0[16:20]) != "MOBI" {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE", Message: "missing MOBI header"}
	}
	mobiLen := int(binary.BigEndian.Uint32(rec0[20:24]))
	encodingCode := uint32(65001)
	if len(rec0) >= 32 {
		encodingCode = binary.BigEndian.Uint32(rec0[28:32])
	}
	var titleOffset, titleLen, resourceStart, huffIdx, numHuff, trailingFlags uint32
	if len(rec0) >= 92 {
		titleOffset = binary.BigEndian.Uint32(rec0[84:88])
		titleLen = binary.BigEndian.Uint32(rec0[88:92])
	}
	if len(rec0) >= 120 {
		resourceStart = binary.BigEndian.Uint32(rec0[108:112])
		huffIdx = binary.BigEndian.Uint32(rec0[112:116])
		numHuff = binary.BigEndian.Uint32(rec0[116:120])
	}
	if len(rec0) >= 244 {
		trailingFlags = binary.BigEndian.Uint32(rec0[240:244])
	}

	decodeStr := func(b []byte) string {
		if encodingCode == 1252 {
			if out, err := charmap.Windows1252.NewDecoder().Bytes(b); err == nil {
				return strings.TrimSpace(string(out))
			}
		}
		return strings.TrimSpace(string(b))
	}

	var title string
	if titleLen > 0 && int(titleOffset+titleLen) <= len(rec0) {
		if t := decodeStr(rec0[titleOffset : titleOffset+titleLen]); t != "" {
			title = t
		}
	}

	var creators []string
	var publisher, description, lang string
	coverOffset := int(-1)

	// Parse EXTH metadata block at 16 + mobiLen.
	exthPos := 16 + mobiLen
	if exthPos+12 <= len(rec0) && string(rec0[exthPos:exthPos+4]) == "EXTH" {
		exthCount := int(binary.BigEndian.Uint32(rec0[exthPos+8 : exthPos+12]))
		p := exthPos + 12
		for i := 0; i < exthCount && p+8 <= len(rec0); i++ {
			id := binary.BigEndian.Uint32(rec0[p : p+4])
			l := int(binary.BigEndian.Uint32(rec0[p+4 : p+8]))
			if l < 8 || p+l > len(rec0) {
				break
			}
			val := rec0[p+8 : p+l]
			switch id {
			case 503:
				if t := decodeStr(val); t != "" {
					title = t
				}
			case 100:
				if c := decodeStr(val); c != "" {
					creators = append(creators, c)
				}
			case 101:
				publisher = decodeStr(val)
			case 103:
				description = decodeStr(val)
			case 524:
				lang = decodeStr(val)
			case 201:
				if len(val) == 4 {
					coverOffset = int(binary.BigEndian.Uint32(val))
				}
			}
			p += l
		}
	}

	var huff *huffDecoder
	if compression == 17480 {
		huff, err = initHuffDecoder(getRecord, int(huffIdx), int(numHuff))
		if err != nil {
			return store.ArticleRecord{}, err
		}
	}

	var rawText bytes.Buffer
	for i := 1; i <= textRecordCount && i < recordCount; i++ {
		rec, err := getRecord(i)
		if err != nil {
			return store.ArticleRecord{}, err
		}
		trimmed := removeKindleTrailingEntries(rec, trailingFlags)
		var chunk []byte
		switch compression {
		case 1:
			chunk = trimmed
		case 2:
			chunk, err = decompressPalmDOC(trimmed)
		case 17480:
			chunk, err = huff.decode(trimmed, maxKindleTextBytes-rawText.Len())
		default:
			return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_UNSUPPORTED_COMPRESSION"}
		}
		if err != nil {
			return store.ArticleRecord{}, err
		}
		if rawText.Len()+len(chunk) > maxKindleTextBytes {
			return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_ENTRY_TOO_LARGE"}
		}
		rawText.Write(chunk)
	}

	htmlText := strings.ReplaceAll(decodeStr(rawText.Bytes()), "\x00", "")
	if len([]rune(htmlText)) > maxEbookTotalChars {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_ENTRY_TOO_LARGE"}
	}

	// Cover image from resourceStart + coverOffset.
	coverDataURL := ""
	if coverOffset >= 0 && resourceStart > 0 && resourceStart < 0xffffffff {
		if imgRec, err := getRecord(int(resourceStart) + coverOffset); err == nil && len(imgRec) > 0 && len(imgRec) <= maxEbookCoverBytes {
			if mime := sniffImageMime(imgRec); mime != "" {
				coverDataURL = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(imgRec)
			}
		}
	}

	originalTitle := title
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	}
	chapters := splitKindleChapters(htmlText, title)
	if len(chapters) == 0 {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_NO_READABLE_CHAPTERS"}
	}

	format := "mobi"
	if strings.HasSuffix(strings.ToLower(fileName), ".azw3") {
		format = "azw3"
	}
	now := store.NowISO()
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	id := "ebook_" + hash
	author := strings.Join(creators, " & ")

	idx := BuildEpubBookIndex(id, chapters)
	metaJSON, _ := json.Marshal(map[string]any{
		"format":              format,
		"fileName":            fileName,
		"fileSize":            len(data),
		"originalTitle":       originalTitle,
		"displayTitle":        store.CleanEbookTitle(originalTitle, fileName, author),
		"titleCleanupVersion": 1,
		"language":            lang,
		"publisher":           publisher,
		"description":         description,
	})
	chapsJSON, _ := json.Marshal(chapters)
	idxJSON, _ := json.Marshal(idx)

	return store.ArticleRecord{
		ID:           id,
		URL:          "ebook:" + id,
		CanonicalURL: "ebook:" + id,
		SourceType:   "ebook",
		Title:        title,
		Byline:       author,
		Excerpt:      description,
		LeadImageURL: coverDataURL,
		ContentHash:  hash,
		Ebook: &store.EbookFull{
			Metadata: metaJSON,
			Chapters: chapsJSON,
			Index:    idxJSON,
		},
		Annotations: []store.AnnotationRecord{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

func removeKindleTrailingEntries(rec []byte, flags uint32) []byte {
	out := rec
	multibyte := flags&1 != 0
	extra := bits.OnesCount32(flags >> 1)
	for i := 0; i < extra && len(out) > 0; i++ {
		n := decodeBackwardVarint(out)
		if n <= 0 || n >= len(out) {
			break
		}
		out = out[:len(out)-n]
	}
	if multibyte && len(out) > 0 {
		n := int(out[len(out)-1]&0x03) + 1
		if n < len(out) {
			out = out[:len(out)-n]
		}
	}
	return out
}

func decodeBackwardVarint(b []byte) int {
	val := 0
	start := len(b) - 4
	if start < 0 {
		start = 0
	}
	for i := start; i < len(b); i++ {
		c := b[i]
		if c&0x80 != 0 {
			val = 0
		}
		val = (val << 7) | int(c&0x7f)
	}
	return val
}

func decompressPalmDOC(in []byte) ([]byte, error) {
	out := make([]byte, 0, len(in)*2)
	for i := 0; i < len(in); {
		b := in[i]
		i++
		switch {
		case b == 0x00 || (b >= 0x09 && b <= 0x7f):
			out = append(out, b)
		case b >= 0x01 && b <= 0x08:
			n := int(b)
			if i+n > len(in) {
				n = len(in) - i
			}
			out = append(out, in[i:i+n]...)
			i += n
		case b >= 0x80 && b <= 0xbf:
			if i >= len(in) {
				break
			}
			w := (uint16(b) << 8) | uint16(in[i])
			i++
			dist := int((w & 0x3fff) >> 3)
			length := int(w&0x07) + 3
			if dist == 0 || dist > len(out) {
				continue
			}
			for j := 0; j < length; j++ {
				out = append(out, out[len(out)-dist])
			}
		default:
			out = append(out, 0x20, b^0x80)
		}
	}
	return out, nil
}

type huffEntry struct {
	found   bool
	codeLen int
	val     uint32
}

type huffDictItem struct {
	raw   []byte
	done  bool
	state uint8 // 0=unseen, 1=visiting, 2=expanded
	out   []byte
}

type huffDecoder struct {
	table1 [256]huffEntry
	table2 [33][2]uint32
	dict   []huffDictItem
	steps  int
}

func initHuffDecoder(getRecord func(int) ([]byte, error), huffIdx, numHuff int) (*huffDecoder, error) {
	if numHuff < 2 {
		return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_HUFF"}
	}
	huffRec, err := getRecord(huffIdx)
	if err != nil || len(huffRec) < 24 || string(huffRec[0:4]) != "HUFF" {
		return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_HUFF"}
	}
	off1 := int(binary.BigEndian.Uint32(huffRec[8:12]))
	off2 := int(binary.BigEndian.Uint32(huffRec[12:16]))
	if off1+256*4 > len(huffRec) || off2+64*4 > len(huffRec) {
		return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_HUFF"}
	}
	dec := &huffDecoder{}
	for i := 0; i < 256; i++ {
		v := binary.BigEndian.Uint32(huffRec[off1+i*4 : off1+i*4+4])
		dec.table1[i] = huffEntry{
			found:   v&0x80 != 0,
			codeLen: int(v & 0x1f),
			val:     v >> 8,
		}
	}
	for i := 1; i <= 32; i++ {
		p := off2 + (i-1)*8
		dec.table2[i][0] = binary.BigEndian.Uint32(huffRec[p : p+4])
		dec.table2[i][1] = binary.BigEndian.Uint32(huffRec[p+4 : p+8])
	}

	for c := 1; c < numHuff; c++ {
		cdic, err := getRecord(huffIdx + c)
		if err != nil || len(cdic) < 16 || string(cdic[0:4]) != "CDIC" {
			return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_CDIC"}
		}
		hdrLen := int(binary.BigEndian.Uint32(cdic[4:8]))
		numEntries := int(binary.BigEndian.Uint32(cdic[8:12]))
		codeLen := int(binary.BigEndian.Uint32(cdic[12:16]))
		if codeLen > maxKindleDictCodeLength || hdrLen > len(cdic) {
			return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_CDIC"}
		}
		slice := cdic[hdrLen:]
		n := 1 << codeLen
		if rem := numEntries - len(dec.dict); rem < n {
			n = rem
		}
		if rem := maxKindleDictEntries - len(dec.dict); rem < n {
			n = rem
		}
		for i := 0; i < n; i++ {
			if i*2+2 > len(slice) {
				break
			}
			off := int(binary.BigEndian.Uint16(slice[i*2 : i*2+2]))
			if off+2 > len(slice) {
				return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_CDIC"}
			}
			val := binary.BigEndian.Uint16(slice[off : off+2])
			entryLen := int(val & 0x7fff)
			done := val&0x8000 != 0
			if off+2+entryLen > len(slice) {
				return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_CDIC"}
			}
			itemBytes := append([]byte(nil), slice[off+2:off+2+entryLen]...)
			dec.dict = append(dec.dict, huffDictItem{raw: itemBytes, done: done})
		}
	}
	return dec, nil
}

func (d *huffDecoder) decode(data []byte, budget int) ([]byte, error) {
	return d.decodeDepth(data, 0, budget)
}

func (d *huffDecoder) decodeDepth(data []byte, depth, budget int) ([]byte, error) {
	if depth > maxKindleDictDepth {
		return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE", Message: "huff recursion depth exceeded"}
	}
	var out bytes.Buffer
	bitsLeft := len(data) * 8
	bitPos := 0

	for bitsLeft > 0 {
		d.steps++
		if d.steps > maxKindleDecodeSteps {
			return nil, &SourceImportError{Code: "EBOOK_IMPORT_ENTRY_TOO_LARGE"}
		}
		w := read32BitsBE(data, bitPos)
		entry := d.table1[w>>24]
		codeLen := entry.codeLen
		val := entry.val
		if !entry.found {
			for codeLen < 32 && (w>>(32-uint(codeLen))) < d.table2[codeLen][0] {
				codeLen++
			}
			val = d.table2[codeLen][1]
		}
		if codeLen <= 0 || codeLen > bitsLeft {
			break
		}
		bitPos += codeLen
		bitsLeft -= codeLen

		idx := int(val) - int(w>>(32-uint(codeLen)))
		if idx < 0 || idx >= len(d.dict) {
			return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE"}
		}
		item := &d.dict[idx]
		var expanded []byte
		if item.done {
			expanded = item.raw
		} else if item.state == 2 {
			expanded = item.out
		} else if item.state == 1 {
			return nil, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE", Message: "huff dictionary cycle"}
		} else {
			item.state = 1
			res, err := d.decodeDepth(item.raw, depth+1, budget-out.Len())
			if err != nil {
				return nil, err
			}
			item.out = res
			item.state = 2
			expanded = res
		}
		if out.Len()+len(expanded) > budget {
			return nil, &SourceImportError{Code: "EBOOK_IMPORT_ENTRY_TOO_LARGE"}
		}
		out.Write(expanded)
	}
	return out.Bytes(), nil
}

func read32BitsBE(data []byte, bitPos int) uint32 {
	bytePos := bitPos / 8
	bitOff := uint(bitPos % 8)
	var v uint64
	for i := 0; i < 5; i++ {
		v <<= 8
		if bytePos+i < len(data) {
			v |= uint64(data[bytePos+i])
		}
	}
	return uint32((v << bitOff) >> 8)
}

var mbpPageBreakRe = regexp.MustCompile(`(?i)<mbp:pagebreak\b[^>]*\/?>`)

func splitKindleChapters(rawHTML, fallbackTitle string) []EbookChapter {
	sections := mbpPageBreakRe.Split(rawHTML, -1)
	var chapters []EbookChapter
	totalChars := 0
	for i, sec := range sections {
		cleaned, tLen := sanitizeEbookHTML(sec)
		if tLen == 0 {
			continue
		}
		if tLen > maxEbookChapterChars || totalChars+tLen > maxEbookTotalChars {
			continue
		}
		totalChars += tLen
		title := extractFirstHeading(cleaned)
		if title == "" {
			if len(sections) == 1 && fallbackTitle != "" {
				title = fallbackTitle
			} else {
				title = fmt.Sprintf("第 %d 章", len(chapters)+1)
			}
		}
		chapters = append(chapters, EbookChapter{
			ID:         fmt.Sprintf("chapter-%d", len(chapters)+1),
			Title:      title,
			Href:       fmt.Sprintf("kindle:section:%d", i),
			HTML:       cleaned,
			TextLength: tLen,
		})
	}
	return chapters
}

func extractFirstHeading(rawHTML string) string {
	doc, err := xhtml.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return ""
	}
	var found string
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if found != "" {
			return
		}
		if n.Type == xhtml.ElementNode {
			switch n.Data {
			case "h1", "h2", "h3", "title":
				txt := strings.Join(strings.Fields(extractPlainText(n)), " ")
				if txt != "" {
					found = txt
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return found
}

func sniffImageMime(b []byte) string {
	switch {
	case len(b) >= 2 && b[0] == 0xff && b[1] == 0xd8:
		return "image/jpeg"
	case len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}):
		return "image/png"
	case len(b) >= 4 && string(b[:4]) == "GIF8":
		return "image/gif"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	default:
		return ""
	}
}
