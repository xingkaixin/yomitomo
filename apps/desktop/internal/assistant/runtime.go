package assistant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/llm"
	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	maxToolCallsPerRun = 20
	mainCompactChars   = 200_000
	progressThrottle   = 150 * time.Millisecond
	turnTimeout        = 120 * time.Second
)

type Channel struct {
	Kind         string `json:"kind"` // "thread" | "annotation" | "chat"
	AnnotationID string `json:"annotationId,omitempty"`
	ThreadID     string `json:"threadId,omitempty"`
	SessionID    string `json:"sessionId,omitempty"`
}

func (c Channel) Key() string {
	switch c.Kind {
	case "thread":
		return "thread:" + c.ThreadID
	case "chat":
		return "chat:" + c.SessionID
	default:
		return "annotation:" + c.AnnotationID
	}
}

type DeliveryRequest struct {
	ArticleID                 string  `json:"articleId"`
	Channel                   Channel `json:"channel"`
	AgentID                   string  `json:"agentId"`
	TriggerID                 string  `json:"triggerId"`
	Instruction               string  `json:"instruction,omitempty"`
	ReviewTargetCommentID     string  `json:"reviewTargetCommentId,omitempty"`
	AllowDisabledAgentForRule bool    `json:"allowDisabledAgentForRule,omitempty"`
}

type CancelRequest struct {
	ArticleID string  `json:"articleId"`
	Channel   Channel `json:"channel"`
	RunKey    string  `json:"runKey,omitempty"`
}

type RunStep struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"` // "active" | "done" | "failed"
}

type RunEvent struct {
	RunKey             string    `json:"runKey"`
	ArticleID          string    `json:"articleId"`
	AgentID            string    `json:"agentId"`
	Channel            Channel   `json:"channel"`
	SettledDeliveryIDs []string  `json:"settledDeliveryIds,omitempty"`
	Status             string    `json:"status"` // "running" | "done" | "failed"
	Text               string    `json:"text"`
	Steps              []RunStep `json:"steps,omitempty"`
	CommentID          string    `json:"commentId,omitempty"`
	Error              string    `json:"error,omitempty"`
	ErrorDetail        string    `json:"errorDetail,omitempty"`
}

type ProviderResolver func(ctx context.Context, providerID string) (*store.LlmProvider, string, bool, error)
type EventEmitter func(ev RunEvent)
type ArticlePatchEmitter func(patch map[string]any)

// Per-article persistent agent memory (main conversations + channel cursors).
type articleSessionFile struct {
	Conversations map[string][]llm.Message `json:"conversations"` // agentId -> main exchanges
	Delivered     map[string][]string      `json:"delivered"`     // "agentId|channelKey" -> message IDs
}

type activeRun struct {
	runKey      string
	articleID   string
	agentID     string
	channel     Channel
	forkID      string
	deliveryIDs []string
	cancel      context.CancelFunc
	steerCh     chan string
	lastEvent   RunEvent
}

type Runtime struct {
	store           *store.Store
	llm             *llm.Client
	texts           *TextStore
	resolveProvider ProviderResolver
	emitRun         EventEmitter
	emitPatch       ArticlePatchEmitter
	sessionsDir     string
	tracePath       string

	mu     sync.Mutex
	active map[string]*activeRun // key: articleId|agentId|channelKey
	fileMu sync.Mutex
}

func NewRuntime(
	st *store.Store,
	client *llm.Client,
	resolveProvider ProviderResolver,
	emitRun EventEmitter,
	emitPatch ArticlePatchEmitter,
) *Runtime {
	return &Runtime{
		store:           st,
		llm:             client,
		texts:           NewTextStore(st.UserDataDir()),
		resolveProvider: resolveProvider,
		emitRun:         emitRun,
		emitPatch:       emitPatch,
		sessionsDir:     filepath.Join(st.UserDataDir(), "assistant-sessions"),
		tracePath:       filepath.Join(st.UserDataDir(), "yomitomo-agent-trace.jsonl"),
		active:          map[string]*activeRun{},
	}
}

func (r *Runtime) TextStore() *TextStore { return r.texts }
func (r *Runtime) TracePath() string     { return r.tracePath }

func (r *Runtime) ResolveArticleReplyLinks(art *store.ArticleRecord) {
	if art == nil {
		return
	}
	hasResolvableAgentComment := false
	for i := range art.Annotations {
		for j := range art.Annotations[i].Comments {
			c := &art.Annotations[i].Comments[j]
			if c.Author.Kind == "agent" && mayContainReplyLinkRef(c.Content) {
				hasResolvableAgentComment = true
				break
			}
		}
		if hasResolvableAgentComment {
			break
		}
	}
	if !hasResolvableAgentComment {
		return
	}
	snap, fullBlocks := r.texts.LoadWithBlocks(art.ID)
	if snap == nil {
		snap = BuildFallbackSnapshot(art)
		if snap == nil {
			return
		}
		fullBlocks = BuildBlockIndex(snap, nil)
	}

	var ebookIdx *ebookChapterIndex
	if art.SourceType == "ebook" && art.Ebook != nil && len(art.Ebook.Index) > 0 {
		ebookIdx = parseEbookChapterIndex(art.Ebook.Index)
	}
	var (
		progressParsed bool
		progressVal    *ebookProgress
	)
	resolver := newArticleLinkResolver(art, fullBlocks)

	for i := range art.Annotations {
		ann := &art.Annotations[i]
		annNeedsResolve := false
		for j := range ann.Comments {
			c := &ann.Comments[j]
			if c.Author.Kind == "agent" && mayContainReplyLinkRef(c.Content) {
				annNeedsResolve = true
				break
			}
		}
		if !annNeedsResolve {
			continue
		}
		var vis []TextRange
		if ebookIdx != nil {
			pa := &resolver.annotations[i]
			if pa.hasAnchor {
				vis = visibleRangesForAnchor(ebookIdx, nil, &pa.anchor)
			} else {
				if !progressParsed {
					progressParsed = true
					if prog, ok := parseEbookProgress(art.ReadingProgress); ok {
						progressVal = &prog
					}
				}
				vis = visibleRangesForAnchor(ebookIdx, progressVal, nil)
			}
		}
		for j := range ann.Comments {
			c := &ann.Comments[j]
			if c.Author.Kind == "agent" {
				c.Content = resolver.resolveText(c.Content, vis)
			}
		}
	}
}

func (r *Runtime) ListActiveRuns(articleID string) []RunEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]RunEvent, 0)
	for _, run := range r.active {
		if articleID == "" || run.articleID == articleID {
			out = append(out, run.lastEvent)
		}
	}
	return out
}

func (r *Runtime) Cancel(req CancelRequest) bool {
	r.mu.Lock()
	var cancels []context.CancelFunc
	for k, run := range r.active {
		if run.articleID != req.ArticleID || run.channel.Key() != req.Channel.Key() {
			continue
		}
		if req.RunKey != "" && run.runKey != req.RunKey {
			continue
		}
		cancels = append(cancels, run.cancel)
		delete(r.active, k)
	}
	r.mu.Unlock()
	for _, c := range cancels {
		c()
	}
	return len(cancels) > 0
}

