package host

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/store"
	"github.com/xingkaixin/yomitomo/apps/desktop-mygo/internal/weread"
)

const wereadAPIKeyRef = "weread:default:apiKey"

func (h *Host) dispatchWindowsAndWeRead(ctx context.Context, channel string, args []json.RawMessage) (any, error) {
	switch channel {
	// ── Annotation Discussion & Sedimentation Windows ───────────────────────
	case "annotation-discussion:open":
		input, err := decodeArg[struct {
			ArticleID    string  `json:"articleId"`
			AnnotationID string  `json:"annotationId"`
			ThoughtDraft *string `json:"thoughtDraft"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.openAnnotationWindow("annotation-discussion", input.ArticleID, input.AnnotationID, input.ThoughtDraft, 960, 720, 720, 520)

	case "annotation-sedimentation:open":
		input, err := decodeArg[struct {
			ArticleID    string `json:"articleId"`
			AnnotationID string `json:"annotationId"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.openAnnotationWindow("annotation-sedimentation", input.ArticleID, input.AnnotationID, nil, 900, 720, 720, 560)

	case "annotation-discussion:close-article":
		input, _ := decodeArg[struct {
			ArticleID string `json:"articleId"`
		}](args, 0)
		closed := h.closeArticleAnnotationWindows(input.ArticleID)
		return map[string]any{"closed": closed}, nil

	case "annotation-discussion:transition-response":
		resp, err := decodeArg[discussionTransitionResponse](args, 0)
		if err != nil {
			return nil, err
		}
		h.handleDiscussionTransitionResponse(resp)
		return nil, nil

	case "annotation-discussion:find-related":
		if entry := h.findAnnotationWindowByCaller(ctx); entry != nil {
			h.emitMain(evAnnFindRelated, map[string]any{
				"articleId":    entry.articleID,
				"annotationId": entry.annotationID,
			})
		}
		return nil, nil

	case "annotation-discussion:consume-thought-draft":
		if entry := h.findAnnotationWindowByCaller(ctx); entry != nil {
			h.mu.Lock()
			draft := entry.pendingDraft
			entry.pendingDraft = nil
			h.mu.Unlock()
			if draft != nil {
				return *draft, nil
			}
		}
		return nil, nil

	case "annotation-sedimentation:commit":
		input, _ := decodeArg[struct {
			ArticleID    string `json:"articleId"`
			AnnotationID string `json:"annotationId"`
			Distillation any    `json:"distillation"`
			Transition   string `json:"transition"`
		}](args, 0)
		var rawPayload map[string]any
		if len(args) > 0 {
			_ = json.Unmarshal(args[0], &rawPayload)
		}
		callerWin := mygo.CallerWindow(ctx)
		closed := 0
		minimized := 0
		var toClose []*mygo.Window
		var toMinimizeEntries []*annotationWindowEntry
		h.mu.Lock()
		for k, entry := range h.annWindows {
			if entry.window == nil || entry.window == callerWin {
				continue
			}
			if entry.route == "annotation-discussion" && entry.articleID == input.ArticleID && entry.annotationID == input.AnnotationID {
				toClose = append(toClose, entry.window)
				delete(h.annWindows, k)
				closed++
			} else if entry.articleID == input.ArticleID {
				toMinimizeEntries = append(toMinimizeEntries, entry)
				minimized++
			}
		}
		mainWin := h.mainWin
		h.mu.Unlock()
		for _, w := range toClose {
			w.Close()
		}
		for _, entry := range toMinimizeEntries {
			if entry.route == "annotation-discussion" {
				go h.transitionDiscussionWindow(entry, "minimize")
			} else if entry.window != nil {
				entry.window.Minimize()
			}
		}
		h.broadcastAll(evAnnDistillCommitted, rawPayload)
		if mainWin != nil {
			mainWin.Show()
			mainWin.Focus()
		}
		if callerWin != nil && callerWin != mainWin {
			go callerWin.Close()
		}
		return map[string]any{"closed": closed, "minimized": minimized}, nil

	// ── WeRead ──────────────────────────────────────────────────────────────
	case "weread:get-settings":
		cfg, _, err := h.store.ReadWeReadSettings(ctx)
		return cfg, err

	case "weread:get-state":
		return h.store.ReadWeReadState(ctx)

	case "weread:read-api-key":
		_, keyRef, _ := h.store.ReadWeReadSettings(ctx)
		if keyRef == "" {
			return "", nil
		}
		val, _, _ := h.vault.Get(keyRef)
		return val, nil

	case "weread:save-settings":
		input, err := decodeArg[struct {
			APIKey     *string `json:"apiKey"`
			OpenMethod *string `json:"openMethod"`
			SyncMode   *string `json:"syncMode"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		cur, keyRef, _ := h.store.ReadWeReadSettings(ctx)
		openMethod := cur.OpenMethod
		if input.OpenMethod != nil && *input.OpenMethod != "" {
			openMethod = *input.OpenMethod
		}
		syncMode := cur.SyncMode
		if input.SyncMode != nil && *input.SyncMode != "" {
			syncMode = *input.SyncMode
		}
		if input.APIKey != nil {
			trimmed := strings.TrimSpace(*input.APIKey)
			if trimmed == "" {
				if keyRef != "" {
					_ = h.vault.Delete(keyRef)
				}
				keyRef = ""
			} else {
				keyRef = wereadAPIKeyRef
				if err := h.vault.Set(keyRef, trimmed); err != nil {
					return nil, err
				}
			}
		}
		if err := h.store.SaveWeReadAccount(ctx, keyRef, openMethod, syncMode, cur.Status, cur.Message, cur.LastSyncAt, cur.LastTestAt); err != nil {
			return nil, err
		}
		state, err := h.store.ReadWeReadState(ctx)
		if err == nil {
			h.broadcastAll(evWeReadStateUpdated, state)
		}
		return state.Settings, err

	case "weread:test":
		input, _ := decodeArg[struct {
			APIKey string `json:"apiKey"`
		}](args, 0)
		apiKey := strings.TrimSpace(input.APIKey)
		if apiKey == "" {
			_, keyRef, _ := h.store.ReadWeReadSettings(ctx)
			apiKey, _, _ = h.vault.Get(keyRef)
		}
		if err := weread.TestConnection(ctx, apiKey); err != nil {
			return map[string]any{"ok": false, "message": err.Error()}, nil
		}
		return map[string]any{"ok": true, "message": "OK"}, nil

	case "weread:sync":
		cur, keyRef, _ := h.store.ReadWeReadSettings(ctx)
		apiKey, _, _ := h.vault.Get(keyRef)
		if apiKey == "" {
			return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "WEREAD_API_KEY_REQUIRED"}
		}
		books, err := weread.FetchNotebooks(ctx, apiKey)
		if err != nil {
			_ = h.store.SaveWeReadAccount(ctx, keyRef, cur.OpenMethod, cur.SyncMode, "error", err.Error(), cur.LastSyncAt, cur.LastTestAt)
			return nil, err
		}
		details, err := weread.SyncAllDetails(ctx, apiKey, books)
		if err != nil {
			_ = h.store.SaveWeReadAccount(ctx, keyRef, cur.OpenMethod, cur.SyncMode, "error", err.Error(), cur.LastSyncAt, cur.LastTestAt)
			return nil, err
		}
		authIDs := make([]string, 0, len(books))
		for _, b := range books {
			authIDs = append(authIDs, b.BookID)
		}
		state, err := h.store.SaveWeReadLibrarySnapshot(ctx, details, authIDs, keyRef)
		if err != nil {
			return nil, err
		}
		h.broadcastAll(evWeReadStateUpdated, state)
		return map[string]any{"settings": state.Settings, "books": state.Books}, nil

	case "weread:sync-book":
		bookID, _ := decodeArg[string](args, 0)
		_, keyRef, _ := h.store.ReadWeReadSettings(ctx)
		apiKey, _, _ := h.vault.Get(keyRef)
		if apiKey == "" {
			return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "WEREAD_API_KEY_REQUIRED"}
		}
		detail, err := weread.FetchBookDetail(ctx, apiKey, bookID)
		if err != nil {
			return nil, err
		}
		saved, err := h.store.SaveWeReadBookDetail(ctx, *detail)
		if err != nil {
			return nil, err
		}
		if state, sErr := h.store.ReadWeReadState(ctx); sErr == nil {
			h.broadcastAll(evWeReadStateUpdated, state)
		}
		return saved, nil

	case "weread:get-book":
		bookID, _ := decodeArg[string](args, 0)
		return h.store.GetWeReadBookDetail(ctx, bookID)

	case "weread:open":
		target, err := decodeArg[weread.OpenTarget](args, 0)
		if err != nil {
			return nil, err
		}
		cfg, _, _ := h.store.ReadWeReadSettings(ctx)
		targetURL := weread.BuildOpenURL(target, cfg.OpenMethod)
		if cfg.OpenMethod == "in-app" {
			h.mu.Lock()
			win := h.mainWin
			h.mu.Unlock()
			return nil, h.weread.Open(win, targetURL, target.Text)
		}
		return nil, mygo.Shell.OpenExternal(targetURL)

	case "weread:set-reader-bounds":
		b, _ := decodeArg[*weread.Bounds](args, 0)
		h.weread.SetBounds(b)
		return nil, nil

	case "weread:turn-reader-page":
		dir, _ := decodeArg[string](args, 0)
		h.weread.TurnPage(dir)
		return nil, nil

	case "weread:close-reader":
		h.weread.Close()
		return nil, nil

	case "weread:get-web-login":
		return h.weread.HasWebLogin(), nil

	case "weread:clear-web-login":
		return nil, h.weread.ClearWebLogin()

	case "weread:get-reading-stats":
		return h.store.ReadWeReadReadingStats(ctx)

	case "weread:query-reading-stats":
		input, err := decodeArg[struct {
			Mode     string `json:"mode"`
			BaseTime *int64 `json:"baseTime"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		_, keyRef, _ := h.store.ReadWeReadSettings(ctx)
		apiKey, _, _ := h.vault.Get(keyRef)
		if apiKey == "" {
			return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "WEREAD_API_KEY_REQUIRED"}
		}
		mode := input.Mode
		if mode == "" {
			mode = "weekly"
		}
		var baseSec *int64
		if mode != "overall" {
			ms := int64(0)
			if input.BaseTime != nil {
				ms = *input.BaseTime
			} else {
				ms = time.Now().UnixMilli()
			}
			sec := ms / 1000
			baseSec = &sec
		}
		payload, err := weread.FetchReadingStats(ctx, apiKey, mode, baseSec)
		if err != nil {
			return nil, err
		}
		periodStart := weread.StatsPeriodStart(mode, baseSec)
		return h.store.SaveWeReadReadingStats(ctx, mode, periodStart, baseSec, payload)

	default:
		return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "unhandled window/weread channel: " + channel}
	}
}

func (h *Host) openAnnotationWindow(route, articleID, annotationID string, thoughtDraft *string, w, ht, minW, minH int) (map[string]any, error) {
	key := route + ":" + articleID + ":" + annotationID
	h.mu.Lock()
	if existing, ok := h.annWindows[key]; ok && existing.window != nil {
		if thoughtDraft != nil {
			existing.pendingDraft = thoughtDraft
			evAnnThoughtDraft.EmitPage(existing.window.Page(), nil)
		}
		win := existing.window
		winID := existing.windowID
		isDiscussion := existing.route == "annotation-discussion"
		h.mu.Unlock()
		if isDiscussion {
			h.transitionDiscussionWindow(existing, "restore")
		} else {
			if win.IsMinimized() {
				win.Restore()
			}
			win.Show()
			win.Focus()
		}
		return map[string]any{"reused": true, "windowId": winID}, nil
	}
	h.nextAnnWinID++
	winID := h.nextAnnWinID
	h.mu.Unlock()

	q := url.Values{}
	q.Set("window", route)
	q.Set("articleId", articleID)
	q.Set("annotationId", annotationID)
	q.Set("windowId", fmt.Sprintf("%d", winID))

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           "Yomitomo",
		Width:           w,
		Height:          ht,
		MinWidth:        minW,
		MinHeight:       minH,
		BackgroundColor: "light-dark(#f6f2ea, #1a1816)",
		URL:             "/?" + q.Encode(),
	})
	if pg := win.Page(); pg != nil {
		pg.OnConsoleMessage(func(m mygo.ConsoleMessage) {
			log.Printf("[AnnotationWindow/%s] %s (%s:%d)", m.Level, m.Text, m.URL, m.Line)
			if m.Stack != "" {
				log.Printf("[AnnotationWindow/stack] %s", m.Stack)
			}
		})
		pg.OnDidFailLoad(func(err *mygo.LoadError) {
			log.Printf("[AnnotationWindow/load-error] %v", err)
		})
		pg.OnWillNavigate(func(e *mygo.NavigateEvent) {
			if strings.HasPrefix(e.URL, "mygo://") || strings.HasPrefix(e.URL, "http://localhost") || strings.HasPrefix(e.URL, "http://127.0.0.1") {
				return
			}
			e.PreventDefault()
			if strings.HasPrefix(e.URL, "https://") || strings.HasPrefix(e.URL, "http://") {
				_ = mygo.Shell.OpenExternal(e.URL)
			}
		})
	}
	entry := &annotationWindowEntry{
		key:          key,
		route:        route,
		articleID:    articleID,
		annotationID: annotationID,
		window:       win,
		windowID:     winID,
		pendingDraft: thoughtDraft,
	}
	if route == "annotation-discussion" {
		entry.cleanupMinimize = installDiscussionMinimizeHook(win, func() {
			h.transitionDiscussionWindow(entry, "minimize")
		})
		win.OnMinimize(func() {
			go h.transitionDiscussionWindow(entry, "minimize")
		})
		win.OnRestore(func() {
			h.mu.Lock()
			entry.minimized = false
			h.mu.Unlock()
			h.emitDiscussionWindowState(entry, false)
		})
		win.OnFocus(func() {
			h.mu.Lock()
			wasMin := entry.minimized
			entry.minimized = false
			h.mu.Unlock()
			if wasMin {
				h.emitDiscussionWindowState(entry, false)
			}
		})
	}
	h.mu.Lock()
	h.annWindows[key] = entry
	h.mu.Unlock()

	win.OnClosed(func() {
		h.cancelDiscussionTransition(winID)
		if entry.cleanupMinimize != nil {
			entry.cleanupMinimize()
		}
		h.mu.Lock()
		if cur, ok := h.annWindows[key]; ok && cur == entry {
			delete(h.annWindows, key)
		}
		h.mu.Unlock()
		if route == "annotation-discussion" {
			h.emitMain(evAnnWindowState, map[string]any{
				"type":         "remove",
				"articleId":    articleID,
				"annotationId": annotationID,
				"windowId":     winID,
			})
		}
	})

	if route == "annotation-discussion" {
		h.emitDiscussionWindowState(entry, false)
	}
	return map[string]any{"reused": false, "windowId": winID}, nil
}

