package weread

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	GatewayURL       = "https://i.weread.qq.com/api/agent/gateway"
	DefaultSkillVer  = "1.0.5"
	SessionName      = "weread-reader"
	OriginURL        = "https://weread.qq.com/"
	CompactZoom                  = 0.7
	SyncConcurrency              = 3
	DefaultResponseHeaderTimeout = 15 * time.Second
	DefaultRequestTimeout        = 30 * time.Second
	CompactBlockRule             = `[
  {
    "trigger": {
      "url-filter": "^https://weread\\.qq\\.com/web/book/read",
      "resource-type": ["raw", "fetch"]
    },
    "action": {
      "type": "block"
    }
  }
]`
)

var defaultGatewayClient atomic.Pointer[Client]

func init() {
	defaultGatewayClient.Store(NewClient())
}

type Client struct {
	GatewayURL string
	HTTPClient *http.Client

	skillVersionMu sync.RWMutex
	skillVersion   string
}

type SyncResult struct {
	Details          []store.WeReadBookDetail
	AuthoritativeIDs []string
	SkippedUnchanged int
	SkippedEmpty     int
}

func NewTransport(responseHeaderTimeout time.Duration) *http.Transport {
	if responseHeaderTimeout <= 0 {
		responseHeaderTimeout = DefaultResponseHeaderTimeout
	}
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
	}
}

func NewClient() *Client {
	return NewClientWithOptions(GatewayURL, DefaultResponseHeaderTimeout, DefaultRequestTimeout)
}

func NewClientWithOptions(gatewayURL string, responseHeaderTimeout, requestTimeout time.Duration) *Client {
	if gatewayURL == "" {
		gatewayURL = GatewayURL
	}
	if requestTimeout <= 0 {
		requestTimeout = DefaultRequestTimeout
	}
	return &Client{
		GatewayURL: gatewayURL,
		HTTPClient: &http.Client{
			Transport: NewTransport(responseHeaderTimeout),
			Timeout:   requestTimeout,
		},
		skillVersion: DefaultSkillVer,
	}
}

func DefaultClient() *Client {
	if c := defaultGatewayClient.Load(); c != nil {
		return c
	}
	c := NewClient()
	defaultGatewayClient.Store(c)
	return c
}

func SetDefaultClient(c *Client) *Client {
	if c == nil {
		c = NewClient()
	}
	return defaultGatewayClient.Swap(c)
}

func (c *Client) gatewayURL() string {
	if c != nil && c.GatewayURL != "" {
		return c.GatewayURL
	}
	return GatewayURL
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTPClient != nil {
		return c.HTTPClient
	}
	return DefaultClient().HTTPClient
}

func (c *Client) currentSkillVersion() string {
	c.skillVersionMu.RLock()
	ver := c.skillVersion
	c.skillVersionMu.RUnlock()
	if ver == "" {
		return DefaultSkillVer
	}
	return ver
}

func (c *Client) setSkillVersion(ver string) {
	c.skillVersionMu.Lock()
	c.skillVersion = ver
	c.skillVersionMu.Unlock()
}

type Bounds struct {
	X       float32 `json:"x"`
	Y       float32 `json:"y"`
	Width   float32 `json:"width"`
	Height  float32 `json:"height"`
	Compact bool    `json:"compact"`
}

type OpenTarget struct {
	BookID     string `json:"bookId"`
	ChapterUID *int   `json:"chapterUid,omitempty"`
	Range      string `json:"range,omitempty"`
	Text       string `json:"text,omitempty"`
	UserVID    *int64 `json:"userVid,omitempty"`
}

type ReaderManager struct {
	mu           sync.Mutex
	win          *mygo.Window
	session      *mygo.Session
	compactRules *mygo.ContentRules
	compact      bool
	view         *mygo.WebView
	viewSig      *ui.Signal[ui.NativeWebView]
	boundsSig    *ui.Signal[*Bounds]
	locateSeq    atomic.Int64
}

func NewReaderManager() *ReaderManager {
	return &ReaderManager{
		session:   mygo.NewSession(SessionName),
		compact:   true,
		viewSig:   ui.NewSignal[ui.NativeWebView](nil),
		boundsSig: ui.NewSignalFunc[*Bounds](nil, nil),
	}
}

func (m *ReaderManager) AttachWindow(win *mygo.Window) {
	m.mu.Lock()
	m.win = win
	m.mu.Unlock()
}

func (m *ReaderManager) runOnMainThread(win *mygo.Window, fn func()) {
	if win != nil {
		win.Update(fn)
		return
	}
	fn()
}

func (m *ReaderManager) ViewSignal() *ui.Signal[ui.NativeWebView] { return m.viewSig }
func (m *ReaderManager) BoundsSignal() *ui.Signal[*Bounds]        { return m.boundsSig }