func (r *Runtime) Deliver(ctx context.Context, req DeliveryRequest) (map[string]any, error) {
	ag, err := r.findAgent(ctx, req.AgentID, req.AllowDisabledAgentForRule)
	if err != nil {
		return nil, err
	}
	prov, apiKey, isChatGPT, err := r.resolveAgentProvider(ctx, ag)
	if err != nil {
		return nil, err
	}
	art, err := r.store.GetArticle(ctx, req.ArticleID)
	if err != nil || art == nil {
		return nil, fmt.Errorf("article not found: %s", req.ArticleID)
	}

	deliveryID := fmt.Sprintf("deliver:%s:%s", ag.ID, req.TriggerID)
	slotKey := fmt.Sprintf("%s|%s|%s", req.ArticleID, ag.ID, req.Channel.Key())

	// Format fresh messages based on channel cursor & reconcile retractions.
	sessFile := r.loadSessionFile(req.ArticleID)
	retracted := r.reconcileRetractions(art, sessFile, ag.ID)
	promptText, newMsgIDs, anchorRaw := r.buildDeliveryPrompt(art, ag, req, sessFile)

	// If no fresh messages and no explicit instruction/review target, return empty unless steering an active run.
	r.mu.Lock()
	existing := r.active[slotKey]
	if existing != nil {
		existing.deliveryIDs = append(existing.deliveryIDs, deliveryID)
		runKey := existing.runKey
		steerCh := existing.steerCh
		r.mu.Unlock()
		if promptText != "" {
			select {
			case steerCh <- promptText:
			default:
			}
		}
		return map[string]any{"runKey": runKey, "deliveryId": deliveryID}, nil
	}
	r.mu.Unlock()

	if promptText == "" && req.Instruction == "" && req.ReviewTargetCommentID == "" {
		return map[string]any{"runKey": nil}, nil
	}

	forkID := store.RandomID("fork")
	runKey := fmt.Sprintf("%s:%s", req.ArticleID, forkID)
	runCtx, cancel := context.WithCancel(context.Background())

	initialEv := RunEvent{
		RunKey:    runKey,
		ArticleID: req.ArticleID,
		AgentID:   ag.ID,
		Channel:   req.Channel,
		Status:    "running",
		Text:      "",
		Steps:     []RunStep{},
	}
	run := &activeRun{
		runKey:      runKey,
		articleID:   req.ArticleID,
		agentID:     ag.ID,
		channel:     req.Channel,
		forkID:      forkID,
		deliveryIDs: []string{deliveryID},
		cancel:      cancel,
		steerCh:     make(chan string, 4),
		lastEvent:   initialEv,
	}

	r.mu.Lock()
	r.active[slotKey] = run
	r.mu.Unlock()
	r.emitRun(initialEv)

	go r.executeDeliveryRun(runCtx, slotKey, run, ag, prov, apiKey, isChatGPT, art, anchorRaw, req, promptText, newMsgIDs, retracted)

	return map[string]any{"runKey": runKey, "deliveryId": deliveryID}, nil
}

func (r *Runtime) executeDeliveryRun(
	ctx context.Context,
	slotKey string,
	run *activeRun,
	ag *store.Agent,
	prov *store.LlmProvider,
	apiKey string,
	isChatGPT bool,
	art *store.ArticleRecord,
	anchorRaw json.RawMessage,
	req DeliveryRequest,
	promptText string,
	newMsgIDs []string,
	retracted []string,
) {
	startedAt := time.Now()
	defer func() {
		run.cancel()
		r.mu.Lock()
		if cur, ok := r.active[slotKey]; ok && cur == run {
			delete(r.active, slotKey)
		}
		r.mu.Unlock()
	}()

	snap := r.texts.Load(art.ID)
	if snap == nil {
		snap = BuildFallbackSnapshot(art)
	}
	visible := ComputeVisibleRanges(art, anchorRaw)
	blockIdx := BuildBlockIndex(snap, visible)

	// Load agent's persisted main conversation in this article.
	sessFile := r.loadSessionFile(art.ID)
	history := append([]llm.Message(nil), sessFile.Conversations[ag.ID]...)
	if len(retracted) > 0 {
		history = append(history, llm.Message{
			Role:    "user",
			Content: fmt.Sprintf("【系统通知】以下消息已被读者删除，视为作废，之后不要再引用：%s", strings.Join(retracted, "、")),
		})
	}
	history = append(history, llm.Message{Role: "user", Content: promptText})

	sysPrompt := buildAssistantSystemPrompt(ag, art, snap != nil)
	if cfg, err := r.store.ReadSettings(ctx); err == nil {
		sysPrompt += responseLanguage(cfg.UILanguage)
	}
	tools := ReadingTools()
	toolBudget := maxToolCallsPerRun

	var (
		totalUsage llm.Usage
		steps      []RunStep
		traceSteps []map[string]any
		finalParts []string
		lastEmit   = time.Now()
	)

	emitProgress := func(currentText string, force bool) {
		if !force && time.Since(lastEmit) < progressThrottle {
			return
		}
		lastEmit = time.Now()
		ev := RunEvent{
			RunKey:    run.runKey,
			ArticleID: art.ID,
			AgentID:   ag.ID,
			Channel:   req.Channel,
			Status:    "running",
			Text:      currentText,
			Steps:     append([]RunStep(nil), steps...),
		}
		r.mu.Lock()
		run.lastEvent = ev
		r.mu.Unlock()
		r.emitRun(ev)
	}

	runErr := error(nil)
	for turn := 0; turn < maxToolCallsPerRun+2; turn++ {
		// Incorporate any steered delivery messages before starting the next model call.
		select {
		case steered := <-run.steerCh:
			if strings.TrimSpace(steered) != "" {
				history = append(history, llm.Message{Role: "user", Content: steered})
			}
		default:
		}

		turnCtx, turnCancel := context.WithTimeout(ctx, turnTimeout)
		var turnBuf strings.Builder
		prefixText := strings.Join(finalParts, "\n\n")
		res, err := r.llm.StreamTurn(turnCtx, llm.Request{
			ProviderType:    prov.Type,
			PresetID:        prov.PresetID,
			BaseURL:         prov.BaseURL,
			APIKey:          apiKey,
			IsChatGPTOAuth:  isChatGPT,
			Model:           prov.ModelName,
			System:          sysPrompt,
			Messages:        history,
			Tools:           tools,
			Temperature:     ag.Temperature,
			ReasoningEffort: prov.ReasoningEffort,
		}, func(delta string) {
			turnBuf.WriteString(delta)
			combined := turnBuf.String()
			if prefixText != "" {
				combined = prefixText + "\n\n" + combined
			}
			emitProgress(combined, false)
		})
		turnCancel()
		if err != nil {
			runErr = err
			break
		}
		totalUsage.Add(res.Usage)
		if strings.TrimSpace(res.Text) != "" {
			finalParts = append(finalParts, strings.TrimSpace(res.Text))
		}
		if len(res.ToolCalls) == 0 {
			break
		}

		history = append(history, llm.Message{
			Role:      "assistant",
			Content:   res.Text,
			ToolCalls: res.ToolCalls,
		})

		for _, tc := range res.ToolCalls {
			stepIdx := len(steps)
			steps = append(steps, RunStep{ID: tc.ID, Label: tc.Name, Status: "active"})
			emitProgress(strings.Join(finalParts, "\n\n"), true)

			t0 := time.Now()
			var output string
			var isErr bool
			if toolBudget <= 0 {
				output = "工具调用次数已用完，请基于已获得的信息直接回复。"
				isErr = true
			} else {
				toolBudget--
				output, isErr = r.executeReadingTool(ctx, tc.Name, tc.Arguments, art, ag.ID, blockIdx, visible)
			}
			if isErr {
				steps[stepIdx].Status = "failed"
			} else {
				steps[stepIdx].Status = "done"
			}
			traceSteps = append(traceSteps, map[string]any{
				"stepIndex":   len(traceSteps),
				"eventType":   "tool_call",
				"toolName":    tc.Name,
				"latencyMs":   time.Since(t0).Milliseconds(),
				"resultCount": 1,
			})
			emitProgress(strings.Join(finalParts, "\n\n"), true)

			history = append(history, llm.Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				ToolName:   tc.Name,
				Content:    output,
				IsError:    isErr,
			})
		}
	}

	r.mu.Lock()
	settled := append([]string(nil), run.deliveryIDs...)
	r.mu.Unlock()

	taskType := "thread_reply"
	if req.Channel.Kind == "annotation" {
		taskType = "create_thought"
	} else if req.Channel.Kind == "chat" {
		taskType = "annotation"
	}

	if runErr != nil {
		errCode := "run_failed"
		if ctx.Err() != nil {
			errCode = "aborted"
		}
		r.recordExecutionAndTrace(ag, prov, art.ID, taskType, "error", errCode, &totalUsage, time.Since(startedAt), traceSteps)
		r.emitRun(RunEvent{
			RunKey:             run.runKey,
			ArticleID:          art.ID,
			AgentID:            ag.ID,
			Channel:            req.Channel,
			SettledDeliveryIDs: settled,
			Status:             "failed",
			Text:               strings.Join(finalParts, "\n\n"),
			Steps:              steps,
			Error:              errCode,
			ErrorDetail:        runErr.Error(),
		})
		return
	}

	rawAnswer := strings.TrimSpace(strings.Join(finalParts, "\n\n"))
	if rawAnswer == "" {
		r.recordExecutionAndTrace(ag, prov, art.ID, taskType, "error", "empty_answer", &totalUsage, time.Since(startedAt), traceSteps)
		r.emitRun(RunEvent{
			RunKey:             run.runKey,
			ArticleID:          art.ID,
			AgentID:            ag.ID,
			Channel:            req.Channel,
			SettledDeliveryIDs: settled,
			Status:             "failed",
			Steps:              steps,
			Error:              "empty_answer",
		})
		return
	}

	latestArt, _ := r.store.GetArticle(context.Background(), art.ID)
	if latestArt == nil {
		latestArt = art
	}
	resolvedAnswer := ResolveReplyLinks(rawAnswer, latestArt, blockIdx, visible)

	// Deterministic reply ID matching Electron's assistant-channel-runtime.
	idHash := sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%s", art.ID, run.forkID, settled[len(settled)-1])))
	idPrefix := "comment"
	if req.Channel.Kind == "chat" {
		idPrefix = "reader_chat_message"
	}
	replyID := idPrefix + "_" + hex.EncodeToString(idHash[:])[:24]

	var progressJSON json.RawMessage
	if len(steps) > 0 {
		progressJSON, _ = json.Marshal(map[string]any{"steps": steps})
	}
	saved, err := r.publishReply(context.Background(), art.ID, ag, req.Channel, replyID, resolvedAnswer, progressJSON)
	if err != nil || !saved {
		errCode := "channel_deleted"
		errDetail := ""
		if err != nil {
			errCode = "run_failed"
			errDetail = err.Error()
		}
		r.emitRun(RunEvent{
			RunKey:             run.runKey,
			ArticleID:          art.ID,
			AgentID:            ag.ID,
			Channel:            req.Channel,
			SettledDeliveryIDs: settled,
			Status:             "failed",
			Text:               resolvedAnswer,
			Steps:              steps,
			Error:              errCode,
			ErrorDetail:        errDetail,
		})
		return
	}

	// Update per-article main conversation + channel delivery cursors + compact if >= 200k chars.
	r.commitMainConversation(ctx, art.ID, ag.ID, req.Channel, promptText, resolvedAnswer, newMsgIDs, replyID)
	r.recordExecutionAndTrace(ag, prov, art.ID, taskType, "success", "", &totalUsage, time.Since(startedAt), traceSteps)

	r.emitRun(RunEvent{
		RunKey:             run.runKey,
		ArticleID:          art.ID,
		AgentID:            ag.ID,
		Channel:            req.Channel,
		SettledDeliveryIDs: settled,
		Status:             "done",
		Text:               resolvedAnswer,
		Steps:              steps,
		CommentID:          replyID,
	})
}

