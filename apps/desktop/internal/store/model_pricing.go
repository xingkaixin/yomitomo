package store

import (
	"context"
	"math"
	"net/url"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"
)

type ModelPriceRecord struct {
	ID                      string
	ProviderID              string
	ModelID                 string
	InputCostPerMillion     *float64
	OutputCostPerMillion    *float64
	CacheReadCostPerMillion *float64
	CacheWriteCostPerMillion *float64
	Currency                string
	Source                  string
	FetchedAt               string
	UpdatedAt               string
}

var presetModelsDevID = map[string]string{
	"dashscope":  "alibaba-cn",
	"deepseek":   "deepseek",
	"moonshot":   "moonshotai-cn",
	"zhipu":      "zhipuai",
	"doubao":     "volcengine",
	"mimo":       "xiaomi",
	"openai":     "openai",
	"anthropic":  "anthropic",
	"gemini":     "google",
	"openrouter": "openrouter",
	"vercel":     "vercel",
}

func (s *Store) LatestModelPriceFetchedAt(ctx context.Context, source string) (string, error) {
	db, err := s.conn()
	if err != nil {
		return "", err
	}
	if !s.objectExists(ctx, "model_price_records") {
		return "", nil
	}
	rows, err := db.Query(ctx, `
		SELECT coalesce(fetched_at, '')
		FROM model_price_records
		WHERE source = ? AND fetched_at IS NOT NULL
		ORDER BY fetched_at DESC
		LIMIT 1
	`, source)
	if err != nil || len(rows.Values) == 0 {
		return "", err
	}
	return strings.TrimSpace(asString(rows.Values[0][0])), nil
}

func (s *Store) ReplaceModelPriceRecords(ctx context.Context, records []ModelPriceRecord) error {
	if s.readOnly || len(records) == 0 {
		return nil
	}
	db, err := s.conn()
	if err != nil || !s.objectExists(ctx, "model_price_records") {
		return err
	}
	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		for _, rec := range records {
			currency := rec.Currency
			if currency == "" {
				currency = "USD"
			}
			_, err := tx.Execute(`
				INSERT INTO model_price_records (
					id, provider_id, model_id,
					input_cost_per_million, output_cost_per_million,
					cache_read_cost_per_million, cache_write_cost_per_million,
					currency, source, fetched_at, updated_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(id) DO UPDATE SET
					input_cost_per_million = excluded.input_cost_per_million,
					output_cost_per_million = excluded.output_cost_per_million,
					cache_read_cost_per_million = excluded.cache_read_cost_per_million,
					cache_write_cost_per_million = excluded.cache_write_cost_per_million,
					currency = excluded.currency,
					source = excluded.source,
					fetched_at = excluded.fetched_at,
					updated_at = excluded.updated_at
			`, rec.ID, rec.ProviderID, rec.ModelID,
				nullFloat64(rec.InputCostPerMillion),
				nullFloat64(rec.OutputCostPerMillion),
				nullFloat64(rec.CacheReadCostPerMillion),
				nullFloat64(rec.CacheWriteCostPerMillion),
				currency, rec.Source, nullString(rec.FetchedAt), rec.UpdatedAt)
			if err != nil {
				return err
			}
		}
		return backfillAssistantExecutionCostsTx(tx)
	})
}

func (s *Store) BackfillAssistantExecutionCosts(ctx context.Context) error {
	if s.readOnly {
		return nil
	}
	db, err := s.conn()
	if err != nil || !s.objectExists(ctx, "model_price_records") || !s.objectExists(ctx, "assistant_execution_runs") {
		return err
	}
	return db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		return backfillAssistantExecutionCostsTx(tx)
	})
}

func (s *Store) estimateCostMicros(ctx context.Context, providerID, providerName, modelName string, u ExecutionUsage) (int64, string, bool) {
	db, err := s.conn()
	if err != nil || !s.objectExists(ctx, "model_price_records") {
		return 0, "", false
	}
	var provider LlmProvider
	if p, err := s.GetProvider(ctx, providerID); err == nil && p != nil {
		provider = *p
	} else {
		provider = LlmProvider{ID: providerID, Name: providerName}
	}
	provider.ModelName = modelName
	aliases := providerPriceAliases(provider)
	models := modelPriceAliases(modelName)
	for _, pID := range aliases {
		for _, mID := range models {
			rows, err := db.Query(ctx, `
				SELECT input_cost_per_million, output_cost_per_million,
				       cache_read_cost_per_million, cache_write_cost_per_million, coalesce(currency, 'USD')
				FROM model_price_records
				WHERE provider_id = ? AND model_id = ?
				LIMIT 1
			`, pID, mID)
			if err != nil || len(rows.Values) == 0 {
				continue
			}
			price := priceFromRow(rows.Values[0])
			return calculateCostMicros(u, price), price.Currency, true
		}
	}
	return 0, "", false
}