func (m *ReaderManager) Open(win *mygo.Window, targetURL, highlightText string) error {
	seq := m.locateSeq.Add(1)
	m.mu.Lock()
	if win == nil {
		m.mu.Unlock()
		return fmt.Errorf("main window unavailable")
	}
	m.win = win
	var v *mygo.WebView
	var newlyCreated *mygo.WebView
	if m.view == nil {
		if m.compactRules == nil {
			if rules, err := mygo.CompileContentRules("weread-block-progress", CompactBlockRule); err == nil {
				m.compactRules = rules
			}
		}
		var initialRules []*mygo.ContentRules
		compact := m.compact
		if compact && m.compactRules != nil {
			initialRules = []*mygo.ContentRules{m.compactRules}
		}
		zoom := 1.0
		if compact {
			zoom = CompactZoom
		}
		created, err := win.NewWebView(mygo.WebViewOptions{
			URL: targetURL,
			Page: mygo.PageOptions{
				Session:      m.session,
				Untrusted:    true,
				ZoomFactor:   zoom,
				ContentRules: initialRules,
			},
		})
		if err != nil {
			m.mu.Unlock()
			return err
		}
		created.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
			if IsWeReadReaderURL(e.URL) {
				return
			}
			e.PreventDefault()
			if strings.HasPrefix(e.URL, "http://") || strings.HasPrefix(e.URL, "https://") {
				_ = mygo.Shell.OpenExternal(e.URL)
			}
		})
		m.view = created
		newlyCreated = created
		v = created
	} else {
		v = m.view
		_ = v.Page().LoadURL(targetURL)
	}
	m.mu.Unlock()

	if newlyCreated != nil {
		m.runOnMainThread(win, func() {
			m.viewSig.Set(newlyCreated)
		})
	}

	go m.postOpenLocate(v, seq, strings.TrimSpace(highlightText))
	return nil
}

