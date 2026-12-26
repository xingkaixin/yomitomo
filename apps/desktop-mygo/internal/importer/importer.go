package importer

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"

	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/store"
)

const (
	maxArticleHTMLBytes   = 5_000_000
	maxPDFImportBytes     = 120 * 1024 * 1024
	maxInlineImageBytes   = 2_000_000
	maxInlineImages       = 40
	maxInlineTotalChars   = 10_000_000
	maxFaviconBytes       = 512 * 1024
	wechatMobileUserAgent = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 MicroMessenger/8.0.49"
)

type EbookChapter struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Href       string `json:"href,omitempty"`
	HTML       string `json:"html"`
	TextLength int    `json:"textLength"`
}

type EpubBookIndex struct {
	Version    int                `json:"version"`
	ArticleID  string             `json:"articleId"`
	TextLength int                `json:"textLength"`
	Chapters   []EpubChapterIndex `json:"chapters"`
	Segments   []EpubSegmentIndex `json:"segments"`
	Paragraphs []EpubParaIndex    `json:"paragraphs"`
}

type EpubChapterIndex struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	ChapterIndex int    `json:"chapterIndex"`
	TextStart    int    `json:"textStart"`
	TextEnd      int    `json:"textEnd"`
	TextLength   int    `json:"textLength"`
}

type EpubSegmentIndex struct {
	ID           string `json:"id"`
	ChapterID    string `json:"chapterId"`
	ChapterIndex int    `json:"chapterIndex"`
	SegmentIndex int    `json:"segmentIndex"`
	TextStart    int    `json:"textStart"`
	TextEnd      int    `json:"textEnd"`
	TextLength   int    `json:"textLength"`
	PreviewStart string `json:"previewStart"`
	PreviewEnd   string `json:"previewEnd"`
}

type EpubParaIndex struct {
	ID         string `json:"id"`
	ChapterID  string `json:"chapterId"`
	SegmentID  string `json:"segmentId"`
	TextStart  int    `json:"textStart"`
	TextEnd    int    `json:"textEnd"`
	TextLength int    `json:"textLength"`
}

// ── Web URL Fetching, Guarding, Challenge/SPA Detection & Extraction ────────

func IsBlockedImportURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return true
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return true
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return isPrivateOrReservedIP(ip)
	}
	return false
}

func isPrivateOrReservedIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		if v4[0] == 0 || v4[0] >= 224 {
			return true
		}
	}
	return false
}

var challengeHtmlMarkers = []string{
	"mmbizwap:secitptpage/verify.html",
	"当前环境异常，完成验证后即可继续访问",
	`id="js_verify"`,
	"SafeLineChallenge",
	"cf-browser-verification",
}

var challengeTextMarkers = []string{
	"Enable JavaScript and cookies",
	"cf-browser-verification",
	"Checking your browser",
	"网页被保护",
	"安全检测能力由",
	"访问已被拦截",
	"雷池",
	"当前环境异常，完成验证后即可继续访问",
}

func IsChallengeHTML(rawHTML string) bool {
	for _, m := range challengeHtmlMarkers {
		if strings.Contains(rawHTML, m) {
			return true
		}
	}
	return false
}

func IsChallengePage(title, text, rawHTML string) bool {
	if IsChallengeHTML(rawHTML) {
		return true
	}
	if strings.Contains(title, "Just a moment") || strings.Contains(title, "Protected By") {
		return true
	}
	for _, m := range challengeTextMarkers {
		if strings.Contains(text, m) {
			return true
		}
	}
	return false
}

var spaMountRe = regexp.MustCompile(`(?i)<(?:div|main|section|span)\b[^>]*\bid\s*=\s*["'](?:root|app|__next|__nuxt|react-root|app-root)["'][^>]*>\s*</(?:div|main|section|span)>`)

func IsSpaShellHTML(rawHTML string) bool {
	return strings.Contains(strings.ToLower(rawHTML), "<script") && spaMountRe.MatchString(rawHTML)
}

type FetchURLOutcome struct {
	FinalURL     string
	RawHTML      string
	NeedsWebView bool
	StatusCode   int
}