func (r *Runtime) publishReply(
	ctx context.Context,
	articleID string,
	ag *store.Agent,
	ch Channel,
	replyID, content string,
	progressJSON json.RawMessage,
) (bool, error) {
	now := store.NowISO()
	if ch.Kind == "chat" {
		art, err := r.store.GetArticle(ctx, articleID)
		if err != nil || art == nil || len(art.ReaderChatState) == 0 {
			return false, err
		}
		var state map[string]any
		if json.Unmarshal(art.ReaderChatState, &state) != nil {
			return false, nil
		}
		sessions, _ := state["sessions"].([]any)
		found := false
		for i, item := range sessions {
			sm, ok := item.(map[string]any)
			if !ok || sm["id"] != ch.SessionID {
				continue
			}
			msgs, _ := sm["messages"].([]any)
			msg := map[string]any{
				"id":          replyID,
				"role":        "assistant",
				"content":     content,
				"assistantId": ag.ID,
				"createdAt":   now,
			}
			if len(progressJSON) > 0 {
				var pObj any
				if json.Unmarshal(progressJSON, &pObj) == nil {
					msg["assistantProgress"] = pObj
				}
			}
			sm["messages"] = append(msgs, msg)
			sm["updatedAt"] = now
			sessions[i] = sm
			found = true
			break
		}
		if !found {
			return false, nil
		}
		state["sessions"] = sessions
		state["updatedAt"] = now
		nextBytes, _ := json.Marshal(state)
		upd, err := r.store.SaveReaderChatState(ctx, articleID, nextBytes)
		if err != nil {
			return false, err
		}
		r.emitPatch(map[string]any{
			"type":            "article-reader-chat-state",
			"articleId":       articleID,
			"readerChatState": json.RawMessage(nextBytes),
			"updatedAt":       upd,
		})
		return true, nil
	}

	art, err := r.store.GetArticle(ctx, articleID)
	if err != nil || art == nil {
		return false, err
	}
	var targetAnn *store.AnnotationRecord
	for i := range art.Annotations {
		if art.Annotations[i].ID == ch.AnnotationID {
			targetAnn = &art.Annotations[i]
			break
		}
	}
	if targetAnn == nil {
		return false, nil
	}
	replyTo := ""
	if ch.Kind == "thread" {
		replyTo = ch.ThreadID
		parentExists := false
		for _, c := range targetAnn.Comments {
			if c.ID == ch.ThreadID {
				parentExists = true
				break
			}
		}
		if !parentExists {
			return false, nil
		}
	}
	cmt := store.CommentRecord{
		ID: replyID,
		Author: store.AnnotationAuthorRef{
			Kind:            "agent",
			AgentID:         ag.ID,
			Username:        ag.Username,
			Nickname:        ag.Nickname,
			Avatar:          ag.Avatar,
			AnnotationColor: ag.AnnotationColor,
		},
		Content:           content,
		CreatedAt:         now,
		ReplyTo:           replyTo,
		AssistantProgress: progressJSON,
	}
	summary, err := r.store.SaveComment(ctx, articleID, ch.AnnotationID, cmt)
	if err != nil || summary == nil {
		return false, err
	}
	r.emitPatch(map[string]any{"type": "article-upsert", "article": summary})
	return true, nil
}

// ── Reading Tools ───────────────────────────────────────────────────────────

func ReadingTools() []llm.ToolDef {
	return []llm.ToolDef{
		{
			Name:        "article_outline",
			Description: "获取当前文章可见范围内的章节目录与起始段落编号。",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "read_article",
			Description: "按章节 ID（sectionId）、起始段落 ID（fromBlockId）或围绕某段（aroundBlockId）读取文章原文段落。",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"sectionId":     map[string]any{"type": "string", "description": "章节 ID"},
					"fromBlockId":   map[string]any{"type": "string", "description": "起始段落 ID（如 b12）"},
					"aroundBlockId": map[string]any{"type": "string", "description": "中心段落 ID（如 b12）"},
					"maxChars":      map[string]any{"type": "integer", "description": "最多读取字符数（500~12000，默认 6000）"},
				},
			},
		},
		{
			Name:        "search_article",
			Description: "在当前文章可见范围内按关键词搜索相关段落。",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "检索词"},
					"limit": map[string]any{"type": "integer", "description": "返回段落数（1~12，默认 6）"},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "search_reading_memory",
			Description: "在当前文章的阅读记忆（读者批注、想法、讨论与沉淀）中搜索相关内容。",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":  map[string]any{"type": "string", "description": "检索词"},
					"author": map[string]any{"type": "string", "enum": []string{"all", "self", "others"}},
					"limit":  map[string]any{"type": "integer", "description": "返回条数（1~20，默认 6）"},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        "read_thread",
			Description: "读取当前文章内某条批注及讨论串的完整对话记录。",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"annotationId": map[string]any{"type": "string", "description": "批注 ID"},
					"threadId":     map[string]any{"type": "string", "description": "可选：根评论 ID"},
				},
				"required": []string{"annotationId"},
			},
		},
	}
}

