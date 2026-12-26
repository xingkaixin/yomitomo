package store

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

type AssistantExecutionRunListItem struct {
	ID                  string         `json:"id"`
	CreatedAt           string         `json:"createdAt"`
	AgentID             string         `json:"agentId"`
	AgentUsername       string         `json:"agentUsername,omitempty"`
	AgentNickname       string         `json:"agentNickname,omitempty"`
	TaskType            string         `json:"taskType"`
	RequestedMode       string         `json:"requestedMode"`
	EffectiveMode       string         `json:"effectiveMode"`
	ProviderID          string         `json:"providerId"`
	ProviderName        string         `json:"providerName"`
	ModelName           string         `json:"modelName"`
	Status              string         `json:"status"`
	FallbackReason      string         `json:"fallbackReason,omitempty"`
	Usage               ExecutionUsage `json:"usage"`
	EstimatedCostMicros *int64         `json:"estimatedCostMicros,omitempty"`
	Currency            string         `json:"currency,omitempty"`
	DurationMs          *int64         `json:"durationMs,omitempty"`
	StepCount           int            `json:"stepCount"`
}

type ExecutionUsage struct {
	InputTokens       int64 `json:"inputTokens"`
	OutputTokens      int64 `json:"outputTokens"`
	ReasoningTokens   int64 `json:"reasoningTokens"`
	CachedInputTokens int64 `json:"cachedInputTokens"`
	CacheWriteTokens  int64 `json:"cacheWriteTokens"`
	TotalTokens       int64 `json:"totalTokens"`
}

type AssistantExecutionTotals struct {
	RunCount          int            `json:"runCount"`
	SuccessCount      int            `json:"successCount"`
	FallbackCount     int            `json:"fallbackCount"`
	ErrorCount        int            `json:"errorCount"`
	Usage             ExecutionUsage `json:"usage"`
	EstimatedCost     int64          `json:"estimatedCostMicros"`
	MissingCostCount  int            `json:"missingCostCount"`
	AverageDurationMs *int64         `json:"averageDurationMs,omitempty"`
}

type AssistantExecutionSummary struct {
	Totals          AssistantExecutionTotals `json:"totals"`
	ByAgent         []map[string]any         `json:"byAgent"`
	ByProviderModel []map[string]any         `json:"byProviderModel"`
	ByTaskType      []map[string]any         `json:"byTaskType"`
	ByMode          []map[string]any         `json:"byMode"`
}

type AssistantExecutionQuery struct {
	From          string `json:"from"`
	To            string `json:"to"`
	AgentID       string `json:"agentId"`
	ProviderID    string `json:"providerId"`
	ModelName     string `json:"modelName"`
	TaskType      string `json:"taskType"`
	Status        string `json:"status"`
	RequestedMode string `json:"requestedMode"`
	EffectiveMode string `json:"effectiveMode"`
	Limit         int    `json:"limit"`
}

type AssistantExecutionInsert struct {
	ID             string
	CreatedAt      string
	AgentID        string
	AgentUsername  string
	AgentNickname  string
	TaskType       string
	RequestedMode  string
	EffectiveMode  string
	ProviderID     string
	ProviderName   string
	ModelName      string
	Status         string
	FallbackReason string
	Usage          *ExecutionUsage
	DurationMs     int64
	StepCount      int
	TraceSteps     []map[string]any
}

