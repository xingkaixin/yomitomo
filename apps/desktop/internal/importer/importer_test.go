package importer

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

type hostRewriteRoundTripper struct {
	base    *http.Transport
	targets map[string]string
}

func (rt *hostRewriteRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	if target, ok := rt.targets[strings.ToLower(req.URL.Hostname())]; ok {
		clone.URL.Scheme = "http"
		clone.URL.Host = target
	} else if target, ok := rt.targets["*"]; ok {
		clone.URL.Scheme = "http"
		clone.URL.Host = target
	}
	return rt.base.RoundTrip(clone)
}

func testPNGBytes() []byte {
	return []byte{
		0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n',
		0x00, 0x00, 0x00, 0x0d, 'I', 'H', 'D', 'R',
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53, 0xde,
	}
}

func TestInlineArticleAssetsDedupAndConcurrency(t *testing.T) {
	var (
		mu         sync.Mutex
		hitsByPath = map[string]int{}
		active     atomic.Int32
		maxActive  atomic.Int32
	)
	png := testPNGBytes()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := active.Add(1)
		for {
			prev := maxActive.Load()
			if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
				break
			}
		}
		defer active.Add(-1)
		time.Sleep(40 * time.Millisecond)
		mu.Lock()
		hitsByPath[r.URL.Path]++
		mu.Unlock()
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(png)
	}))
	defer srv.Close()

	tr := &hostRewriteRoundTripper{
		base:    newImageTransport(2 * time.Second),
		targets: map[string]string{"cdn.example.test": srv.Listener.Addr().String()},
	}

	var htmlBuf bytes.Buffer
	// 10 body img tags referencing only 6 unique URLs; img-0 also matches LeadImageURL.
	for i := 0; i < 10; i++ {
		fmt.Fprintf(&htmlBuf, `<p><img src="https://cdn.example.test/img-%d.png" srcset="ignored"></p>`, i%6)
	}
	rec := store.ArticleRecord{
		URL:          "https://cdn.example.test/article",
		SiteIconURL:  "https://cdn.example.test/favicon.png",
		LeadImageURL: "https://cdn.example.test/img-0.png",
		ContentHTML:  htmlBuf.String(),
	}

	t0 := time.Now()
	InlineArticleAssetsWithOptions(t.Context(), &rec, true, InlineAssetsOptions{
		Transport:   tr,
		TotalBudget: 5 * time.Second,
		Concurrency: 6,
	})
	elapsed := time.Since(t0)

	if !strings.HasPrefix(rec.SiteIconURL, "data:image/png;base64,") {
		t.Fatalf("favicon was not inlined: %q", rec.SiteIconURL)
	}
	if !strings.HasPrefix(rec.LeadImageURL, "data:image/png;base64,") {
		t.Fatalf("lead image was not inlined: %q", rec.LeadImageURL)
	}
	if strings.Contains(rec.ContentHTML, "https://cdn.example.test/") {
		t.Fatalf("body still contains un-inlined image URLs: %s", rec.ContentHTML)
	}
	if got := strings.Count(rec.ContentHTML, "data:image/png;base64,"); got != 10 {
		t.Fatalf("expected all 10 img tags to be inlined, got %d", got)
	}
	// 6 unique body images (one shared with lead) + 1 favicon = 7 requests total.
	if len(hitsByPath) != 7 {
		t.Fatalf("expected 7 unique paths fetched, got %+v", hitsByPath)
	}
	for p, count := range hitsByPath {
		if count != 1 {
			t.Fatalf("duplicate fetch for %s: count=%d", p, count)
		}
	}
	if maxActive.Load() < 3 {
		t.Fatalf("expected concurrent fetching across favicon/lead/body, maxActive=%d (elapsed=%v)", maxActive.Load(), elapsed)
	}
}

func TestInlineArticleAssetsCircuitBreakerAndBudget(t *testing.T) {
	t.Run("trips per-host circuit breaker after 2 timeouts without hurting healthy hosts", func(t *testing.T) {
		var deadHits atomic.Int32
		done := make(chan struct{})
		deadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			deadHits.Add(1)
			select {
			case <-r.Context().Done():
			case <-done:
			}
		}))
		defer deadSrv.Close()
		defer close(done)

		png := testPNGBytes()
		goodSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/missing-") {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(png)
		}))
		defer goodSrv.Close()

		tr := &hostRewriteRoundTripper{
			base: newImageTransport(80 * time.Millisecond),
			targets: map[string]string{
				"dead.example.test": deadSrv.Listener.Addr().String(),
				"good.example.test": goodSrv.Listener.Addr().String(),
			},
		}

		var htmlBuf bytes.Buffer
		for i := 0; i < 12; i++ {
			fmt.Fprintf(&htmlBuf, `<img src="https://dead.example.test/d-%d.png">`, i)
		}
		for i := 0; i < 3; i++ {
			fmt.Fprintf(&htmlBuf, `<img src="https://good.example.test/missing-%d.png">`, i)
		}
		for i := 0; i < 3; i++ {
			fmt.Fprintf(&htmlBuf, `<img src="https://good.example.test/ok-%d.png">`, i)
		}
		rec := store.ArticleRecord{
			URL:         "https://good.example.test/article",
			ContentHTML: htmlBuf.String(),
		}

		t0 := time.Now()
		InlineArticleAssetsWithOptions(t.Context(), &rec, true, InlineAssetsOptions{
			Transport:            tr,
			TotalBudget:          5 * time.Second,
			Concurrency:          6,
			HostFailureThreshold: 2,
			ImageTimeout:         500 * time.Millisecond,
		})
		elapsed := time.Since(t0)

		if got := deadHits.Load(); got > 6 {
			t.Fatalf("circuit breaker failed to skip remaining URLs on dead host: deadHits=%d (want <= 6 for 12 URLs)", got)
		}
		if elapsed > 600*time.Millisecond {
			t.Fatalf("dead host took too long despite circuit breaker: %v", elapsed)
		}
		if got := strings.Count(rec.ContentHTML, "data:image/png;base64,"); got != 3 {
			t.Fatalf("healthy host images affected by 404s or dead host: got %d inlined, want 3", got)
		}
	})

	t.Run("enforces overall asset-inlining deadline budget", func(t *testing.T) {
		done := make(chan struct{})
		slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(600 * time.Millisecond):
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write(testPNGBytes())
			case <-r.Context().Done():
			case <-done:
			}
		}))
		defer slowSrv.Close()
		defer close(done)

		tr := &hostRewriteRoundTripper{
			base:    newImageTransport(2 * time.Second),
			targets: map[string]string{"*": slowSrv.Listener.Addr().String()},
		}
		var htmlBuf bytes.Buffer
		for i := 0; i < 12; i++ {
			fmt.Fprintf(&htmlBuf, `<img src="https://slow-%d.example.test/img.png">`, i)
		}
		rec := store.ArticleRecord{
			URL:         "https://slow-0.example.test/post",
			ContentHTML: htmlBuf.String(),
		}

		t0 := time.Now()
		InlineArticleAssetsWithOptions(context.Background(), &rec, true, InlineAssetsOptions{
			Transport:   tr,
			TotalBudget: 150 * time.Millisecond,
			Concurrency: 6,
		})
		if elapsed := time.Since(t0); elapsed > 450*time.Millisecond {
			t.Fatalf("InlineArticleAssets exceeded total budget: %v", elapsed)
		}
	})
}