func (r *Runtime) executeReadingTool(
	ctx context.Context,
	name, rawArgs string,
	art *store.ArticleRecord,
	agentID string,
	bi *BlockIndex,
	visible []TextRange,
) (string, bool) {
	switch name {
	case "article_outline":
		if bi == nil || bi.Snapshot == nil || len(bi.Snapshot.Sections) == 0 {
			return "这篇文章没有章节目录，可直接用 search_article 或 read_article 按段落读取。", false
		}
		var lines []string
		for _, sec := range bi.Snapshot.Sections {
			firstID := ""
			cnt := 0
			for _, b := range bi.Blocks {
				if b.Start >= sec.Start && b.Start < sec.End {
					if firstID == "" {
						firstID = b.ID
					}
					cnt++
				}
			}
			if cnt == 0 {
				continue
			}
			indent := strings.Repeat("  ", maxInt(0, sec.Depth))
			lines = append(lines, fmt.Sprintf("%s- [%s] %s（起始段落 %s，共 %d 段）", indent, sec.ID, sec.Title, firstID, cnt))
		}
		if len(lines) == 0 {
			return "这篇文章没有章节目录，可直接用 search_article 或 read_article 按段落读取。", false
		}
		return strings.Join(lines, "\n"), false

	case "read_article":
		var args struct {
			SectionID     string `json:"sectionId"`
			FromBlockID   string `json:"fromBlockId"`
			AroundBlockID string `json:"aroundBlockId"`
			MaxChars      int    `json:"maxChars"`
		}
		_ = json.Unmarshal([]byte(rawArgs), &args)
		if bi == nil || len(bi.Blocks) == 0 {
			return "这里没有可读内容（可能超出可读范围）。", false
		}
		maxChars := args.MaxChars
		if maxChars < 500 {
			maxChars = 6000
		}
		if maxChars > 12000 {
			maxChars = 12000
		}

		var chosen []TextBlock
		nextBlockID := ""
		switch {
		case args.SectionID != "":
			var sec *ArticleTextSection
			for i := range bi.Snapshot.Sections {
				if bi.Snapshot.Sections[i].ID == args.SectionID {
					sec = &bi.Snapshot.Sections[i]
					break
				}
			}
			if sec == nil {
				return fmt.Sprintf("未找到章节 %s。", args.SectionID), true
			}
			startIdx := -1
			if args.FromBlockID != "" {
				if idx, ok := bi.ByID[args.FromBlockID]; ok {
					startIdx = idx
				}
			}
			if startIdx < 0 {
				for idx, b := range bi.Blocks {
					if b.Start >= sec.Start && b.Start < sec.End {
						startIdx = idx
						break
					}
				}
			}
			if startIdx < 0 {
				return "这里没有可读内容（可能超出可读范围）。", false
			}
			chars := 0
			for idx := startIdx; idx < len(bi.Blocks); idx++ {
				b := bi.Blocks[idx]
				if b.Start >= sec.End {
					break
				}
				if len(chosen) > 0 && chars+len([]rune(b.Text)) > maxChars {
					nextBlockID = b.ID
					break
				}
				chosen = append(chosen, b)
				chars += len([]rune(b.Text))
			}

		case args.FromBlockID != "":
			startIdx, ok := bi.ByID[args.FromBlockID]
			if !ok {
				return fmt.Sprintf("未找到段落 %s（或超出可读范围）。", args.FromBlockID), true
			}
			chars := 0
			for idx := startIdx; idx < len(bi.Blocks); idx++ {
				b := bi.Blocks[idx]
				if len(chosen) > 0 && chars+len([]rune(b.Text)) > maxChars {
					nextBlockID = b.ID
					break
				}
				chosen = append(chosen, b)
				chars += len([]rune(b.Text))
			}

		case args.AroundBlockID != "":
			center, ok := bi.ByID[args.AroundBlockID]
			if !ok {
				return fmt.Sprintf("未找到段落 %s（或超出可读范围）。", args.AroundBlockID), true
			}
			lo, hi := center, center
			chars := len([]rune(bi.Blocks[center].Text))
			for {
				added := false
				if lo > 0 && chars+len([]rune(bi.Blocks[lo-1].Text)) <= maxChars {
					lo--
					chars += len([]rune(bi.Blocks[lo].Text))
					added = true
				}
				if hi+1 < len(bi.Blocks) && chars+len([]rune(bi.Blocks[hi+1].Text)) <= maxChars {
					hi++
					chars += len([]rune(bi.Blocks[hi].Text))
					added = true
				}
				if !added {
					break
				}
			}
			chosen = bi.Blocks[lo : hi+1]
			if hi+1 < len(bi.Blocks) {
				nextBlockID = bi.Blocks[hi+1].ID
			}

		default:
			return "请至少提供 sectionId、fromBlockId 或 aroundBlockId 之一。", true
		}

		if len(chosen) == 0 {
			return "这里没有可读内容（可能超出可读范围）。", false
		}
		var parts []string
		for _, b := range chosen {
			parts = append(parts, fmt.Sprintf("[%s] %s", b.ID, b.Text))
		}
		out := strings.Join(parts, "\n\n")
		if nextBlockID != "" {
			out += fmt.Sprintf("\n\n（未读完，继续读取请用 fromBlockId=%s）", nextBlockID)
		}
		return out, false

	case "search_article":
		var args struct {
			Query string `json:"query"`
			Limit int    `json:"limit"`
		}
		_ = json.Unmarshal([]byte(rawArgs), &args)
		if strings.TrimSpace(args.Query) == "" {
			return "query 不能为空。", true
		}
		limit := args.Limit
		if limit < 1 {
			limit = 6
		}
		if limit > 12 {
			limit = 12
		}
		hits := bi.SearchBlocks(args.Query, limit)
		if len(hits) == 0 {
			return fmt.Sprintf("没有找到与「%s」相关的段落。", args.Query), false
		}
		var parts []string
		for _, b := range hits {
			secTitle := bi.SectionTitle(b.SectionID)
			if secTitle != "" {
				parts = append(parts, fmt.Sprintf("[%s] §%s\n%s", b.ID, secTitle, b.Text))
			} else {
				parts = append(parts, fmt.Sprintf("[%s]\n%s", b.ID, b.Text))
			}
		}
		return strings.Join(parts, "\n\n"), false

	case "search_reading_memory":
		var args struct {
			Query  string `json:"query"`
			Author string `json:"author"`
			Limit  int    `json:"limit"`
		}
		_ = json.Unmarshal([]byte(rawArgs), &args)
		q := strings.ToLower(strings.TrimSpace(args.Query))
		if q == "" {
			return "query 不能为空。", true
		}
		limit := args.Limit
		if limit < 1 {
			limit = 6
		}
		if limit > 20 {
			limit = 20
		}
		latest, _ := r.store.GetArticle(ctx, art.ID)
		if latest == nil {
			latest = art
		}
		var lines []string
		for _, ann := range latest.Annotations {
			if !readableAnnotation(ann.Anchor, visible) {
				continue
			}
			quote := anchorQuote(ann.Anchor)
			for _, c := range ann.Comments {
				if c.Pending || strings.TrimSpace(c.Content) == "" {
					continue
				}
				if args.Author == "self" && c.Author.AgentID != agentID {
					continue
				}
				if args.Author == "others" && (c.Author.Kind != "agent" || c.Author.AgentID == agentID) {
					continue
				}
				if !strings.Contains(strings.ToLower(c.Content+" "+quote), q) {
					continue
				}
				label := "读者"
				if c.Author.Kind == "agent" {
					if c.Author.AgentID == agentID {
						label = "你自己"
					} else if c.Author.Nickname != "" {
						label = c.Author.Nickname
					} else {
						label = "其他助手"
					}
				}
				lines = append(lines, fmt.Sprintf("- %s（批注 %s，评论 %s）：%s", label, ann.ID, c.ID, strings.TrimSpace(c.Content)))
				if len(lines) >= limit {
					break
				}
			}
			if len(lines) >= limit {
				break
			}
		}
		if len(lines) == 0 {
			return fmt.Sprintf("没有找到与「%s」相关的阅读记忆。", args.Query), false
		}
		return strings.Join(lines, "\n"), false

	case "read_thread":
		var args struct {
			AnnotationID string `json:"annotationId"`
			ThreadID     string `json:"threadId"`
		}
		_ = json.Unmarshal([]byte(rawArgs), &args)
		latest, _ := r.store.GetArticle(ctx, art.ID)
		if latest == nil {
			latest = art
		}
		for _, ann := range latest.Annotations {
			if ann.ID != args.AnnotationID || !readableAnnotation(ann.Anchor, visible) {
				continue
			}
			var sb strings.Builder
			fmt.Fprintf(&sb, "批注 %s 的原文：「%s」\n", ann.ID, anchorQuote(ann.Anchor))
			for _, c := range ann.Comments {
				if args.ThreadID != "" && c.ID != args.ThreadID && c.ReplyTo != args.ThreadID {
					continue
				}
				who := "读者"
				if c.Author.Kind == "agent" {
					who = "@" + c.Author.Username
				}
				fmt.Fprintf(&sb, "\n[%s] %s：%s", c.ID, who, strings.TrimSpace(c.Content))
			}
			return sb.String(), false
		}
		return fmt.Sprintf("未找到批注 %s。", args.AnnotationID), true

	default:
		return "未知工具: " + name, true
	}
}

