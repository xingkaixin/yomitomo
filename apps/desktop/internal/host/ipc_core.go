package host

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/jpeg"
	"log"
	"strings"
	"time"

	"github.com/egoist/mygo"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/importer"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

func (h *Host) dispatchCore(ctx context.Context, channel string, args []json.RawMessage) (any, error) {
	switch channel {
	case "store:get":
		st, err := h.store.ReadShellStore(ctx)
		if err != nil {
			if tooNew, ok := err.(*store.DatabaseTooNewError); ok {
				return map[string]any{
					"ok": false,
					"error": map[string]any{
						"code":                 "DATABASE_TOO_NEW",
						"detail":               tooNew.Error(),
						"requiredReaderLevel":  tooNew.Required,
						"supportedReaderLevel": tooNew.Supported,
						"logPath":              h.logPath,
					},
				}, nil
			}
			return map[string]any{
				"ok": false,
				"error": map[string]any{
					"code":    "DATABASE_UNAVAILABLE",
					"detail":  err.Error(),
					"logPath": h.logPath,
				},
			}, nil
		}
		return map[string]any{"ok": true, "store": st}, nil

	case "app:info":
		return map[string]any{"desktopVersion": AppVersion}, nil

	case "app:pdfium-wasm-url":
		return "/pdfium/pdfium.wasm", nil

	case "app:capture-region":
		return h.handleCaptureRegion(args)

	case "app:save-reader-appearance":
		if h.store.ReadOnly() {
			return nil, nil
		}
		appearance, err := decodeArg[readerAppearance](args, 0)
		if err != nil {
			return nil, err
		}
		return nil, h.saveAppearance(appearance)

	case "app:save-markdown-file":
		return h.handleSaveMarkdownFile(ctx, args)

	case "performance:timing":
		return nil, nil

	case "url:open":
		rawURL, _ := decodeArg[string](args, 0)
		if strings.HasPrefix(rawURL, "http://") || strings.HasPrefix(rawURL, "https://") || strings.HasPrefix(rawURL, "weread://") {
			return nil, mygo.Shell.OpenExternal(rawURL)
		}
		return nil, nil

	case "release-notes:get":
		return h.handleReleaseNotesGet(ctx, args)

	case "settings:save":
		patch, err := decodeArg[map[string]any](args, 0)
		if err != nil {
			return nil, err
		}
		delete(patch, "readingMemoryRemoteConsent")
		for key, value := range patch {
			if value == nil && key != "appLockShortcut" && key != "libraryPageSize" && key != "onboardingCompletedAt" && key != "lastSeenVersion" && !strings.HasSuffix(key, "ProviderId") {
				delete(patch, key)
			}
		}
		cur, _ := h.store.ReadSettings(ctx)
		if lockedVal, hasLocked := patch["appLockLocked"]; hasLocked {
			if b, ok := lockedVal.(bool); ok && b != cur.AppLockLocked {
				return nil, &IPCError{Code: "APP_LOCK_LOCKED_STATE_RESTRICTED", Message: "APP_LOCK_LOCKED_STATE_RESTRICTED"}
			}
		}
		if enVal, hasEn := patch["appLockEnabled"]; hasEn {
			if b, ok := enVal.(bool); ok && b != cur.AppLockEnabled {
				if !b || !h.hasAppLockPin() {
					return nil, &IPCError{Code: "APP_LOCK_PIN_REQUIRED", Message: "APP_LOCK_PIN_REQUIRED"}
				}
			}
		}
		next, err := h.saveSettings(ctx, patch)
		if err != nil {
			return nil, err
		}
		if _, changed := patch["logRetentionDays"]; changed {
			if err := h.pruneLog(next.LogRetentionDays); err != nil {
				return nil, err
			}
		}
		if _, changed := patch["telemetryEnabled"]; changed && h.telemetry != nil {
			h.telemetry.Check("manual")
		}
		h.syncAppLockGlobalShortcut(ctx)
		st, err := h.store.ReadShellStore(ctx)
		if err != nil {
			return nil, err
		}
		h.broadcastExceptCaller(ctx, evStoreUpdated, st)
		return st, nil

	case "user:save":
		input, err := decodeArg[store.UserProfile](args, 0)
		if err != nil {
			return nil, err
		}
		saved, err := h.store.SaveUser(ctx, input)
		if err != nil {
			return nil, err
		}
		if st, err := h.store.ReadShellStore(ctx); err == nil {
			h.broadcastExceptCaller(ctx, evStoreUpdated, st)
		}
		return map[string]any{"user": saved}, nil

	// ── App Lock ─────────────────────────────────────────────────────────────
	case "appLock:getStatus":
		return h.getAppLockStatus(ctx)

	case "appLock:setPin":
		input, _ := decodeArg[struct {
			CurrentPin string `json:"currentPin"`
			Pin        string `json:"pin"`
			ConfirmPin string `json:"confirmPin"`
		}](args, 0)
		if !appLockPinRegexp.MatchString(input.Pin) {
			return nil, &IPCError{Code: "APP_LOCK_PIN_INVALID", Message: "APP_LOCK_PIN_INVALID"}
		}
		if input.ConfirmPin != "" && input.Pin != input.ConfirmPin {
			return nil, &IPCError{Code: "APP_LOCK_PIN_MISMATCH", Message: "APP_LOCK_PIN_MISMATCH"}
		}
		if h.hasAppLockPin() {
			res := h.verifyAppLockPin(input.CurrentPin)
			if ok, _ := res["ok"].(bool); !ok {
				code := "APP_LOCK_PIN_INVALID"
				if res["status"] == "blocked" {
					code = "APP_LOCK_RATE_LIMITED"
				}
				return nil, &IPCError{Code: code, Message: code, Detail: map[string]any{"retryAfterMs": res["retryAfterMs"]}}
			}
		}
		if err := h.saveAppLockPin(input.Pin); err != nil {
			return nil, err
		}
		h.resetAppLockAttempts()
		return h.getAppLockStatus(ctx)

	case "appLock:verifyPin":
		input, _ := decodeArg[struct {
			Pin string `json:"pin"`
		}](args, 0)
		return h.verifyAppLockPin(input.Pin), nil

	case "appLock:setEnabled":
		input, _ := decodeArg[struct {
			Enabled       bool   `json:"enabled"`
			Pin           string `json:"pin"`
			LockOnStartup *bool  `json:"lockOnStartup"`
		}](args, 0)
		if input.Enabled && !h.hasAppLockPin() {
			return nil, &IPCError{Code: "APP_LOCK_PIN_REQUIRED", Message: "APP_LOCK_PIN_REQUIRED"}
		}
		if !input.Enabled {
			if input.Pin == "" {
				return nil, &IPCError{Code: "APP_LOCK_PIN_INVALID", Message: "APP_LOCK_PIN_INVALID"}
			}
			res := h.verifyAppLockPin(input.Pin)
			if ok, _ := res["ok"].(bool); !ok {
				code := "APP_LOCK_PIN_INVALID"
				if res["status"] == "blocked" {
					code = "APP_LOCK_RATE_LIMITED"
				}
				return nil, &IPCError{Code: code, Message: code, Detail: map[string]any{"retryAfterMs": res["retryAfterMs"]}}
			}
		}
		patch := map[string]any{"appLockEnabled": input.Enabled}
		if !input.Enabled {
			patch["appLockLocked"] = false
			patch["appLockLockOnStartup"] = false
		} else if input.LockOnStartup != nil {
			patch["appLockLockOnStartup"] = *input.LockOnStartup
		}
		if _, err := h.saveSettings(ctx, patch); err != nil {
			return nil, err
		}
		if !input.Enabled {
			_ = h.vault.Delete(appLockPinRef)
			h.resetAppLockAttempts()
		}
		h.syncAppLockGlobalShortcut(ctx)
		st, err := h.store.ReadShellStore(ctx)
		if err != nil {
			return nil, err
		}
		h.broadcastAll(evStoreUpdated, st)
		return st, nil

	case "appLock:setLocked":
		input, _ := decodeArg[struct {
			Locked bool `json:"locked"`
		}](args, 0)
		if !input.Locked {
			return nil, &IPCError{Code: "APP_LOCK_UNLOCK_REQUIRED", Message: "APP_LOCK_UNLOCK_REQUIRED"}
		}
		cfg, _ := h.store.ReadSettings(ctx)
		if !cfg.AppLockEnabled {
			return nil, &IPCError{Code: "APP_LOCK_DISABLED", Message: "APP_LOCK_DISABLED"}
		}
		h.closeAllAnnotationWindows()
		h.weread.Close()
		if _, err := h.saveSettings(ctx, map[string]any{"appLockLocked": true}); err != nil {
			return nil, err
		}
		st, err := h.store.ReadShellStore(ctx)
		if err != nil {
			return nil, err
		}
		h.broadcastAll(evStoreUpdated, st)
		return st, nil

	case "appLock:setShortcut":
		input, _ := decodeArg[struct {
			Shortcut *string `json:"shortcut"`
		}](args, 0)
		if _, err := h.saveSettings(ctx, map[string]any{"appLockShortcut": input.Shortcut}); err != nil {
			return nil, err
		}
		h.syncAppLockGlobalShortcut(ctx)
		st, err := h.store.ReadShellStore(ctx)
		if err != nil {
			return nil, err
		}
		h.broadcastAll(evStoreUpdated, st)
		return st, nil

	case "appLock:unlock":
		input, _ := decodeArg[struct {
			Pin string `json:"pin"`
		}](args, 0)
		res := h.verifyAppLockPin(input.Pin)
		if ok, _ := res["ok"].(bool); !ok {
			code := "APP_LOCK_PIN_INVALID"
			if res["status"] == "blocked" {
				code = "APP_LOCK_RATE_LIMITED"
			}
			return nil, &IPCError{Code: code, Message: code, Detail: map[string]any{"retryAfterMs": res["retryAfterMs"]}}
		}
		if _, err := h.saveSettings(ctx, map[string]any{"appLockLocked": false}); err != nil {
			return nil, err
		}
		st, err := h.store.ReadShellStore(ctx)
		if err != nil {
			return nil, err
		}
		h.broadcastAll(evStoreUpdated, st)
		return st, nil

	// ── Library Catalog, Collections, Pins, Distillations ───────────────────
	case "library-catalog:list":
		input, err := decodeArg[store.LibraryCatalogListInput](args, 0)
		if err != nil {
			return nil, err
		}
		return h.store.ListLibraryCatalog(ctx, input)

	case "library-catalog:recent-reading":
		return h.store.ReadRecentReading(ctx)

	case "library:quick-search":
		query, err := decodeArg[string](args, 0)
		if err != nil {
			return nil, err
		}
		return h.store.QuickSearch(ctx, query, 50)

	case "distillation-library:list":
		input, err := decodeArg[store.DistillationLibraryInput](args, 0)
		if err != nil {
			return nil, err
		}
		return h.store.ListDistillations(ctx, input)

	case "library-collection:list":
		return h.store.ListCollectionsWithMembers(ctx)

	case "library-collection:create":
		input, err := decodeArg[struct {
			Name    string             `json:"name"`
			Desc    string             `json:"desc"`
			Members []store.ContentRef `json:"members"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		col, members, err := h.store.CreateCollection(ctx, input.Name, input.Desc, input.Members)
		if err != nil {
			return nil, err
		}
		upsertPatch := map[string]any{"type": "collection-upsert", "collection": col}
		h.broadcastExceptCaller(ctx, evCollectionPatched, upsertPatch)
		var membersPatch any
		if len(members) > 0 {
			membersPatch = map[string]any{"type": "collection-members", "collectionId": col.ID, "members": members}
			h.broadcastExceptCaller(ctx, evCollectionPatched, membersPatch)
		}
		return map[string]any{"collection": col, "members": members, "patch": upsertPatch}, nil

	case "library-collection:rename":
		input, err := decodeArg[struct {
			CollectionID string  `json:"collectionId"`
			Name         string  `json:"name"`
			Desc         *string `json:"desc"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		col, err := h.store.RenameCollection(ctx, input.CollectionID, input.Name, input.Desc)
		if err != nil {
			return nil, err
		}
		patch := map[string]any{"type": "collection-upsert", "collection": col}
		h.broadcastExceptCaller(ctx, evCollectionPatched, patch)
		return patch, nil

	case "library-collection:delete":
		id, _ := decodeArg[string](args, 0)
		if id == "" {
			var obj struct {
				ID           string `json:"id"`
				CollectionID string `json:"collectionId"`
			}
			_ = json.Unmarshal(args[0], &obj)
			id = obj.ID
			if id == "" {
				id = obj.CollectionID
			}
		}
		if err := h.store.DeleteCollection(ctx, id); err != nil {
			return nil, err
		}
		patch := map[string]any{"type": "collection-delete", "collectionId": id}
		h.broadcastExceptCaller(ctx, evCollectionPatched, patch)
		return patch, nil

	case "library-collection:add-members":
		input, err := decodeArg[struct {
			CollectionID string             `json:"collectionId"`
			Members      []store.ContentRef `json:"members"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		members, err := h.store.AddCollectionMembers(ctx, input.CollectionID, input.Members)
		if err != nil {
			return nil, err
		}
		patch := map[string]any{"type": "collection-members", "collectionId": input.CollectionID, "members": members}
		h.broadcastExceptCaller(ctx, evCollectionPatched, patch)
		return patch, nil

	case "library-collection:remove-member":
		input, err := decodeArg[struct {
			CollectionID string           `json:"collectionId"`
			Member       store.ContentRef `json:"member"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		members, err := h.store.RemoveCollectionMember(ctx, input.CollectionID, input.Member)
		if err != nil {
			return nil, err
		}
		patch := map[string]any{"type": "collection-members", "collectionId": input.CollectionID, "members": members}
		h.broadcastExceptCaller(ctx, evCollectionPatched, patch)
		return patch, nil

	case "library-pin:list":
		return h.store.ListPins(ctx)

	case "library-pin:set":
		input, err := decodeArg[struct {
			Target store.ContentRef `json:"target"`
			Pinned bool             `json:"pinned"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		pin, err := h.store.SetPin(ctx, input.Target.Kind, input.Target.ID, input.Pinned)
		if err != nil {
			return nil, err
		}
		patch := map[string]any{"type": "library-pin", "pin": pin, "pinned": input.Pinned}
		h.broadcastExceptCaller(ctx, evLibraryPinPatched, patch)
		return patch, nil

	// ── Articles, Annotations, Comments, Stats ──────────────────────────────
	case "article:get":
		id, _ := decodeArg[string](args, 0)
		art, err := h.store.GetArticle(ctx, id)
		if err == nil && art != nil {
			h.assistant.ResolveArticleReplyLinks(art)
		}
		return art, err

	case "article:get-cover":
		id, _ := decodeArg[string](args, 0)
		return h.store.GetArticleCover(ctx, id)

	case "article:get-site-icon":
		id, _ := decodeArg[string](args, 0)
		icon, err := h.store.GetArticleSiteIcon(ctx, id)
		if err != nil || icon == "" || strings.HasPrefix(icon, "data:") {
			return icon, err
		}
		if strings.HasPrefix(icon, "http://") || strings.HasPrefix(icon, "https://") {
			dataURL := importer.FetchImageDataURL(ctx, icon, "", 512*1024, 8*time.Second)
			_ = h.store.SaveArticleSiteIcon(ctx, id, dataURL)
			return dataURL, nil
		}
		return icon, nil

	case "pdf:get-thumbnail":
		id, _ := decodeArg[string](args, 0)
		return h.store.ReadPDFThumbnailDataURL(id), nil

	case "pdf:cache-thumbnail":
		id, _ := decodeArg[string](args, 0)
		if _, err := h.store.ResolvePDFPath(id); err != nil {
			return nil, err
		}
		thumb, err := decodeArg[[]byte](args, 1)
		if err != nil {
			return nil, err
		}
		if _, err := jpeg.DecodeConfig(bytes.NewReader(thumb)); err != nil {
			return nil, err
		}
		_, err = h.store.WritePDFThumbnail(id, thumb)
		return nil, err

	case "article:list-library":
		input, _ := decodeArg[struct {
			Source   string `json:"source"`
			Query    string `json:"query"`
			Page     int    `json:"page"`
			PageSize int    `json:"pageSize"`
		}](args, 0)
		cat, err := h.store.ListLibraryCatalog(ctx, store.LibraryCatalogListInput{
			Scope:    store.LibraryCatalogScope{Kind: "library"},
			Types:    []string{input.Source},
			Query:    input.Query,
			Page:     input.Page,
			PageSize: input.PageSize,
		})
		if err != nil {
			return nil, err
		}
		arts := make([]store.ArticleSummaryRecord, 0, len(cat.Entities))
		for _, e := range cat.Entities {
			if e.Article != nil {
				arts = append(arts, *e.Article)
			}
		}
		return map[string]any{
			"articles": arts,
			"page":     cat.Page,
			"pageSize": cat.PageSize,
			"query":    cat.Query,
			"source":   input.Source,
			"sourceCounts": map[string]int{
				"web":   cat.ItemCounts.Web,
				"ebook": cat.ItemCounts.Ebook,
				"pdf":   cat.ItemCounts.Pdf,
				"text":  cat.ItemCounts.Text,
			},
			"totalCount": cat.TotalCount,
		}, nil

	case "article:delete":
		id, _ := decodeArg[string](args, 0)
		if err := h.store.DeleteArticle(ctx, id); err != nil {
			return nil, err
		}
		h.closeArticleAnnotationWindows(id)
		if err := h.assistant.RemoveArticle(id); err != nil {
			log.Printf("remove assistant session: %v", err)
		}
		patch := map[string]any{"type": "article-delete", "articleId": id}
		h.broadcastExceptCaller(ctx, evArticlePatched, patch)
		return map[string]any{"articleId": id}, nil

	case "article:reading-progress":
		input, err := decodeArg[struct {
			ArticleID string          `json:"articleId"`
			Progress  json.RawMessage `json:"progress"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.saveReadingProgress(ctx, input.ArticleID, input.Progress)

	case "article:reader-chat-state":
		var rawObj map[string]json.RawMessage
		if len(args) > 0 {
			_ = json.Unmarshal(args[0], &rawObj)
		}
		var input struct {
			ArticleID           string          `json:"articleId"`
			SelectedAssistantID string          `json:"selectedAssistantId"`
			InitialSessionID    string          `json:"initialSessionId"`
			ReaderChatState     json.RawMessage `json:"readerChatState"`
		}
		if len(args) > 0 {
			if err := json.Unmarshal(args[0], &input); err != nil {
				return nil, err
			}
		}
		var (
			nextState json.RawMessage
			upd       string
			err       error
		)
		if _, hasSel := rawObj["selectedAssistantId"]; hasSel && rawObj["readerChatState"] == nil {
			nextState, upd, err = h.store.SelectReaderChatAssistant(ctx, input.ArticleID, input.SelectedAssistantID, input.InitialSessionID)
		} else {
			nextState, upd, err = h.store.MergeReaderChatState(ctx, input.ArticleID, input.ReaderChatState)
		}
		if err != nil {
			return nil, err
		}
		patch := map[string]any{"type": "article-reader-chat-state", "articleId": input.ArticleID, "updatedAt": upd}
		if len(nextState) > 0 && string(nextState) != "null" {
			patch["readerChatState"] = nextState
		}
		h.broadcastExceptCaller(ctx, evArticlePatched, patch)
		return patch, nil

	case "article:update-metadata":
		input, err := decodeArg[struct {
			ArticleID string  `json:"articleId"`
			Title     *string `json:"title"`
			Byline    *string `json:"byline"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		summary, err := h.store.UpdateArticleMetadata(ctx, input.ArticleID, input.Title, input.Byline)
		if err != nil || summary == nil {
			return nil, err
		}
		patch := map[string]any{"type": "article-upsert", "article": summary}
		h.broadcastExceptCaller(ctx, evArticlePatched, patch)
		return patch, nil

	case "article:save-annotation":
		input, err := decodeArg[struct {
			ArticleID  string                 `json:"articleId"`
			Annotation store.AnnotationRecord `json:"annotation"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		return h.saveAnnotation(ctx, input.ArticleID, input.Annotation)

	case "article:save-annotation-color":
		input, err := decodeArg[struct {
			ArticleID    string `json:"articleId"`
			AnnotationID string `json:"annotationId"`
			Color        string `json:"color"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		summary, err := h.store.SaveAnnotationColor(ctx, input.ArticleID, input.AnnotationID, input.Color)
		if err != nil || summary == nil {
			return nil, err
		}
		patch := map[string]any{"type": "article-upsert", "article": summary}
		h.broadcastExceptCaller(ctx, evArticlePatched, patch)
		return patch, nil

	case "article:save-annotation-distillation":
		var rawObj map[string]json.RawMessage
		if len(args) > 0 {
			_ = json.Unmarshal(args[0], &rawObj)
		}
		input, err := decodeArg[struct {
			ArticleID                     string                        `json:"articleId"`
			AnnotationID                  string                        `json:"annotationId"`
			Distillation                  *store.AnnotationDistillation `json:"distillation"`
			ExpectedDistillationUpdatedAt *string                       `json:"expectedDistillationUpdatedAt"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		_, hasExpected := rawObj["expectedDistillationUpdatedAt"]
		summary, err := h.store.SaveAnnotationDistillation(ctx, input.ArticleID, input.AnnotationID, input.Distillation, hasExpected, input.ExpectedDistillationUpdatedAt)
		if err != nil {
			var conflict *store.AnnotationDistillationConflictError
			if errors.As(err, &conflict) {
				return nil, &IPCError{
					Code:    "ANNOTATION_DISTILLATION_CONFLICT",
					Message: "ANNOTATION_DISTILLATION_CONFLICT",
					Detail: map[string]any{
						"annotationId":      conflict.AnnotationID,
						"expectedUpdatedAt": conflict.ExpectedUpdatedAt,
						"storedUpdatedAt":   conflict.StoredUpdatedAt,
					},
				}
			}
			return nil, err
		}
		if summary == nil {
			return nil, nil
		}
		go h.memory.OnAnnotationMutated(input.ArticleID, input.AnnotationID)
		patch := map[string]any{"type": "article-upsert", "article": summary}
		h.broadcastExceptCaller(ctx, evArticlePatched, patch)
		return patch, nil

	case "article:delete-annotation":
		input, err := decodeArg[struct {
			ArticleID    string `json:"articleId"`
			AnnotationID string `json:"annotationId"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		summary, err := h.store.DeleteAnnotation(ctx, input.ArticleID, input.AnnotationID)
		if err != nil || summary == nil {
			return nil, err
		}
		go h.memory.OnAnnotationMutated(input.ArticleID, input.AnnotationID)
		patch := map[string]any{"type": "article-upsert", "article": summary}
		h.broadcastExceptCaller(ctx, evArticlePatched, patch)
		return patch, nil

	case "article:save-comment":
		input, err := decodeArg[struct {
			ArticleID    string              `json:"articleId"`
			AnnotationID string              `json:"annotationId"`
			Comment      store.CommentRecord `json:"comment"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		summary, err := h.store.SaveComment(ctx, input.ArticleID, input.AnnotationID, input.Comment)
		if err != nil {
			var parentErr *store.CommentParentNotFoundError
			if errors.As(err, &parentErr) {
				return nil, &IPCError{Code: "COMMENT_PARENT_NOT_FOUND", Message: "COMMENT_PARENT_NOT_FOUND"}
			}
			return nil, err
		}
		if summary == nil {
			return nil, nil
		}
		go h.memory.OnAnnotationMutated(input.ArticleID, input.AnnotationID)
		patch := map[string]any{"type": "article-upsert", "article": summary}
		h.broadcastExceptCaller(ctx, evArticlePatched, patch)
		return patch, nil

	case "article:delete-comment":
		input, err := decodeArg[struct {
			ArticleID    string `json:"articleId"`
			AnnotationID string `json:"annotationId"`
			CommentID    string `json:"commentId"`
		}](args, 0)
		if err != nil {
			return nil, err
		}
		summary, err := h.store.DeleteComment(ctx, input.ArticleID, input.AnnotationID, input.CommentID)
		if err != nil || summary == nil {
			return nil, err
		}
		go h.memory.OnAnnotationMutated(input.ArticleID, input.AnnotationID)
		patch := map[string]any{"type": "article-upsert", "article": summary}
		h.broadcastExceptCaller(ctx, evArticlePatched, patch)
		return patch, nil

	case "article:stats-summaries":
		return h.store.ReadStatsSummaries(ctx)

	case "article:stats-snapshot":
		return h.store.ReadStatsSnapshot(ctx)

	case "article:relink-source-file":
		return h.handleRelinkSourceFile(ctx, args)

	// ── Importers ───────────────────────────────────────────────────────────
	case "text:import-prepare":
		return h.handleTextImportPrepare(args)

	case "text:import-commit":
		return h.handleTextImportCommit(ctx, args)

	case "article:import-url":
		return h.handleArticleImportURL(ctx, args)

	case "article:import-url-cancel":
		reqID, _ := decodeArg[string](args, 0)
		h.mu.Lock()
		cancel, ok := h.importCancels[reqID]
		delete(h.importCancels, reqID)
		h.mu.Unlock()
		if ok && cancel != nil {
			cancel()
		}
		return ok, nil

	case "article:clear-import-browser-session":
		sess := mygo.NewSession("yomitomo-article-import")
		return nil, sess.ClearData(mygo.SiteDataAll)

	case "ebook:import-file":
		return h.handleEbookImport(ctx, args)

	case "pdf:import-file":
		return h.handlePDFImport(ctx, args)

	default:
		return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "unhandled core channel: " + channel}
	}
}

func (h *Host) saveReadingProgress(ctx context.Context, id string, progress json.RawMessage) (any, error) {
	updatedAt, err := h.store.SaveReadingProgress(ctx, id, progress)
	if err != nil {
		return nil, err
	}
	patch := map[string]any{"articleId": id, "readingProgress": progress, "updatedAt": updatedAt}
	h.broadcastExceptCaller(ctx, evArticlePatched, map[string]any{"type": "article-reading-progress", "articleId": id, "readingProgress": progress, "updatedAt": updatedAt})
	return patch, nil
}

func (h *Host) saveAnnotation(ctx context.Context, id string, record store.AnnotationRecord) (any, error) {
	summary, err := h.store.SaveAnnotation(ctx, id, record)
	if err != nil || summary == nil {
		return nil, err
	}
	go h.memory.OnAnnotationMutated(id, record.ID)
	patch := map[string]any{"type": "article-upsert", "article": summary}
	h.broadcastExceptCaller(ctx, evArticlePatched, patch)
	return patch, nil
}

func legacyHashPin(pin string) string {
	sum := sha256.Sum256([]byte("yomitomo-pin:" + pin))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (h *Host) handleTextImportPrepare(args []json.RawMessage) (any, error) {
	input, err := decodeArg[struct {
		Kind    string `json:"kind"`
		Content string `json:"content"`
		Format  string `json:"format"`
		Text    string `json:"text"`
		Files   []struct {
			FileName string          `json:"fileName"`
			Data     json.RawMessage `json:"data"`
			Text     string          `json:"text"`
		} `json:"files"`
	}](args, 0)
	if err != nil {
		return nil, err
	}
	items := []importer.PreparedTextItem{}
	switch {
	case input.Kind == "paste" || (len(input.Files) == 0 && (input.Content != "" || input.Text != "")):
		content := input.Content
		if content == "" {
			content = input.Text
		}
		items = append(items, importer.PrepareTextPaste(content, input.Format))
	case len(input.Files) > 0:
		for _, f := range input.Files {
			if f.Text != "" {
				items = append(items, importer.PrepareTextItem(f.FileName, []byte(f.Text)))
			} else if raw, err := decodeBytesField(f.Data); err == nil {
				items = append(items, importer.PrepareTextItem(f.FileName, raw))
			} else {
				items = append(items, importer.PreparedTextItem{OK: false, FileName: f.FileName, Reason: "undecodable"})
			}
		}
	}
	return map[string]any{"items": items}, nil
}

func (h *Host) handleTextImportCommit(ctx context.Context, args []json.RawMessage) (any, error) {
	input, err := decodeArg[struct {
		Items []struct {
			Title       string               `json:"title"`
			Author      string               `json:"author"`
			Format      string               `json:"format"`
			Body        string               `json:"body"`
			FrontMatter importer.FrontMatter `json:"frontMatter"`
		} `json:"items"`
	}](args, 0)
	if err != nil {
		return nil, err
	}
	articles := make([]store.ArticleRecord, 0, len(input.Items))
	patches := make([]map[string]any, 0, len(input.Items))
	for _, it := range input.Items {
		rec := importer.BuildTextArticle(it.Title, it.Author, it.Format, it.Body, it.FrontMatter)
		summary, err := h.store.UpsertArticle(ctx, rec)
		if err != nil {
			return nil, err
		}
		articles = append(articles, rec)
		patch := map[string]any{"type": "article-upsert", "article": summary}
		patches = append(patches, patch)
		h.broadcastExceptCaller(ctx, evArticlePatched, patch)
	}
	return map[string]any{"articles": articles, "patches": patches}, nil
}

func mapSourceImportErr(err error, fallbackCode string) error {
	if err == nil {
		return nil
	}
	var sie *importer.SourceImportError
	if errors.As(err, &sie) {
		return &IPCError{Code: sie.Code, Message: sie.Code}
	}
	return &IPCError{Code: fallbackCode, Message: err.Error()}
}

func (h *Host) handleArticleImportURL(ctx context.Context, args []json.RawMessage) (any, error) {
	var rawURL, requestID string
	var interactive bool
	if len(args) > 0 {
		if err := json.Unmarshal(args[0], &rawURL); err != nil {
			var obj struct {
				URL         string `json:"url"`
				RequestID   string `json:"requestId"`
				Interactive bool   `json:"interactive"`
			}
			_ = json.Unmarshal(args[0], &obj)
			rawURL = obj.URL
			requestID = obj.RequestID
			interactive = obj.Interactive
		}
	}
	rawURL = strings.TrimSpace(rawURL)

	// Fast pre-fetch duplicate hit when non-interactive and URL has no query/fragment.
	if !interactive && !strings.ContainsAny(rawURL, "?#") {
		if existing, _ := h.store.FindArticleByURLOrCanonical(ctx, rawURL); existing != nil &&
			existing.URL == rawURL && importer.CanReuseWebArticle(existing) {
			return map[string]any{"status": "duplicate", "article": existing}, nil
		}
	}

	impCtx, cancel := context.WithCancel(ctx)
	if requestID != "" {
		h.mu.Lock()
		if prev, ok := h.importCancels[requestID]; ok && prev != nil {
			prev()
		}
		h.importCancels[requestID] = cancel
		h.mu.Unlock()
		defer func() {
			h.mu.Lock()
			delete(h.importCancels, requestID)
			h.mu.Unlock()
		}()
	}
	defer cancel()

	var (
		rec store.ArticleRecord
		err error
	)
	if interactive {
		rec, err = h.importURLInteractively(impCtx, rawURL)
	} else {
		var outcome importer.FetchURLOutcome
		outcome, err = importer.FetchURLDirect(impCtx, rawURL)
		if err == nil {
			if outcome.NeedsWebView {
				rec, err = h.importURLHiddenWebView(impCtx, outcome.FinalURL)
			} else {
				rec, err = h.extractArticle(impCtx, outcome.FinalURL, outcome.RawHTML)
				// SPA shell fallback: if page looks like an unhydrated JS app with very little extracted text, re-render in hidden WebView.
				if err == nil && importer.IsSpaShellHTML(outcome.RawHTML) && importer.ExtractedTextLen(rec.ContentHTML) <= 120 {
					if rendered, rErr := h.importURLHiddenWebView(impCtx, outcome.FinalURL); rErr == nil {
						rec = rendered
					}
				} else if err != nil && impCtx.Err() == nil && importer.IsSpaShellHTML(outcome.RawHTML) {
					rec, err = h.importURLHiddenWebView(impCtx, outcome.FinalURL)
				}
			}
		}
	}
	if err != nil {
		if impCtx.Err() != nil || strings.Contains(err.Error(), "ARTICLE_IMPORT_CANCELED") {
			return map[string]any{"status": "canceled"}, nil
		}
		return nil, mapSourceImportErr(err, "ARTICLE_IMPORT_REQUEST_FAILED")
	}

	// Dedup check against existing records (replaces prior challenge/empty stubs with 0 annotations).
	if existing, _ := h.store.GetArticle(ctx, rec.ID); existing != nil {
		if len(existing.Annotations) == 0 && !importer.CanReuseWebArticle(existing) {
			rec.ID = existing.ID
			rec.CreatedAt = existing.CreatedAt
		} else {
			return map[string]any{"status": "duplicate", "article": existing}, nil
		}
	} else if existing, _ := h.store.FindArticleByURLOrCanonical(ctx, rec.CanonicalURL); existing != nil {
		if len(existing.Annotations) == 0 && !importer.CanReuseWebArticle(existing) {
			rec.ID = existing.ID
			rec.CreatedAt = existing.CreatedAt
		} else {
			return map[string]any{"status": "duplicate", "article": existing}, nil
		}
	}

	cfg, _ := h.store.ReadSettings(ctx)
	importer.InlineArticleAssets(impCtx, &rec, cfg.SaveArticleImages)

	summary, err := h.store.UpsertArticle(ctx, rec)
	if err != nil {
		return nil, err
	}
	patch := map[string]any{"type": "article-upsert", "article": summary}
	h.broadcastExceptCaller(ctx, evArticlePatched, patch)
	return map[string]any{"article": &rec, "patch": patch, "status": "imported"}, nil
}

func (h *Host) handleEbookImport(ctx context.Context, args []json.RawMessage) (any, error) {
	input, err := decodeArg[struct {
		FileName string          `json:"fileName"`
		Data     json.RawMessage `json:"data"`
	}](args, 0)
	if err != nil {
		return nil, err
	}
	raw, err := decodeBytesField(input.Data)
	if err != nil {
		return nil, &IPCError{Code: "EBOOK_IMPORT_INVALID_FILE", Message: err.Error()}
	}
	return h.importEbookBytes(ctx, input.FileName, raw)
}

func (h *Host) importEbookBytes(ctx context.Context, fileName string, raw []byte) (any, error) {
	if len(raw) == 0 {
		return nil, &IPCError{Code: "EBOOK_IMPORT_INVALID_FILE", Message: "missing binary payload"}
	}
	rec, ext, err := importer.ImportEbook(fileName, raw)
	if err != nil {
		return nil, mapSourceImportErr(err, "EBOOK_IMPORT_INVALID_FILE")
	}
	if existing, _ := h.store.FindArticleByContentHash(ctx, "ebook", rec.ContentHash); existing != nil {
		if _, err := h.store.ResolveEbookPath(existing.ID); err != nil {
			_, _ = h.store.WriteEbookFile(existing.ID, ext, raw)
		}
		return map[string]any{"article": existing, "status": "duplicate"}, nil
	}
	if _, err := h.store.WriteEbookFile(rec.ID, ext, raw); err != nil {
		return nil, err
	}
	summary, err := h.store.UpsertArticle(ctx, rec)
	if err != nil {
		return nil, err
	}
	patch := map[string]any{"type": "article-upsert", "article": summary}
	h.broadcastExceptCaller(ctx, evArticlePatched, patch)
	return map[string]any{"article": &rec, "patch": patch, "status": "imported"}, nil
}

func (h *Host) handlePDFImport(ctx context.Context, args []json.RawMessage) (any, error) {
	input, err := decodeArg[struct {
		FileName string          `json:"fileName"`
		Data     json.RawMessage `json:"data"`
	}](args, 0)
	if err != nil {
		return nil, err
	}
	raw, err := decodeBytesField(input.Data)
	if err != nil {
		return nil, &IPCError{Code: "PDF_IMPORT_INVALID_FILE", Message: err.Error()}
	}
	return h.importPDFBytes(ctx, input.FileName, raw)
}

func (h *Host) importPDFBytes(ctx context.Context, fileName string, raw []byte) (any, error) {
	if len(raw) == 0 {
		return nil, &IPCError{Code: "PDF_IMPORT_INVALID_FILE", Message: "missing binary payload"}
	}
	rec, thumbJPEG, err := importer.ImportPDF(fileName, raw)
	if err != nil {
		return nil, mapSourceImportErr(err, "PDF_IMPORT_INVALID_FILE")
	}
	if existing, _ := h.store.FindArticleByContentHash(ctx, "pdf", rec.ContentHash); existing != nil {
		if _, err := h.store.ResolvePDFPath(existing.ID); err != nil {
			_, _ = h.store.WritePDFFile(existing.ID, raw)
		}
		if len(thumbJPEG) > 0 && h.store.ReadPDFThumbnailDataURL(existing.ID) == "" {
			_, _ = h.store.WritePDFThumbnail(existing.ID, thumbJPEG)
		}
		return map[string]any{"article": existing, "status": "duplicate"}, nil
	}
	if _, err := h.store.WritePDFFile(rec.ID, raw); err != nil {
		return nil, err
	}
	if len(thumbJPEG) > 0 {
		_, _ = h.store.WritePDFThumbnail(rec.ID, thumbJPEG)
	}
	summary, err := h.store.UpsertArticle(ctx, rec)
	if err != nil {
		return nil, err
	}
	patch := map[string]any{"type": "article-upsert", "article": summary}
	h.broadcastExceptCaller(ctx, evArticlePatched, patch)
	return map[string]any{"article": &rec, "patch": patch, "status": "imported"}, nil
}

func (h *Host) handleRelinkSourceFile(ctx context.Context, args []json.RawMessage) (any, error) {
	articleID, _ := decodeArg[string](args, 0)
	art, err := h.store.GetArticle(ctx, articleID)
	if err != nil || art == nil {
		return map[string]any{"canceled": true}, nil
	}
	if art.SourceType != "pdf" && art.SourceType != "ebook" {
		return nil, &IPCError{Code: "IPC_HANDLER_FAILED", Message: "ARTICLE_SOURCE_RELINK_UNSUPPORTED"}
	}
	filter := mygo.FileFilter{Name: "Ebook", Extensions: []string{"epub", "azw3", "mobi"}}
	if art.SourceType == "pdf" {
		filter = mygo.FileFilter{Name: "PDF", Extensions: []string{"pdf"}}
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:  h.callerOrMainWindow(ctx),
		Filters: []mygo.FileFilter{filter},
	})
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return map[string]any{"canceled": true}, nil
	}
	raw, ext, err := importer.ReadMatchingSource(art, paths[0])
	if err != nil {
		return nil, mapSourceImportErr(err, strings.ToUpper(art.SourceType)+"_IMPORT_INVALID_FILE")
	}
	if art.SourceType == "pdf" {
		if _, err := h.store.WritePDFFile(articleID, raw); err != nil {
			return nil, err
		}
		if thumb, _ := importer.RenderPDFThumbnail(raw); len(thumb) > 0 {
			_, _ = h.store.WritePDFThumbnail(articleID, thumb)
		}
		return map[string]any{"canceled": false}, nil
	}

	if _, err := h.store.WriteEbookFile(articleID, ext, raw); err != nil {
		return nil, err
	}
	summary, err := h.store.UpdateArticleEbookFormat(ctx, articleID, ext)
	if err != nil {
		return nil, err
	}
	var patch any
	if summary != nil {
		patch = map[string]any{"type": "article-upsert", "article": summary}
		h.broadcastExceptCaller(ctx, evArticlePatched, patch)
	}
	return map[string]any{"canceled": false, "patch": patch}, nil
}
