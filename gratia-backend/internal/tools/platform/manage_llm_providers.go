package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/jobqueue"
	"gratia/internal/llmcatalog"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
)

func init() {
	register("llms.providers.list", actionListLLMProviders)
	register("llms.providers.get", actionGetLLMProvider)
	register("llms.providers.create", actionCreateLLMProvider)
	register("llms.providers.update", actionUpdateLLMProvider)
	register("llms.providers.delete", actionDeleteLLMProvider)
}

func actionListLLMProviders(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	rows, err := queries.ListLLMProviders(ctx)
	if err != nil {
		return "", err
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for _, p := range rows {
		out = append(out, llmProviderSummary(p))
	}
	return encodeJSON(map[string]interface{}{"count": len(out), "providers": out})
}

func actionGetLLMProvider(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	p, err := resolveLLMProvider(ctx, queries, strings.TrimSpace(params.ID), strings.TrimSpace(params.Name))
	if err != nil {
		return "", err
	}
	return encodeJSON(llmProviderSummary(p))
}

func actionCreateLLMProvider(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name     string                 `json:"name"`
		Kind     string                 `json:"kind"`
		Upstream string                 `json:"upstream"`
		Config   map[string]interface{} `json:"config"`
		Enabled  *bool                  `json:"enabled"`
		APIKey   string                 `json:"api_key"`
		Confirm  bool                   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "llms.providers.create"); err != nil {
		return "", err
	}
	name := llmgateway.BifrostProviderName(strings.TrimSpace(params.Name))
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	kind := strings.ToLower(strings.TrimSpace(params.Kind))
	if kind == "" {
		kind = name
	}
	upstream, uerr := llmgateway.CanonicalUpstream(params.Upstream)
	if uerr != nil {
		return "", uerr
	}
	if err := llmgateway.ValidateProviderUpstream(kind, upstream); err != nil {
		return "", err
	}
	apiKey := strings.TrimSpace(params.APIKey)
	if apiKey == "" {
		return "", fmt.Errorf("api_key is required")
	}
	enabled := true
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	configJSON, err := json.Marshal(params.Config)
	if err != nil {
		return "", fmt.Errorf("invalid config: %w", err)
	}
	if params.Config == nil {
		configJSON = []byte("{}")
	}
	sealedKey, sealedEnc, sealErr := llmgateway.SealAPIKey(apiKey)
	if sealErr != nil {
		return "", fmt.Errorf("cannot seal api_key")
	}
	row, err := queries.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:      name,
		Kind:      kind,
		Config:    configJSON,
		Enabled:   enabled,
		APIKey:    sealedKey,
		APIKeyEnc: sealedEnc,
		Upstream:  upstream,
	})
	if err != nil {
		if db.IsUniqueViolation(err) {
			return "", fmt.Errorf("provider %q already exists", name)
		}
		return "", fmt.Errorf("create provider: %w", err)
	}
	afterLLMProviderPlatformChange(ctx, queries)
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "llm_provider",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "created LLM provider via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"created": true, "provider": llmProviderSummary(row)})
}