func (h *Host) findAnnotationWindowByCaller(ctx context.Context) *annotationWindowEntry {
	return h.findAnnotationWindow(mygo.CallerWindow(ctx))
}

func (h *Host) findAnnotationWindow(w *mygo.Window) *annotationWindowEntry {
	if w == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, entry := range h.annWindows {
		if entry.window == w {
			return entry
		}
	}
	return nil
}

func (h *Host) findDiscussionWindow(w *mygo.Window) *annotationWindowEntry {
	entry := h.findAnnotationWindow(w)
	if entry != nil && entry.route == "annotation-discussion" {
		return entry
	}
	return nil
}

func (h *Host) closeArticleAnnotationWindows(articleID string) int {
	h.mu.Lock()
	var toClose []*mygo.Window
	for key, entry := range h.annWindows {
		if entry.articleID == articleID {
			toClose = append(toClose, entry.window)
			delete(h.annWindows, key)
		}
	}
	h.mu.Unlock()
	for _, w := range toClose {
		w.Close()
	}
	return len(toClose)
}

func (h *Host) closeAllAnnotationWindows() {
	h.mu.Lock()
	var toClose []*mygo.Window
	for key, entry := range h.annWindows {
		toClose = append(toClose, entry.window)
		delete(h.annWindows, key)
	}
	h.mu.Unlock()
	for _, w := range toClose {
		w.Close()
	}
}