// ── Distillation Review Stream ──────────────────────────────────────────────

type DistillationReviewPayload struct {
	AgentID                      string `json:"agentId"`
	AgentUsername                string `json:"agentUsername"`
	UILanguage                   string `json:"uiLanguage"`
	DistillationReviewMode       string `json:"distillationReviewMode"`
	DistillationDraft            string `json:"distillationDraft"`
	DistillationReviewRequest    string `json:"distillationReviewRequest"`
	DistillationReviewTranscript string `json:"distillationReviewTranscript"`
	Instruction                  string `json:"instruction"`
	ReviewMessageID              string `json:"reviewMessageId"`
	Article                      struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		URL   string `json:"url"`
		Text  string `json:"text"`
	} `json:"article"`
	Annotation store.AnnotationRecord `json:"annotation"`
}

func distillationReviewTool() llm.ToolDef {
	return llm.ToolDef{
		Name:        "add_review_item",
		Description: "提交一条结构化的沉淀审阅结果（overview、finding 或 proposal）。每次调用提交一条。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"type":            map[string]any{"type": "string", "enum": []string{"overview", "finding", "proposal"}},
				"stance":          map[string]any{"type": "string", "enum": []string{"solid", "mixed", "weak"}},
				"category":        map[string]any{"type": "string", "enum": []string{"evidence", "logic", "coverage", "clarity", "actionability"}},
				"severity":        map[string]any{"type": "string", "enum": []string{"low", "medium", "high"}},
				"kind":            map[string]any{"type": "string", "enum": []string{"insert", "replace", "delete"}},
				"title":           map[string]any{"type": "string"},
				"content":         map[string]any{"type": "string"},
				"rationale":       map[string]any{"type": "string"},
				"insertAfterText": map[string]any{"type": "string"},
				"targetText":      map[string]any{"type": "string"},
				"replacementText": map[string]any{"type": "string"},
				"draftTargetText": map[string]any{"type": "string"},
			},
			"required": []string{"type"},
		},
	}
}

func (r *Runtime) RunDistillationReview(ctx context.Context, rawPayload json.RawMessage, emit func(ev map[string]any)) {
	startedAt := time.Now()
	var payload DistillationReviewPayload
	_ = json.Unmarshal(rawPayload, &payload)

	ag, err := r.findReviewAgent(ctx, payload.AgentID, payload.AgentUsername)
	if err != nil {
		emit(map[string]any{"type": "error", "message": "REVIEW_AGENT_NOT_FOUND", "error": map[string]any{"code": "REVIEW_AGENT_NOT_FOUND", "message": err.Error()}})
		return
	}
	prov, apiKey, isChatGPT, err := r.resolveAgentProvider(ctx, ag)
	if err != nil {
		emit(map[string]any{"type": "error", "message": err.Error(), "error": map[string]any{"code": "PROVIDER_ROUTE_REQUIRED", "message": err.Error()}})
		return
	}

	msgID := payload.ReviewMessageID
	if msgID == "" {
		msgID = store.RandomID("distillation_review_message")
	}
	startMsg := map[string]any{
		"id": msgID,
		"author": map[string]any{
			"kind":            "agent",
			"agentId":         ag.ID,
			"username":        ag.Username,
			"nickname":        ag.Nickname,
			"avatar":          ag.Avatar,
			"annotationColor": ag.AnnotationColor,
		},
		"content":   "",
		"createdAt": store.NowISO(),
	}
	emit(map[string]any{"type": "start", "message": startMsg})

	var art *store.ArticleRecord
	if payload.Article.ID != "" {
		art, _ = r.store.GetArticle(ctx, payload.Article.ID)
	}
	snap := r.texts.Load(payload.Article.ID)
	if snap == nil && payload.Article.Text != "" {
		snap = &ArticleTextSnapshot{Text: payload.Article.Text}
	}
	if snap == nil && art != nil {
		snap = BuildFallbackSnapshot(art)
	}
	visible := ComputeVisibleRanges(art, payload.Annotation.Anchor)
	blockIdx := BuildBlockIndex(snap, visible)

	var userPrompt strings.Builder
	fmt.Fprintf(&userPrompt, "文章标题：%s\n", payload.Article.Title)
	if q := anchorQuote(payload.Annotation.Anchor); q != "" {
		fmt.Fprintf(&userPrompt, "划线原文：「%s」\n", q)
	}
	if payload.DistillationDraft != "" {
		fmt.Fprintf(&userPrompt, "\n当前沉淀草稿：\n%s\n", payload.DistillationDraft)
	} else {
		userPrompt.WriteString("\n用户还没有写沉淀草稿。\n")
	}
	userPrompt.WriteString("\n已有想法和讨论：\n")
	for _, c := range payload.Annotation.Comments {
		if strings.TrimSpace(c.Content) == "" || c.Pending {
			continue
		}
		name := "@" + c.Author.Username
		if c.Author.Nickname != "" {
			name = c.Author.Nickname + " (" + name + ")"
		}
		fmt.Fprintf(&userPrompt, "- [%s] %s: %s\n", c.ID, name, c.Content)
	}
	if payload.DistillationReviewTranscript != "" {
		fmt.Fprintf(&userPrompt, "\n此前沉淀审阅讨论：\n%s\n", payload.DistillationReviewTranscript)
	}
	if payload.DistillationReviewRequest != "" {
		fmt.Fprintf(&userPrompt, "\n读者审阅请求：%s\n", payload.DistillationReviewRequest)
	} else if payload.Instruction != "" {
		fmt.Fprintf(&userPrompt, "\n读者要求：%s\n", payload.Instruction)
	}
	if payload.DistillationReviewMode == "organize_discussion" {
		userPrompt.WriteString("\n请把高亮、想法和审阅讨论整理为可以补充到沉淀稿的新内容。草稿仅用于避免重复。不要评价、修改或删除已有草稿。proposal 只能是 insert。")
	} else {
		userPrompt.WriteString("\n请审阅这份沉淀草稿，全部通过调用 add_review_item 工具逐条提交：先提交一条 overview（含 stance 与 content），再提交具体的 finding 和可应用的 proposal。")
	}

	sysPrompt := fmt.Sprintf("你是沉淀审阅助手 %s。%s\n通过 add_review_item 逐条提交审阅项，先提交一条 overview，再提交具体的 finding 或 proposal。引用原文使用 [短引语](#b12)，引用讨论使用 [简短的讨论描述](#comment_x)。不要替读者改写整篇草稿或决定是否发布。targetText、insertAfterText 和 draftTargetText 必须逐字取自当前草稿。", ag.Nickname, ag.Soul) + responseLanguage(payload.UILanguage)
	tools := append(ReadingTools(), distillationReviewTool())
	history := []llm.Message{{Role: "user", Content: userPrompt.String()}}

	var (
		items       []map[string]any
		proposals   []map[string]any
		contentBits []string
		totalUsage  llm.Usage
		traceSteps  []map[string]any
		budget      = maxToolCallsPerRun
		lastText    string
	)

	for turn := 0; turn < maxToolCallsPerRun+2; turn++ {
		turnCtx, cancel := context.WithTimeout(ctx, turnTimeout)
		res, err := r.llm.StreamTurn(turnCtx, llm.Request{
			ProviderType:    prov.Type,
			PresetID:        prov.PresetID,
			BaseURL:         prov.BaseURL,
			APIKey:          apiKey,
			IsChatGPTOAuth:  isChatGPT,
			Model:           prov.ModelName,
			System:          sysPrompt,
			Messages:        history,
			Tools:           tools,
			Temperature:     ag.Temperature,
			ReasoningEffort: prov.ReasoningEffort,
		}, nil)
		cancel()
		if err != nil {
			r.recordExecutionAndTrace(ag, prov, payload.Article.ID, "distillation_review", "error", err.Error(), &totalUsage, time.Since(startedAt), traceSteps)
			emit(map[string]any{"type": "error", "message": err.Error()})
			return
		}
		totalUsage.Add(res.Usage)
		if strings.TrimSpace(res.Text) != "" {
			lastText = strings.TrimSpace(res.Text)
		}
		if len(res.ToolCalls) == 0 {
			break
		}
		history = append(history, llm.Message{
			Role:      "assistant",
			Content:   res.Text,
			ToolCalls: res.ToolCalls,
		})
		for _, tc := range res.ToolCalls {
			t0 := time.Now()
			var toolOut string
			var isErr bool
			if tc.Name == "add_review_item" {
				item, prop, vErr := parseAndValidateReviewItem(tc.Arguments, art, blockIdx, visible)
				if payload.DistillationReviewMode == "organize_discussion" && prop != nil && prop["kind"] != "insert" {
					vErr = errors.New("整理讨论只允许新增内容，请使用 insert")
				}
				if vErr != nil {
					toolOut = vErr.Error()
					isErr = true
				} else {
					items = append(items, item)
					if prop != nil {
						proposals = append(proposals, prop)
					}
					if c, _ := item["content"].(string); c != "" {
						contentBits = append(contentBits, c)
					}
					emit(map[string]any{"type": "item", "item": item})
					toolOut = "已记录。"
				}
			} else if budget <= 0 {
				toolOut = "工具调用次数已用完，请直接通过 add_review_item 提交审阅结论。"
				isErr = true
			} else {
				budget--
				toolOut, isErr = r.executeReadingTool(ctx, tc.Name, tc.Arguments, art, ag.ID, blockIdx, visible)
			}
			traceSteps = append(traceSteps, map[string]any{
				"stepIndex":   len(traceSteps),
				"eventType":   "tool_call",
				"toolName":    tc.Name,
				"latencyMs":   time.Since(t0).Milliseconds(),
				"resultCount": 1,
			})
			history = append(history, llm.Message{
				Role:       "tool",
				ToolCallID: tc.ID,
				ToolName:   tc.Name,
				Content:    toolOut,
				IsError:    isErr,
			})
		}
	}

	// Fallback: if a weaker model ignored tool calling and returned plain text, wrap as an overview item so the user still sees useful review output.
	if len(items) == 0 && lastText != "" {
		resolved := ResolveReplyLinks(lastText, art, blockIdx, visible)
		ov := map[string]any{
			"id":      store.RandomID("distillation_review_item"),
			"type":    "overview",
			"stance":  "mixed",
			"content": resolved,
		}
		items = append(items, ov)
		contentBits = append(contentBits, resolved)
		emit(map[string]any{"type": "item", "item": ov})
	}
	if len(items) == 0 {
		r.recordExecutionAndTrace(ag, prov, payload.Article.ID, "distillation_review", "error", "no_items", &totalUsage, time.Since(startedAt), traceSteps)
		emit(map[string]any{"type": "error", "message": "Provider returned no distillation review items"})
		return
	}

	r.recordExecutionAndTrace(ag, prov, payload.Article.ID, "distillation_review", "success", "", &totalUsage, time.Since(startedAt), traceSteps)
	doneMsg := map[string]any{
		"id":        startMsg["id"],
		"author":    startMsg["author"],
		"createdAt": startMsg["createdAt"],
		"content":   strings.Join(contentBits, "\n\n"),
		"items":     items,
		"proposals": proposals,
	}
	emit(map[string]any{"type": "done", "message": doneMsg})
}