func (s *Store) InsertAssistantExecutionRun(ctx context.Context, rec AssistantExecutionInsert) error {
	if s.readOnly {
		return nil
	}
	db, err := s.conn()
	if err != nil || !s.objectExists(ctx, "assistant_execution_runs") {
		return nil
	}
	if rec.ID == "" {
		rec.ID = RandomID("assistant_run")
	}
	if rec.CreatedAt == "" {
		rec.CreatedAt = NowISO()
	}
	if rec.RequestedMode == "" {
		rec.RequestedMode = "fast_response"
	}
	if rec.EffectiveMode == "" {
		rec.EffectiveMode = rec.RequestedMode
	}
	var inTok, outTok, reasTok, cacheIn, cacheWr, totTok any
	var costMicros any
	var currency any
	if rec.Usage != nil {
		inTok = rec.Usage.InputTokens
		outTok = rec.Usage.OutputTokens
		reasTok = rec.Usage.ReasoningTokens
		cacheIn = rec.Usage.CachedInputTokens
		cacheWr = rec.Usage.CacheWriteTokens
		tot := rec.Usage.TotalTokens
		if tot == 0 {
			tot = rec.Usage.InputTokens + rec.Usage.OutputTokens + rec.Usage.ReasoningTokens + rec.Usage.CacheWriteTokens
		}
		totTok = tot
		if micros, cur, ok := s.estimateCostMicros(ctx, rec.ProviderID, rec.ModelName, *rec.Usage); ok {
			costMicros = micros
			currency = cur
		}
	}
	var traceJSON any
	if len(rec.TraceSteps) > 0 {
		b, _ := json.Marshal(map[string]any{"steps": rec.TraceSteps})
		traceJSON = string(b)
	}
	_, err = db.Execute(ctx, `
		INSERT INTO assistant_execution_runs (
			id, created_at, agent_id, agent_username, agent_nickname,
			task_type, requested_mode, effective_mode, provider_id, provider_name, model_name,
			status, fallback_reason,
			input_tokens, output_tokens, reasoning_tokens, cached_input_tokens, cache_write_tokens, total_tokens,
			estimated_cost_micros, currency, duration_ms, step_count, trace_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, rec.ID, rec.CreatedAt, rec.AgentID, nullString(rec.AgentUsername), nullString(rec.AgentNickname),
		rec.TaskType, rec.RequestedMode, rec.EffectiveMode, rec.ProviderID, rec.ProviderName, rec.ModelName,
		rec.Status, nullString(rec.FallbackReason),
		inTok, outTok, reasTok, cacheIn, cacheWr, totTok,
		costMicros, currency, rec.DurationMs, rec.StepCount, traceJSON)
	return err
}

func (s *Store) estimateCostMicros(ctx context.Context, providerID, modelName string, u ExecutionUsage) (int64, string, bool) {
	db, err := s.conn()
	if err != nil || !s.objectExists(ctx, "model_price_records") {
		return 0, "", false
	}
	rows, err := db.Query(ctx, `
		SELECT input_cost_per_million, output_cost_per_million,
		       cache_read_cost_per_million, cache_write_cost_per_million, coalesce(currency,'USD')
		FROM model_price_records
		WHERE model_id = ? OR (provider_id = ? AND model_id = ?)
		ORDER BY CASE WHEN provider_id = ? THEN 0 ELSE 1 END
		LIMIT 1
	`, modelName, providerID, modelName, providerID)
	if err != nil || len(rows.Values) == 0 {
		return 0, "", false
	}
	r := rows.Values[0]
	if r[0] == nil || r[1] == nil {
		return 0, "", false
	}
	inCost := asFloat64(r[0])
	outCost := asFloat64(r[1])
	cacheReadCost := inCost
	if r[2] != nil {
		cacheReadCost = asFloat64(r[2])
	}
	cacheWriteCost := inCost
	if r[3] != nil {
		cacheWriteCost = asFloat64(r[3])
	}
	cached := u.CachedInputTokens
	if cached > u.InputTokens {
		cached = u.InputTokens
	}
	billableIn := u.InputTokens - cached
	if billableIn < 0 {
		billableIn = 0
	}
	micros := math.Round(
		float64(billableIn)*inCost +
			float64(cached)*cacheReadCost +
			float64(u.CacheWriteTokens)*cacheWriteCost +
			float64(u.OutputTokens)*outCost,
	)
	return int64(micros), asString(r[4]), true
}

func (s *Store) ListAssistantExecutions(ctx context.Context, q AssistantExecutionQuery) ([]AssistantExecutionRunListItem, error) {
	db, err := s.conn()
	if err != nil {
		return []AssistantExecutionRunListItem{}, err
	}
	if !s.objectExists(ctx, "assistant_execution_runs") {
		return []AssistantExecutionRunListItem{}, nil
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	status := strings.TrimSpace(q.Status)
	if status == "all" {
		status = ""
	}
	rows, err := db.Query(ctx, `
		SELECT id, created_at, agent_id, coalesce(agent_username,''), coalesce(agent_nickname,''),
		       task_type, requested_mode, effective_mode, provider_id, provider_name, model_name,
		       status, coalesce(fallback_reason,''),
		       coalesce(input_tokens,0), coalesce(output_tokens,0), coalesce(reasoning_tokens,0),
		       coalesce(cached_input_tokens,0), coalesce(cache_write_tokens,0), total_tokens,
		       estimated_cost_micros, coalesce(currency,''), duration_ms, step_count
		FROM assistant_execution_runs
		WHERE (? = '' OR created_at >= ?)
		  AND (? = '' OR created_at <= ?)
		  AND (? = '' OR agent_id = ?)
		  AND (? = '' OR provider_id = ?)
		  AND (? = '' OR model_name = ?)
		  AND (? = '' OR task_type = ?)
		  AND (? = '' OR status = ?)
		  AND (? = '' OR requested_mode = ?)
		  AND (? = '' OR effective_mode = ?)
		ORDER BY created_at DESC LIMIT ?
	`, q.From, q.From, q.To, q.To,
		q.AgentID, q.AgentID, q.ProviderID, q.ProviderID, q.ModelName, q.ModelName,
		q.TaskType, q.TaskType, status, status, q.RequestedMode, q.RequestedMode,
		q.EffectiveMode, q.EffectiveMode, limit)
	if err != nil {
		return []AssistantExecutionRunListItem{}, nil
	}
	out := make([]AssistantExecutionRunListItem, 0, len(rows.Values))
	for _, r := range rows.Values {
		inT := asInt64(r[13])
		outT := asInt64(r[14])
		reasT := asInt64(r[15])
		cacheIn := asInt64(r[16])
		cacheWr := asInt64(r[17])
		tot := asInt64(r[18])
		if r[18] == nil {
			tot = inT + outT + reasT + cacheWr
		}
		out = append(out, AssistantExecutionRunListItem{
			ID:             asString(r[0]),
			CreatedAt:      asString(r[1]),
			AgentID:        asString(r[2]),
			AgentUsername:  asString(r[3]),
			AgentNickname:  asString(r[4]),
			TaskType:       asString(r[5]),
			RequestedMode:  asString(r[6]),
			EffectiveMode:  asString(r[7]),
			ProviderID:     asString(r[8]),
			ProviderName:   asString(r[9]),
			ModelName:      asString(r[10]),
			Status:         asString(r[11]),
			FallbackReason: asString(r[12]),
			Usage: ExecutionUsage{
				InputTokens:       inT,
				OutputTokens:      outT,
				ReasoningTokens:   reasT,
				CachedInputTokens: cacheIn,
				CacheWriteTokens:  cacheWr,
				TotalTokens:       tot,
			},
			EstimatedCostMicros: asInt64Ptr(r[19]),
			Currency:            asString(r[20]),
			DurationMs:          asInt64Ptr(r[21]),
			StepCount:           int(asInt64(r[22])),
		})
	}
	return out, nil
}

func (s *Store) GetAssistantExecutionDetail(ctx context.Context, id string) (map[string]any, error) {
	db, err := s.conn()
	if err != nil {
		return nil, err
	}
	if !s.objectExists(ctx, "assistant_execution_runs") {
		return nil, nil
	}
	rows, err := db.Query(ctx, `SELECT id, trace_json FROM assistant_execution_runs WHERE id = ?`, id)
	if err != nil || len(rows.Values) == 0 {
		return nil, nil
	}
	var steps []any
	if raw := asRawJSON(rows.Values[0][1]); len(raw) > 0 {
		var wrapper struct {
			Steps []any `json:"steps"`
		}
		if json.Unmarshal(raw, &wrapper) == nil && wrapper.Steps != nil {
			steps = wrapper.Steps
		} else {
			_ = json.Unmarshal(raw, &steps)
		}
	}
	if steps == nil {
		steps = []any{}
	}
	return map[string]any{"id": id, "safeSteps": steps}, nil
}

type execGroupAcc struct {
	key    string
	meta   map[string]any
	totals AssistantExecutionTotals
	durSum int64
	durCnt int64
}

func (a *execGroupAcc) add(it AssistantExecutionRunListItem) {
	a.totals.RunCount++
	switch it.Status {
	case "success":
		a.totals.SuccessCount++
	case "fallback":
		a.totals.FallbackCount++
	default:
		a.totals.ErrorCount++
	}
	a.totals.Usage.InputTokens += it.Usage.InputTokens
	a.totals.Usage.OutputTokens += it.Usage.OutputTokens
	a.totals.Usage.ReasoningTokens += it.Usage.ReasoningTokens
	a.totals.Usage.CachedInputTokens += it.Usage.CachedInputTokens
	a.totals.Usage.CacheWriteTokens += it.Usage.CacheWriteTokens
	a.totals.Usage.TotalTokens += it.Usage.TotalTokens
	if it.EstimatedCostMicros != nil {
		a.totals.EstimatedCost += *it.EstimatedCostMicros
	} else {
		a.totals.MissingCostCount++
	}
	if it.DurationMs != nil {
		a.durSum += *it.DurationMs
		a.durCnt++
	}
}

func (a *execGroupAcc) toMap() map[string]any {
	out := make(map[string]any, len(a.meta)+8)
	for k, v := range a.meta {
		out[k] = v
	}
	out["runCount"] = a.totals.RunCount
	out["successCount"] = a.totals.SuccessCount
	out["fallbackCount"] = a.totals.FallbackCount
	out["errorCount"] = a.totals.ErrorCount
	out["usage"] = a.totals.Usage
	out["estimatedCostMicros"] = a.totals.EstimatedCost
	out["missingCostCount"] = a.totals.MissingCostCount
	if a.durCnt > 0 {
		out["averageDurationMs"] = a.durSum / a.durCnt
	}
	return out
}

func finalizeGroups(groups map[string]*execGroupAcc) []map[string]any {
	list := make([]*execGroupAcc, 0, len(groups))
	for _, g := range groups {
		list = append(list, g)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].totals.EstimatedCost != list[j].totals.EstimatedCost {
			return list[i].totals.EstimatedCost > list[j].totals.EstimatedCost
		}
		return list[i].totals.RunCount > list[j].totals.RunCount
	})
	out := make([]map[string]any, 0, len(list))
	for _, g := range list {
		out = append(out, g.toMap())
	}
	return out
}

func (s *Store) SummarizeAssistantExecutions(ctx context.Context, q AssistantExecutionQuery) (AssistantExecutionSummary, error) {
	q.Limit = 500
	items, _ := s.ListAssistantExecutions(ctx, q)
	totalAcc := &execGroupAcc{}
	byAgent := map[string]*execGroupAcc{}
	byProvModel := map[string]*execGroupAcc{}
	byTask := map[string]*execGroupAcc{}
	byMode := map[string]*execGroupAcc{}

	getOrCreate := func(m map[string]*execGroupAcc, key string, meta map[string]any) *execGroupAcc {
		if g, ok := m[key]; ok {
			return g
		}
		g := &execGroupAcc{key: key, meta: meta}
		m[key] = g
		return g
	}

	for _, it := range items {
		totalAcc.add(it)
		getOrCreate(byAgent, it.AgentID, map[string]any{
			"agentId":       it.AgentID,
			"agentUsername": it.AgentUsername,
			"agentNickname": it.AgentNickname,
		}).add(it)
		pmKey := fmt.Sprintf("%s:%s", it.ProviderID, it.ModelName)
		getOrCreate(byProvModel, pmKey, map[string]any{
			"providerId":   it.ProviderID,
			"providerName": it.ProviderName,
			"modelName":    it.ModelName,
		}).add(it)
		getOrCreate(byTask, it.TaskType, map[string]any{"taskType": it.TaskType}).add(it)
		getOrCreate(byMode, it.EffectiveMode, map[string]any{"effectiveMode": it.EffectiveMode}).add(it)
	}

	totals := totalAcc.totals
	if totalAcc.durCnt > 0 {
		avg := totalAcc.durSum / totalAcc.durCnt
		totals.AverageDurationMs = &avg
	}
	return AssistantExecutionSummary{
		Totals:          totals,
		ByAgent:         finalizeGroups(byAgent),
		ByProviderModel: finalizeGroups(byProvModel),
		ByTaskType:      finalizeGroups(byTask),
		ByMode:          finalizeGroups(byMode),
	}, nil
}
