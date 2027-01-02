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
	"errors"
	"fmt"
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

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	maxArticleHTMLBytes                = 5_000_000
	maxPDFImportBytes                  = 120 * 1024 * 1024
	maxInlineImageBytes                = 2_000_000
	maxInlineImages                    = 40
	maxInlineTotalChars                = 10_000_000
	maxFaviconBytes                    = 512 * 1024
	defaultInlineResponseHeaderTimeout = 4 * time.Second
	defaultImageResponseHeaderTimeout  = 10 * time.Second
	defaultInlineAssetsBudget          = 15 * time.Second
	defaultInlineAssetsConcurrency     = 6
	defaultInlineHostFailureThreshold  = 2
	wechatMobileUserAgent              = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 MicroMessenger/8.0.49"
)

var errImportRedirectDenied = errors.New("redirect denied")

type InlineAssetsOptions struct {
	ResponseHeaderTimeout time.Duration
	TotalBudget           time.Duration
	Concurrency           int
	HostFailureThreshold  int
	FaviconTimeout        time.Duration
	ImageTimeout          time.Duration
	Transport             http.RoundTripper
}

type inlineAssetsConfig struct {
	client               *http.Client
	totalBudget          time.Duration
	concurrency          int
	hostFailureThreshold int
	faviconTimeout       time.Duration
	imageTimeout         time.Duration
}

func newImageTransport(responseHeaderTimeout time.Duration) *http.Transport {
	dialTimeout := responseHeaderTimeout
	if dialTimeout <= 0 || dialTimeout > 10*time.Second {
		dialTimeout = 10 * time.Second
	}
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   dialTimeout,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   dialTimeout,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
	}
}

func newImageHTTPClient(tr http.RoundTripper) *http.Client {
	return &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || IsBlockedImportURL(req.URL.String()) {
				return errImportRedirectDenied
			}
			return nil
		},
	}
}

var (
	sharedImageClient = newImageHTTPClient(newImageTransport(defaultImageResponseHeaderTimeout))
	defaultInlineCfg  = inlineAssetsConfig{
		client:               newImageHTTPClient(newImageTransport(defaultInlineResponseHeaderTimeout)),
		totalBudget:          defaultInlineAssetsBudget,
		concurrency:          defaultInlineAssetsConcurrency,
		hostFailureThreshold: defaultInlineHostFailureThreshold,
		faviconTimeout:       3 * time.Second,
		imageTimeout:         10 * time.Second,
	}
)

type EbookChapter struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Href       string `json:"href,omitempty"`
	HTML       string `json:"html"`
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

var spaMountRe = regexp.MustCompile(`(?is)<(?:div|main|section|span)\b[^>]*\bid\s*=\s*["'](?:root|app|__next|__nuxt|react-root|app-root)["'][^>]*>\s*(?:(?:<!--.*?-->|<noscript\b[^>]*>.*?</noscript>)\s*)*</(?:div|main|section|span)>`)

func IsSpaShellHTML(rawHTML string) bool {
	if !strings.Contains(strings.ToLower(rawHTML), "<script") {
		return false
	}
	return spaMountRe.MatchString(rawHTML) || strings.Contains(rawHTML, `id="loading-x-anim-svgs"`)
}

// HasMeaningfulContent reports whether an extracted HTML fragment has visible text
// or non-decorative visual media (ignoring aria-hidden spinner SVGs).
func HasMeaningfulContent(contentHTML string) bool {
	doc, err := xhtml.Parse(strings.NewReader("<html><body>" + contentHTML + "</body></html>"))
	if err != nil {
		return false
	}
	body := findTag(doc, "body")
	if body == nil {
		return false
	}
	stripNoiseNodes(body)
	plain := strings.Join(strings.Fields(extractPlainText(body)), " ")
	return plain != "" || hasMeaningfulVisualMedia(body)
}

// ExtractedPlainText returns normalized visible text from an HTML fragment.
func ExtractedPlainText(contentHTML string) string {
	doc, err := xhtml.Parse(strings.NewReader("<html><body>" + contentHTML + "</body></html>"))
	if err != nil {
		return ""
	}
	body := findTag(doc, "body")
	if body == nil {
		return ""
	}
	stripNoiseNodes(body)
	return strings.Join(strings.Fields(extractPlainText(body)), " ")
}

