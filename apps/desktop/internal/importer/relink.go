package importer

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func ReadMatchingSource(article *store.ArticleRecord, path string) ([]byte, string, error) {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	pdf := article.SourceType == "pdf"
	limit, prefix := maxEbookImportBytes, "EBOOK_IMPORT_"
	if pdf {
		limit, prefix = maxPDFImportBytes, "PDF_IMPORT_"
	}
	invalid := &SourceImportError{Code: prefix + "INVALID_FILE"}
	if pdf && ext != "pdf" || !pdf && ext != "epub" && ext != "azw3" && ext != "mobi" {
		return nil, "", invalid
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, "", invalid
	}
	if info.Size() > int64(limit) {
		return nil, "", &SourceImportError{Code: prefix + "FILE_TOO_LARGE"}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(data)
	matches := hex.EncodeToString(sum[:]) == article.ContentHash
	if pdf {
		if !matches || !bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")) {
			return nil, "", invalid
		}
		return data, ext, nil
	}
	var meta struct{ Format, FileName string }
	if article.Ebook != nil {
		if json.Unmarshal(article.Ebook.Metadata, &meta) != nil || meta.Format != ext {
			return nil, "", invalid
		}
	}
	if ext == "epub" && (len(data) < 4 || !bytes.HasPrefix(data, []byte("PK"))) {
		return nil, "", invalid
	}
	if !matches {
		if strings.HasPrefix(article.ID, "ebook_") || article.Ebook == nil {
			return nil, "", invalid
		}
		name := meta.FileName
		if name == "" {
			name = filepath.Base(path)
		}
		book, format, err := ImportEbook(name, data)
		if err != nil || format != ext || !matchesLegacyEbook(article, book, format) {
			return nil, "", invalid
		}
	}
	return data, ext, nil
}

func matchesLegacyEbook(article *store.ArticleRecord, imported store.ArticleRecord, format string) bool {
	var saved, chapters []EbookChapter
	if json.Unmarshal(article.Ebook.Chapters, &saved) != nil || json.Unmarshal(imported.Ebook.Chapters, &chapters) != nil || len(saved) == 0 || !slices.Equal(saved, chapters) {
		return false
	}
	// Electron derived old IDs from only the first 12,000 UTF-16 units, hence the full chapter check above.
	prefix := "ebook:"
	if format != "epub" {
		prefix += format + ":"
	}
	var paragraphs []string
	for _, ch := range chapters {
		blocks := extractLeafParagraphs(ch.HTML)
		if len(blocks) == 0 {
			blocks = []string{strings.TrimSpace(stripTagsSimple(ch.HTML))}
		}
		paragraphs = append(paragraphs, blocks...)
	}
	text := utf16.Encode([]rune(strings.Join(paragraphs, "\n\n")))
	id := HashText(prefix + imported.Title + ":" + imported.Byline + ":" + hashUnits(text[:min(len(text), 12000)]))
	return id == article.ID
}

// HashText matches the JavaScript hash used for Electron book IDs and translation segments.
func HashText(text string) string {
	return hashUnits(utf16.Encode([]rune(text)))
}

func hashUnits(units []uint16) string {
	hash := uint32(5381)
	for _, unit := range units {
		hash = hash*33 ^ uint32(unit)
	}
	return strconv.FormatUint(uint64(hash), 36)
}