func (m *ReaderManager) postOpenLocate(v *mygo.WebView, seq int64, highlightText string) {
	if v == nil {
		return
	}
	// Give the page a moment to commit the new URL before probing DOM.
	time.Sleep(600 * time.Millisecond)
	if m.locateSeq.Load() != seq {
		return
	}
	if !m.HasWebLogin() {
		m.showNotice(v, "登录一次即可，登录状态只保存在本机，可在设置中退出。", "知道了")
		return
	}
	if highlightText == "" {
		return
	}
	m.showNotice(v, "正在定位划线", "停止")
	defer func() {
		if m.locateSeq.Load() == seq {
			m.clearNotice(v)
		}
	}()

	// Temporarily shift .readerControls inside viewport in compact mode so the note button is visible.
	_, _ = v.Page().Eval(`(() => {
		let st = document.getElementById('yomitomo-locate-css');
		if (!st) {
			st = document.createElement('style');
			st.id = 'yomitomo-locate-css';
			st.textContent = '.readerControls { left: auto !important; right: 12px !important; margin-left: 0 !important; }';
			document.head?.appendChild(st);
		}
	})()`)
	defer func() {
		_, _ = v.Page().Eval(`document.getElementById('yomitomo-locate-css')?.remove()`)
	}()

	// Poll up to 10s for note panel button and click via synthetic pointer + mouse events.
	deadline := time.Now().Add(10 * time.Second)
	openedPanel := false
	for time.Now().Before(deadline) {
		if m.locateSeq.Load() != seq || !m.noticeVisible(v) {
			return
		}
		res, _ := v.Page().Eval(`(() => {
			if (document.querySelector('.wr_reader_note_panel_item_cell_wrapper')) return 'open';
			const btn = document.querySelector('.readerControls_item.wr_note');
			if (!btn) return 'wait';
			const r = btn.getBoundingClientRect();
			if (r.width === 0 || r.height === 0) return 'wait';
			const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
			for (const t of ['pointerdown','mousedown','pointerup','mouseup','click']) {
				btn.dispatchEvent(new MouseEvent(t, { bubbles: true, cancelable: true, view: window, clientX: cx, clientY: cy }));
			}
			return 'clicked';
		})()`)
		if s, _ := res.(string); s == "open" || s == "clicked" {
			openedPanel = true
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if !openedPanel {
		return
	}

	// Poll up to 5s for the matching note entry and click it.
	entryDeadline := time.Now().Add(5 * time.Second)
	targetJSON, _ := json.Marshal(highlightText)
	script := fmt.Sprintf(`(() => {
		const normalize = (val) => String(val || '').replace(/[\s\u200b-\u200d\ufeff]/g, '').replace(/[“”„‟]/g, '"').replace(/[‘’]/g, "'");
		const target = normalize(%s);
		const entries = Array.from(document.querySelectorAll('.wr_reader_note_panel_item_cell_wrapper')).filter(e => e.getBoundingClientRect().height > 0);
		if (entries.length === 0) return 'pending';
		const texts = entries.map(e => normalize(e.textContent));
		let matches = entries.filter((_, i) => texts[i] === target);
		if (matches.length === 0) matches = entries.filter((_, i) => texts[i].includes(target));
		if (matches.length !== 1) return 'missing';
		const el = matches[0];
		el.scrollIntoView({ block: 'center' });
		const r = el.getBoundingClientRect();
		const cx = r.left + r.width / 2, cy = r.top + r.height / 2;
		for (const t of ['pointerdown','mousedown','pointerup','mouseup','click']) {
			el.dispatchEvent(new MouseEvent(t, { bubbles: true, cancelable: true, view: window, clientX: cx, clientY: cy }));
		}
		return 'found';
	})()`, string(targetJSON))

	for time.Now().Before(entryDeadline) {
		if m.locateSeq.Load() != seq || !m.noticeVisible(v) {
			return
		}
		res, _ := v.Page().Eval(script)
		if s, _ := res.(string); s == "found" || s == "missing" {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func (m *ReaderManager) showNotice(v *mygo.WebView, text, actionLabel string) {
	tJSON, _ := json.Marshal(text)
	aJSON, _ := json.Marshal(actionLabel)
	_, _ = v.Page().Eval(fmt.Sprintf(`(() => {
		const id = 'yomitomo-reader-notice';
		document.getElementById(id)?.remove();
		const host = document.createElement('div');
		host.id = id;
		const root = host.attachShadow({ mode: 'closed' });
		const style = document.createElement('style');
		style.textContent = ":host{all:initial}.notice{position:fixed;top:16px;left:50%%;z-index:2147483647;transform:translateX(-50%%);display:flex;align-items:center;gap:10px;padding:6px 6px 6px 14px;border:1px solid rgba(28,26,23,.13);border-radius:9999px;background:linear-gradient(180deg,#fff,#fbfaf7);color:#1c1a17;box-shadow:0 12px 28px -8px rgba(28,26,23,.2);font:13px/20px 'PingFang SC',system-ui,sans-serif}button{height:26px;padding:0 10px;border:0;border-radius:9999px;background:transparent;color:#68635b;font:500 12px/16px inherit;cursor:pointer}button:hover{background:#efede8;color:#1c1a17}";
		const box = document.createElement('div');
		box.className = 'notice';
		const span = document.createElement('span');
		span.textContent = %s;
		const btn = document.createElement('button');
		btn.type = 'button';
		btn.textContent = %s;
		btn.addEventListener('click', () => host.remove());
		box.append(span, btn);
		root.append(style, box);
		document.documentElement.append(host);
	})()`, string(tJSON), string(aJSON)))
}

func (m *ReaderManager) clearNotice(v *mygo.WebView) {
	_, _ = v.Page().Eval(`document.getElementById('yomitomo-reader-notice')?.remove()`)
}

func (m *ReaderManager) noticeVisible(v *mygo.WebView) bool {
	res, err := v.Page().Eval(`document.getElementById('yomitomo-reader-notice') !== null`)
	if err != nil {
		return false
	}
	b, _ := res.(bool)
	return b
}

func (m *ReaderManager) SetBounds(b *Bounds) {
	m.mu.Lock()
	win := m.win
	v := m.view
	rules := m.compactRules
	// Window.Update posts a later frame. Open needs the mode immediately,
	// before the first request can leave the embedded reader.
	m.compact = b == nil || b.Compact
	m.mu.Unlock()

	m.runOnMainThread(win, func() {
		m.boundsSig.Set(b)
	})
	if v == nil || b == nil {
		return
	}
	if b.Compact {
		v.Page().SetZoomFactor(CompactZoom)
		if rules != nil {
			v.Page().SetContentRules(rules)
		}
	} else {
		v.Page().SetZoomFactor(1.0)
		v.Page().SetContentRules()
	}
}

func (m *ReaderManager) TurnPage(direction string) {
	m.mu.Lock()
	v := m.view
	m.mu.Unlock()
	if v == nil {
		return
	}
	key := "ArrowRight"
	code := 39
	if direction == "left" {
		key = "ArrowLeft"
		code = 37
	}
	_, _ = v.Page().Eval(fmt.Sprintf(
		`window.dispatchEvent(new KeyboardEvent('keydown', { key: %q, code: %q, keyCode: %d, which: %d, bubbles: true }))`,
		key, key, code, code,
	))
}

func (m *ReaderManager) Close() {
	m.locateSeq.Add(1)
	m.mu.Lock()
	win := m.win
	v := m.view
	m.view = nil
	m.compact = true
	m.mu.Unlock()
	m.runOnMainThread(win, func() {
		m.boundsSig.Set(nil)
		m.viewSig.Set(nil)
	})
	if v != nil {
		v.Destroy()
	}
}

func (m *ReaderManager) HasWebLogin() bool {
	if m.session == nil {
		return false
	}
	cookies, err := m.session.Cookies.List(mygo.CookieFilter{
		URL:  OriginURL,
		Name: "wr_vid",
	})
	return err == nil && len(cookies) > 0
}

func (m *ReaderManager) ClearWebLogin() error {
	m.Close()
	if m.session == nil {
		return nil
	}
	return m.session.ClearData(mygo.SiteDataAll)
}

var digitsOnlyRegexp = regexp.MustCompile(`^\d+$`)

// BuildOpenURL builds either a WeRead web reader URL or native deeplink URL.
func BuildOpenURL(target OpenTarget, method string) string {
	if method != "deeplink" {
		webBookID := buildWeReadWebBookID(target.BookID)
		webReaderID := webBookID
		if target.ChapterUID != nil {
			webReaderID = webBookID + "k" + buildWeReadWebBookID(strconv.Itoa(*target.ChapterUID))
		}
		return OriginURL + "web/reader/" + url.PathEscape(webReaderID)
	}
	if target.ChapterUID != nil && target.Range != "" {
		parts := strings.SplitN(target.Range, "-", 2)
		q := url.Values{}
		q.Set("bookId", target.BookID)
		q.Set("chapterUid", strconv.Itoa(*target.ChapterUID))
		if len(parts) > 0 && parts[0] != "" {
			q.Set("rangeStart", parts[0])
		}
		if len(parts) > 1 && parts[1] != "" {
			q.Set("rangeEnd", parts[1])
		}
		if target.UserVID != nil {
			q.Set("userVid", strconv.FormatInt(*target.UserVID, 10))
		}
		return "weread://bestbookmark?" + q.Encode()
	}
	q := url.Values{}
	q.Set("bId", target.BookID)
	if target.ChapterUID != nil {
		q.Set("chapterUid", strconv.Itoa(*target.ChapterUID))
	}
	return "weread://reading?" + q.Encode()
}

func IsWeReadReaderURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return u.Scheme == "https" && strings.EqualFold(u.Hostname(), "weread.qq.com") && u.Port() == ""
}

func buildWeReadWebBookID(bookID string) string {
	digest := md5Hex(bookID)
	kind, segs := transformWeReadBookID(bookID)
	var sb strings.Builder
	sb.WriteString(digest[:3])
	sb.WriteString(kind)
	sb.WriteByte('2')
	sb.WriteString(digest[len(digest)-2:])
	for i, seg := range segs {
		fmt.Fprintf(&sb, "%02x%s", len(seg), seg)
		if i < len(segs)-1 {
			sb.WriteByte('g')
		}
	}
	res := sb.String()
	if len(res) < 20 {
		res += digest[:20-len(res)]
	}
	return res + md5Hex(res)[:3]
}

func transformWeReadBookID(bookID string) (string, []string) {
	if digitsOnlyRegexp.MatchString(bookID) {
		var segs []string
		for i := 0; i < len(bookID); i += 9 {
			end := i + 9
			if end > len(bookID) {
				end = len(bookID)
			}
			n, _ := strconv.ParseInt(bookID[i:end], 10, 64)
			segs = append(segs, strconv.FormatInt(n, 16))
		}
		return "3", segs
	}
	var hexID strings.Builder
	for _, r := range bookID {
		fmt.Fprintf(&hexID, "%x", r)
	}
	return "4", []string{hexID.String()}
}

func md5Hex(v string) string {
	sum := md5.Sum([]byte(v))
	return hex.EncodeToString(sum[:])
}

// ── WeRead Agent Gateway Client ─────────────────────────────────────────────

func TestConnection(ctx context.Context, apiKey string) error {
	return DefaultClient().TestConnection(ctx, apiKey)
}

func (c *Client) TestConnection(ctx context.Context, apiKey string) error {
	resp, err := c.gatewayRequest(ctx, apiKey, "/user/notebooks", map[string]any{"count": 1})
	if err != nil {
		return err
	}
	if _, ok := resp["books"].([]any); !ok {
		return fmt.Errorf("/user/notebooks.books missing")
	}
	return nil
}

func FetchNotebooks(ctx context.Context, apiKey string) ([]store.WeReadBookRecord, error) {
	return DefaultClient().FetchNotebooks(ctx, apiKey)
}

func (c *Client) FetchNotebooks(ctx context.Context, apiKey string) ([]store.WeReadBookRecord, error) {
	var books []store.WeReadBookRecord
	seen := map[string]bool{}
	var lastSort *int

	for page := 0; page < 50; page++ {
		params := map[string]any{"count": 100}
		if lastSort != nil {
			params["lastSort"] = *lastSort
		}
		resp, err := c.gatewayRequest(ctx, apiKey, "/user/notebooks", params)
		if err != nil {
			return nil, err
		}
		rawBooks, ok := resp["books"].([]any)
		if !ok {
			return nil, fmt.Errorf("/user/notebooks.books must be an array")
		}
		for _, item := range rawBooks {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			rec := parseNotebookBook(m)
			if rec.BookID == "" || seen[rec.BookID] {
				continue
			}
			seen[rec.BookID] = true
			books = append(books, rec)
		}
		hasMore := intVal(resp["hasMore"]) == 1
		if !hasMore {
			sort.Slice(books, func(i, j int) bool {
				li := bookSortKey(books[i])
				lj := bookSortKey(books[j])
				if li != lj {
					return li > lj
				}
				return books[i].UpdatedAt > books[j].UpdatedAt
			})
			return books, nil
		}
		if len(books) == 0 || books[len(books)-1].Sort == nil {
			return nil, fmt.Errorf("incomplete notebooks pagination cursor")
		}
		nextSort := *books[len(books)-1].Sort
		if lastSort != nil && nextSort == *lastSort {
			return nil, fmt.Errorf("stalled notebooks pagination cursor")
		}
		lastSort = &nextSort
	}
	return nil, fmt.Errorf("notebooks pagination exceeds 50 pages")
}

func FetchBookDetail(ctx context.Context, apiKey, bookID string) (*store.WeReadBookDetail, error) {
	return DefaultClient().FetchBookDetail(ctx, apiKey, bookID)
}

func (c *Client) FetchBookDetail(ctx context.Context, apiKey, bookID string) (*store.WeReadBookDetail, error) {
	detailCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		infoResp, chapResp, progResp, bmResp map[string]any
		rawThoughts                          []map[string]any
		errMu                                sync.Mutex
		firstErr                             error
		wg                                   sync.WaitGroup
	)
	recordErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
		cancel()
	}

	wg.Add(5)
	go func() {
		defer wg.Done()
		var err error
		infoResp, err = c.gatewayRequest(detailCtx, apiKey, "/book/info", map[string]any{"bookId": bookID})
		recordErr(err)
	}()
	go func() {
		defer wg.Done()
		var err error
		chapResp, err = c.gatewayRequest(detailCtx, apiKey, "/book/chapterinfo", map[string]any{"bookId": bookID})
		recordErr(err)
	}()
	go func() {
		defer wg.Done()
		var err error
		progResp, err = c.gatewayRequest(detailCtx, apiKey, "/book/getprogress", map[string]any{"bookId": bookID})
		recordErr(err)
	}()
	go func() {
		defer wg.Done()
		var err error
		bmResp, err = c.gatewayRequest(detailCtx, apiKey, "/book/bookmarklist", map[string]any{"bookId": bookID})
		recordErr(err)
	}()
	go func() {
		defer wg.Done()
		var err error
		rawThoughts, err = c.fetchBookThoughts(detailCtx, apiKey, bookID)
		recordErr(err)
	}()
	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	rawChaps, _ := chapResp["chapters"].([]any)
	chapters := make([]store.WeReadChapterRecord, 0, len(rawChaps))
	chapIdxByUID := map[int]int{}
	for _, it := range rawChaps {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		uid := intVal(m["chapterUid"])
		idx := intVal(m["chapterIdx"])
		lvl := intVal(m["level"])
		if lvl == 0 {
			lvl = 1
		}
		title := strVal(m["title"])
		if title == "" {
			title = "未命名章节"
		}
		chapIdxByUID[uid] = idx
		chapters = append(chapters, store.WeReadChapterRecord{
			BookID:     bookID,
			ChapterUID: uid,
			ChapterIdx: idx,
			Title:      title,
			Level:      lvl,
			WordCount:  optIntPtr(m["wordCount"]),
		})
	}

	rawBMs, _ := bmResp["updated"].([]any)
	highlights := make([]store.WeReadHighlightRecord, 0, len(rawBMs))
	for _, it := range rawBMs {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		uid := intVal(m["chapterUid"])
		rng := strVal(m["range"])
		mark := strVal(m["markText"])
		if uid == 0 || rng == "" || strings.TrimSpace(mark) == "" {
			continue
		}
		bmID := strVal(m["bookmarkId"])
		if bmID == "" {
			bmID = fmt.Sprintf("%s:%d:%s", bookID, uid, rng)
		}
		var cIdx *int
		if idx, ok := chapIdxByUID[uid]; ok {
			v := idx
			cIdx = &v
		}
		highlights = append(highlights, store.WeReadHighlightRecord{
			BookmarkID: bmID,
			BookID:     nonEmpty(strVal(m["bookId"]), bookID),
			ChapterUID: uid,
			ChapterIdx: cIdx,
			Range:      rng,
			MarkText:   mark,
			ColorStyle: optIntPtr(m["colorStyle"]),
			CreateTime: int64Val(m["createTime"]),
		})
	}

	thoughts := make([]store.WeReadThoughtRecord, 0, len(rawThoughts))
	for _, item := range rawThoughts {
		rev, _ := item["review"].(map[string]any)
		if rev == nil {
			rev = item
		}
		uidPtr := optIntPtr(rev["chapterUid"])
		rng := strVal(rev["range"])
		abs := strVal(rev["abstract"])
		content := nonEmpty(strVal(rev["content"]), strVal(rev["htmlContent"]))
		if uidPtr == nil || rng == "" || (strings.TrimSpace(abs) == "" && strings.TrimSpace(content) == "") {
			continue
		}
		var cIdx *int
		if idx, ok := chapIdxByUID[*uidPtr]; ok {
			v := idx
			cIdx = &v
		}
		var authorJSON json.RawMessage
		if authorMap, ok := rev["author"].(map[string]any); ok {
			authorJSON, _ = json.Marshal(authorMap)
		}
		thoughts = append(thoughts, store.WeReadThoughtRecord{
			ReviewID:    nonEmpty(strVal(rev["reviewId"]), strVal(item["reviewId"])),
			BookID:      nonEmpty(strVal(rev["bookId"]), bookID),
			UserVID:     optInt64Ptr(rev["userVid"]),
			Author:      authorJSON,
			ChapterUID:  uidPtr,
			ChapterIdx:  cIdx,
			ChapterName: strVal(rev["chapterName"]),
			Range:       rng,
			Abstract:    abs,
			Content:     content,
			CreateTime:  int64Val(rev["createTime"]),
		})
	}

	book := parseNotebookBook(map[string]any{"bookId": bookID, "book": infoResp})
	if progBook, ok := progResp["book"].(map[string]any); ok {
		book.ReadingProgress = intVal(progBook["progress"])
		book.CurrentChapterUID = optIntPtr(progBook["chapterUid"])
		book.CurrentChapterOffset = optIntPtr(progBook["chapterOffset"])
		book.ReadingTime = optIntPtr(progBook["readingTime"])
		book.RecordReadingTime = optIntPtr(progBook["recordReadingTime"])
		book.LastReadAt = optInt64Ptr(progBook["updateTime"])
	}
	book.ReviewCount = len(thoughts)
	book.NoteCount = len(highlights)
	book.BookmarkCount = len(highlights)

	return &store.WeReadBookDetail{
		Book:       book,
		Chapters:   chapters,
		Highlights: highlights,
		Thoughts:   thoughts,
	}, nil
}

func HasNoNotes(b store.WeReadBookRecord) bool {
	return b.NoteCount <= 0 && b.ReviewCount <= 0 && b.BookmarkCount <= 0
}

func IsBookUnchanged(nb, prev store.WeReadBookRecord) bool {
	if nb.BookID == "" || nb.BookID != prev.BookID {
		return false
	}
	// Sort is WeRead's per-book activity timestamp; absent sort cannot prove unchanged state.
	if nb.Sort == nil || prev.Sort == nil || *nb.Sort != *prev.Sort {
		return false
	}
	if !intPtrEqual(nb.MarkedStatus, prev.MarkedStatus) {
		return false
	}
	if nb.ReviewCount != prev.ReviewCount {
		return false
	}
	// /user/notebooks may populate noteCount, bookmarkCount, or both; only compare fields present.
	switch {
	case nb.NoteCount > 0 && nb.BookmarkCount > 0:
		if nb.NoteCount != prev.NoteCount || nb.BookmarkCount != prev.BookmarkCount {
			return false
		}
	case nb.NoteCount > 0:
		if nb.NoteCount != prev.NoteCount {
			return false
		}
	case nb.BookmarkCount > 0:
		if nb.BookmarkCount != prev.BookmarkCount {
			return false
		}
	default:
		if prev.NoteCount != 0 || prev.BookmarkCount != 0 {
			return false
		}
	}
	if nb.ReadingProgress > 0 && nb.ReadingProgress != prev.ReadingProgress {
		return false
	}
	if nb.Title != "" && nb.Title != "未命名书籍" && nb.Title != prev.Title {
		return false
	}
	if nb.Author != "" && nb.Author != prev.Author {
		return false
	}
	if nb.Cover != "" && prev.Cover == "" {
		return false
	}
	if nb.Intro != "" && prev.Intro == "" {
		return false
	}
	return prev.NoteCount+prev.ReviewCount+prev.BookmarkCount > 0
}

func intPtrEqual(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// SyncAllDetails fetches full details for all non-empty notebook books with bounded concurrency (3).
func SyncAllDetails(ctx context.Context, apiKey string, books []store.WeReadBookRecord) ([]store.WeReadBookDetail, error) {
	return DefaultClient().SyncAllDetails(ctx, apiKey, books)
}

func (c *Client) SyncAllDetails(ctx context.Context, apiKey string, books []store.WeReadBookRecord) ([]store.WeReadBookDetail, error) {
	res, err := c.SyncIncremental(ctx, apiKey, books, nil)
	if err != nil {
		return nil, err
	}
	return res.Details, nil
}

// SyncIncremental skips zero-note books and unchanged books present in existing,
// fetching only new or changed books with bounded concurrency and fail-fast cancellation.
func SyncIncremental(ctx context.Context, apiKey string, books []store.WeReadBookRecord, existing map[string]store.WeReadBookRecord) (SyncResult, error) {
	return DefaultClient().SyncIncremental(ctx, apiKey, books, existing)
}

func (c *Client) SyncIncremental(ctx context.Context, apiKey string, books []store.WeReadBookRecord, existing map[string]store.WeReadBookRecord) (SyncResult, error) {
	var (
		res     SyncResult
		toFetch []store.WeReadBookRecord
		keptIDs []string
	)
	for _, nb := range books {
		if HasNoNotes(nb) {
			res.SkippedEmpty++
			continue
		}
		if len(existing) > 0 {
			if prev, ok := existing[nb.BookID]; ok && IsBookUnchanged(nb, prev) {
				res.SkippedUnchanged++
				keptIDs = append(keptIDs, nb.BookID)
				continue
			}
		}
		toFetch = append(toFetch, nb)
	}

	if len(toFetch) == 0 {
		res.AuthoritativeIDs = keptIDs
		return res, ctx.Err()
	}

	syncCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		errMu    sync.Mutex
		firstErr error
	)
	recordErr := func(err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		errMu.Unlock()
		cancel()
	}

	fetched := make([]*store.WeReadBookDetail, len(toFetch))
	jobs := make(chan int, len(toFetch))
	for i := range toFetch {
		jobs <- i
	}
	close(jobs)

	workers := min(SyncConcurrency, len(toFetch))
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for {
				if syncCtx.Err() != nil {
					return
				}
				var idx int
				var ok bool
				select {
				case <-syncCtx.Done():
					return
				case idx, ok = <-jobs:
					if !ok {
						return
					}
				}
				if syncCtx.Err() != nil {
					return
				}
				nb := toFetch[idx]
				d, err := c.FetchBookDetail(syncCtx, apiKey, nb.BookID)
				if err != nil {
					recordErr(err)
					return
				}
				if d.Book.Cover == "" {
					d.Book.Cover = nb.Cover
				}
				if d.Book.Intro == "" {
					d.Book.Intro = nb.Intro
				}
				d.Book.MarkedStatus = nb.MarkedStatus
				d.Book.Sort = nb.Sort
				d.Book.SyncedAt = nb.SyncedAt
				d.Book.UpdatedAt = nb.UpdatedAt
				fetched[idx] = d
			}
		}()
	}
	wg.Wait()

	if firstErr != nil {
		return SyncResult{}, firstErr
	}
	if err := ctx.Err(); err != nil {
		return SyncResult{}, err
	}

	res.Details = make([]store.WeReadBookDetail, 0, len(toFetch))
	res.AuthoritativeIDs = make([]string, 0, len(keptIDs)+len(toFetch))
	res.AuthoritativeIDs = append(res.AuthoritativeIDs, keptIDs...)
	for _, d := range fetched {
		if d != nil && len(d.Highlights)+len(d.Thoughts) > 0 {
			res.Details = append(res.Details, *d)
			res.AuthoritativeIDs = append(res.AuthoritativeIDs, d.Book.BookID)
		}
	}
	return res, nil
}