// ExtractedTextLen returns the rune length of visible text in an HTML fragment.
func ExtractedTextLen(contentHTML string) int {
	return len([]rune(ExtractedPlainText(contentHTML)))
}

// CanReuseWebArticle mirrors Electron's canReuseWebArticleImport check so broken
// empty/challenge stubs with zero annotations are replaced on re-import.
func CanReuseWebArticle(art *store.ArticleRecord) bool {
	if art == nil || strings.TrimSpace(art.Title) == "" || strings.TrimSpace(art.ContentHash) == "" || strings.TrimSpace(art.ContentHTML) == "" {
		return false
	}
	if IsChallengePage(art.Title, art.ContentHTML, art.ContentHTML) {
		return false
	}
	return HasMeaningfulContent(art.ContentHTML)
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
	if contentHTML == "" || (plain == "" && !hasMeaningfulVisualMedia(root)) {
		return store.ArticleRecord{}, &SourceImportError{Code: "ARTICLE_IMPORT_RENDER_EMPTY"}
	}

	return buildWebArticleRecord(pageURL, canonicalURL, title, byline, excerpt, siteName, siteIcon, leadImg, themeColor, contentHTML, plain), nil
}

func buildWebArticleRecord(pageURL, canonicalURL, title, byline, excerpt, siteName, siteIcon, leadImg, themeColor, contentHTML, plain string) store.ArticleRecord {
	baseURL, _ := url.Parse(pageURL)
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
	}
}

type hostBreakerState struct {
	failures int
	open     bool
	ctx      context.Context
	cancel   context.CancelFunc
}

type hostCircuitBreaker struct {
	mu        sync.Mutex
	parent    context.Context
	threshold int
	hosts     map[string]*hostBreakerState
}

func newHostCircuitBreaker(parent context.Context, threshold int) *hostCircuitBreaker {
	if threshold <= 0 {
		threshold = defaultInlineHostFailureThreshold
	}
	return &hostCircuitBreaker{
		parent:    parent,
		threshold: threshold,
		hosts:     map[string]*hostBreakerState{},
	}
}

func (b *hostCircuitBreaker) acquire(host string) (context.Context, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if st, ok := b.hosts[host]; ok {
		if st.open {
			return nil, false
		}
		return st.ctx, true
	}
	hCtx, cancel := context.WithCancel(b.parent)
	b.hosts[host] = &hostBreakerState{ctx: hCtx, cancel: cancel}
	return hCtx, true
}

func (b *hostCircuitBreaker) recordSuccess(host string) {
	b.mu.Lock()
	if st := b.hosts[host]; st != nil && !st.open {
		st.failures = 0
	}
	b.mu.Unlock()
}

