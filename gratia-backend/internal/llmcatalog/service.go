package llmcatalog

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
)

// CatalogEntry is one upstream model enriched for Gratia UI/API.
type CatalogEntry struct {
	Provider                 string                 `json:"provider"`
	ProviderModelID          string                 `json:"provider_model_id"`
	BifrostID                string                 `json:"bifrost_id,omitempty"`
	Name                     string                 `json:"name,omitempty"`
	Description              string                 `json:"description,omitempty"`
	ContextLength            int                    `json:"context_length,omitempty"`
	Capabilities             Capabilities           `json:"capabilities"`
	Pricing                  map[string]interface{} `json:"pricing,omitempty"`
	Registered               bool                   `json:"registered"`
	RegisteredLLMName        string                 `json:"registered_llm_name,omitempty"`
	RegisteredLLMID          string                 `json:"registered_llm_id,omitempty"`
	Categories               []string               `json:"categories,omitempty"`
	UseCases                 []string               `json:"use_cases,omitempty"`
	Recommendation           string                 `json:"recommendation,omitempty"`
	SuggestedReasoningEffort string                 `json:"suggested_reasoning_effort,omitempty"`
	Warnings                 []string               `json:"warnings,omitempty"`
}

// ListParams controls upstream catalog listing.
type ListParams struct {
	Provider   string
	Query      string
	Capability string
	Registered *bool
	PageSize   int
	PageToken  string
}

// ListResult is a paginated catalog page.
type ListResult struct {
	Data          []CatalogEntry `json:"data"`
	NextPageToken string         `json:"next_page_token,omitempty"`
	Provider      string         `json:"provider"`
}

// Service lists upstream models via Bifrost and enriches with Gratia overlay.
type Service struct {
	Gateway llmgateway.Gateway
	cache   *catalogCache
}

func NewService(g llmgateway.Gateway) *Service {
	if g == nil {
		g = llmgateway.NewBifrostClient("")
	}
	return &Service{Gateway: g, cache: newCatalogCache(defaultCatalogCacheTTL)}
}

func (s *Service) client() *llmgateway.BifrostClient {
	if c, ok := s.Gateway.(*llmgateway.BifrostClient); ok {
		return c
	}
	c, ok := llmgateway.NewBifrostClient("").(*llmgateway.BifrostClient)
	if !ok {
		return &llmgateway.BifrostClient{}
	}
	return c
}

// List returns upstream models for a provider with enrichment.
func (s *Service) List(ctx context.Context, q *db.Queries, p ListParams) (ListResult, error) {
	key := cacheKey(p)
	if cached, ok := s.cache.get(key); ok {
		return cached, nil
	}
	provider := llmgateway.BifrostProviderName(p.Provider)
	if provider == "" {
		providers, err := s.client().ListProvidersWithKeys(ctx)
		if err != nil {
			return ListResult{}, err
		}
		if len(providers) == 0 {
			return ListResult{Data: []CatalogEntry{}}, nil
		}
		provider = providers[0]
		for _, name := range providers {
			if name == "openrouter" {
				provider = name
				break
			}
		}
	}
	page, err := s.client().ListUpstreamModels(ctx, provider, p.PageSize, p.PageToken)
	if err != nil {
		return ListResult{}, err
	}
	registered, err := buildRegisteredIndex(ctx, q)
	if err != nil {
		return ListResult{}, err
	}
	qLower := strings.ToLower(strings.TrimSpace(p.Query))
	out := make([]CatalogEntry, 0, len(page.Models))
	for _, m := range page.Models {
		entry := enrichEntry(m, registered)
		if qLower != "" && !strings.Contains(strings.ToLower(entry.Name+" "+entry.ProviderModelID+" "+entry.Description), qLower) {
			continue
		}
		if !MatchCapabilityFilter(entry.Capabilities, p.Capability) {
			continue
		}
		if p.Registered != nil && entry.Registered != *p.Registered {
			continue
		}
		out = append(out, entry)
	}
	res := ListResult{
		Data:          out,
		NextPageToken: page.NextPageToken,
		Provider:      provider,
	}
	return s.storeListCache(p, res), nil
}

func (s *Service) storeListCache(p ListParams, res ListResult) ListResult {
	if p.Query == "" && p.Capability == "" && p.Registered == nil {
		s.cache.set(cacheKey(p), res)
	}
	return res
}

func enrichEntry(m llmgateway.UpstreamModel, registered map[string]db.GratiaLLM) CatalogEntry {
	entry := CatalogEntry{
		Provider:        m.Provider,
		ProviderModelID: m.ModelName,
		BifrostID:       m.ID,
		Name:            m.Name,
		Description:     m.Description,
		ContextLength:   m.ContextLength,
		Pricing:         m.Pricing,
		Capabilities:    InferCapabilities(m.SupportedParams, m.InputModalities, m.ArchitectureModality),
	}
	key := overlayKey(m.Provider, m.ModelName)
	if llm, ok := registered[key]; ok {
		entry.Registered = true
		entry.RegisteredLLMName = llm.Name
		entry.RegisteredLLMID = llm.ID.String()
	}
	if overlay, ok := LookupOverlay(m.Provider, m.ModelName); ok {
		entry.Categories = overlay.Categories
		entry.UseCases = overlay.UseCases
		entry.Recommendation = overlay.Recommendation
		entry.SuggestedReasoningEffort = overlay.SuggestedReasoningEffort
		entry.Warnings = overlay.Warnings
	}
	return entry
}

func buildRegisteredIndex(ctx context.Context, q *db.Queries) (map[string]db.GratiaLLM, error) {
	llms, err := q.ListLLMs(ctx)
	if err != nil {
		return nil, fmt.Errorf("list llms: %w", err)
	}
	idx := make(map[string]db.GratiaLLM, len(llms))
	for _, llm := range llms {
		key := overlayKey(llm.Provider, llm.ModelName)
		idx[key] = llm
	}
	return idx, nil
}

// Get returns one catalog entry by provider and model name when upstream lists it.
func (s *Service) Get(ctx context.Context, q *db.Queries, provider, modelName string) (CatalogEntry, error) {
	provider = llmgateway.BifrostProviderName(provider)
	modelName = strings.TrimSpace(modelName)
	if provider == "" || modelName == "" {
		return CatalogEntry{}, fmt.Errorf("provider and model_name are required")
	}
	page, err := s.client().ListUpstreamModels(ctx, provider, 200, "")
	if err != nil {
		return CatalogEntry{}, err
	}
	registered, err := buildRegisteredIndex(ctx, q)
	if err != nil {
		return CatalogEntry{}, err
	}
	target := normalizeModelName(modelName)
	for _, m := range page.Models {
		if normalizeModelName(m.ModelName) == target || normalizeModelName(m.ID) == target {
			return enrichEntry(m, registered), nil
		}
	}
	// Fallback: overlay-only entry when upstream list misses (offline/dev).
	entry := CatalogEntry{
		Provider:        provider,
		ProviderModelID: modelName,
		Capabilities:    Capabilities{},
	}
	if overlay, ok := LookupOverlay(provider, modelName); ok {
		entry.Categories = overlay.Categories
		entry.UseCases = overlay.UseCases
		entry.Recommendation = overlay.Recommendation
		entry.SuggestedReasoningEffort = overlay.SuggestedReasoningEffort
		entry.Warnings = overlay.Warnings
	}
	if llm, ok := registered[overlayKey(provider, modelName)]; ok {
		entry.Registered = true
		entry.RegisteredLLMName = llm.Name
		entry.RegisteredLLMID = llm.ID.String()
	}
	return entry, nil
}