// importURLHiddenWebView loads a URL in an offscreen MyGo WebView with an ephemeral
// sandboxed session to hydrate SPA pages or clear JS challenges, polling up to 20s.
func (h *Host) importURLHiddenWebView(ctx context.Context, rawURL string) (store.ArticleRecord, error) {
	if importer.IsBlockedImportURL(rawURL) {
		return store.ArticleRecord{}, &importer.SourceImportError{Code: "ARTICLE_IMPORT_UNSUPPORTED_PROTOCOL"}
	}
	sess := mygo.NewSession("yomitomo-import-" + store.RandomID("ephem"))
	defer func() { _ = sess.ClearData(mygo.SiteDataAll) }()

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:  "Import",
		Width:  1280,
		Height: 900,
		Hidden: true,
		URL:    rawURL,
		Page: mygo.PageOptions{
			Session:   sess,
			Untrusted: true,
		},
	})
	defer win.Close()

	win.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
		if importer.IsBlockedImportURL(e.URL) {
			e.PreventDefault()
		}
	})

	deadline := time.Now().Add(20 * time.Second)
	var lastHTML, lastURL, lastTitle, lastText string
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return store.ArticleRecord{}, &importer.SourceImportError{Code: "ARTICLE_IMPORT_CANCELED"}
		case <-time.After(1500 * time.Millisecond):
		}
		v, err := win.Page().Eval(`({ html: document.documentElement?.outerHTML || '', url: location.href, title: document.title || '', text: document.body?.innerText || '' })`)
		if err != nil {
			continue
		}
		m, _ := v.(map[string]any)
		lastHTML, _ = m["html"].(string)
		lastURL, _ = m["url"].(string)
		lastTitle, _ = m["title"].(string)
		lastText, _ = m["text"].(string)
		if lastHTML == "" {
			continue
		}
		if importer.IsChallengePage(lastTitle, lastText, lastHTML) {
			continue
		}
		if importer.IsSpaShellHTML(lastHTML) && len([]rune(strings.TrimSpace(lastText))) <= 120 {
			continue
		}
		finalURL := lastURL
		if finalURL == "" {
			finalURL = rawURL
		}
		return importer.ExtractHTMLArticle(finalURL, lastHTML)
	}
	if importer.IsChallengePage(lastTitle, lastText, lastHTML) {
		return store.ArticleRecord{}, &importer.SourceImportError{Code: "ARTICLE_IMPORT_CHALLENGE_BLOCKED"}
	}
	if lastHTML != "" {
		finalURL := lastURL
		if finalURL == "" {
			finalURL = rawURL
		}
		return importer.ExtractHTMLArticle(finalURL, lastHTML)
	}
	return store.ArticleRecord{}, &importer.SourceImportError{Code: "ARTICLE_IMPORT_TIMEOUT"}
}