func actionUpdateLLMProvider(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID       string                 `json:"id"`
		Name     string                 `json:"name"`
		Kind     string                 `json:"kind"`
		Upstream string                 `json:"upstream"`
		Config   map[string]interface{} `json:"config"`
		Enabled  *bool                  `json:"enabled"`
		APIKey   string                 `json:"api_key"`
		Confirm  bool                   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "llms.providers.update"); err != nil {
		return "", err
	}
	existing, err := resolveLLMProvider(ctx, queries, strings.TrimSpace(params.ID), strings.TrimSpace(params.Name))
	if err != nil {
		return "", err
	}
	name := existing.Name
	if s := strings.TrimSpace(params.Name); s != "" {
		name = llmgateway.BifrostProviderName(s)
	}
	kind := existing.Kind
	if s := strings.TrimSpace(params.Kind); s != "" {
		kind = strings.ToLower(s)
	}
	upstream := existing.Upstream
	if strings.TrimSpace(params.Upstream) != "" {
		canon, uerr := llmgateway.CanonicalUpstream(params.Upstream)
		if uerr != nil {
			return "", uerr
		}
		upstream = canon
	}
	if upstream == "" {
		upstream = llmgateway.UpstreamBifrost
	}
	if err := llmgateway.ValidateProviderUpstream(kind, upstream); err != nil {
		return "", err
	}
	enabled := existing.Enabled
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	configJSON := existing.Config
	if params.Config != nil {
		configJSON, err = json.Marshal(params.Config)
		if err != nil {
			return "", fmt.Errorf("invalid config: %w", err)
		}
	}
	apiKey := existing.APIKey
	apiKeyEnc := existing.APIKeyEnc
	if strings.TrimSpace(params.APIKey) != "" {
		sealed, enc, sealErr := llmgateway.SealAPIKey(params.APIKey)
		if sealErr != nil {
			return "", fmt.Errorf("cannot seal api_key")
		}
		apiKey = sealed
		apiKeyEnc = enc
	}
	row, err := queries.UpdateLLMProvider(ctx, db.UpdateLLMProviderParams{
		ID:        existing.ID,
		Name:      name,
		Kind:      kind,
		Config:    configJSON,
		Enabled:   enabled,
		APIKey:    apiKey,
		APIKeyEnc: apiKeyEnc,
		Upstream:  upstream,
	})
	if err != nil {
		if db.IsUniqueViolation(err) {
			return "", fmt.Errorf("provider %q already exists", name)
		}
		return "", fmt.Errorf("update provider: %w", err)
	}
	afterLLMProviderPlatformChange(ctx, queries)
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "llm_provider",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "updated LLM provider via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"updated": true, "provider": llmProviderSummary(row)})
}

func actionDeleteLLMProvider(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "llms.providers.delete"); err != nil {
		return "", err
	}
	existing, err := resolveLLMProvider(ctx, queries, strings.TrimSpace(params.ID), strings.TrimSpace(params.Name))
	if err != nil {
		return "", err
	}
	count, err := queries.CountLLMsByProvider(ctx, existing.Name)
	if err != nil {
		return "", err
	}
	if count > 0 {
		return "", fmt.Errorf("cannot delete: %d LLM(s) still use provider %q", count, existing.Name)
	}
	if err := queries.DeleteLLMProvider(ctx, existing.ID); err != nil {
		return "", fmt.Errorf("delete provider: %w", err)
	}
	llmcatalog.InvalidateCatalogCache()
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "llm_provider",
		ResourceID: existing.ID.String(), ResourceName: existing.Name,
		Summary: "deleted LLM provider via platform assistant",
	})
	return encodeJSON(map[string]interface{}{
		"deleted": true,
		"id":      existing.ID.String(),
		"name":    existing.Name,
	})
}

func resolveLLMProvider(ctx context.Context, queries *db.Queries, id, name string) (db.GratiaLLMProvider, error) {
	if id != "" {
		parsed, err := uuid.Parse(id)
		if err != nil {
			return db.GratiaLLMProvider{}, fmt.Errorf("invalid id")
		}
		return queries.GetLLMProviderByID(ctx, parsed)
	}
	name = llmgateway.BifrostProviderName(name)
	if name == "" {
		return db.GratiaLLMProvider{}, fmt.Errorf("id or name is required")
	}
	return queries.GetLLMProviderByName(ctx, name)
}

func llmProviderSummary(p db.GratiaLLMProvider) map[string]interface{} {
	out := map[string]interface{}{
		"id":          p.ID.String(),
		"name":        p.Name,
		"kind":        p.Kind,
		"upstream":    llmgateway.NormalizeUpstreamPublic(p.Upstream),
		"enabled":     p.Enabled,
		"has_api_key": llmgateway.ProviderHasAPIKey(p),
	}
	if p.LastSyncedAt.Valid {
		out["last_synced_at"] = p.LastSyncedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}

func afterLLMProviderPlatformChange(ctx context.Context, queries *db.Queries) {
	llmcatalog.InvalidateCatalogCache()
	_ = jobqueue.Enqueue(ctx, queries, "ReconcileBifrostJob", map[string]string{}, 2)
}