func parseAndValidateReviewItem(rawArgs string, art *store.ArticleRecord, bi *BlockIndex, vis []TextRange) (map[string]any, map[string]any, error) {
	var a struct {
		Type            string `json:"type"`
		Stance          string `json:"stance"`
		Category        string `json:"category"`
		Severity        string `json:"severity"`
		Kind            string `json:"kind"`
		Title           string `json:"title"`
		Content         string `json:"content"`
		Rationale       string `json:"rationale"`
		InsertAfterText string `json:"insertAfterText"`
		TargetText      string `json:"targetText"`
		ReplacementText string `json:"replacementText"`
		DraftTargetText string `json:"draftTargetText"`
	}
	if err := json.Unmarshal([]byte(rawArgs), &a); err != nil {
		return nil, nil, fmt.Errorf("invalid JSON arguments")
	}
	itemID := store.RandomID("distillation_review_item")
	switch a.Type {
	case "overview":
		if a.Stance != "solid" && a.Stance != "mixed" && a.Stance != "weak" {
			a.Stance = "mixed"
		}
		if strings.TrimSpace(a.Content) == "" {
			return nil, nil, fmt.Errorf("overview requires content")
		}
		return map[string]any{
			"id":      itemID,
			"type":    "overview",
			"stance":  a.Stance,
			"content": ResolveReplyLinks(strings.TrimSpace(a.Content), art, bi, vis),
		}, nil, nil

	case "finding":
		if a.Category == "" {
			a.Category = "logic"
		}
		if a.Severity != "low" && a.Severity != "medium" && a.Severity != "high" {
			a.Severity = "medium"
		}
		if strings.TrimSpace(a.Title) == "" || strings.TrimSpace(a.Content) == "" {
			return nil, nil, fmt.Errorf("finding requires title and content")
		}
		item := map[string]any{
			"id":       itemID,
			"type":     "finding",
			"category": a.Category,
			"severity": a.Severity,
			"title":    strings.TrimSpace(a.Title),
			"content":  ResolveReplyLinks(strings.TrimSpace(a.Content), art, bi, vis),
		}
		if a.DraftTargetText != "" {
			item["draftTargetText"] = a.DraftTargetText
		}
		return item, nil, nil

	case "proposal":
		if a.Kind != "insert" && a.Kind != "replace" && a.Kind != "delete" {
			return nil, nil, fmt.Errorf("proposal requires kind: insert | replace | delete")
		}
		if strings.TrimSpace(a.Title) == "" {
			return nil, nil, fmt.Errorf("proposal requires title")
		}
		prop := map[string]any{
			"id":        store.RandomID("distillation_proposal"),
			"kind":      a.Kind,
			"status":    "pending",
			"title":     strings.TrimSpace(a.Title),
			"updatedAt": store.NowISO(),
		}
		if a.Rationale != "" {
			prop["rationale"] = ResolveReplyLinks(strings.TrimSpace(a.Rationale), art, bi, vis)
		}
		if a.InsertAfterText != "" {
			prop["insertAfterText"] = a.InsertAfterText
		}
		if a.TargetText != "" {
			prop["targetText"] = a.TargetText
		}
		if a.Kind == "replace" {
			if a.TargetText == "" || a.ReplacementText == "" {
				return nil, nil, fmt.Errorf("replace proposal requires targetText and replacementText")
			}
			prop["replacementText"] = a.ReplacementText
		} else if a.Kind == "delete" {
			if a.TargetText == "" {
				return nil, nil, fmt.Errorf("delete proposal requires targetText")
			}
		} else if a.Kind == "insert" {
			if strings.TrimSpace(a.Content) == "" {
				return nil, nil, fmt.Errorf("insert proposal requires content")
			}
			prop["content"] = a.Content
		}
		return map[string]any{
			"id":       itemID,
			"type":     "proposal",
			"proposal": prop,
		}, prop, nil

	default:
		return nil, nil, fmt.Errorf("unsupported item type: %s", a.Type)
	}
}

// ── Prompt & Session Persistence Helpers ────────────────────────────────────

func responseLanguage(locale string) string {
	language := "简体中文"
	switch locale {
	case "en":
		language = "English"
	case "ja":
		language = "自然な日本語"
	}
	return "\n\n回复语言：最终面向读者的自然语言内容必须使用" + language + "。引用原文、用户名、助手名、代码、JSON 字段名和工具参数保持原样，不要为了语言设置翻译这些内容。"
}

