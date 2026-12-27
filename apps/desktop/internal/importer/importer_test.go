package importer

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func TestTextImportGB18030AndMarkdownFrontMatter(t *testing.T) {
	gbBytes, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte("中文旧编码测试内容"))
	if err != nil {
		t.Fatalf("encode gb18030: %v", err)
	}
	prep := PrepareTextItem("legacy.txt", gbBytes)
	if !prep.OK || prep.Format != "plain" || prep.Body != "中文旧编码测试内容" {
		t.Fatalf("expected GB18030 decoded text, got %+v", prep)
	}

	md := "---\ntitle: 深度阅读笔记\nauthor: 鲁迅\n---\n\n# 标题\n\n这是**加粗**与`代码`。\n\n- 列表一\n- 列表二"
	mdPrep := PrepareTextItem("note.md", []byte(md))
	if !mdPrep.OK || mdPrep.Format != "markdown" || mdPrep.SuggestedTitle != "深度阅读笔记" || mdPrep.SuggestedAuthor != "鲁迅" {
		t.Fatalf("unexpected markdown prepare: %+v", mdPrep)
	}
	art := BuildTextArticle(mdPrep.SuggestedTitle, mdPrep.SuggestedAuthor, mdPrep.Format, mdPrep.Body, mdPrep.FrontMatter)
	if !strings.Contains(art.ContentHTML, `<dl class="text-frontmatter">`) ||
		!strings.Contains(art.ContentHTML, "<strong>加粗</strong>") ||
		!strings.Contains(art.ContentHTML, "<ul><li>列表一</li><li>列表二</li></ul>") {
		t.Fatalf("unexpected markdown HTML: %s", art.ContentHTML)
	}
}

func TestKindlePalmDOCImportAndDRMDetection(t *testing.T) {
	buildSyntheticMOBI := func(encryption uint16, body string) []byte {
		// Record 0: 16B PalmDOC + 248B MOBI header + EXTH with title (503) & creator (100)
		exth := bytes.NewBuffer(nil)
		exth.WriteString("EXTH")
		titleBytes := []byte("合成 Kindle 书籍")
		authorBytes := []byte("测试作者")
		exthLen := 12 + (8 + len(titleBytes)) + (8 + len(authorBytes))
		_ = binary.Write(exth, binary.BigEndian, uint32(exthLen))
		_ = binary.Write(exth, binary.BigEndian, uint32(2))
		_ = binary.Write(exth, binary.BigEndian, uint32(503))
		_ = binary.Write(exth, binary.BigEndian, uint32(8+len(titleBytes)))
		exth.Write(titleBytes)
		_ = binary.Write(exth, binary.BigEndian, uint32(100))
		_ = binary.Write(exth, binary.BigEndian, uint32(8+len(authorBytes)))
		exth.Write(authorBytes)

		rec0 := make([]byte, 16+232)
		binary.BigEndian.PutUint16(rec0[0:2], 1) // no compression
		binary.BigEndian.PutUint32(rec0[4:8], uint32(len(body)))
		binary.BigEndian.PutUint16(rec0[8:10], 1) // 1 text record
		binary.BigEndian.PutUint16(rec0[12:14], encryption)
		copy(rec0[16:20], "MOBI")
		binary.BigEndian.PutUint32(rec0[20:24], 232)
		binary.BigEndian.PutUint32(rec0[28:32], 65001)
		rec0 = append(rec0, exth.Bytes()...)

		rec1 := []byte(body)
		hdr := make([]byte, 78+2*8)
		copy(hdr[60:68], "BOOKMOBI")
		binary.BigEndian.PutUint16(hdr[76:78], 2)
		off0 := uint32(len(hdr))
		off1 := off0 + uint32(len(rec0))
		binary.BigEndian.PutUint32(hdr[78:82], off0)
		binary.BigEndian.PutUint32(hdr[86:90], off1)
		out := append(hdr, rec0...)
		return append(out, rec1...)
	}

	drmBytes := buildSyntheticMOBI(2, "<h1>DRM</h1>")
	if _, _, err := ImportEbook("locked.azw3", drmBytes); err == nil || !strings.Contains(err.Error(), "EBOOK_IMPORT_DRM_PROTECTED") {
		t.Fatalf("expected DRM error, got %v", err)
	}

	okBytes := buildSyntheticMOBI(0, "<h1>第一章</h1><p>你好世界</p><mbp:pagebreak/><h1>第二章</h1><p>再见世界</p>")
	rec, ext, err := ImportEbook("sample.azw3", okBytes)
	if err != nil {
		t.Fatalf("ImportEbook kindle failed: %v", err)
	}
	if ext != "azw3" || rec.Title != "合成 Kindle 书籍" || rec.Byline != "测试作者" {
		t.Fatalf("unexpected kindle metadata: ext=%s title=%q byline=%q", ext, rec.Title, rec.Byline)
	}
	var chaps []EbookChapter
	if err := json.Unmarshal(rec.Ebook.Chapters, &chaps); err != nil || len(chaps) != 2 {
		t.Fatalf("expected 2 kindle chapters, got %d (%v)", len(chaps), err)
	}
	var idx EpubBookIndex
	if err := json.Unmarshal(rec.Ebook.Index, &idx); err != nil || len(idx.Chapters) != 2 || idx.TextLength == 0 {
		t.Fatalf("expected valid ebook_index, got %+v (%v)", idx, err)
	}

	t.Run("relink a book saved before full-file hashes", func(t *testing.T) {
		rec.ID, rec.ContentHash = "1iaah52", "legacy"
		path := filepath.Join(t.TempDir(), "sample.azw3")
		if err := os.WriteFile(path, okBytes, 0600); err != nil {
			t.Fatal(err)
		}
		data, _, err := ReadMatchingSource(&rec, path)
		if err != nil || !bytes.Equal(data, okBytes) {
			t.Fatalf("original source rejected: %v", err)
		}
		chaps[1].HTML = "<p>另一版的第二章</p>"
		rec.Ebook.Chapters, _ = json.Marshal(chaps)
		if _, _, err := ReadMatchingSource(&rec, path); err == nil {
			t.Fatal("accepted a different edition with the same legacy ID")
		}
	})
}