func FetchReadingStats(ctx context.Context, apiKey, mode string, baseTimeSec *int64) (json.RawMessage, error) {
	return DefaultClient().FetchReadingStats(ctx, apiKey, mode, baseTimeSec)
}

func (c *Client) FetchReadingStats(ctx context.Context, apiKey, mode string, baseTimeSec *int64) (json.RawMessage, error) {
	params := map[string]any{"mode": mode}
	if mode != "overall" && baseTimeSec != nil {
		params["baseTime"] = *baseTimeSec
	}
	resp, err := c.gatewayRequest(ctx, apiKey, "/readdata/detail", params)
	if err != nil {
		return nil, err
	}
	stats := map[string]any{
		"mode":          mode,
		"totalReadTime": intVal(resp["totalReadTime"]),
		"readStat":      parseReadStatItems(resp["readStat"]),
		"readTimes":     parseNumberMap(resp["readTimes"]),
		"readLongest":   parseReadLongestBooks(resp["readLongest"]),
	}
	for _, k := range []string{"readDays", "dayAverageReadTime", "compare", "readRate", "wrReadTime", "wrListenTime", "authorCount", "registTime"} {
		if v := optInt64Ptr(resp[k]); v != nil {
			stats[k] = *v
		}
	}
	if v := strVal(resp["preferCategoryWord"]); v != "" {
		stats["preferCategoryWord"] = v
	}
	if v := strVal(resp["preferTimeWord"]); v != "" {
		stats["preferTimeWord"] = v
	}
	if arr, ok := resp["preferTime"].([]any); ok {
		var nums []int64
		for _, item := range arr {
			if n := optInt64Ptr(item); n != nil {
				nums = append(nums, *n)
			}
		}
		if len(nums) > 0 {
			stats["preferTime"] = nums
		}
	}
	b, err := json.Marshal(stats)
	return json.RawMessage(b), err
}

