package llmgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// UpstreamModel is a normalized view of a Bifrost /v1/models entry.
type UpstreamModel struct {
	ID                   string                 `json:"id"`
	Provider             string                 `json:"provider"`
	ModelName            string                 `json:"model_name"`
	Name                 string                 `json:"name,omitempty"`
	Description          string                 `json:"description,omitempty"`
	ContextLength        int                    `json:"context_length,omitempty"`
	SupportedParams      []string               `json:"supported_parameters,omitempty"`
	InputModalities      []string               `json:"input_modalities,omitempty"`
	OutputModalities     []string               `json:"output_modalities,omitempty"`
	ArchitectureModality string                 `json:"architecture_modality,omitempty"`
	Pricing              map[string]interface{} `json:"pricing,omitempty"`
	Raw                  map[string]interface{} `json:"-"`
}

// UpstreamModelsPage is a paginated upstream listing.
type UpstreamModelsPage struct {
	Models        []UpstreamModel `json:"models"`
	NextPageToken string          `json:"next_page_token,omitempty"`
}

type bifrostModelsResponse struct {
	Data          []map[string]interface{} `json:"data"`
	NextPageToken string                   `json:"next_page_token"`
}

// ListUpstreamModels queries Bifrost GET /v1/models for one provider.
func (c *BifrostClient) ListUpstreamModels(ctx context.Context, provider string, pageSize int, pageToken string) (UpstreamModelsPage, error) {
	provider = BifrostProviderName(provider)
	if provider == "" {
		return UpstreamModelsPage{}, fmt.Errorf("provider is required")
	}
	if pageSize <= 0 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}
	q := url.Values{}
	q.Set("provider", provider)
	q.Set("page_size", strconv.Itoa(pageSize))
	if strings.TrimSpace(pageToken) != "" {
		q.Set("page_token", strings.TrimSpace(pageToken))
	}
	path := "/v1/models?" + q.Encode()
	resp, err := c.doRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return UpstreamModelsPage{}, fmt.Errorf("list upstream models: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return UpstreamModelsPage{}, fmt.Errorf("list upstream models: status %d: %s", resp.StatusCode, string(body))
	}
	var parsed bifrostModelsResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return UpstreamModelsPage{}, fmt.Errorf("decode upstream models: %w", err)
	}
	out := UpstreamModelsPage{NextPageToken: parsed.NextPageToken}
	for _, row := range parsed.Data {
		out.Models = append(out.Models, mapUpstreamModel(provider, row))
	}
	return out, nil
}

func mapUpstreamModel(provider string, row map[string]interface{}) UpstreamModel {
	m := UpstreamModel{
		Provider: provider,
		Raw:      row,
	}
	if v, ok := row["id"].(string); ok {
		m.ID = v
		m.ModelName = stripBifrostProviderPrefix(provider, v)
	}
	if v, ok := row["name"].(string); ok {
		m.Name = v
	}
	if v, ok := row["description"].(string); ok {
		m.Description = v
	}
	if v, ok := row["context_length"].(float64); ok {
		m.ContextLength = int(v)
	}
	if arch, ok := row["architecture"].(map[string]interface{}); ok {
		if v, ok := arch["modality"].(string); ok {
			m.ArchitectureModality = v
		}
		if in, ok := arch["input_modalities"].([]interface{}); ok {
			for _, x := range in {
				if s, ok := x.(string); ok {
					m.InputModalities = append(m.InputModalities, s)
				}
			}
		}
		if out, ok := arch["output_modalities"].([]interface{}); ok {
			for _, x := range out {
				if s, ok := x.(string); ok {
					m.OutputModalities = append(m.OutputModalities, s)
				}
			}
		}
	}
	if params, ok := row["supported_parameters"].([]interface{}); ok {
		for _, x := range params {
			if s, ok := x.(string); ok {
				m.SupportedParams = append(m.SupportedParams, s)
			}
		}
	}
	if pricing, ok := row["pricing"].(map[string]interface{}); ok {
		m.Pricing = pricing
	}
	if m.ModelName == "" {
		if v, ok := row["model"].(string); ok {
			m.ModelName = v
		}
	}
	return m
}

func stripBifrostProviderPrefix(provider, id string) string {
	id = strings.TrimSpace(id)
	p := strings.ToLower(strings.TrimSpace(provider))
	if p != "" {
		prefix := p + "/"
		if strings.HasPrefix(strings.ToLower(id), prefix) {
			return strings.TrimPrefix(strings.ToLower(id), prefix)
		}
	}
	if idx := strings.Index(id, "/"); idx > 0 {
		return id[idx+1:]
	}
	return id
}

// FindCatalogModel loads GET /v1/models and returns the row whose id matches modelName.
// Used for direct OpenRouter setup, where the catalogue id is the model field sent upstream.
func (c *BifrostClient) FindCatalogModel(ctx context.Context, modelName string) (UpstreamModel, error) {
	if c == nil {
		return UpstreamModel{}, fmt.Errorf("upstream client not available")
	}
	want := strings.ToLower(strings.TrimSpace(modelName))
	if want == "" {
		return UpstreamModel{}, fmt.Errorf("model name is required")
	}
	resp, err := c.doRequest(ctx, http.MethodGet, "/v1/models", nil)
	if err != nil {
		return UpstreamModel{}, fmt.Errorf("provider catalog is unavailable")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return UpstreamModel{}, fmt.Errorf("provider catalog is unavailable")
	}
	var parsed bifrostModelsResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return UpstreamModel{}, fmt.Errorf("provider catalog is unavailable")
	}
	for _, row := range parsed.Data {
		id, _ := row["id"].(string)
		if !strings.EqualFold(strings.TrimSpace(id), want) {
			continue
		}
		m := mapUpstreamModel("", row)
		m.ID = id
		m.ModelName = id
		return m, nil
	}
	return UpstreamModel{}, fmt.Errorf("model %q is not in the provider catalog", modelName)
}

// ListProvidersWithKeys returns provider names that have at least one key in Bifrost.
func (c *BifrostClient) ListProvidersWithKeys(ctx context.Context) ([]string, error) {
	resp, err := c.doRequest(ctx, http.MethodGet, "/api/keys", nil)
	if err != nil {
		return nil, fmt.Errorf("list bifrost keys: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("list bifrost keys: status %d: %s", resp.StatusCode, string(body))
	}
	var keys []map[string]interface{}
	if err := json.Unmarshal(body, &keys); err != nil {
		return nil, fmt.Errorf("decode bifrost keys: %w", err)
	}
	seen := map[string]struct{}{}
	for _, k := range keys {
		if p, ok := k["provider"].(string); ok && strings.TrimSpace(p) != "" {
			seen[strings.TrimSpace(p)] = struct{}{}
		}
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	return out, nil
}