func FetchURLDirect(ctx context.Context, rawURL string) (FetchURLOutcome, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return FetchURLOutcome{}, &SourceImportError{Code: "ARTICLE_IMPORT_INVALID_URL"}
	}
	if IsBlockedImportURL(u.String()) {
		return FetchURLOutcome{}, &SourceImportError{Code: "ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL"}
	}

	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			if IsBlockedImportURL(req.URL.String()) {
				return fmt.Errorf("blocked redirect target")
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		return FetchURLOutcome{}, &SourceImportError{Code: "ARTICLE_IMPORT_REQUEST_FAILED", Message: err.Error()}
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	if strings.EqualFold(u.Hostname(), "mp.weixin.qq.com") {
		req.Header.Set("User-Agent", wechatMobileUserAgent)
	}

	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return FetchURLOutcome{}, &SourceImportError{Code: "ARTICLE_IMPORT_CANCELED"}
		}
		return FetchURLOutcome{}, &SourceImportError{Code: "ARTICLE_IMPORT_REQUEST_FAILED", Message: err.Error()}
	}
	defer resp.Body.Close()

	finalURL := resp.Request.URL.String()
	if resp.Header.Get("cf-mitigated") == "challenge" || (resp.StatusCode >= 401 && resp.StatusCode <= 499 && resp.StatusCode != 404) {
		return FetchURLOutcome{FinalURL: finalURL, NeedsWebView: true, StatusCode: resp.StatusCode}, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return FetchURLOutcome{}, &SourceImportError{Code: "ARTICLE_IMPORT_REQUEST_FAILED", Message: fmt.Sprintf("HTTP %d", resp.StatusCode)}
	}
	if resp.ContentLength > maxArticleHTMLBytes {
		return FetchURLOutcome{}, &SourceImportError{Code: "ARTICLE_IMPORT_RESPONSE_TOO_LARGE"}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxArticleHTMLBytes+1))
	if err != nil {
		return FetchURLOutcome{}, &SourceImportError{Code: "ARTICLE_IMPORT_REQUEST_FAILED", Message: err.Error()}
	}
	if len(raw) > maxArticleHTMLBytes {
		return FetchURLOutcome{}, &SourceImportError{Code: "ARTICLE_IMPORT_RESPONSE_TOO_LARGE"}
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if ct != "" && !strings.Contains(ct, "html") && !strings.Contains(ct, "xml") {
		if bytes.HasPrefix(raw, []byte("%PDF-")) || bytes.IndexByte(raw[:minInt(len(raw), 512)], 0) >= 0 {
			return FetchURLOutcome{}, &SourceImportError{Code: "ARTICLE_IMPORT_UNSUPPORTED_CONTENT_TYPE"}
		}
	}

	htmlStr := string(raw)
	if IsChallengeHTML(htmlStr) {
		return FetchURLOutcome{FinalURL: finalURL, RawHTML: htmlStr, NeedsWebView: true, StatusCode: resp.StatusCode}, nil
	}
	return FetchURLOutcome{FinalURL: finalURL, RawHTML: htmlStr, StatusCode: resp.StatusCode}, nil
}

func FetchAndExtractURL(ctx context.Context, rawURL string) (store.ArticleRecord, error) {
	out, err := FetchURLDirect(ctx, rawURL)
	if err != nil {
		return store.ArticleRecord{}, err
	}
	if out.NeedsWebView {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_CHALLENGE_BLOCKED"}
	}
	return ExtractHTMLArticle(out.FinalURL, out.RawHTML)
}