func StatsPeriodStart(mode string, baseTimeSec *int64) int64 {
	if mode == "overall" {
		return 0
	}
	t := time.Now()
	if baseTimeSec != nil && *baseTimeSec > 0 {
		t = time.Unix(*baseTimeSec, 0)
	}
	loc := t.Location()
	switch mode {
	case "weekly":
		wd := int(t.Weekday())
		if wd == 0 {
			wd = 7
		}
		mon := t.AddDate(0, 0, -(wd - 1))
		return time.Date(mon.Year(), mon.Month(), mon.Day(), 0, 0, 0, 0, loc).Unix()
	case "monthly":
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc).Unix()
	case "annually":
		return time.Date(t.Year(), time.January, 1, 0, 0, 0, 0, loc).Unix()
	default:
		return 0
	}
}

func (c *Client) fetchBookThoughts(ctx context.Context, apiKey, bookID string) ([]map[string]any, error) {
	var all []map[string]any
	var syncKey *int64
	for page := 0; page < 50; page++ {
		params := map[string]any{"bookid": bookID, "count": 100}
		if syncKey != nil {
			params["synckey"] = *syncKey
		}
		resp, err := c.gatewayRequest(ctx, apiKey, "/review/list/mine", params)
		if err != nil {
			return nil, err
		}
		raw, _ := resp["reviews"].([]any)
		for _, item := range raw {
			if m, ok := item.(map[string]any); ok {
				all = append(all, m)
			}
		}
		if intVal(resp["hasMore"]) != 1 {
			return all, nil
		}
		nextKey := optInt64Ptr(resp["synckey"])
		if nextKey == nil || (syncKey != nil && *nextKey == *syncKey) {
			return all, nil
		}
		syncKey = nextKey
	}
	return all, nil
}

