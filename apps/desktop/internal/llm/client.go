package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Message struct {
	Role       string     `json:"role"` // "user" | "assistant" | "tool"
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"toolCalls,omitempty"`
	ToolCallID string     `json:"toolCallId,omitempty"`
	ToolName   string     `json:"toolName,omitempty"`
	IsError    bool       `json:"isError,omitempty"`
}

type Usage struct {
	InputTokens       int64 `json:"inputTokens"`
	OutputTokens      int64 `json:"outputTokens"`
	ReasoningTokens   int64 `json:"reasoningTokens"`
	CachedInputTokens int64 `json:"cachedInputTokens"`
	CacheWriteTokens  int64 `json:"cacheWriteTokens"`
	TotalTokens       int64 `json:"totalTokens"`
}

func (u *Usage) Add(other Usage) {
	u.InputTokens += other.InputTokens
	u.OutputTokens += other.OutputTokens
	u.ReasoningTokens += other.ReasoningTokens
	u.CachedInputTokens += other.CachedInputTokens
	u.CacheWriteTokens += other.CacheWriteTokens
	u.TotalTokens += other.TotalTokens
}

type TurnResult struct {
	Text      string
	ToolCalls []ToolCall
	Usage     Usage
}

type Request struct {
	ProviderType    string
	PresetID        string
	BaseURL         string
	APIKey          string
	IsChatGPTOAuth  bool
	Model           string
	System          string
	Messages        []Message
	Tools           []ToolDef
	Temperature     float64
	MaxTokens       int
	ReasoningEffort string
}

type ModelInfo struct {
	ID                        string   `json:"id"`
	Name                      string   `json:"name"`
	SupportedReasoningEfforts []string `json:"supportedReasoningEfforts,omitempty"`
}

const (
	DefaultResponseHeaderTimeout = 45 * time.Second
	DefaultStreamIdleTimeout     = 45 * time.Second
	DefaultRetryBackoff          = 400 * time.Millisecond
	DefaultMaxPreTokenRetries    = 1
)

var ErrStreamIdleTimeout = errors.New("llm stream idle timeout")

type ClientOptions struct {
	ResponseHeaderTimeout time.Duration
	StreamIdleTimeout     time.Duration
	RetryBackoff          time.Duration
	MaxPreTokenRetries    *int
	Transport             http.RoundTripper
}

type Client struct {
	http               *http.Client
	StreamIdleTimeout  time.Duration
	RetryBackoff       time.Duration
	MaxPreTokenRetries int
}

func NewTransport(responseHeaderTimeout time.Duration) *http.Transport {
	if responseHeaderTimeout <= 0 {
		responseHeaderTimeout = DefaultResponseHeaderTimeout
	}
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
	}
}

func NewClient() *Client {
	return NewClientWithOptions(ClientOptions{})
}

func NewClientWithOptions(opts ClientOptions) *Client {
	tr := opts.Transport
	if tr == nil {
		tr = NewTransport(opts.ResponseHeaderTimeout)
	}
	idleTimeout := opts.StreamIdleTimeout
	if idleTimeout <= 0 {
		idleTimeout = DefaultStreamIdleTimeout
	}
	backoff := opts.RetryBackoff
	if backoff <= 0 {
		backoff = DefaultRetryBackoff
	}
	maxRetries := DefaultMaxPreTokenRetries
	if opts.MaxPreTokenRetries != nil {
		maxRetries = *opts.MaxPreTokenRetries
	}
	return &Client{
		http:               &http.Client{Transport: tr},
		StreamIdleTimeout:  idleTimeout,
		RetryBackoff:       backoff,
		MaxPreTokenRetries: maxRetries,
	}
}

func (c *Client) idleTimeout() time.Duration {
	if c.StreamIdleTimeout > 0 {
		return c.StreamIdleTimeout
	}
	return DefaultStreamIdleTimeout
}

type idleTimeoutReader struct {
	rc        io.ReadCloser
	timeout   time.Duration
	cancelReq context.CancelFunc

	mu       sync.Mutex
	timer    *time.Timer
	closed   atomic.Bool
	timedOut atomic.Bool
}

func newIdleTimeoutReader(rc io.ReadCloser, timeout time.Duration, cancelReq context.CancelFunc) *idleTimeoutReader {
	r := &idleTimeoutReader{
		rc:        rc,
		timeout:   timeout,
		cancelReq: cancelReq,
	}
	if timeout > 0 {
		r.timer = time.AfterFunc(timeout, r.onTimeout)
	}
	return r
}

func (r *idleTimeoutReader) onTimeout() {
	r.mu.Lock()
	if r.closed.Load() {
		r.mu.Unlock()
		return
	}
	r.timedOut.Store(true)
	r.mu.Unlock()
	// Cancel the request context rather than closing rc from another goroutine
	// so net/http tears down the stalled stream without racing with Read.
	if r.cancelReq != nil {
		r.cancelReq()
	}
}

func (r *idleTimeoutReader) Read(p []byte) (int, error) {
	if r.timedOut.Load() {
		return 0, ErrStreamIdleTimeout
	}
	n, err := r.rc.Read(p)
	if n > 0 && r.timer != nil && !r.closed.Load() {
		r.mu.Lock()
		if !r.closed.Load() && !r.timedOut.Load() {
			r.timer.Reset(r.timeout)
		}
		r.mu.Unlock()
	}
	if err != nil && r.timedOut.Load() {
		return n, ErrStreamIdleTimeout
	}
	return n, err
}

func (r *idleTimeoutReader) Close() error {
	r.mu.Lock()
	alreadyClosed := r.closed.Swap(true)
	if r.timer != nil {
		r.timer.Stop()
	}
	r.mu.Unlock()
	if alreadyClosed {
		return nil
	}
	return r.rc.Close()
}

type toolCallBuilder struct {
	id   string
	name strings.Builder
	args strings.Builder
}

func (b *toolCallBuilder) build(fallbackID string) ToolCall {
	id := b.id
	if id == "" {
		id = fallbackID
	}
	return ToolCall{
		ID:        id,
		Name:      b.name.String(),
		Arguments: b.args.String(),
	}
}

func isTransientStreamError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, ErrStreamIdleTimeout) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return !errors.Is(urlErr.Err, context.Canceled)
	}
	return false
}

func (c *Client) openStreamBody(ctx context.Context, endpoint string, body []byte, headers map[string]string) (io.ReadCloser, func(), error) {
	reqCtx, cancelReq := context.WithCancel(ctx)
	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		cancelReq()
		return nil, nil, err
	}
	for k, v := range headers {
		httpReq.Header.Set(k, v)
	}
	resp, err := c.http.Do(httpReq)
	if err != nil {
		cancelReq()
		return nil, nil, err
	}
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		cancelReq()
		return nil, nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	reader := newIdleTimeoutReader(resp.Body, c.idleTimeout(), cancelReq)
	// Close body before canceling reqCtx so healthy EOF connections return to the idle pool.
	cleanup := func() {
		_ = reader.Close()
		cancelReq()
	}
	return reader, cleanup, nil
}

var (
	openAIVersionSuffix    = regexp.MustCompile(`/v\d+(?:beta)?$`)
	anthropicVersionSuffix = regexp.MustCompile(`/v\d+$`)
	effortOrder            = []string{"none", "minimal", "low", "medium", "high", "xhigh", "max"}
)

func NormalizeBaseURL(providerType, baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	switch providerType {
	case "anthropic":
		if base == "" {
			return "https://api.anthropic.com/v1"
		}
		if anthropicVersionSuffix.MatchString(base) {
			return base
		}
		return base + "/v1"
	case "gemini":
		if base == "" {
			return "https://generativelanguage.googleapis.com/v1beta"
		}
		base = strings.TrimSuffix(base, "/v1beta")
		return base + "/v1beta"
	default:
		if base == "" {
			return "https://api.openai.com/v1"
		}
		if openAIVersionSuffix.MatchString(base) {
			return base
		}
		return base + "/v1"
	}
}

func NormalizeEfforts(raw []string) []string {
	allowed := map[string]bool{}
	for _, e := range raw {
		v := strings.ToLower(strings.TrimSpace(e))
		if v == "off" {
			v = "none"
		}
		allowed[v] = true
	}
	out := make([]string, 0, len(allowed))
	for _, e := range effortOrder {
		if allowed[e] {
			out = append(out, e)
		}
	}
	return out
}

func ThinkingLevelsForProvider(providerType, presetID, modelName string, chatGPTCaps map[string][]string) (supported []string, defaultEffort string) {
	model := strings.TrimSpace(modelName)
	if model == "" {
		return []string{}, "none"
	}
	if presetID == "chatgpt" {
		if caps, ok := chatGPTCaps[model]; ok {
			supported = NormalizeEfforts(caps)
		} else {
			supported = inferModelThinkingEfforts("openai-responses", model)
			if len(supported) == 0 {
				supported = []string{"low", "medium", "high", "xhigh", "max"}
			}
		}
	} else {
		supported = inferModelThinkingEfforts(providerType, model)
	}
	if len(supported) == 0 || (len(supported) == 1 && supported[0] == "none") {
		return []string{}, "none"
	}
	for _, e := range supported {
		if e == "none" {
			return supported, "none"
		}
	}
	return supported, supported[0]
}

func inferModelThinkingEfforts(providerType, model string) []string {
	m := strings.ToLower(model)
	switch {
	case strings.Contains(m, "gpt-5") || strings.Contains(m, "o1") || strings.Contains(m, "o3") || strings.Contains(m, "o4"):
		return []string{"none", "low", "medium", "high"}
	case strings.Contains(m, "claude-3-7") || strings.Contains(m, "claude-3.7") || strings.Contains(m, "claude-4") || strings.Contains(m, "claude-sonnet-4") || strings.Contains(m, "claude-opus-4") || strings.Contains(m, "claude-haiku-4"):
		return []string{"none", "low", "medium", "high"}
	case strings.Contains(m, "gemini-2.5") || strings.Contains(m, "gemini-3") || strings.Contains(m, "thinking"):
		return []string{"none", "low", "medium", "high"}
	case strings.Contains(m, "deepseek-r1") || strings.Contains(m, "deepseek-reasoner") || strings.Contains(m, "qwq") || strings.Contains(m, "qwen3") || strings.Contains(m, "doubao-seed"):
		return []string{"none", "low", "medium", "high"}
	case providerType == "openai-responses" && strings.Contains(m, "codex"):
		return []string{"low", "medium", "high", "xhigh"}
	default:
		return []string{}
	}
}

func (c *Client) ListModels(ctx context.Context, providerType, presetID, baseURL, apiKey string) ([]ModelInfo, map[string][]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()

	if presetID == "chatgpt" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.openai.com/v1/models", nil)
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("Authorization", "Bearer "+apiKey)
		req.Header.Set("Accept", "application/json")
		var raw struct {
			Models []struct {
				Slug                    string            `json:"slug"`
				DisplayName             string            `json:"display_name"`
				Visibility              string            `json:"visibility"`
				SupportedReasoningLevel []json.RawMessage `json:"supported_reasoning_levels"`
			} `json:"models"`
			Data []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"data"`
		}
		if err := c.doJSON(req, &raw); err != nil {
			return nil, nil, err
		}
		caps := map[string][]string{}
		seen := map[string]bool{}
		var out []ModelInfo
		if len(raw.Models) > 0 {
			for _, m := range raw.Models {
				slug := strings.TrimSpace(m.Slug)
				if slug == "" || (m.Visibility != "" && m.Visibility != "list") || seen[slug] {
					continue
				}
				seen[slug] = true
				var efforts []string
				for _, r := range m.SupportedReasoningLevel {
					var s string
					if json.Unmarshal(r, &s) == nil && s != "" {
						efforts = append(efforts, s)
						continue
					}
					var obj struct {
						Effort string `json:"effort"`
					}
					if json.Unmarshal(r, &obj) == nil && obj.Effort != "" {
						efforts = append(efforts, obj.Effort)
					}
				}
				norm := NormalizeEfforts(efforts)
				if len(norm) > 0 {
					caps[slug] = norm
				}
				name := strings.TrimSpace(m.DisplayName)
				if name == "" {
					name = slug
				}
				out = append(out, ModelInfo{
					ID:                        slug,
					Name:                      name,
					SupportedReasoningEfforts: norm,
				})
			}
			return out, caps, nil
		}
		for _, m := range raw.Data {
			id := strings.TrimSpace(m.ID)
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			name := strings.TrimSpace(m.Name)
			if name == "" {
				name = id
			}
			out = append(out, ModelInfo{ID: id, Name: name})
		}
		return out, caps, nil
	}

	base := NormalizeBaseURL(providerType, baseURL)
	switch providerType {
	case "anthropic":
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
		var resp struct {
			Data []struct {
				ID          string `json:"id"`
				DisplayName string `json:"display_name"`
			} `json:"data"`
		}
		if err := c.doJSON(req, &resp); err != nil {
			return nil, nil, err
		}
		seen := map[string]bool{}
		out := make([]ModelInfo, 0, len(resp.Data))
		for _, m := range resp.Data {
			if m.ID == "" || seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			name := m.DisplayName
			if name == "" {
				name = m.ID
			}
			out = append(out, ModelInfo{ID: m.ID, Name: name})
		}
		return out, nil, nil

	case "gemini":
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models?key="+url.QueryEscape(apiKey), nil)
		if err != nil {
			return nil, nil, err
		}
		var resp struct {
			Models []struct {
				Name        string `json:"name"`
				DisplayName string `json:"displayName"`
			} `json:"models"`
		}
		if err := c.doJSON(req, &resp); err != nil {
			return nil, nil, err
		}
		seen := map[string]bool{}
		out := make([]ModelInfo, 0, len(resp.Models))
		for _, m := range resp.Models {
			id := strings.TrimPrefix(m.Name, "models/")
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			name := m.DisplayName
			if name == "" {
				name = id
			}
			out = append(out, ModelInfo{ID: id, Name: name})
		}
		return out, nil, nil

	default:
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/models", nil)
		if err != nil {
			return nil, nil, err
		}
		if apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
		var resp struct {
			Data []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"data"`
		}
		if err := c.doJSON(req, &resp); err != nil {
			return nil, nil, err
		}
		seen := map[string]bool{}
		out := make([]ModelInfo, 0, len(resp.Data))
		for _, m := range resp.Data {
			if m.ID == "" || seen[m.ID] {
				continue
			}
			seen[m.ID] = true
			name := m.Name
			if name == "" {
				name = m.ID
			}
			out = append(out, ModelInfo{ID: m.ID, Name: name})
		}
		return out, nil, nil
	}
}

func (c *Client) Complete(ctx context.Context, req Request) (string, error) {
	res, err := c.StreamTurn(ctx, req, nil)
	return res.Text, err
}

func (c *Client) CompleteWithUsage(ctx context.Context, req Request) (TurnResult, error) {
	return c.StreamTurn(ctx, req, nil)
}

func (c *Client) Stream(ctx context.Context, req Request, onDelta func(string)) error {
	_, err := c.StreamTurn(ctx, req, onDelta)
	return err
}

// StreamTurn executes a single model turn supporting streaming text, tool calls, and token usage.
func (c *Client) StreamTurn(ctx context.Context, req Request, onDelta func(string)) (TurnResult, error) {
	if req.MaxTokens <= 0 {
		req.MaxTokens = 4096
	}
	if req.IsChatGPTOAuth || req.PresetID == "chatgpt" {
		req.IsChatGPTOAuth = true
		req.ProviderType = "openai-responses"
		req.BaseURL = "https://api.openai.com/v1"
	}
	maxRetries := c.MaxPreTokenRetries
	if maxRetries < 0 {
		maxRetries = 0
	}
	backoff := c.RetryBackoff
	if backoff < 0 {
		backoff = 0
	}

	for attempt := 0; ; attempt++ {
		emitted := false
		emit := func(delta string) {
			if delta != "" {
				emitted = true
				if onDelta != nil {
					onDelta(delta)
				}
			}
		}
		var (
			res TurnResult
			err error
		)
		switch req.ProviderType {
		case "anthropic":
			res, err = c.streamAnthropic(ctx, req, emit)
		case "gemini":
			res, err = c.streamGemini(ctx, req, emit)
		case "openai-responses":
			res, err = c.streamOpenAIResponses(ctx, req, emit)
		default:
			res, err = c.streamOpenAIChat(ctx, req, emit)
		}
		if err == nil {
			return res, nil
		}
		if emitted || attempt >= maxRetries || ctx.Err() != nil || !isTransientStreamError(err) {
			return TurnResult{}, err
		}
		if backoff > 0 {
			timer := time.NewTimer(backoff)
			select {
			case <-ctx.Done():
				timer.Stop()
				return TurnResult{}, ctx.Err()
			case <-timer.C:
			}
		}
	}
}

func activeReasoningEffort(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "", "default", "auto", "none", "off":
		return ""
	default:
		return v
	}
}

func (c *Client) streamOpenAIChat(ctx context.Context, r Request, onDelta func(string)) (TurnResult, error) {
	base := NormalizeBaseURL("openai-chat", r.BaseURL)
	msgs := make([]map[string]any, 0, len(r.Messages)+1)
	if strings.TrimSpace(r.System) != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": r.System})
	}
	for _, m := range r.Messages {
		switch m.Role {
		case "tool":
			msgs = append(msgs, map[string]any{
				"role":         "tool",
				"tool_call_id": m.ToolCallID,
				"content":      m.Content,
			})
		case "assistant":
			entry := map[string]any{"role": "assistant"}
			if m.Content != "" {
				entry["content"] = m.Content
			}
			if len(m.ToolCalls) > 0 {
				tcs := make([]map[string]any, 0, len(m.ToolCalls))
				for _, tc := range m.ToolCalls {
					args := tc.Arguments
					if args == "" {
						args = "{}"
					}
					tcs = append(tcs, map[string]any{
						"id":   tc.ID,
						"type": "function",
						"function": map[string]any{
							"name":      tc.Name,
							"arguments": args,
						},
					})
				}
				entry["tool_calls"] = tcs
			}
			msgs = append(msgs, entry)
		default:
			msgs = append(msgs, map[string]any{"role": m.Role, "content": m.Content})
		}
	}

	payload := map[string]any{
		"model":          r.Model,
		"messages":       msgs,
		"stream":         true,
		"max_tokens":     r.MaxTokens,
		"stream_options": map[string]any{"include_usage": true},
	}
	if r.Temperature > 0 {
		payload["temperature"] = r.Temperature
	}
	if len(r.Tools) > 0 {
		tools := make([]map[string]any, 0, len(r.Tools))
		for _, t := range r.Tools {
			tools = append(tools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        t.Name,
					"description": t.Description,
					"parameters":  t.Parameters,
				},
			})
		}
		payload["tools"] = tools
	}
	if eff := activeReasoningEffort(r.ReasoningEffort); eff != "" {
		switch r.PresetID {
		case "dashscope":
			payload["enable_thinking"] = true
		case "openrouter":
			payload["reasoning"] = map[string]any{"effort": eff}
		case "zhipu", "doubao", "moonshot", "mimo":
			payload["thinking"] = map[string]any{"type": "enabled"}
		default:
			payload["reasoning_effort"] = eff
		}
	}

	body, _ := json.Marshal(payload)
	headers := map[string]string{"Content-Type": "application/json"}
	if r.APIKey != "" {
		headers["Authorization"] = "Bearer " + r.APIKey
	}
	streamBody, cleanup, err := c.openStreamBody(ctx, base+"/chat/completions", body, headers)
	if err != nil {
		return TurnResult{}, err
	}
	defer cleanup()

	var result TurnResult
	var textBuf strings.Builder
	tcByIndex := map[int]*toolCallBuilder{}

	scanner := bufio.NewScanner(streamBody)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" || data == "" {
			continue
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens        int64 `json:"prompt_tokens"`
				CompletionTokens    int64 `json:"completion_tokens"`
				TotalTokens         int64 `json:"total_tokens"`
				PromptTokensDetails *struct {
					CachedTokens int64 `json:"cached_tokens"`
				} `json:"prompt_tokens_details"`
				CompletionTokensDetails *struct {
					ReasoningTokens int64 `json:"reasoning_tokens"`
				} `json:"completion_tokens_details"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue
		}
		if chunk.Usage != nil {
			result.Usage.InputTokens = chunk.Usage.PromptTokens
			result.Usage.OutputTokens = chunk.Usage.CompletionTokens
			result.Usage.TotalTokens = chunk.Usage.TotalTokens
			if chunk.Usage.PromptTokensDetails != nil {
				result.Usage.CachedInputTokens = chunk.Usage.PromptTokensDetails.CachedTokens
			}
			if chunk.Usage.CompletionTokensDetails != nil {
				result.Usage.ReasoningTokens = chunk.Usage.CompletionTokensDetails.ReasoningTokens
			}
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		d := chunk.Choices[0].Delta
		if d.Content != "" {
			textBuf.WriteString(d.Content)
			onDelta(d.Content)
		}
		for _, tc := range d.ToolCalls {
			entry, ok := tcByIndex[tc.Index]
			if !ok {
				entry = &toolCallBuilder{}
				tcByIndex[tc.Index] = entry
			}
			if tc.ID != "" {
				entry.id = tc.ID
			}
			if tc.Function.Name != "" {
				entry.name.WriteString(tc.Function.Name)
			}
			if tc.Function.Arguments != "" {
				entry.args.WriteString(tc.Function.Arguments)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return TurnResult{}, err
	}
	result.Text = textBuf.String()
	if len(tcByIndex) > 0 {
		indices := make([]int, 0, len(tcByIndex))
		for idx := range tcByIndex {
			indices = append(indices, idx)
		}
		sort.Ints(indices)
		for _, idx := range indices {
			result.ToolCalls = append(result.ToolCalls, tcByIndex[idx].build(fmt.Sprintf("call_%d", idx)))
		}
	}
	return result, nil
}

func (c *Client) streamOpenAIResponses(ctx context.Context, r Request, onDelta func(string)) (TurnResult, error) {
	base := NormalizeBaseURL("openai-responses", r.BaseURL)
	input := make([]map[string]any, 0, len(r.Messages)+2)

	// Sign in with ChatGPT tokens require developer role instructions and additional_tools inside input,
	// and reject max_output_tokens and temperature.
	if r.IsChatGPTOAuth {
		if strings.TrimSpace(r.System) != "" {
			input = append(input, map[string]any{
				"role":    "developer",
				"content": r.System,
			})
		}
		if len(r.Tools) > 0 {
			addTools := make([]map[string]any, 0, len(r.Tools))
			for _, t := range r.Tools {
				addTools = append(addTools, map[string]any{
					"type":        "function",
					"name":        t.Name,
					"description": t.Description,
					"parameters":  t.Parameters,
				})
			}
			input = append(input, map[string]any{
				"type":  "additional_tools",
				"role":  "developer",
				"tools": addTools,
			})
		}
	}

	for _, m := range r.Messages {
		switch m.Role {
		case "tool":
			input = append(input, map[string]any{
				"type":    "function_call_output",
				"call_id": m.ToolCallID,
				"output":  m.Content,
			})
		case "assistant":
			if m.Content != "" {
				input = append(input, map[string]any{
					"role":    "assistant",
					"content": m.Content,
				})
			}
			for _, tc := range m.ToolCalls {
				args := tc.Arguments
				if args == "" {
					args = "{}"
				}
				input = append(input, map[string]any{
					"type":      "function_call",
					"call_id":   tc.ID,
					"name":      tc.Name,
					"arguments": args,
				})
			}
		default:
			input = append(input, map[string]any{
				"role":    "user",
				"content": m.Content,
			})
		}
	}

	payload := map[string]any{
		"model":  r.Model,
		"input":  input,
		"stream": true,
		"store":  false,
	}
	if !r.IsChatGPTOAuth {
		if strings.TrimSpace(r.System) != "" {
			payload["instructions"] = r.System
		}
		if r.MaxTokens > 0 {
			payload["max_output_tokens"] = r.MaxTokens
		}
		if r.Temperature > 0 {
			payload["temperature"] = r.Temperature
		}
		if len(r.Tools) > 0 {
			tools := make([]map[string]any, 0, len(r.Tools))
			for _, t := range r.Tools {
				tools = append(tools, map[string]any{
					"type":        "function",
					"name":        t.Name,
					"description": t.Description,
					"parameters":  t.Parameters,
				})
			}
			payload["tools"] = tools
		}
	}
	if eff := activeReasoningEffort(r.ReasoningEffort); eff != "" {
		payload["reasoning"] = map[string]any{
			"effort":  eff,
			"summary": "auto",
		}
		payload["include"] = []string{"reasoning.encrypted_content"}
	}

	body, _ := json.Marshal(payload)
	headers := map[string]string{"Content-Type": "application/json"}
	if r.APIKey != "" {
		headers["Authorization"] = "Bearer " + r.APIKey
	}
	streamBody, cleanup, err := c.openStreamBody(ctx, base+"/responses", body, headers)
	if err != nil {
		return TurnResult{}, err
	}
	defer cleanup()

	var result TurnResult
	var textBuf strings.Builder
	tcByItemID := map[string]*toolCallBuilder{}
	tcOrder := []string{}

	scanner := bufio.NewScanner(streamBody)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" || data == "" {
			continue
		}
		var ev struct {
			Type   string `json:"type"`
			Delta  string `json:"delta"`
			ItemID string `json:"item_id"`
			Item   *struct {
				ID        string `json:"id"`
				Type      string `json:"type"`
				CallID    string `json:"call_id"`
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			} `json:"item"`
			Response *struct {
				Usage *struct {
					InputTokens        int64 `json:"input_tokens"`
					OutputTokens       int64 `json:"output_tokens"`
					TotalTokens        int64 `json:"total_tokens"`
					InputTokensDetails *struct {
						CachedTokens int64 `json:"cached_tokens"`
					} `json:"input_tokens_details"`
					OutputTokensDetails *struct {
						ReasoningTokens int64 `json:"reasoning_tokens"`
					} `json:"output_tokens_details"`
				} `json:"usage"`
			} `json:"response"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "response.output_text.delta":
			if ev.Delta != "" {
				textBuf.WriteString(ev.Delta)
				onDelta(ev.Delta)
			}
		case "response.output_item.added":
			if ev.Item != nil && ev.Item.Type == "function_call" {
				key := ev.Item.ID
				if key == "" {
					key = ev.Item.CallID
				}
				if _, exists := tcByItemID[key]; !exists {
					tcOrder = append(tcOrder, key)
					b := &toolCallBuilder{id: ev.Item.CallID}
					b.name.WriteString(ev.Item.Name)
					b.args.WriteString(ev.Item.Arguments)
					tcByItemID[key] = b
				}
			}
		case "response.function_call_arguments.delta":
			if tc, ok := tcByItemID[ev.ItemID]; ok {
				tc.args.WriteString(ev.Delta)
			}
		case "response.output_item.done":
			if ev.Item != nil && ev.Item.Type == "function_call" {
				key := ev.Item.ID
				if key == "" {
					key = ev.Item.CallID
				}
				tc, exists := tcByItemID[key]
				if !exists {
					tcOrder = append(tcOrder, key)
					tc = &toolCallBuilder{}
					tcByItemID[key] = tc
				}
				if ev.Item.CallID != "" {
					tc.id = ev.Item.CallID
				}
				if ev.Item.Name != "" {
					tc.name.Reset()
					tc.name.WriteString(ev.Item.Name)
				}
				if ev.Item.Arguments != "" {
					tc.args.Reset()
					tc.args.WriteString(ev.Item.Arguments)
				}
			}
		case "response.completed":
			if ev.Response != nil && ev.Response.Usage != nil {
				u := ev.Response.Usage
				result.Usage.InputTokens = u.InputTokens
				result.Usage.OutputTokens = u.OutputTokens
				result.Usage.TotalTokens = u.TotalTokens
				if u.InputTokensDetails != nil {
					result.Usage.CachedInputTokens = u.InputTokensDetails.CachedTokens
				}
				if u.OutputTokensDetails != nil {
					result.Usage.ReasoningTokens = u.OutputTokensDetails.ReasoningTokens
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return TurnResult{}, err
	}
	result.Text = textBuf.String()
	for i, key := range tcOrder {
		result.ToolCalls = append(result.ToolCalls, tcByItemID[key].build(fmt.Sprintf("call_%d", i)))
	}
	return result, nil
}

func (c *Client) streamAnthropic(ctx context.Context, r Request, onDelta func(string)) (TurnResult, error) {
	base := NormalizeBaseURL("anthropic", r.BaseURL)
	msgs := make([]map[string]any, 0, len(r.Messages))
	for _, m := range r.Messages {
		switch m.Role {
		case "tool":
			block := map[string]any{
				"type":        "tool_result",
				"tool_use_id": m.ToolCallID,
				"content":     m.Content,
			}
			if m.IsError {
				block["is_error"] = true
			}
			// Merge consecutive tool results into one user message per Anthropic spec.
			if len(msgs) > 0 && msgs[len(msgs)-1]["role"] == "user" {
				if arr, ok := msgs[len(msgs)-1]["content"].([]map[string]any); ok {
					msgs[len(msgs)-1]["content"] = append(arr, block)
					continue
				}
			}
			msgs = append(msgs, map[string]any{
				"role":    "user",
				"content": []map[string]any{block},
			})
		case "assistant":
			blocks := []map[string]any{}
			if m.Content != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": m.Content})
			}
			for _, tc := range m.ToolCalls {
				var inp any = map[string]any{}
				if tc.Arguments != "" {
					_ = json.Unmarshal([]byte(tc.Arguments), &inp)
				}
				blocks = append(blocks, map[string]any{
					"type":  "tool_use",
					"id":    tc.ID,
					"name":  tc.Name,
					"input": inp,
				})
			}
			msgs = append(msgs, map[string]any{"role": "assistant", "content": blocks})
		default:
			msgs = append(msgs, map[string]any{"role": "user", "content": m.Content})
		}
	}

	payload := map[string]any{
		"model":      r.Model,
		"messages":   msgs,
		"max_tokens": r.MaxTokens,
		"stream":     true,
	}
	if strings.TrimSpace(r.System) != "" {
		payload["system"] = r.System
	}
	if len(r.Tools) > 0 {
		tools := make([]map[string]any, 0, len(r.Tools))
		for _, t := range r.Tools {
			tools = append(tools, map[string]any{
				"name":         t.Name,
				"description":  t.Description,
				"input_schema": t.Parameters,
			})
		}
		payload["tools"] = tools
	}
	if eff := activeReasoningEffort(r.ReasoningEffort); eff != "" {
		budget := 2048
		switch eff {
		case "low":
			budget = 1024
		case "medium":
			budget = 4096
		case "high", "xhigh", "max":
			budget = 8192
		}
		if r.MaxTokens <= budget {
			payload["max_tokens"] = budget + 2048
		}
		payload["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
	} else if r.Temperature > 0 {
		payload["temperature"] = r.Temperature
	}

	body, _ := json.Marshal(payload)
	streamBody, cleanup, err := c.openStreamBody(ctx, base+"/messages", body, map[string]string{
		"Content-Type":      "application/json",
		"x-api-key":         r.APIKey,
		"anthropic-version": "2023-06-01",
	})
	if err != nil {
		return TurnResult{}, err
	}
	defer cleanup()

	var result TurnResult
	var textBuf strings.Builder
	tcByBlock := map[int]*toolCallBuilder{}
	blockOrder := []int{}

	scanner := bufio.NewScanner(streamBody)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		var ev struct {
			Type         string `json:"type"`
			Index        int    `json:"index"`
			ContentBlock *struct {
				Type string `json:"type"`
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"content_block"`
			Delta struct {
				Type        string `json:"type"`
				Text        string `json:"text"`
				PartialJSON string `json:"partial_json"`
			} `json:"delta"`
			Message *struct {
				Usage *struct {
					InputTokens              int64 `json:"input_tokens"`
					CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
					CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
			Usage *struct {
				OutputTokens int64 `json:"output_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		switch ev.Type {
		case "message_start":
			if ev.Message != nil && ev.Message.Usage != nil {
				result.Usage.InputTokens = ev.Message.Usage.InputTokens
				result.Usage.CachedInputTokens = ev.Message.Usage.CacheReadInputTokens
				result.Usage.CacheWriteTokens = ev.Message.Usage.CacheCreationInputTokens
			}
		case "message_delta":
			if ev.Usage != nil {
				result.Usage.OutputTokens = ev.Usage.OutputTokens
			}
		case "content_block_start":
			if ev.ContentBlock != nil && ev.ContentBlock.Type == "tool_use" {
				blockOrder = append(blockOrder, ev.Index)
				b := &toolCallBuilder{id: ev.ContentBlock.ID}
				b.name.WriteString(ev.ContentBlock.Name)
				tcByBlock[ev.Index] = b
			}
		case "content_block_delta":
			switch ev.Delta.Type {
			case "text_delta":
				if ev.Delta.Text != "" {
					textBuf.WriteString(ev.Delta.Text)
					onDelta(ev.Delta.Text)
				}
			case "input_json_delta":
				if tc, ok := tcByBlock[ev.Index]; ok {
					tc.args.WriteString(ev.Delta.PartialJSON)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return TurnResult{}, err
	}
	result.Text = textBuf.String()
	result.Usage.TotalTokens = result.Usage.InputTokens + result.Usage.OutputTokens + result.Usage.CacheWriteTokens
	for _, idx := range blockOrder {
		result.ToolCalls = append(result.ToolCalls, tcByBlock[idx].build(""))
	}
	return result, nil
}

func (c *Client) streamGemini(ctx context.Context, r Request, onDelta func(string)) (TurnResult, error) {
	base := NormalizeBaseURL("gemini", r.BaseURL)
	contents := make([]map[string]any, 0, len(r.Messages))
	for _, m := range r.Messages {
		switch m.Role {
		case "tool":
			var respObj any = map[string]any{"result": m.Content}
			part := map[string]any{
				"functionResponse": map[string]any{
					"name":     m.ToolName,
					"response": respObj,
				},
			}
			if len(contents) > 0 && contents[len(contents)-1]["role"] == "user" {
				if parts, ok := contents[len(contents)-1]["parts"].([]map[string]any); ok {
					contents[len(contents)-1]["parts"] = append(parts, part)
					continue
				}
			}
			contents = append(contents, map[string]any{
				"role":  "user",
				"parts": []map[string]any{part},
			})
		case "assistant":
			parts := []map[string]any{}
			if m.Content != "" {
				parts = append(parts, map[string]any{"text": m.Content})
			}
			for _, tc := range m.ToolCalls {
				var args any = map[string]any{}
				if tc.Arguments != "" {
					_ = json.Unmarshal([]byte(tc.Arguments), &args)
				}
				parts = append(parts, map[string]any{
					"functionCall": map[string]any{
						"name": tc.Name,
						"args": args,
					},
				})
			}
			contents = append(contents, map[string]any{"role": "model", "parts": parts})
		default:
			contents = append(contents, map[string]any{
				"role":  "user",
				"parts": []map[string]any{{"text": m.Content}},
			})
		}
	}

	payload := map[string]any{"contents": contents}
	if strings.TrimSpace(r.System) != "" {
		payload["systemInstruction"] = map[string]any{
			"parts": []map[string]string{{"text": r.System}},
		}
	}
	genCfg := map[string]any{}
	if r.Temperature > 0 {
		genCfg["temperature"] = r.Temperature
	}
	if r.MaxTokens > 0 {
		genCfg["maxOutputTokens"] = r.MaxTokens
	}
	if len(genCfg) > 0 {
		payload["generationConfig"] = genCfg
	}
	if len(r.Tools) > 0 {
		decls := make([]map[string]any, 0, len(r.Tools))
		for _, t := range r.Tools {
			decls = append(decls, map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"parameters":  sanitizeGeminiSchema(t.Parameters),
			})
		}
		payload["tools"] = []map[string]any{{"functionDeclarations": decls}}
	}

	body, _ := json.Marshal(payload)
	endpoint := fmt.Sprintf("%s/models/%s:streamGenerateContent?alt=sse&key=%s", base, url.PathEscape(r.Model), url.QueryEscape(r.APIKey))
	streamBody, cleanup, err := c.openStreamBody(ctx, endpoint, body, map[string]string{"Content-Type": "application/json"})
	if err != nil {
		return TurnResult{}, err
	}
	defer cleanup()

	var result TurnResult
	var textBuf strings.Builder
	callCounter := 0

	scanner := bufio.NewScanner(streamBody)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		var chunk struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text         string `json:"text"`
						FunctionCall *struct {
							Name string          `json:"name"`
							Args json.RawMessage `json:"args"`
						} `json:"functionCall"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
			UsageMetadata *struct {
				PromptTokenCount        int64 `json:"promptTokenCount"`
				CandidatesTokenCount    int64 `json:"candidatesTokenCount"`
				TotalTokenCount         int64 `json:"totalTokenCount"`
				CachedContentTokenCount int64 `json:"cachedContentTokenCount"`
				ThoughtsTokenCount      int64 `json:"thoughtsTokenCount"`
			} `json:"usageMetadata"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue
		}
		if chunk.UsageMetadata != nil {
			result.Usage.InputTokens = chunk.UsageMetadata.PromptTokenCount
			result.Usage.OutputTokens = chunk.UsageMetadata.CandidatesTokenCount
			result.Usage.TotalTokens = chunk.UsageMetadata.TotalTokenCount
			result.Usage.CachedInputTokens = chunk.UsageMetadata.CachedContentTokenCount
			result.Usage.ReasoningTokens = chunk.UsageMetadata.ThoughtsTokenCount
		}
		if len(chunk.Candidates) == 0 {
			continue
		}
		for _, p := range chunk.Candidates[0].Content.Parts {
			if p.Text != "" {
				textBuf.WriteString(p.Text)
				onDelta(p.Text)
			}
			if p.FunctionCall != nil && p.FunctionCall.Name != "" {
				callCounter++
				args := string(p.FunctionCall.Args)
				if args == "" {
					args = "{}"
				}
				result.ToolCalls = append(result.ToolCalls, ToolCall{
					ID:        fmt.Sprintf("gemini_call_%d", callCounter),
					Name:      p.FunctionCall.Name,
					Arguments: args,
				})
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return TurnResult{}, err
	}
	result.Text = textBuf.String()
	return result, nil
}

// sanitizeGeminiSchema strips JSON Schema keywords unsupported by Gemini's OpenAPI subset.
func sanitizeGeminiSchema(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if k == "additionalProperties" || k == "$schema" {
			continue
		}
		if sub, ok := v.(map[string]any); ok {
			out[k] = sanitizeGeminiSchema(sub)
		} else {
			out[k] = v
		}
	}
	return out
}

func (c *Client) doJSON(req *http.Request, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4*1024*1024)).Decode(out)
}