func (b *hostCircuitBreaker) recordTransportError(host string) {
	if b.parent.Err() != nil {
		return
	}
	var cancel context.CancelFunc
	b.mu.Lock()
	if st := b.hosts[host]; st != nil && !st.open {
		st.failures++
		if st.failures >= b.threshold {
			st.open = true
			cancel = st.cancel
		}
	}
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (b *hostCircuitBreaker) close() {
	b.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(b.hosts))
	for _, st := range b.hosts {
		if st.cancel != nil {
			cancels = append(cancels, st.cancel)
		}
	}
	b.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

// InlineArticleAssets inlines favicon (always) and lead/body images (when saveImages=true).
func InlineArticleAssets(ctx context.Context, rec *store.ArticleRecord, saveImages bool) {
	inlineArticleAssetsWithConfig(ctx, rec, saveImages, defaultInlineCfg)
}

func InlineArticleAssetsWithOptions(ctx context.Context, rec *store.ArticleRecord, saveImages bool, opts InlineAssetsOptions) {
	cfg := defaultInlineCfg
	if opts.TotalBudget > 0 {
		cfg.totalBudget = opts.TotalBudget
	}
	if opts.Concurrency > 0 {
		cfg.concurrency = opts.Concurrency
	}
	if opts.HostFailureThreshold > 0 {
		cfg.hostFailureThreshold = opts.HostFailureThreshold
	}
	if opts.FaviconTimeout > 0 {
		cfg.faviconTimeout = opts.FaviconTimeout
	}
	if opts.ImageTimeout > 0 {
		cfg.imageTimeout = opts.ImageTimeout
	}
	if opts.Transport != nil {
		cfg.client = newImageHTTPClient(opts.Transport)
	} else if opts.ResponseHeaderTimeout > 0 {
		cfg.client = newImageHTTPClient(newImageTransport(opts.ResponseHeaderTimeout))
	}
	inlineArticleAssetsWithConfig(ctx, rec, saveImages, cfg)
}

func inlineArticleAssetsWithConfig(ctx context.Context, rec *store.ArticleRecord, saveImages bool, cfg inlineAssetsConfig) {
	if rec == nil {
		return
	}
	type assetFetchJob struct {
		url      string
		host     string
		maxBytes int64
		timeout  time.Duration
	}
	type assetFetchResult struct {
		rawLen  int
		dataURL string
	}

	jobIdxByURL := map[string]int{}
	var jobs []assetFetchJob
	addJob := func(rawURL string, maxBytes int64, timeout time.Duration) {
		if rawURL == "" || strings.HasPrefix(rawURL, "data:") || !strings.HasPrefix(rawURL, "http") || IsBlockedImportURL(rawURL) {
			return
		}
		if idx, ok := jobIdxByURL[rawURL]; ok {
			if maxBytes > jobs[idx].maxBytes {
				jobs[idx].maxBytes = maxBytes
			}
			if timeout > jobs[idx].timeout {
				jobs[idx].timeout = timeout
			}
			return
		}
		u, err := url.Parse(rawURL)
		if err != nil {
			return
		}
		jobIdxByURL[rawURL] = len(jobs)
		jobs = append(jobs, assetFetchJob{
			url:      rawURL,
			host:     strings.ToLower(u.Hostname()),
			maxBytes: maxBytes,
			timeout:  timeout,
		})
	}

	addJob(rec.SiteIconURL, maxFaviconBytes, cfg.faviconTimeout)

	var doc *xhtml.Node
	var imgs []*xhtml.Node
	if saveImages {
		addJob(rec.LeadImageURL, maxInlineImageBytes, cfg.imageTimeout)
		if parsed, err := xhtml.Parse(strings.NewReader("<html><body>" + rec.ContentHTML + "</body></html>")); err == nil {
			doc = parsed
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
			for _, img := range imgs {
				addJob(attrVal(img, "src"), maxInlineImageBytes, cfg.imageTimeout)
			}
		}
	}

	if len(jobs) == 0 {
		return
	}

	budgetCtx, cancelBudget := context.WithTimeout(ctx, cfg.totalBudget)
	defer cancelBudget()

	breaker := newHostCircuitBreaker(budgetCtx, cfg.hostFailureThreshold)
	defer breaker.close()

	results := make([]assetFetchResult, len(jobs))
	workCh := make(chan int, len(jobs))
	for i := range jobs {
		workCh <- i
	}
	close(workCh)

	workers := min(cfg.concurrency, len(jobs))
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for idx := range workCh {
				if budgetCtx.Err() != nil {
					return
				}
				job := jobs[idx]
				hostCtx, ok := breaker.acquire(job.host)
				if !ok {
					continue
				}
				raw, ct, transportErr := fetchImageBytesWithClient(hostCtx, cfg.client, job.url, rec.URL, job.maxBytes, job.timeout)
				if transportErr != nil {
					breaker.recordTransportError(job.host)
					continue
				}
				breaker.recordSuccess(job.host)
				if len(raw) > 0 {
					results[idx] = assetFetchResult{
						rawLen:  len(raw),
						dataURL: "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(raw),
					}
				}
			}
		}()
	}
	wg.Wait()

	if idx, ok := jobIdxByURL[rec.SiteIconURL]; ok {
		res := results[idx]
		if res.dataURL != "" && res.rawLen <= maxFaviconBytes {
			rec.SiteIconURL = res.dataURL
		}
	}
	if !saveImages {
		return
	}

	totalChars := 0
	if idx, ok := jobIdxByURL[rec.LeadImageURL]; ok {
		res := results[idx]
		if res.dataURL != "" && totalChars+len(res.dataURL) <= maxInlineTotalChars {
			rec.LeadImageURL = res.dataURL
			totalChars += len(res.dataURL)
		}
	}
	if doc == nil || len(imgs) == 0 {
		return
	}

	changed := false
	for _, img := range imgs {
		idx, ok := jobIdxByURL[attrVal(img, "src")]
		if !ok {
			continue
		}
		dataURL := results[idx].dataURL
		if dataURL == "" || totalChars+len(dataURL) > maxInlineTotalChars {
			continue
		}
		setAttr(img, "src", dataURL)
		removeAttrs(img, "srcset", "data-src", "data-original", "data-lazy-src", "data-actualsrc", "data-srcset")
		totalChars += len(dataURL)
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

func FetchImageBytes(ctx context.Context, rawURL, referer string, maxBytes int64, timeout time.Duration) ([]byte, string) {
	raw, ct, _ := fetchImageBytesWithClient(ctx, sharedImageClient, rawURL, referer, maxBytes, timeout)
	return raw, ct
}

func fetchImageBytesWithClient(ctx context.Context, client *http.Client, rawURL, referer string, maxBytes int64, timeout time.Duration) ([]byte, string, error) {
	if IsBlockedImportURL(rawURL) {
		return nil, "", nil
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/gif,*/*;q=0.8")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, errImportRedirectDenied) {
			return nil, "", nil
		}
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, "", nil
	}
	if resp.ContentLength > maxBytes {
		return nil, "", nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(raw) == 0 || int64(len(raw)) > maxBytes {
		return nil, "", nil
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if !strings.HasPrefix(ct, "image/") {
		if ct != "" && ct != "application/octet-stream" {
			return nil, "", nil
		}
		sniffed := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(raw), ";")[0]))
		if !strings.HasPrefix(sniffed, "image/") {
			return nil, "", nil
		}
		ct = sniffed
	}
	return raw, ct, nil
}

func FetchImageDataURL(ctx context.Context, rawURL, referer string, maxBytes int64, timeout time.Duration) string {
	raw, ct := FetchImageBytes(ctx, rawURL, referer, maxBytes, timeout)
	if len(raw) == 0 {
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
		cleaned, tLen := sanitizeEbookHTML(string(b))
		if tLen == 0 {
			continue
		}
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

	originalTitle := strings.TrimSpace(pkg.Metadata.Title)
	title := originalTitle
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
	idx := BuildEpubBookIndex(id, chapters)

	metaJSON, _ := json.Marshal(map[string]any{
		"format":              "epub",
		"fileName":            fileName,
		"fileSize":            len(data),
		"originalTitle":       originalTitle,
		"displayTitle":        store.CleanEbookTitle(originalTitle, fileName, author),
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

func sanitizeEbookHTML(rawHTML string) (string, int) {
	doc, err := xhtml.Parse(strings.NewReader(rawHTML))
	if err != nil {
		return "", 0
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
	return strings.TrimSpace(buf.String()), chapterTextLength(body)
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

func hasMeaningfulVisualMedia(root *xhtml.Node) bool {
	if root == nil {
		return false
	}
	found := false
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if found {
			return
		}
		if n.Type == xhtml.ElementNode {
			switch n.Data {
			case "img", "video", "audio":
				found = true
				return
			case "svg":
				if !strings.EqualFold(strings.TrimSpace(attrVal(n, "aria-hidden")), "true") {
					found = true
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return found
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
			case "svg":
				if strings.EqualFold(strings.TrimSpace(attrVal(c, "aria-hidden")), "true") {
					n.RemoveChild(c)
					c = next
					continue
				}
			}
			if attrVal(c, "id") == "loading-x-anim-svgs" {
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