func ExtractHTMLArticle(pageURL, rawHTML string) (store.ArticleRecord, error) {
	baseURL, _ := url.Parse(pageURL)
	doc, err := xhtml.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_PARSE_FAILED", Message: err.Error()}
	}

	var title, byline, siteName, leadImg, siteIcon, canonicalURL, themeColor, excerpt string
	var wechatNode, articleNode, mainNode, bodyNode *xhtml.Node

	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			switch n.Data {
			case "title":
				if title == "" && n.FirstChild != nil {
					title = strings.TrimSpace(n.FirstChild.Data)
				}
			case "link":
				rel := strings.ToLower(attrVal(n, "rel"))
				href := strings.TrimSpace(attrVal(n, "href"))
				if href != "" {
					resolved := resolveRelURL(baseURL, href)
					if rel == "canonical" && canonicalURL == "" {
						canonicalURL = resolved
					} else if (strings.Contains(rel, "apple-touch-icon") || strings.Contains(rel, "icon")) && siteIcon == "" {
						siteIcon = resolved
					}
				}
			case "meta":
				name := strings.ToLower(attrVal(n, "name"))
				prop := strings.ToLower(attrVal(n, "property"))
				content := strings.TrimSpace(attrVal(n, "content"))
				switch {
				case prop == "og:title" && content != "":
					title = content
				case (prop == "og:description" || name == "description") && excerpt == "" && content != "":
					excerpt = content
				case prop == "og:site_name" && siteName == "" && content != "":
					siteName = content
				case (prop == "og:image:secure_url" || prop == "og:image:url" || prop == "og:image") && leadImg == "" && content != "":
					leadImg = resolveRelURL(baseURL, content)
				case name == "author" && byline == "" && content != "":
					byline = content
				case name == "theme-color" && themeColor == "" && isHexColor(content):
					themeColor = content
				}
			case "article":
				if articleNode == nil {
					articleNode = n
				}
			case "main":
				if mainNode == nil {
					mainNode = n
				}
			case "body":
				bodyNode = n
			}
			if attrVal(n, "id") == "js_content" {
				wechatNode = n
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	root := wechatNode
	if root == nil {
		root = articleNode
	}
	if root == nil {
		root = pickBestContentNode(mainNode, bodyNode)
	}
	if root == nil {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_RENDER_EMPTY"}
	}

	stripNoiseNodes(root)
	normalizeMediaURLs(root, baseURL)

	var buf bytes.Buffer
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		_ = xhtml.Render(&buf, c)
	}
	contentHTML := strings.TrimSpace(buf.String())
	plain := strings.Join(strings.Fields(extractPlainText(root)), " ")
	if contentHTML == "" || (plain == "" && !hasVisualMediaTag(contentHTML)) {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_RENDER_EMPTY"}
	}

	if baseURL != nil {
		host := strings.TrimPrefix(baseURL.Hostname(), "www.")
		if siteName == "" {
			siteName = host
		}
		if title == "" {
			title = host
		}
		if canonicalURL == "" {
			clean := *baseURL
			clean.Fragment = ""
			canonicalURL = clean.String()
		}
		if siteIcon == "" {
			siteIcon = fmt.Sprintf("%s://%s/favicon.ico", baseURL.Scheme, baseURL.Host)
		}
	}
	if canonicalURL == "" {
		canonicalURL = pageURL
	}
	if excerpt == "" {
		if r := []rune(plain); len(r) > 180 {
			excerpt = string(r[:180]) + "…"
		} else {
			excerpt = plain
		}
	}

	now := store.NowISO()
	prefix := plain
	if r := []rune(prefix); len(r) > 8000 {
		prefix = string(r[:8000])
	}
	cSum := sha256.Sum256([]byte(prefix))
	contentHash := hex.EncodeToString(cSum[:16])
	idKey := canonicalURL
	if idKey == "" {
		idKey = contentHash
	}
	idSum := sha256.Sum256([]byte(idKey))
	id := "web_" + hex.EncodeToString(idSum[:])

	return store.ArticleRecord{
		ID:           id,
		URL:          pageURL,
		CanonicalURL: canonicalURL,
		SourceType:   "web",
		Title:        title,
		Byline:       byline,
		Excerpt:      excerpt,
		SiteName:     siteName,
		SiteIconURL:  siteIcon,
		LeadImageURL: leadImg,
		ThemeColor:   themeColor,
		ContentHTML:  contentHTML,
		ContentHash:  contentHash,
		Annotations:  []store.AnnotationRecord{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

// InlineArticleAssets inlines favicon (always) and lead/body images (when saveImages=true).
func InlineArticleAssets(ctx context.Context, rec *store.ArticleRecord, saveImages bool) {
	if rec == nil {
		return
	}
	if rec.SiteIconURL != "" && !strings.HasPrefix(rec.SiteIconURL, "data:") {
		if dataURL := FetchImageDataURL(ctx, rec.SiteIconURL, rec.URL, maxFaviconBytes, 3*time.Second); dataURL != "" {
			rec.SiteIconURL = dataURL
		}
	}
	if !saveImages {
		return
	}
	totalChars := 0
	if rec.LeadImageURL != "" && !strings.HasPrefix(rec.LeadImageURL, "data:") {
		if dataURL := FetchImageDataURL(ctx, rec.LeadImageURL, rec.URL, maxInlineImageBytes, 10*time.Second); dataURL != "" {
			rec.LeadImageURL = dataURL
			totalChars += len(dataURL)
		}
	}
	doc, err := xhtml.Parse(strings.NewReader("<html><body>" + rec.ContentHTML + "</body></html>"))
	if err != nil {
		return
	}
	var imgs []*xhtml.Node
	var collect func(*xhtml.Node)
	collect = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && n.Data == "img" && len(imgs) < maxInlineImages {
			imgs = append(imgs, n)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			collect(c)
		}
	}
	collect(doc)
	if len(imgs) == 0 {
		return
	}

	type fetchRes struct {
		node    *xhtml.Node
		dataURL string
	}
	results := make([]fetchRes, len(imgs))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, img := range imgs {
		src := attrVal(img, "src")
		if src == "" || strings.HasPrefix(src, "data:") || !strings.HasPrefix(src, "http") {
			continue
		}
		wg.Add(1)
		go func(idx int, node *xhtml.Node, imgURL string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[idx] = fetchRes{
				node:    node,
				dataURL: FetchImageDataURL(ctx, imgURL, rec.URL, maxInlineImageBytes, 10*time.Second),
			}
		}(i, img, src)
	}
	wg.Wait()

	changed := false
	for _, r := range results {
		if r.dataURL == "" || totalChars+len(r.dataURL) > maxInlineTotalChars {
			continue
		}
		setAttr(r.node, "src", r.dataURL)
		removeAttrs(r.node, "srcset", "data-src", "data-original", "data-lazy-src", "data-actualsrc", "data-srcset")
		totalChars += len(r.dataURL)
		changed = true
	}
	if changed {
		if body := findTag(doc, "body"); body != nil {
			var buf bytes.Buffer
			for c := body.FirstChild; c != nil; c = c.NextSibling {
				_ = xhtml.Render(&buf, c)
			}
			rec.ContentHTML = strings.TrimSpace(buf.String())
		}
	}
}

func FetchImageDataURL(ctx context.Context, rawURL, referer string, maxBytes int64, timeout time.Duration) string {
	if IsBlockedImportURL(rawURL) {
		return ""
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	client := &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || IsBlockedImportURL(req.URL.String()) {
				return fmt.Errorf("redirect denied")
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return ""
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ""
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if !strings.HasPrefix(ct, "image/") {
		return ""
	}
	if resp.ContentLength > maxBytes {
		return ""
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil || len(raw) == 0 || int64(len(raw)) > maxBytes {
		return ""
	}
	return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

// ── Ebook Unified Dispatcher + Full EPUB Parser ─────────────────────────────

func ImportEbook(fileName string, data []byte) (store.ArticleRecord, string, error) {
	if len(data) == 0 {
		return store.ArticleRecord{}, "", &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE"}
	}
	if len(data) > maxEbookImportBytes {
		return store.ArticleRecord{}, "", &SourceImportError{Code: "EBOOK_IMPORT_FILE_TOO_LARGE"}
	}
	if IsKindleBuffer(fileName, data) {
		rec, err := ImportKindle(fileName, data)
		if err != nil {
			return store.ArticleRecord{}, "", err
		}
		ext := "mobi"
		if strings.HasSuffix(strings.ToLower(fileName), ".azw3") {
			ext = "azw3"
		}
		return rec, ext, nil
	}
	rec, err := ImportEPUB(fileName, data)
	return rec, "epub", err
}

func ImportEPUB(fileName string, data []byte) (store.ArticleRecord, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_INVALID_FILE", Message: err.Error()}
	}
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[path.Clean(f.Name)] = f
	}
	opfPath := findOPFPath(files)
	if opfPath == "" {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_MISSING_OPF"}
	}
	opfFile := files[path.Clean(opfPath)]
	if opfFile == nil {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_OPF_UNREADABLE"}
	}
	opfRaw, err := readZipFile(opfFile, 1_000_000)
	if err != nil {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_OPF_UNREADABLE", Message: err.Error()}
	}

	var pkg struct {
		Metadata struct {
			Title       string   `xml:"title"`
			Creators    []string `xml:"creator"`
			Language    string   `xml:"language"`
			Publisher   string   `xml:"publisher"`
			Description string   `xml:"description"`
			Metas       []struct {
				Name    string `xml:"name,attr"`
				Content string `xml:"content,attr"`
			} `xml:"meta"`
		} `xml:"metadata"`
		Manifest struct {
			Items []struct {
				ID         string `xml:"id,attr"`
				Href       string `xml:"href,attr"`
				MediaType  string `xml:"media-type,attr"`
				Properties string `xml:"properties,attr"`
			} `xml:"item"`
		} `xml:"manifest"`
		Spine struct {
			Itemrefs []struct {
				IDRef string `xml:"idref,attr"`
			} `xml:"itemref"`
		} `xml:"spine"`
		Guide struct {
			References []struct {
				Type string `xml:"type,attr"`
				Href string `xml:"href,attr"`
			} `xml:"reference"`
		} `xml:"guide"`
	}
	if err := xml.Unmarshal(opfRaw, &pkg); err != nil {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_OPF_UNREADABLE", Message: err.Error()}
	}

	opfDir := path.Dir(opfPath)
	resolveOPFPath := func(href string) string {
		href = strings.SplitN(href, "#", 2)[0]
		if dec, err := url.PathUnescape(href); err == nil {
			href = dec
		}
		if opfDir != "." && opfDir != "" {
			return path.Clean(opfDir + "/" + href)
		}
		return path.Clean(href)
	}

	type manifestItem struct {
		ID         string
		Href       string
		FullPath   string
		MediaType  string
		Properties string
	}
	byID := map[string]manifestItem{}
	var items []manifestItem
	var navPath, ncxPath string
	for _, it := range pkg.Manifest.Items {
		mi := manifestItem{
			ID:         it.ID,
			Href:       it.Href,
			FullPath:   resolveOPFPath(it.Href),
			MediaType:  strings.ToLower(strings.TrimSpace(it.MediaType)),
			Properties: it.Properties,
		}
		byID[mi.ID] = mi
		items = append(items, mi)
		if strings.Contains(mi.Properties, "nav") && navPath == "" {
			navPath = mi.FullPath
		}
		if mi.MediaType == "application/x-dtbncx+xml" && ncxPath == "" {
			ncxPath = mi.FullPath
		}
	}

	// Build TOC chapter titles from EPUB 3 nav or EPUB 2 NCX.
	tocTitles := map[string]string{}
	if navPath != "" {
		if b, err := readZipFile(files[navPath], 1_000_000); err == nil {
			parseEPUB3NavTitles(navPath, string(b), tocTitles)
		}
	}
	if len(tocTitles) == 0 && ncxPath != "" {
		if b, err := readZipFile(files[ncxPath], 1_000_000); err == nil {
			parseEPUB2NCXTitles(ncxPath, b, tocTitles)
		}
	}

	tocPaths := map[string]bool{}
	for _, ref := range pkg.Guide.References {
		if strings.EqualFold(ref.Type, "toc") {
			tocPaths[resolveOPFPath(ref.Href)] = true
		}
	}

	// Cover extraction (priority: cover-image property -> meta[name=cover] -> id/path cover -> first image).
	coverID := ""
	for _, m := range pkg.Metadata.Metas {
		if strings.EqualFold(m.Name, "cover") && m.Content != "" {
			coverID = m.Content
			break
		}
	}
	coverDataURL := ""
	pickCover := func(mi manifestItem) bool {
		if !strings.HasPrefix(mi.MediaType, "image/") {
			return false
		}
		zf := files[mi.FullPath]
		if zf == nil {
			return false
		}
		b, err := readZipFile(zf, maxEbookCoverBytes)
		if err != nil || len(b) == 0 {
			return false
		}
		coverDataURL = "data:" + mi.MediaType + ";base64," + base64.StdEncoding.EncodeToString(b)
		return true
	}
	for _, mi := range items {
		if strings.Contains(mi.Properties, "cover-image") && pickCover(mi) {
			break
		}
	}
	if coverDataURL == "" && coverID != "" {
		if mi, ok := byID[coverID]; ok {
			pickCover(mi)
		}
	}
	if coverDataURL == "" {
		for _, mi := range items {
			if strings.Contains(strings.ToLower(mi.ID+" "+mi.FullPath), "cover") && pickCover(mi) {
				break
			}
		}
	}
	if coverDataURL == "" {
		for _, mi := range items {
			if pickCover(mi) {
				break
			}
		}
	}

	chapters := []EbookChapter{}
	totalChars := 0
	for _, ref := range pkg.Spine.Itemrefs {
		mi, ok := byID[ref.IDRef]
		if !ok {
			continue
		}
		if mi.MediaType != "application/xhtml+xml" && mi.MediaType != "text/html" && mi.MediaType != "application/xml" && mi.MediaType != "text/xml" {
			continue
		}
		if strings.Contains(mi.Properties, "nav") || tocPaths[mi.FullPath] {
			continue
		}
		zf := files[mi.FullPath]
		if zf == nil {
			continue
		}
		b, err := readZipFile(zf, 2_000_000)
		if err != nil {
			continue
		}
		cleaned := sanitizeEbookHTML(string(b))
		plain := strings.TrimSpace(stripTagsSimple(cleaned))
		if plain == "" {
			continue
		}
		tLen := len([]rune(plain))
		if tLen > maxEbookChapterChars || totalChars+tLen > maxEbookTotalChars {
			return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_ENTRY_TOO_LARGE"}
		}
		totalChars += tLen
		chapTitle := tocTitles[mi.FullPath]
		if chapTitle == "" {
			chapTitle = extractFirstHeading(cleaned)
		}
		if chapTitle == "" {
			chapTitle = fmt.Sprintf("第 %d 章", len(chapters)+1)
		}
		chapters = append(chapters, EbookChapter{
			ID:         fmt.Sprintf("chapter-%d", len(chapters)+1),
			Title:      chapTitle,
			Href:       mi.Href,
			HTML:       cleaned,
			TextLength: tLen,
		})
	}
	if len(chapters) == 0 {
		return store.ArticleRecord{}, &SourceImportError{Code: "EBOOK_IMPORT_NO_READABLE_CHAPTERS"}
	}

	title := strings.TrimSpace(pkg.Metadata.Title)
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	}
	var cleanCreators []string
	for _, c := range pkg.Metadata.Creators {
		if t := strings.TrimSpace(c); t != "" {
			cleanCreators = append(cleanCreators, t)
		}
	}
	author := strings.Join(cleanCreators, " & ")

	now := store.NowISO()
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	id := "ebook_" + hash
	idx := buildEpubBookIndex(id, chapters)

	metaJSON, _ := json.Marshal(map[string]any{
		"format":              "epub",
		"fileName":            fileName,
		"fileSize":            len(data),
		"displayTitle":        title,
		"titleCleanupVersion": 1,
		"language":            strings.TrimSpace(pkg.Metadata.Language),
		"publisher":           strings.TrimSpace(pkg.Metadata.Publisher),
		"description":         strings.TrimSpace(pkg.Metadata.Description),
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
		Excerpt:      strings.TrimSpace(pkg.Metadata.Description),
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

func buildEpubBookIndex(articleID string, chapters []EbookChapter) EpubBookIndex {
	idx := EpubBookIndex{
		Version:    1,
		ArticleID:  articleID,
		Chapters:   make([]EpubChapterIndex, 0, len(chapters)),
		Segments:   []EpubSegmentIndex{},
		Paragraphs: []EpubParaIndex{},
	}
	offset := 0
	for ci, ch := range chapters {
		if ci > 0 && offset > 0 {
			offset += 2
		}
		chStart := offset
		paras := extractLeafParagraphs(ch.HTML)
		if len(paras) == 0 {
			if p := strings.TrimSpace(stripTagsSimple(ch.HTML)); p != "" {
				paras = []string{p}
			}
		}
		segIdx := 0
		segStart := chStart
		segID := fmt.Sprintf("%s-seg-%d", ch.ID, segIdx+1)
		var segTexts []string
		segChars := 0

		flushSeg := func(segEnd int) {
			if segChars == 0 {
				return
			}
			full := strings.Join(segTexts, "\n\n")
			r := []rune(full)
			prevS := string(r[:minInt(len(r), 80)])
			prevE := string(r[maxInt(0, len(r)-80):])
			idx.Segments = append(idx.Segments, EpubSegmentIndex{
				ID:           segID,
				ChapterID:    ch.ID,
				ChapterIndex: ci,
				SegmentIndex: segIdx,
				TextStart:    segStart,
				TextEnd:      segEnd,
				TextLength:   segEnd - segStart,
				PreviewStart: prevS,
				PreviewEnd:   prevE,
			})
			segIdx++
			segID = fmt.Sprintf("%s-seg-%d", ch.ID, segIdx+1)
			segStart = segEnd + 2
			segTexts = nil
			segChars = 0
		}

		for pi, p := range paras {
			if pi > 0 {
				offset += 2
			}
			pLen := utf8.RuneCountInString(p)
			if segChars >= 900 && segChars+pLen > 2800 {
				flushSeg(offset - 2)
				segStart = offset
			}
			pStart := offset
			pEnd := offset + pLen
			idx.Paragraphs = append(idx.Paragraphs, EpubParaIndex{
				ID:         fmt.Sprintf("%s-p-%d", ch.ID, pi+1),
				ChapterID:  ch.ID,
				SegmentID:  segID,
				TextStart:  pStart,
				TextEnd:    pEnd,
				TextLength: pLen,
			})
			segTexts = append(segTexts, p)
			segChars += pLen
			offset = pEnd
		}
		flushSeg(offset)
		idx.Chapters = append(idx.Chapters, EpubChapterIndex{
			ID:           ch.ID,
			Title:        ch.Title,
			ChapterIndex: ci,
			TextStart:    chStart,
			TextEnd:      offset,
			TextLength:   offset - chStart,
		})
	}
	idx.TextLength = offset
	return idx
}

// ── PDF Importer ────────────────────────────────────────────────────────────

var (
	pdfPageRegexp  = regexp.MustCompile(`/Type\s*/Page\b`)
	pdfCountRegexp = regexp.MustCompile(`/Type\s*/Pages\b[^>]*?/Count\s+(\d+)`)
	pdfTitleRegexp = regexp.MustCompile(`/Title\s*\(([^)]{1,240})\)`)
	pdfAuthRegexp  = regexp.MustCompile(`/Author\s*\(([^)]{1,180})\)`)
)

func ImportPDF(fileName string, data []byte) (store.ArticleRecord, []byte, error) {
	if len(data) == 0 {
		return store.ArticleRecord{}, nil, &SourceImportError{Code: "PDF_IMPORT_INVALID_FILE"}
	}
	if len(data) > maxPDFImportBytes {
		return store.ArticleRecord{}, nil, &SourceImportError{Code: "PDF_IMPORT_FILE_TOO_LARGE"}
	}
	headLen := minInt(len(data), 1024)
	if !bytes.Contains(data[:headLen], []byte("%PDF-")) {
		return store.ArticleRecord{}, nil, &SourceImportError{Code: "PDF_IMPORT_INVALID_FILE"}
	}

	thumbJPEG, cgPages := RenderPDFThumbnail(data)
	pageCount := cgPages
	if pageCount <= 0 {
		for _, m := range pdfCountRegexp.FindAllSubmatch(data, -1) {
			if n, err := strconv.Atoi(string(m[1])); err == nil && n > pageCount {
				pageCount = n
			}
		}
	}
	if pageCount <= 0 {
		pageCount = len(pdfPageRegexp.FindAllIndex(data, -1))
	}
	if pageCount <= 0 {
		pageCount = 1
	}

	title := strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	if m := pdfTitleRegexp.FindSubmatch(data); len(m) == 2 {
		if t := cleanPDFInfoString(m[1]); t != "" {
			title = t
		}
	}
	if title == "" {
		title = "Untitled.pdf"
	}
	byline := ""
	if m := pdfAuthRegexp.FindSubmatch(data); len(m) == 2 {
		byline = cleanPDFInfoString(m[1])
	}

	now := store.NowISO()
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	id := "pdf_" + hash[:24]

	meta := map[string]any{
		"format":    "pdf",
		"fileName":  fileName,
		"fileSize":  len(data),
		"pageCount": pageCount,
		"title":     title,
	}
	if byline != "" {
		meta["author"] = byline
	}
	metaJSON, _ := json.Marshal(meta)
	progJSON, _ := json.Marshal(map[string]any{
		"kind":      "page",
		"pageIndex": 0,
		"pageCount": pageCount,
		"updatedAt": now,
	})

	return store.ArticleRecord{
		ID:              id,
		URL:             "pdf:" + id,
		CanonicalURL:    "pdf:" + hash,
		SourceType:      "pdf",
		Title:           title,
		Byline:          byline,
		SiteName:        "PDF",
		ContentHash:     hash,
		ReadingProgress: progJSON,
		Pdf:             &store.PdfPayload{Metadata: metaJSON},
		Annotations:     []store.AnnotationRecord{},
		CreatedAt:       now,
		UpdatedAt:       now,
	}, thumbJPEG, nil
}

func cleanPDFInfoString(raw []byte) string {
	if !utf8.Valid(raw) {
		return ""
	}
	s := strings.TrimSpace(string(raw))
	if strings.ContainsRune(s, 0) {
		return ""
	}
	return s
}

// ── Shared HTML / XML Helpers ───────────────────────────────────────────────

func parseEPUB3NavTitles(navPath, rawHTML string, out map[string]string) {
	doc, err := xhtml.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return
	}
	navDir := path.Dir(navPath)
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && n.Data == "a" {
			href := strings.SplitN(strings.TrimSpace(attrVal(n, "href")), "#", 2)[0]
			label := strings.Join(strings.Fields(extractPlainText(n)), " ")
			if href != "" && label != "" {
				if dec, err := url.PathUnescape(href); err == nil {
					href = dec
				}
				full := path.Clean(navDir + "/" + href)
				if navDir == "." || navDir == "" {
					full = path.Clean(href)
				}
				if _, exists := out[full]; !exists {
					out[full] = label
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
}

func parseEPUB2NCXTitles(ncxPath string, raw []byte, out map[string]string) {
	type navPoint struct {
		Label struct {
			Text string `xml:"text"`
		} `xml:"navLabel"`
		Content struct {
			Src string `xml:"src,attr"`
		} `xml:"content"`
		Children []navPoint `xml:"navPoint"`
	}
	var ncx struct {
		NavMap struct {
			Points []navPoint `xml:"navPoint"`
		} `xml:"navMap"`
	}
	if xml.Unmarshal(raw, &ncx) != nil {
		return
	}
	ncxDir := path.Dir(ncxPath)
	var visit func([]navPoint)
	visit = func(pts []navPoint) {
		for _, p := range pts {
			src := strings.SplitN(strings.TrimSpace(p.Content.Src), "#", 2)[0]
			label := strings.TrimSpace(p.Label.Text)
			if src != "" && label != "" {
				if dec, err := url.PathUnescape(src); err == nil {
					src = dec
				}
				full := path.Clean(ncxDir + "/" + src)
				if ncxDir == "." || ncxDir == "" {
					full = path.Clean(src)
				}
				if _, exists := out[full]; !exists {
					out[full] = label
				}
			}
			visit(p.Children)
		}
	}
	visit(ncx.NavMap.Points)
}

func sanitizeEbookHTML(rawHTML string) string {
	doc, err := xhtml.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return rawHTML
	}
	body := findTag(doc, "body")
	if body == nil {
		body = doc
	}
	var clean func(*xhtml.Node)
	clean = func(n *xhtml.Node) {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == xhtml.ElementNode {
				switch c.Data {
				case "script", "style", "link", "noscript", "iframe", "meta":
					n.RemoveChild(c)
					c = next
					continue
				case "img", "image":
					removeAttrs(c, "src", "srcset", "data-src", "data-original", "data-lazy-src", "data-actualsrc", "data-srcset", "recindex", "data-recindex", "href", "xlink:href", "style")
				default:
					removeAttrs(c, "style")
				}
			}
			clean(c)
			c = next
		}
	}
	clean(body)
	var buf bytes.Buffer
	for c := body.FirstChild; c != nil; c = c.NextSibling {
		_ = xhtml.Render(&buf, c)
	}
	return strings.TrimSpace(buf.String())
}

func extractLeafParagraphs(rawHTML string) []string {
	doc, err := xhtml.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return nil
	}
	blockTags := map[string]bool{
		"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
		"p": true, "li": true, "blockquote": true, "pre": true, "figcaption": true, "td": true, "th": true,
	}
	var hasBlockChild func(*xhtml.Node) bool
	hasBlockChild = func(n *xhtml.Node) bool {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == xhtml.ElementNode && (blockTags[c.Data] || hasBlockChild(c)) {
				return true
			}
		}
		return false
	}
	var out []string
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && blockTags[n.Data] && !hasBlockChild(n) {
			txt := strings.Join(strings.Fields(extractPlainText(n)), " ")
			if txt != "" {
				out = append(out, txt)
			}
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

func pickBestContentNode(mainNode, bodyNode *xhtml.Node) *xhtml.Node {
	if mainNode != nil {
		if len([]rune(strings.TrimSpace(extractPlainText(mainNode)))) > 200 {
			return mainNode
		}
	}
	if bodyNode == nil {
		return mainNode
	}
	best := bodyNode
	bestScore := 0
	var scoreWalk func(*xhtml.Node)
	scoreWalk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode && (n.Data == "div" || n.Data == "section" || n.Data == "main") {
			cls := strings.ToLower(attrVal(n, "class") + " " + attrVal(n, "id"))
			if !strings.Contains(cls, "sidebar") && !strings.Contains(cls, "comment") && !strings.Contains(cls, "footer") && !strings.Contains(cls, "nav") {
				pChars := 0
				pCount := 0
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					if c.Type == xhtml.ElementNode && (c.Data == "p" || c.Data == "h2" || c.Data == "blockquote" || c.Data == "pre") {
						pCount++
						pChars += len([]rune(strings.TrimSpace(extractPlainText(c))))
					}
				}
				score := pChars + pCount*40
				if strings.Contains(cls, "article") || strings.Contains(cls, "content") || strings.Contains(cls, "post") || strings.Contains(cls, "entry") {
					score += 200
				}
				if score > bestScore && pCount >= 2 {
					bestScore = score
					best = n
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			scoreWalk(c)
		}
	}
	scoreWalk(bodyNode)
	return best
}

func normalizeMediaURLs(root *xhtml.Node, base *url.URL) {
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			switch n.Data {
			case "img":
				src := ""
				for _, k := range []string{"data-src", "data-original", "data-lazy-src", "data-actualsrc", "src"} {
					if v := strings.TrimSpace(attrVal(n, k)); v != "" {
						src = v
						break
					}
				}
				if src != "" {
					setAttr(n, "src", resolveRelURL(base, src))
				}
			case "a":
				if href := strings.TrimSpace(attrVal(n, "href")); href != "" {
					setAttr(n, "href", resolveRelURL(base, href))
				}
			}
			removeAttrs(n, "style")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
}

func resolveRelURL(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "data:") || strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if base == nil {
		return raw
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return base.ResolveReference(ref).String()
}

func isHexColor(s string) bool {
	if !strings.HasPrefix(s, "#") || (len(s) != 4 && len(s) != 7) {
		return false
	}
	for _, r := range s[1:] {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func hasVisualMediaTag(htmlStr string) bool {
	low := strings.ToLower(htmlStr)
	return strings.Contains(low, "<img") || strings.Contains(low, "<video") || strings.Contains(low, "<audio") || strings.Contains(low, "<svg")
}

func findTag(n *xhtml.Node, tag string) *xhtml.Node {
	if n.Type == xhtml.ElementNode && n.Data == tag {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if found := findTag(c, tag); found != nil {
			return found
		}
	}
	return nil
}

func findOPFPath(files map[string]*zip.File) string {
	if cf := files["META-INF/container.xml"]; cf != nil {
		if raw, err := readZipFile(cf, 1_000_000); err == nil {
			var container struct {
				Rootfiles []struct {
					FullPath string `xml:"full-path,attr"`
				} `xml:"rootfiles>rootfile"`
			}
			if xml.Unmarshal(raw, &container) == nil && len(container.Rootfiles) > 0 {
				return container.Rootfiles[0].FullPath
			}
		}
	}
	for name := range files {
		if strings.HasSuffix(strings.ToLower(name), ".opf") {
			return name
		}
	}
	return ""
}

func readZipFile(f *zip.File, maxBytes int64) ([]byte, error) {
	if f == nil {
		return nil, fmt.Errorf("missing zip entry")
	}
	if f.UncompressedSize64 > uint64(maxBytes) {
		return nil, &SourceImportError{Code: "EBOOK_IMPORT_ENTRY_TOO_LARGE"}
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maxBytes {
		return nil, &SourceImportError{Code: "EBOOK_IMPORT_ENTRY_TOO_LARGE"}
	}
	return b, nil
}

func attrVal(n *xhtml.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return a.Val
		}
	}
	return ""
}

func setAttr(n *xhtml.Node, key, val string) {
	for i := range n.Attr {
		if strings.EqualFold(n.Attr[i].Key, key) {
			n.Attr[i].Val = val
			return
		}
	}
	n.Attr = append(n.Attr, xhtml.Attribute{Key: key, Val: val})
}

func removeAttrs(n *xhtml.Node, keys ...string) {
	drop := make(map[string]bool, len(keys))
	for _, k := range keys {
		drop[strings.ToLower(k)] = true
	}
	kept := n.Attr[:0]
	for _, a := range n.Attr {
		if !drop[strings.ToLower(a.Key)] {
			kept = append(kept, a)
		}
	}
	n.Attr = kept
}

func stripNoiseNodes(n *xhtml.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == xhtml.ElementNode {
			switch c.Data {
			case "script", "style", "noscript", "iframe", "nav", "footer", "form":
				n.RemoveChild(c)
				c = next
				continue
			}
		}
		stripNoiseNodes(c)
		c = next
	}
}

func extractPlainText(n *xhtml.Node) string {
	var sb strings.Builder
	var walk func(*xhtml.Node)
	walk = func(cur *xhtml.Node) {
		if cur.Type == xhtml.TextNode {
			sb.WriteString(cur.Data)
			sb.WriteByte(' ')
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}

var tagStripRegexp = regexp.MustCompile(`<[^>]+>`)

func stripTagsSimple(in string) string {
	return strings.TrimSpace(tagStripRegexp.ReplaceAllString(in, " "))
}

func plainTextToHTML(body string) string {
	paras := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n\n")
	var sb strings.Builder
	for _, p := range paras {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		sb.WriteString("<p>")
		sb.WriteString(strings.ReplaceAll(html.EscapeString(p), "\n", "<br/>"))
		sb.WriteString("</p>")
	}
	return sb.String()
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