func buildAssistantSystemPrompt(ag *store.Agent, art *store.ArticleRecord, hasText bool) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "你是阅读伴读助手 %s（@%s）。\n", ag.Nickname, ag.Username)
	if strings.TrimSpace(ag.Soul) != "" {
		sb.WriteString(strings.TrimSpace(ag.Soul))
		sb.WriteString("\n")
	}
	if art != nil && art.Title != "" {
		fmt.Fprintf(&sb, "当前阅读作品：《%s》", art.Title)
		if art.Byline != "" {
			fmt.Fprintf(&sb, "（作者：%s）", art.Byline)
		}
		sb.WriteString("\n")
	}
	sb.WriteString("回答原则：直接给出克制、具体、有原文依据的洞察，不改写读者的想法，不寒暄。")
	if hasText {
		sb.WriteString("需要核对上下文或细节时，优先使用 article_outline / read_article / search_article / search_reading_memory / read_thread 工具。引用原文段落时可直接标注段落号（如 [短引语](#b12) 或 b12），系统会自动转成可跳转链接。")
	}
	return sb.String()
}

func (r *Runtime) buildDeliveryPrompt(art *store.ArticleRecord, ag *store.Agent, req DeliveryRequest, sess *articleSessionFile) (string, []string, json.RawMessage) {
	cursorKey := ag.ID + "|" + req.Channel.Key()
	delivered := map[string]bool{}
	for _, id := range sess.Delivered[cursorKey] {
		delivered[id] = true
	}

	var sb strings.Builder
	var newIDs []string
	var anchorRaw json.RawMessage

	switch req.Channel.Kind {
	case "chat":
		var quote string
		var lines []string
		if len(art.ReaderChatState) > 0 {
			var cs struct {
				Sessions []struct {
					ID       string `json:"id"`
					Messages []struct {
						ID          string `json:"id"`
						Role        string `json:"role"`
						Content     string `json:"content"`
						AssistantID string `json:"assistantId"`
						Context     *struct {
							Quote  string          `json:"quote"`
							Anchor json.RawMessage `json:"anchor"`
						} `json:"context"`
					} `json:"messages"`
				} `json:"sessions"`
			}
			if json.Unmarshal(art.ReaderChatState, &cs) == nil {
				for _, s0 := range cs.Sessions {
					if s0.ID != req.Channel.SessionID {
						continue
					}
					for _, m := range s0.Messages {
						if m.Context != nil && m.Context.Quote != "" {
							quote = m.Context.Quote
							if len(m.Context.Anchor) > 0 {
								anchorRaw = m.Context.Anchor
							}
						}
						if delivered[m.ID] || strings.TrimSpace(m.Content) == "" {
							continue
						}
						newIDs = append(newIDs, m.ID)
						label := "读者"
						if m.Role == "assistant" {
							if m.AssistantID == ag.ID {
								label = fmt.Sprintf("你（@%s）", ag.Username)
							} else {
								label = "其他助手"
							}
						}
						line := fmt.Sprintf("[%s] %s：%s", m.ID, label, strings.TrimSpace(m.Content))
						if m.Role == "user" && m.Context != nil && m.Context.Quote != "" {
							line += fmt.Sprintf("\n（针对选中的原文：「%s」）", m.Context.Quote)
						}
						lines = append(lines, line)
					}
				}
			}
		}
		if len(lines) == 0 && req.Instruction == "" {
			return "", nil, anchorRaw
		}
		fmt.Fprintf(&sb, "【问一问｜会话 %s】", req.Channel.SessionID)
		if quote != "" {
			fmt.Fprintf(&sb, "读者最近选中的划线原文：「%s」", quote)
		}
		if len(lines) > 0 {
			sb.WriteString("\n\n")
			sb.WriteString(strings.Join(lines, "\n"))
		}
		if req.Instruction != "" {
			fmt.Fprintf(&sb, "\n\n读者的具体要求：%s", req.Instruction)
		}
		sb.WriteString("\n\n请直接回答读者的问题。")
		return sb.String(), newIDs, anchorRaw

	default:
		var ann *store.AnnotationRecord
		for i := range art.Annotations {
			if art.Annotations[i].ID == req.Channel.AnnotationID {
				ann = &art.Annotations[i]
				break
			}
		}
		if ann == nil {
			return "", nil, nil
		}
		anchorRaw = ann.Anchor
		quote := anchorQuote(ann.Anchor)

		var lines []string
		for _, c := range ann.Comments {
			if c.Pending || strings.TrimSpace(c.Content) == "" {
				continue
			}
			if req.Channel.Kind == "thread" && c.ID != req.Channel.ThreadID && c.ReplyTo != req.Channel.ThreadID {
				continue
			}
			if delivered[c.ID] {
				continue
			}
			newIDs = append(newIDs, c.ID)
			var label string
			if c.Author.Kind == "agent" {
				if c.Author.AgentID == ag.ID {
					label = fmt.Sprintf("你（@%s）", ag.Username)
				} else {
					nick := c.Author.Nickname
					if nick == "" {
						nick = c.Author.Username
					}
					label = fmt.Sprintf("%s（@%s）", nick, c.Author.Username)
				}
			} else {
				nick := c.Author.Nickname
				if nick == "" {
					nick = c.Author.Username
				}
				label = fmt.Sprintf("%s（读者）", nick)
			}
			lines = append(lines, fmt.Sprintf("[%s] %s：%s", c.ID, label, strings.TrimSpace(c.Content)))
		}
		if len(lines) == 0 && req.Instruction == "" && req.ReviewTargetCommentID == "" && req.Channel.Kind != "annotation" {
			return "", nil, anchorRaw
		}

		if req.Channel.Kind == "thread" {
			fmt.Fprintf(&sb, "【讨论串 %s｜批注 %s】", req.Channel.ThreadID, ann.ID)
		} else {
			fmt.Fprintf(&sb, "【批注 %s】", ann.ID)
		}
		if quote != "" {
			fmt.Fprintf(&sb, "划线原文：「%s」", quote)
		}
		if len(lines) > 0 {
			sb.WriteString("\n\n")
			sb.WriteString(strings.Join(lines, "\n"))
		}
		if req.ReviewTargetCommentID != "" {
			fmt.Fprintf(&sb, "\n\n请复核想法 [%s]：先判断它有没有原文依据、推理缺口、表达风险或可保留价值，再给出可执行的观点，不要改写读者的想法。", req.ReviewTargetCommentID)
		}
		if req.Instruction != "" {
			fmt.Fprintf(&sb, "\n\n读者的具体要求：%s", req.Instruction)
		}
		if req.Channel.Kind == "thread" {
			sb.WriteString("\n\n请在这个讨论串里回复。")
		} else {
			sb.WriteString("\n\n请就这段原文写一条新的想法，它会作为新的讨论串发布：只写一个可带走的观点或判断框架，不要写成对话回复，不要 @ 任何人。")
		}
		return sb.String(), newIDs, anchorRaw
	}
}

func (r *Runtime) reconcileRetractions(art *store.ArticleRecord, sess *articleSessionFile, agentID string) []string {
	liveIDs := map[string]bool{}
	for _, a := range art.Annotations {
		for _, c := range a.Comments {
			liveIDs[c.ID] = true
		}
	}
	if len(art.ReaderChatState) > 0 {
		var cs struct {
			Sessions []struct {
				Messages []struct {
					ID string `json:"id"`
				} `json:"messages"`
			} `json:"sessions"`
		}
		if json.Unmarshal(art.ReaderChatState, &cs) == nil {
			for _, s0 := range cs.Sessions {
				for _, m := range s0.Messages {
					liveIDs[m.ID] = true
				}
			}
		}
	}
	prefix := agentID + "|"
	var retracted []string
	for k, ids := range sess.Delivered {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		var kept []string
		for _, id := range ids {
			if liveIDs[id] {
				kept = append(kept, id)
			} else {
				retracted = append(retracted, "["+id+"]")
			}
		}
		sess.Delivered[k] = kept
	}
	return retracted
}

