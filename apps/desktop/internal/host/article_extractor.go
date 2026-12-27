package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	extractorPageURL          = "mygo://localhost/article-extractor.html"
	extractorMaxReqBodyBytes  = 64 * 1024
	extractorMaxRespBodyBytes = 5_000_000
	extractorLoadTimeout      = 10 * time.Second
	extractorEvalTimeout      = 45 * time.Second
	extractorFetchTimeout     = 10 * time.Second
)

type ExtractorFetchRequest struct {
	URL     string            `json:"url"`
	Method  string            `json:"method,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
}

type ExtractorFetchResponse struct {
	Status      int    `json:"status"`
	ContentType string `json:"contentType,omitempty"`
	Body        string `json:"body"`
}

var allowedExtractorHeaders = map[string]bool{
	"accept":          true,
	"accept-language": true,
	"content-type":    true,
	"origin":          true,
	"referer":         true,
	"user-agent":      true,
}

// ExtractorFetch proxies network requests for @yomitomo/core's Defuddle async extractors
// from the ephemeral hidden extractor WebView so they avoid CORS while keeping Go SSRF guards.
func (d *DesktopIPC) ExtractorFetch(ctx context.Context, req ExtractorFetchRequest) (ExtractorFetchResponse, error) {
	if !d.host.isExtractorPage(mygo.CallerPage(ctx)) {
		return ExtractorFetchResponse{}, errors.New("forbidden")
	}
	return doExtractorFetch(ctx, req)
}

func doExtractorFetch(ctx context.Context, req ExtractorFetchRequest) (ExtractorFetchResponse, error) {
	if importer.IsBlockedImportURL(req.URL) {
		return ExtractorFetchResponse{}, errors.New("blocked url")
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	if method != http.MethodGet && method != http.MethodPost {
		return ExtractorFetchResponse{}, errors.New("unsupported method")
	}
	if len(req.Body) > extractorMaxReqBodyBytes {
		return ExtractorFetchResponse{}, errors.New("request body too large")
	}

	reqCtx, cancel := context.WithTimeout(ctx, extractorFetchTimeout)
	defer cancel()

	var bodyReader io.Reader
	if method == http.MethodPost && req.Body != "" {
		bodyReader = strings.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(reqCtx, method, req.URL, bodyReader)
	if err != nil {
		return ExtractorFetchResponse{}, err
	}
	for k, v := range req.Headers {
		if allowedExtractorHeaders[strings.ToLower(strings.TrimSpace(k))] {
			httpReq.Header.Set(k, v)
		}
	}

	client := &http.Client{
		CheckRedirect: func(r *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if importer.IsBlockedImportURL(r.URL.String()) {
				return errors.New("blocked redirect")
			}
			return nil
		},
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return ExtractorFetchResponse{}, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, extractorMaxRespBodyBytes+1))
	if err != nil {
		return ExtractorFetchResponse{}, err
	}
	if len(raw) > extractorMaxRespBodyBytes {
		return ExtractorFetchResponse{}, errors.New("response too large")
	}
	return ExtractorFetchResponse{
		Status:      resp.StatusCode,
		ContentType: resp.Header.Get("Content-Type"),
		Body:        string(raw),
	}, nil
}

func (h *Host) registerExtractorPage(p *mygo.Page) {
	if p == nil {
		return
	}
	h.mu.Lock()
	h.extractorPages[p] = struct{}{}
	h.mu.Unlock()
}

func (h *Host) unregisterExtractorPage(p *mygo.Page) {
	if p == nil {
		return
	}
	h.mu.Lock()
	delete(h.extractorPages, p)
	h.mu.Unlock()
}

func (h *Host) isExtractorPage(p *mygo.Page) bool {
	if p == nil {
		return false
	}
	h.mu.Lock()
	_, ok := h.extractorPages[p]
	h.mu.Unlock()
	return ok
}

func (h *Host) hasLiveWindow() bool {
	h.mu.Lock()
	ok := h.mainWin != nil
	h.mu.Unlock()
	return ok
}

// extractArticle runs @yomitomo/core's Defuddle + Readability + DOMPurify pipeline inside
// an ephemeral hidden WebView, falling back to Go HTML extraction only when WebView is unavailable.
func (h *Host) extractArticle(ctx context.Context, pageURL, rawHTML string) (store.ArticleRecord, error) {
	if ctx.Err() != nil {
		return store.ArticleRecord{}, &importer.SourceImportError{Code: "ARTICLE_IMPORT_CANCELED"}
	}
	if mygo.WebViewAvailable() && h.hasLiveWindow() {
		rec, usedWebView, err := h.extractArticleWithDefuddle(ctx, pageURL, rawHTML)
		if err == nil {
			return rec, nil
		}
		if ctx.Err() != nil || usedWebView {
			return store.ArticleRecord{}, err
		}
	}
	return importer.ExtractHTMLArticle(pageURL, rawHTML)
}

type defuddleExtractedArticle struct {
	URL          string `json:"url"`
	CanonicalURL string `json:"canonicalUrl"`
	Title        string `json:"title"`
	Byline       string `json:"byline"`
	Excerpt      string `json:"excerpt"`
	SiteName     string `json:"siteName"`
	SiteIconURL  string `json:"siteIconUrl"`
	LeadImageURL string `json:"leadImageUrl"`
	ThemeColor   string `json:"themeColor"`
	Content      string `json:"content"`
	ContentHash  string `json:"contentHash"`
}

func (h *Host) extractArticleWithDefuddle(ctx context.Context, pageURL, rawHTML string) (store.ArticleRecord, bool, error) {
	sess := mygo.NewSession("yomitomo-extract-" + store.RandomID("ephem"))
	defer func() { _ = sess.ClearData(mygo.SiteDataAll) }()

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:        "Article Extractor",
		Width:        800,
		Height:       600,
		Hidden:       true,
		DisableFocus: true,
		URL:          extractorPageURL,
		Page:         mygo.PageOptions{Session: sess},
	})
	defer win.Close()

	page := win.Page()
	if page == nil {
		return store.ArticleRecord{}, false, errors.New("extractor page unavailable")
	}
	h.registerExtractorPage(page)
	defer h.unregisterExtractorPage(page)

	if err := waitForExtractorReady(ctx, page); err != nil {
		if ctx.Err() != nil {
			return store.ArticleRecord{}, true, &importer.SourceImportError{Code: "ARTICLE_IMPORT_CANCELED"}
		}
		return store.ArticleRecord{}, false, err
	}

	payload, err := json.Marshal(struct {
		HTML string `json:"html"`
		URL  string `json:"url"`
	}{HTML: rawHTML, URL: pageURL})
	if err != nil {
		return store.ArticleRecord{}, true, &importer.SourceImportError{Code: "ARTICLE_IMPORT_PARSE_FAILED", Message: err.Error()}
	}

	evalCtx, cancel := context.WithTimeout(ctx, extractorEvalTimeout)
	defer cancel()

	rawVal, err := page.EvalContext(evalCtx, "return window.yomitomoExtractArticle("+string(payload)+")")
	if err != nil {
		if ctx.Err() != nil {
			return store.ArticleRecord{}, true, &importer.SourceImportError{Code: "ARTICLE_IMPORT_CANCELED"}
		}
		if evalCtx.Err() != nil {
			return store.ArticleRecord{}, true, &importer.SourceImportError{Code: "ARTICLE_IMPORT_TIMEOUT"}
		}
		return store.ArticleRecord{}, true, &importer.SourceImportError{Code: "ARTICLE_IMPORT_PARSE_FAILED", Message: err.Error()}
	}

	encoded, err := json.Marshal(rawVal)
	if err != nil {
		return store.ArticleRecord{}, true, &importer.SourceImportError{Code: "ARTICLE_IMPORT_PARSE_FAILED", Message: err.Error()}
	}
	var out struct {
		OK      bool                     `json:"ok"`
		Article defuddleExtractedArticle `json:"article"`
		Error   string                   `json:"error"`
	}
	if err := json.Unmarshal(encoded, &out); err != nil || !out.OK {
		return store.ArticleRecord{}, true, &importer.SourceImportError{Code: "ARTICLE_IMPORT_PARSE_FAILED", Message: out.Error}
	}

	if !importer.HasMeaningfulContent(out.Article.Content) {
		return store.ArticleRecord{}, true, &importer.SourceImportError{Code: "ARTICLE_IMPORT_RENDER_EMPTY"}
	}

	canonicalURL := strings.TrimSpace(out.Article.CanonicalURL)
	if canonicalURL == "" {
		canonicalURL = pageURL
	}
	identity := canonicalURL
	if identity == "" {
		identity = out.Article.ContentHash
	}
	idSum := sha256.Sum256([]byte(identity))
	now := store.NowISO()

	excerpt := strings.TrimSpace(out.Article.Excerpt)
	if excerpt == "" {
		plain := importer.ExtractedPlainText(out.Article.Content)
		if r := []rune(plain); len(r) > 180 {
			excerpt = string(r[:180]) + "…"
		} else {
			excerpt = plain
		}
	}

	return store.ArticleRecord{
		ID:           "web_" + hex.EncodeToString(idSum[:]),
		URL:          firstNonEmpty(out.Article.URL, pageURL),
		CanonicalURL: canonicalURL,
		SourceType:   "web",
		Title:        firstNonEmpty(out.Article.Title, "Untitled"),
		Byline:       strings.TrimSpace(out.Article.Byline),
		Excerpt:      excerpt,
		SiteName:     strings.TrimSpace(out.Article.SiteName),
		SiteIconURL:  strings.TrimSpace(out.Article.SiteIconURL),
		LeadImageURL: strings.TrimSpace(out.Article.LeadImageURL),
		ThemeColor:   strings.TrimSpace(out.Article.ThemeColor),
		ContentHTML:  strings.TrimSpace(out.Article.Content),
		ContentHash:  strings.TrimSpace(out.Article.ContentHash),
		Annotations:  []store.AnnotationRecord{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}, true, nil
}

func waitForExtractorReady(ctx context.Context, page *mygo.Page) error {
	loadCtx, cancel := context.WithTimeout(ctx, extractorLoadTimeout)
	defer cancel()

	loaded := make(chan struct{}, 1)
	failed := make(chan error, 1)
	offFinish := page.OnDidFinishLoad(func() {
		select {
		case loaded <- struct{}{}:
		default:
		}
	})
	defer offFinish()
	offFail := page.OnDidFailLoad(func(e *mygo.LoadError) {
		select {
		case failed <- errors.New(e.Description):
		default:
		}
	})
	defer offFail()

	checkReady := func() bool {
		v, err := page.EvalContext(loadCtx, `typeof window.yomitomoExtractArticle === 'function'`)
		if err != nil {
			return false
		}
		ready, _ := v.(bool)
		return ready
	}
	if checkReady() {
		return nil
	}

	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-loadCtx.Done():
			return loadCtx.Err()
		case err := <-failed:
			return err
		case <-loaded:
			if checkReady() {
				return nil
			}
		case <-ticker.C:
			if checkReady() {
				return nil
			}
		}
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