func (c *Client) gatewayRequest(ctx context.Context, apiKey, apiName string, params map[string]any) (map[string]any, error) {
	ver := c.currentSkillVersion()

	data, err := c.postGateway(ctx, apiKey, apiName, params, ver)
	if err != nil {
		return nil, err
	}
	if upInfo, ok := data["upgrade_info"].(map[string]any); ok {
		if latest := strVal(upInfo["latest_version"]); latest != "" && latest != ver {
			c.setSkillVersion(latest)
			data, err = c.postGateway(ctx, apiKey, apiName, params, latest)
			if err != nil {
				return nil, err
			}
		}
		if up2, ok := data["upgrade_info"].(map[string]any); ok {
			return nil, fmt.Errorf("%s", nonEmpty(strVal(up2["message"]), "WeRead API version needs upgrade"))
		}
	}
	if code := intVal(data["errcode"]); code != 0 {
		return nil, fmt.Errorf("WeRead API error %d: %s", code, strVal(data["errmsg"]))
	}
	return data, nil
}

func (c *Client) postGateway(ctx context.Context, apiKey, apiName string, params map[string]any, version string) (map[string]any, error) {
	payload := map[string]any{
		"api_name":      apiName,
		"skill_version": version,
	}
	for k, v := range params {
		payload[k] = v
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.gatewayURL(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("WeRead HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	return parsed, nil
}

func parseNotebookBook(item map[string]any) store.WeReadBookRecord {
	book, _ := item["book"].(map[string]any)
	if book == nil {
		book = item
	}
	now := store.NowISO()
	title := strVal(book["title"])
	if title == "" {
		title = "未命名书籍"
	}
	return store.WeReadBookRecord{
		BookID:          nonEmpty(strVal(item["bookId"]), strVal(book["bookId"])),
		Title:           title,
		Author:          strVal(book["author"]),
		Cover:           strVal(book["cover"]),
		Intro:           strVal(book["intro"]),
		ReviewCount:     intVal(item["reviewCount"]),
		NoteCount:       intVal(item["noteCount"]),
		BookmarkCount:   intVal(item["bookmarkCount"]),
		ReadingProgress: intVal(item["readingProgress"]),
		MarkedStatus:    optIntPtr(item["markedStatus"]),
		Sort:            optIntPtr(item["sort"]),
		SyncedAt:        now,
		UpdatedAt:       now,
	}
}

func bookSortKey(b store.WeReadBookRecord) int64 {
	if b.LastReadAt != nil && *b.LastReadAt > 0 {
		return *b.LastReadAt
	}
	if b.Sort != nil {
		return int64(*b.Sort)
	}
	return 0
}

func parseReadStatItems(v any) []map[string]any {
	arr, _ := v.([]any)
	out := make([]map[string]any, 0, len(arr))
	for _, it := range arr {
		if m, ok := it.(map[string]any); ok {
			out = append(out, map[string]any{"stat": strVal(m["stat"]), "counts": strVal(m["counts"])})
		}
	}
	return out
}

func parseNumberMap(v any) map[string]int64 {
	m, _ := v.(map[string]any)
	out := map[string]int64{}
	for k, val := range m {
		if n := optInt64Ptr(val); n != nil {
			out[k] = *n
		}
	}
	return out
}

func parseReadLongestBooks(v any) []map[string]any {
	arr, _ := v.([]any)
	out := make([]map[string]any, 0, len(arr))
	for _, it := range arr {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		nested, _ := m["book"].(map[string]any)
		if nested == nil {
			nested, _ = m["bookInfo"].(map[string]any)
		}
		if nested == nil {
			nested, _ = m["albumInfo"].(map[string]any)
		}
		entry := map[string]any{}
		if id := nonEmpty(strVal(m["bookId"]), mapStr(nested, "bookId")); id != "" {
			entry["bookId"] = id
		}
		if title := nonEmpty(strVal(m["title"]), mapStr(nested, "title")); title != "" {
			entry["title"] = title
		}
		if author := nonEmpty(strVal(m["author"]), mapStr(nested, "author")); author != "" {
			entry["author"] = author
		}
		if cover := nonEmpty(strVal(m["cover"]), mapStr(nested, "cover")); cover != "" {
			entry["cover"] = cover
		}
		if rt := optInt64Ptr(m["readTime"]); rt != nil {
			entry["readTime"] = *rt
		}
		if ft := optInt64Ptr(m["finishReadingTime"]); ft != nil {
			entry["finishReadingTime"] = *ft
		}
		out = append(out, entry)
	}
	return out
}

func mapStr(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	return strVal(m[key])
}

func nonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func strVal(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func intVal(v any) int {
	return int(int64Val(v))
}

func int64Val(v any) int64 {
	if p := optInt64Ptr(v); p != nil {
		return *p
	}
	return 0
}

func optIntPtr(v any) *int {
	p := optInt64Ptr(v)
	if p == nil {
		return nil
	}
	i := int(*p)
	return &i
}

func optInt64Ptr(v any) *int64 {
	switch x := v.(type) {
	case float64:
		i := int64(x)
		return &i
	case int64:
		i := x
		return &i
	case int:
		i := int64(x)
		return &i
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return &n
		}
	case string:
		if n, err := strconv.ParseInt(x, 10, 64); err == nil {
			return &n
		}
	}
	return nil
}