func (r *Runtime) commitMainConversation(ctx context.Context, articleID, agentID string, ch Channel, deliveredUser, assistantAnswer string, newMsgIDs []string, replyID string) {
	r.fileMu.Lock()
	defer r.fileMu.Unlock()
	if ctx.Err() != nil {
		return
	}
	sess := r.loadSessionFileLocked(articleID)
	conv := sess.Conversations[agentID]
	conv = append(conv,
		llm.Message{Role: "user", Content: deliveredUser},
		llm.Message{Role: "assistant", Content: assistantAnswer},
	)
	// Compact main conversation if serialized length reaches 200k chars.
	if raw, _ := json.Marshal(conv); len(raw) >= mainCompactChars && len(conv) > 6 {
		summary := summarizeDroppedExchanges(conv[:len(conv)-4])
		conv = append([]llm.Message{{Role: "user", Content: "【历史对话摘要】\n" + summary}}, conv[len(conv)-4:]...)
	}
	sess.Conversations[agentID] = conv

	cursorKey := agentID + "|" + ch.Key()
	sess.Delivered[cursorKey] = appendUnique(sess.Delivered[cursorKey], append(newMsgIDs, replyID)...)
	if ch.Kind == "annotation" && replyID != "" {
		tKey := agentID + "|thread:" + replyID
		sess.Delivered[tKey] = appendUnique(sess.Delivered[tKey], replyID)
	}
	r.saveSessionFileLocked(articleID, sess)
}

func summarizeDroppedExchanges(msgs []llm.Message) string {
	var parts []string
	for _, m := range msgs {
		r := []rune(strings.TrimSpace(m.Content))
		if len(r) > 200 {
			r = append(r[:200], '…')
		}
		parts = append(parts, fmt.Sprintf("%s: %s", m.Role, string(r)))
	}
	if len(parts) > 20 {
		parts = parts[len(parts)-20:]
	}
	return strings.Join(parts, "\n")
}

func appendUnique(dst []string, items ...string) []string {
	seen := make(map[string]bool, len(dst))
	for _, v := range dst {
		seen[v] = true
	}
	for _, v := range items {
		if v != "" && !seen[v] {
			seen[v] = true
			dst = append(dst, v)
		}
	}
	return dst
}

func (r *Runtime) RemoveArticle(articleID string) error {
	safe, err := SafeArticleID(articleID)
	if err != nil {
		return err
	}

	r.mu.Lock()
	for key, run := range r.active {
		if run.articleID == articleID {
			run.cancel()
			delete(r.active, key)
		}
	}
	r.mu.Unlock()

	r.fileMu.Lock()
	defer r.fileMu.Unlock()
	r.texts.mu.Lock()
	defer r.texts.mu.Unlock()
	delete(r.texts.cache, articleID)
	r.texts.order = slices.DeleteFunc(r.texts.order, func(id string) bool { return id == articleID })

	var failures []error
	for _, suffix := range []string{".text.json", ".text.json.tmp", ".mygo-sessions.json", ".mygo-sessions.json.tmp", ".sqlite", ".sqlite-wal", ".sqlite-shm", ".pending"} {
		if err := os.Remove(filepath.Join(r.sessionsDir, safe+suffix)); err != nil && !os.IsNotExist(err) {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (r *Runtime) sessionFilePath(articleID string) (string, error) {
	safe, err := SafeArticleID(articleID)
	if err != nil {
		return "", err
	}
	return filepath.Join(r.sessionsDir, safe+".mygo-sessions.json"), nil
}

func (r *Runtime) loadSessionFile(articleID string) *articleSessionFile {
	r.fileMu.Lock()
	defer r.fileMu.Unlock()
	return r.loadSessionFileLocked(articleID)
}

func (r *Runtime) loadSessionFileLocked(articleID string) *articleSessionFile {
	out := &articleSessionFile{
		Conversations: map[string][]llm.Message{},
		Delivered:     map[string][]string{},
	}
	p, err := r.sessionFilePath(articleID)
	if err != nil {
		return out
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(raw, out)
	if out.Conversations == nil {
		out.Conversations = map[string][]llm.Message{}
	}
	if out.Delivered == nil {
		out.Delivered = map[string][]string{}
	}
	return out
}

func (r *Runtime) saveSessionFileLocked(articleID string, sess *articleSessionFile) {
	p, err := r.sessionFilePath(articleID)
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	b, err := json.Marshal(sess)
	if err != nil {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, p)
	}
}

func (r *Runtime) findAgent(ctx context.Context, agentID string, allowDisabled bool) (*store.Agent, error) {
	agents, err := r.store.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	for i := range agents {
		if agents[i].ID == agentID {
			if !agents[i].Enabled && !(allowDisabled && agents[i].Kind == "annotation") {
				return nil, fmt.Errorf("AGENT_NOT_FOUND")
			}
			return &agents[i], nil
		}
	}
	return nil, fmt.Errorf("AGENT_NOT_FOUND")
}

func (r *Runtime) findReviewAgent(ctx context.Context, agentID, username string) (*store.Agent, error) {
	agents, err := r.store.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	for i := range agents {
		a := &agents[i]
		if a.Kind != "review" || !a.Enabled {
			continue
		}
		if (agentID != "" && a.ID == agentID) || (username != "" && a.Username == username) {
			return a, nil
		}
	}
	return nil, fmt.Errorf("REVIEW_AGENT_NOT_FOUND")
}

func (r *Runtime) resolveAgentProvider(ctx context.Context, ag *store.Agent) (*store.LlmProvider, string, bool, error) {
	cfg, err := r.store.ReadSettings(ctx)
	if err != nil {
		return nil, "", false, err
	}
	override := cfg.ReadingAssistantProviderID
	if ag.Kind == "review" {
		override = cfg.ReviewAssistantProviderID
	}
	id := cfg.TaskProviderID(override)
	if id == "" {
		return nil, "", false, fmt.Errorf("PROVIDER_ROUTE_REQUIRED")
	}
	prov, key, oauth, err := r.resolveProvider(ctx, id)
	if err == nil && prov == nil {
		err = fmt.Errorf("PROVIDER_ROUTE_REQUIRED")
	}
	return prov, key, oauth, err
}

func (r *Runtime) recordExecutionAndTrace(
	ag *store.Agent,
	prov *store.LlmProvider,
	articleID, taskType, status, failReason string,
	usage *llm.Usage,
	dur time.Duration,
	traceSteps []map[string]any,
) {
	var u *store.ExecutionUsage
	if usage != nil && (usage.InputTokens > 0 || usage.OutputTokens > 0 || usage.TotalTokens > 0) {
		u = &store.ExecutionUsage{
			InputTokens:       usage.InputTokens,
			OutputTokens:      usage.OutputTokens,
			ReasoningTokens:   usage.ReasoningTokens,
			CachedInputTokens: usage.CachedInputTokens,
			CacheWriteTokens:  usage.CacheWriteTokens,
			TotalTokens:       usage.TotalTokens,
		}
	}
	_ = r.store.InsertAssistantExecutionRun(context.Background(), store.AssistantExecutionInsert{
		AgentID:        ag.ID,
		AgentUsername:  ag.Username,
		AgentNickname:  ag.Nickname,
		TaskType:       taskType,
		RequestedMode:  "fast_response",
		EffectiveMode:  "fast_response",
		ProviderID:     prov.ID,
		ProviderName:   prov.Name,
		ModelName:      prov.ModelName,
		Status:         status,
		FallbackReason: failReason,
		Usage:          u,
		DurationMs:     dur.Milliseconds(),
		StepCount:      len(traceSteps),
		TraceSteps:     traceSteps,
	})
	entry := map[string]any{
		"at":         store.NowISO(),
		"taskType":   taskType,
		"agentId":    ag.ID,
		"articleId":  articleID,
		"providerId": prov.ID,
		"modelName":  prov.ModelName,
		"status":     status,
		"error":      failReason,
		"durationMs": dur.Milliseconds(),
		"stepCount":  len(traceSteps),
		"steps":      traceSteps,
	}
	if line, err := json.Marshal(entry); err == nil {
		if f, err := os.OpenFile(r.tracePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			_, _ = f.Write(append(line, '\n'))
			_ = f.Close()
		}
	}
}

func (r *Runtime) ListTraces(taskType, agentID, articleID string, failureOnly bool, limit int) []map[string]any {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	raw, err := os.ReadFile(r.tracePath)
	if err != nil {
		return []map[string]any{}
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	var out []map[string]any
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		if taskType != "" && m["taskType"] != taskType {
			continue
		}
		if agentID != "" && m["agentId"] != agentID {
			continue
		}
		if articleID != "" && m["articleId"] != articleID {
			continue
		}
		if failureOnly && m["status"] == "success" {
			continue
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := out[i]["at"].(string)
		b, _ := out[j]["at"].(string)
		return a > b
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

func (r *Runtime) ClearTraces() error {
	err := os.Remove(r.tracePath)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