func backfillAssistantExecutionCostsTx(tx *sqlite.Tx) error {
	runRows, err := tx.Query(`
		SELECT id, provider_id, provider_name, model_name,
		       coalesce(input_tokens, 0), coalesce(output_tokens, 0),
		       coalesce(cached_input_tokens, 0), coalesce(cache_write_tokens, 0)
		FROM assistant_execution_runs
		WHERE estimated_cost_micros IS NULL AND total_tokens IS NOT NULL
	`)
	if err != nil || len(runRows.Values) == 0 {
		return err
	}

	providersByID := map[string]LlmProvider{}
	if provRows, err := tx.Query(`SELECT id, name, type, coalesce(preset_id, ''), coalesce(base_url, '') FROM providers`); err == nil {
		for _, r := range provRows.Values {
			p := LlmProvider{
				ID:       asString(r[0]),
				Name:     asString(r[1]),
				Type:     asString(r[2]),
				PresetID: asString(r[3]),
				BaseURL:  asString(r[4]),
			}
			providersByID[p.ID] = p
		}
	}

	priceRows, err := tx.Query(`
		SELECT provider_id, model_id,
		       input_cost_per_million, output_cost_per_million,
		       cache_read_cost_per_million, cache_write_cost_per_million,
		       coalesce(currency, 'USD')
		FROM model_price_records
	`)
	if err != nil || len(priceRows.Values) == 0 {
		return err
	}
	priceIndex := make(map[string]ModelPriceRecord, len(priceRows.Values))
	for _, r := range priceRows.Values {
		p := priceFromRow(r[2:])
		p.ProviderID = asString(r[0])
		p.ModelID = asString(r[1])
		priceIndex[p.ProviderID+"\x00"+p.ModelID] = p
	}

	for _, r := range runRows.Values {
		runID := asString(r[0])
		provID := asString(r[1])
		provName := asString(r[2])
		modelName := asString(r[3])

		provider, ok := providersByID[provID]
		if !ok {
			provider = LlmProvider{ID: provID, Name: provName, Type: "openai-chat"}
		}
		provider.ModelName = modelName
		price, found := lookupIndexedPrice(priceIndex, provider)
		if !found {
			continue
		}
		usage := ExecutionUsage{
			InputTokens:       asInt64(r[4]),
			OutputTokens:      asInt64(r[5]),
			CachedInputTokens: asInt64(r[6]),
			CacheWriteTokens:  asInt64(r[7]),
		}
		micros := calculateCostMicros(usage, price)
		if _, err := tx.Execute(`
			UPDATE assistant_execution_runs
			SET estimated_cost_micros = ?, currency = ?
			WHERE id = ?
		`, micros, price.Currency, runID); err != nil {
			return err
		}
	}
	return nil
}

func lookupIndexedPrice(index map[string]ModelPriceRecord, provider LlmProvider) (ModelPriceRecord, bool) {
	for _, pID := range providerPriceAliases(provider) {
		for _, mID := range modelPriceAliases(provider.ModelName) {
			if rec, ok := index[pID+"\x00"+mID]; ok {
				return rec, true
			}
		}
	}
	return ModelPriceRecord{}, false
}

func priceFromRow(r []any) ModelPriceRecord {
	rec := ModelPriceRecord{Currency: "USD"}
	if len(r) > 0 && r[0] != nil {
		v := asFloat64(r[0])
		rec.InputCostPerMillion = &v
	}
	if len(r) > 1 && r[1] != nil {
		v := asFloat64(r[1])
		rec.OutputCostPerMillion = &v
	}
	if len(r) > 2 && r[2] != nil {
		v := asFloat64(r[2])
		rec.CacheReadCostPerMillion = &v
	}
	if len(r) > 3 && r[3] != nil {
		v := asFloat64(r[3])
		rec.CacheWriteCostPerMillion = &v
	}
	if len(r) > 4 {
		if c := strings.TrimSpace(asString(r[4])); c != "" {
			rec.Currency = c
		}
	}
	return rec
}

func calculateCostMicros(u ExecutionUsage, price ModelPriceRecord) int64 {
	inCost := floatOrZero(price.InputCostPerMillion)
	outCost := floatOrZero(price.OutputCostPerMillion)
	cacheReadCost := inCost
	if price.CacheReadCostPerMillion != nil {
		cacheReadCost = *price.CacheReadCostPerMillion
	}
	cacheWriteCost := inCost
	if price.CacheWriteCostPerMillion != nil {
		cacheWriteCost = *price.CacheWriteCostPerMillion
	}
	cached := u.CachedInputTokens
	if cached > u.InputTokens {
		cached = u.InputTokens
	}
	billableIn := u.InputTokens - cached
	if billableIn < 0 {
		billableIn = 0
	}
	micros := float64(billableIn)*inCost +
		float64(cached)*cacheReadCost +
		float64(u.CacheWriteTokens)*cacheWriteCost +
		float64(u.OutputTokens)*outCost
	return int64(math.Round(micros))
}

func providerPriceAliases(provider LlmProvider) []string {
	if provider.PresetID == "chatgpt" {
		return nil
	}
	return uniqueNonEmpty(
		providerIDFromBaseURL(provider.BaseURL),
		presetModelsDevID[provider.PresetID],
		strings.Join(strings.Fields(strings.ToLower(provider.Name)), "-"),
	)
}

func providerIDFromBaseURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Host)
	if host == "" {
		return ""
	}
	switch host {
	case "token-plan-cn.xiaomimimo.com":
		return "xiaomi-token-plan-cn"
	case "token-plan-ams.xiaomimimo.com":
		return "xiaomi-token-plan-ams"
	case "token-plan-sgp.xiaomimimo.com":
		return "xiaomi-token-plan-sgp"
	case "api.xiaomimimo.com":
		return "xiaomi"
	case "api.openai.com":
		return "openai"
	case "api.anthropic.com":
		return "anthropic"
	case "generativelanguage.googleapis.com":
		return "google"
	case "api.deepseek.com":
		return "deepseek"
	case "ai-gateway.vercel.sh":
		return "vercel"
	}
	trimmed := strings.TrimPrefix(host, "api.")
	first, _, _ := strings.Cut(trimmed, ".")
	return first
}

func modelPriceAliases(modelName string) []string {
	m := strings.TrimSpace(modelName)
	if m == "" {
		return nil
	}
	return uniqueNonEmpty(m, "xiaomi/"+m)
}

func uniqueNonEmpty(values ...string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func nullFloat64(v *float64) any {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return nil
	}
	return *v
}

func floatOrZero(v *float64) float64 {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return 0
	}
	return *v
}