// importURLInteractively opens a native MyGo window with a Native UI capture toolbar
// above an embedded WebView sharing the persistent yomitomo-article-import session.
func (h *Host) importURLInteractively(ctx context.Context, rawURL string) (store.ArticleRecord, error) {
	sess := mygo.NewSession("yomitomo-article-import")
	type result struct {
		html string
		url  string
		err  error
	}
	ch := make(chan result, 1)
	wvSig := ui.NewSignal[ui.NativeWebView](nil)
	var captureWV *mygo.WebView
	var win *mygo.Window

	view := func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			ui.Row().Style(s.Padding(8, 12), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.Surface)).Children(func() {
				ui.Text("完成登录或验证后，点击右侧按钮抓取当前页面").Style(s.FontSize(13), s.Grow(1))
				ui.Button("取消").OnClick(func() {
					select {
					case ch <- result{err: fmt.Errorf("ARTICLE_IMPORT_CANCELED")}:
					default:
					}
					if win != nil {
						win.Close()
					}
				})
				ui.PrimaryButton("确认抓取").OnClick(func() {
					if captureWV == nil {
						return
					}
					go func() {
						v, err := captureWV.Page().Eval(`({ html: document.documentElement.outerHTML, url: location.href })`)
						if err != nil {
							select {
							case ch <- result{err: err}:
							default:
							}
							return
						}
						m, _ := v.(map[string]any)
						htmlStr, _ := m["html"].(string)
						urlStr, _ := m["url"].(string)
						select {
						case ch <- result{html: htmlStr, url: urlStr}:
						default:
						}
						if win != nil {
							win.Close()
						}
					}()
				})
			})
			ui.Dynamic(func() {
				if v := wvSig.Get(); v != nil {
					ui.WebView(v).Style(s.Grow(1), s.MinHeight(0))
				}
			})
		})
	}

	win = mygo.NewWindow(mygo.WindowOptions{
		Title:   "在浏览器中导入网页 — Yomitomo",
		Width:   1180,
		Height:  820,
		Content: ui.View(view),
	})
	win.OnClosed(func() {
		select {
		case ch <- result{err: fmt.Errorf("ARTICLE_IMPORT_CANCELED")}:
		default:
		}
	})
	wv, err := win.NewWebView(mygo.WebViewOptions{
		URL: rawURL,
		Page: mygo.PageOptions{
			Session:   sess,
			Untrusted: true,
		},
	})
	if err != nil {
		win.Close()
		return store.ArticleRecord{}, err
	}
	captureWV = wv
	win.Update(func() { wvSig.Set(wv) })

	select {
	case <-ctx.Done():
		win.Close()
		return store.ArticleRecord{}, fmt.Errorf("ARTICLE_IMPORT_CANCELED")
	case r := <-ch:
		if r.err != nil {
			return store.ArticleRecord{}, r.err
		}
		finalURL := r.url
		if finalURL == "" {
			finalURL = rawURL
		}
		return importer.ExtractHTMLArticle(finalURL, r.html)
	}
}