func TestPDFThumbnail(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("CoreGraphics PDF thumbnail test runs on darwin")
	}
	const samplePath = "../testdata/river.pdf"
	raw, err := os.ReadFile(samplePath)
	if err != nil {
		t.Fatalf("read sample pdf: %v", err)
	}
	_, thumb, err := ImportPDF(filepath.Base(samplePath), raw)
	if err != nil {
		t.Fatalf("ImportPDF failed: %v", err)
	}
	if len(thumb) < 1000 || thumb[0] != 0xff || thumb[1] != 0xd8 {
		t.Fatalf("expected valid JPEG thumbnail from CoreGraphics, got %d bytes", len(thumb))
	}
}

func TestWebShellRejectionAndStubReplacement(t *testing.T) {
	shellHTML := `<!doctype html><html><head><title>X</title><script>boot()</script></head><body><div id="loading-x-anim-svgs"><svg aria-hidden="true" viewBox="0 0 24 24"><path d="M0 0h24v24H0z"/></svg></div><noscript><h1>JavaScript is not available.</h1></noscript></body></html>`
	if !IsSpaShellHTML(shellHTML) {
		t.Fatal("expected X loading shell to be detected as SPA shell")
	}
	if _, err := ExtractHTMLArticle("https://x.com/mitchellh/status/2052397933522506079", shellHTML); err == nil {
		t.Fatal("expected unhydrated spinner shell to fail instead of saving empty SVGs")
	}

	brokenStub := &store.ArticleRecord{
		Title:       "X",
		ContentHash: "abc",
		ContentHTML: `<div id="loading-x-anim-svgs"><svg aria-hidden="true" viewBox="0 0 24 24"><path d="M0 0"/></svg></div>`,
	}
	if CanReuseWebArticle(brokenStub) {
		t.Fatal("expected broken spinner-only stub to be replaceable on re-import")
	}

	spaWithNoscript := `<html><head><script src="app.js"></script></head><body><div id="react-root"><!-- mount --><noscript>Enable JS</noscript></div></body></html>`
	if !IsSpaShellHTML(spaWithNoscript) {
		t.Fatal("expected SPA mount with comments and noscript to be detected")
	}
}
