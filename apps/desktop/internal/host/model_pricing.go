package host

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/xingkaixin/yomitomo/apps/desktop/internal/store"
)

const (
	defaultModelsDevURL     = "https://models.dev/api.json"
	modelsDevTimeout        = 15 * time.Second
	modelPriceStartupDelay  = 5 * time.Second
	modelPriceRefreshPeriod = 24 * time.Hour
	modelPriceSource        = "models.dev"
	maxModelsDevBodyBytes   = 32 * 1024 * 1024
)

type modelPriceSyncer struct {
	store      *store.Store
	httpClient *http.Client
	endpoint   string
	now        func() time.Time
	timeout    time.Duration

	mu      sync.Mutex
	running bool
	stop    context.CancelFunc
	baseCtx context.Context
}

type modelsDevProviderEntry struct {
	ID     string                         `json:"id"`
	Models map[string]modelsDevModelEntry `json:"models"`
}

type modelsDevModelEntry struct {
	ID   string                `json:"id"`
	Cost *modelsDevCostPayload `json:"cost"`
}

type modelsDevCostPayload struct {
	Input      *float64 `json:"input"`
	Output     *float64 `json:"output"`
	CacheRead  *float64 `json:"cache_read"`
	CacheWrite *float64 `json:"cache_write"`
}

func newModelPriceSyncer(st *store.Store) *modelPriceSyncer {
	if st == nil || st.ReadOnly() {
		return nil
	}
	baseCtx, cancel := context.WithCancel(context.Background())
	return &modelPriceSyncer{
		store:      st,
		httpClient: &http.Client{},
		endpoint:   defaultModelsDevURL,
		now:        time.Now,
		timeout:    modelsDevTimeout,
		baseCtx:    baseCtx,
		stop:       cancel,
	}
}

func (m *modelPriceSyncer) Start() {
	if m == nil {
		return
	}
	go func() {
		timer := time.NewTimer(modelPriceStartupDelay)
		defer timer.Stop()
		for {
			select {
			case <-m.baseCtx.Done():
				return
			case <-timer.C:
				m.runOnce("startup")
				ticker := time.NewTicker(modelPriceRefreshPeriod)
				defer ticker.Stop()
				for {
					select {
					case <-m.baseCtx.Done():
						return
					case <-ticker.C:
						m.runOnce("interval")
					}
				}
			}
		}
	}()
}

func (m *modelPriceSyncer) Close() {
	if m == nil {
		return
	}
	m.mu.Lock()
	stop := m.stop
	m.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func (m *modelPriceSyncer) runOnce(reason string) {
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return
	}
	m.running = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.running = false
		m.mu.Unlock()
	}()

	refreshed, count, err := m.Refresh(m.baseCtx)
	if err != nil {
		if m.baseCtx.Err() == nil {
			log.Printf("[ModelPricing] refresh failed (%s): %v", reason, err)
		}
		return
	}
	if refreshed {
		log.Printf("[ModelPricing] refreshed %d records (%s)", count, reason)
	}
}

func (m *modelPriceSyncer) Refresh(ctx context.Context) (bool, int, error) {
	if m == nil || m.store == nil || m.store.ReadOnly() {
		return false, 0, nil
	}
	latest, err := m.store.LatestModelPriceFetchedAt(ctx, modelPriceSource)
	if err != nil {
		return false, 0, err
	}
	if latest != "" {
		if ts, err := time.Parse(time.RFC3339Nano, latest); err == nil {
			if m.now().Sub(ts) < modelPriceRefreshPeriod {
				_ = m.store.BackfillAssistantExecutionCosts(ctx)
				return false, 0, nil
			}
		}
	}

	reqCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, m.endpoint, nil)
	if err != nil {
		return false, 0, err
	}
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return false, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, 0, fmt.Errorf("models.dev HTTP %d", resp.StatusCode)
	}

	var catalogue map[string]modelsDevProviderEntry
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxModelsDevBodyBytes)).Decode(&catalogue); err != nil {
		return false, 0, fmt.Errorf("decode models.dev catalogue: %w", err)
	}
	fetchedAt := m.now().UTC().Format("2006-01-02T15:04:05.000Z")
	records := normalizeModelsDevCatalogue(catalogue, fetchedAt)
	if len(records) == 0 {
		return false, 0, nil
	}
	if err := m.store.ReplaceModelPriceRecords(ctx, records); err != nil {
		return false, 0, err
	}
	return true, len(records), nil
}

func normalizeModelsDevCatalogue(catalogue map[string]modelsDevProviderEntry, fetchedAt string) []store.ModelPriceRecord {
	var records []store.ModelPriceRecord
	for providerKey, prov := range catalogue {
		providerID := strings.TrimSpace(prov.ID)
		if providerID == "" {
			providerID = strings.TrimSpace(providerKey)
		}
		if providerID == "" {
			continue
		}
		for modelKey, model := range prov.Models {
			if model.Cost == nil {
				continue
			}
			in := finiteFloatPtr(model.Cost.Input)
			out := finiteFloatPtr(model.Cost.Output)
			cacheRead := finiteFloatPtr(model.Cost.CacheRead)
			cacheWrite := finiteFloatPtr(model.Cost.CacheWrite)
			if in == nil && out == nil && cacheRead == nil && cacheWrite == nil {
				continue
			}
			modelID := strings.TrimSpace(model.ID)
			if modelID == "" {
				modelID = strings.TrimSpace(modelKey)
			}
			if modelID == "" {
				continue
			}
			records = append(records, store.ModelPriceRecord{
				ID:                       providerID + ":" + modelID,
				ProviderID:               providerID,
				ModelID:                  modelID,
				InputCostPerMillion:      in,
				OutputCostPerMillion:     out,
				CacheReadCostPerMillion:  cacheRead,
				CacheWriteCostPerMillion: cacheWrite,
				Currency:                 "USD",
				Source:                   modelPriceSource,
				FetchedAt:                fetchedAt,
				UpdatedAt:                fetchedAt,
			})
		}
	}
	return records
}

func finiteFloatPtr(v *float64) *float64 {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return nil
	}
	copied := *v
	return &copied
}