// InstallAppMenu installs the native macOS/Windows/Linux menu bar forwarding
// Yomitomo commands into the main React renderer.
func (h *Host) InstallAppMenu() {
	send := func(cmd string) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { h.emitMain(evAppMenuCommand, cmd) }
	}
	openURL := func(u string) func(*mygo.MenuItem, *mygo.Window) {
		return func(*mygo.MenuItem, *mygo.Window) { _ = mygo.Shell.OpenExternal(u) }
	}
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: "Yomitomo",
			Submenu: []*mygo.MenuItem{
				{Label: "关于 Yomitomo", Click: send("open-about")},
				{Label: "检查更新…", Click: send("check-updates")},
				mygo.Separator(),
				{Label: "设置…", Accelerator: "CmdOrCtrl+,", Click: send("open-settings")},
				mygo.Separator(),
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			},
		},
		{
			Label: "文件",
			Submenu: []*mygo.MenuItem{
				{Label: "导入网页…", Click: send("import-web")},
				{Label: "导入电子书…", Click: send("import-ebook")},
				{Label: "导入 PDF…", Click: send("import-pdf")},
				{Label: "导入文本…", Click: send("import-text")},
				mygo.Separator(),
				{Label: "同步微信读书", Click: send("sync-weread")},
				mygo.Separator(),
				{Label: "备份数据库…", Click: send("backup-database")},
				{Label: "恢复数据库…", Click: send("restore-database")},
				mygo.Separator(),
				{Role: mygo.RoleClose},
			},
		},
		{Role: mygo.RoleEditMenu},
		{
			Label: "视图",
			Submenu: []*mygo.MenuItem{
				{Label: "快速搜索", Accelerator: "CmdOrCtrl+K", Click: send("quick-search")},
				mygo.Separator(),
				{Role: mygo.RoleReload},
				{Role: mygo.RoleToggleFullScreen},
			},
		},
		{
			Label: "窗口",
			Submenu: []*mygo.MenuItem{
				{
					Label:       "最小化",
					Accelerator: "CmdOrCtrl+M",
					Click: func(_ *mygo.MenuItem, w *mygo.Window) {
						if w == nil {
							return
						}
						if entry := h.findDiscussionWindow(w); entry != nil {
							go h.transitionDiscussionWindow(entry, "minimize")
							return
						}
						w.Minimize()
					},
				},
				{Role: mygo.RoleZoom},
				mygo.Separator(),
				{Role: mygo.RoleFront},
			},
		},
		{
			Label: "帮助",
			Submenu: []*mygo.MenuItem{
				{Label: "使用文档", Click: openURL("https://yomitomo.app/docs/?utm_source=desktop-app")},
				{Label: "更新日志", Click: openURL("https://yomitomo.app/changelogs/?utm_source=desktop-app")},
				{Label: "反馈问题", Click: openURL("https://github.com/xingkaixin/yomitomo/issues")},
			},
		},
	}))
}
