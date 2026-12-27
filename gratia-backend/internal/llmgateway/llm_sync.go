package llmgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

// llm_sync.go owns the gratia.llms ↔ Bifrost reconciliation flow.
// The supporting key-management helpers live in bifrost_keys.go and
// the CRUD-trigger wrapper lives in syncer.go.

// providerSpecFromLLM derives the ProviderSpec Bifrost expects on
// EnsureProvider from a gratia.llms row. Fields:
//   - base_url       lifted from BaseURL (or the "base_url" key in Extra).
//   - everything else copied verbatim from Extra, except the internal
//     "gm" envelope key (and its legacy "sofia" alias) which we never
//     forward upstream.
func providerSpecFromLLM(llm db.GratiaLLM) ProviderSpec {
	network := map[string]interface{}{}
	if llm.BaseURL.Valid && strings.TrimSpace(llm.BaseURL.String) != "" {
		network["base_url"] = strings.TrimRight(strings.TrimSpace(llm.BaseURL.String), "/")
	}
	if len(llm.Extra) > 0 {
		var extra map[string]interface{}
		if err := json.Unmarshal(llm.Extra, &extra); err == nil {
			for k, v := range extra {
				switch k {
				case "base_url":
					if s, ok := v.(string); ok && s != "" {
						network["base_url"] = strings.TrimRight(s, "/")
					}
				case "gm", "sofia":
					// internal metadata; never forward
				default:
					network[k] = v
				}
			}
		}
	}
	spec := ProviderSpec{Provider: BifrostProviderName(llm.Provider)}
	if len(network) > 0 {
		if u, ok := network["base_url"].(string); ok {
			network["base_url"] = normalizeBifrostBaseURL(spec.Provider, u)
		}
		spec.NetworkConfig = network
	}
	return spec
}

// SyncLLM pushes provider + API key to Bifrost for one gratia.llms row.
// The flow is:
//  1. Validate the row has the minimum required fields.
//  2. EnsureProvider (idempotent).
//  3. Clean up stale keys (id-collision + display-name orphans).
//  4. PUT the new key; fall back to POST when Bifrost replies 404 because
//     PUT-with-create is not supported on older Bifrost versions.
//  5. Record the sync state row so the admin UI can show /api/bifrost/status.
func (c *BifrostClient) SyncLLM(ctx context.Context, q *db.Queries, llm db.GratiaLLM) error {
	if IsPoolLLM(llm) {
		return nil
	}
	provider := BifrostProviderName(llm.Provider)
	if provider == "" {
		return fmt.Errorf("llm %s: provider is required", llm.Name)
	}
	modelName := EffectiveModelName(llm.ModelName, llm.Name)
	if modelName == "" {
		return fmt.Errorf("llm %s: model_name is required", llm.Name)
	}
	// Secrets live on gratia.llm_providers since migration 00094. Always
	// resolve the shared provider credential before pushing the key upstream.
	apiKey, err := resolveProviderKeyForSync(ctx, q, llm)
	if err != nil {
		recordSyncFailure(ctx, q, llm.ID, err)
		return err
	}

	llm = enrichAzureLLMFromProvider(ctx, q, llm)

	spec := providerSpecFromLLM(llm)
	if err := c.EnsureProvider(ctx, spec); err != nil {
		recordSyncFailure(ctx, q, llm.ID, err)
		return err
	}

	c.cleanupBifrostKeysBeforeSync(ctx, llm)

	if err := c.putOrPostKey(ctx, provider, llm, modelName, apiKey); err != nil {
		recordSyncFailure(ctx, q, llm.ID, err)
		return err
	}

	_, _ = q.CreateBifrostSyncState(ctx, db.CreateBifrostSyncStateParams{
		EntityType:  "llm",
		EntityID:    llm.ID,
		BifrostName: pgtype.Text{String: provider, Valid: true},
		SyncStatus:  "synced",
	})
	return nil
}

// putOrPostKey writes the provider key. The PUT path is the happy path
// (we always know the key id); the POST fallback exists for Bifrost
// versions that 404 on PUT-as-create.
//
// Bifrost expects "value" to be {value, env_var, from_env}, not a plain
// string (see v2/README.md "Bifrost upstream contract").
func (c *BifrostClient) putOrPostKey(ctx context.Context, provider string, llm db.GratiaLLM, modelName, apiKey string) error {
	payload := map[string]interface{}{
		"id":   llm.ID.String(),
		"name": bifrostKeyName(llm),
		"value": map[string]interface{}{
			"value":    apiKey,
			"env_var":  "",
			"from_env": false,
		},
		"models":  []string{modelName},
		"weight":  1.0,
		"enabled": llm.Enabled,
	}
	if azureCfg := azureKeyConfigFromLLM(llm, modelName); azureCfg != nil {
		payload["azure_key_config"] = azureCfg
	}
	keyBody, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal key: %w", err)
	}
	keyPath := "/api/providers/" + provider + "/keys/" + llm.ID.String()
	resp, err := c.doRequest(ctx, http.MethodPut, keyPath, keyBody)
	if err != nil {
		return fmt.Errorf("sync llm key: %w", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if bifrostKeySyncNeedsCreate(resp.StatusCode, body) {
		resp, err = c.doRequest(ctx, http.MethodPost, "/api/providers/"+provider+"/keys", keyBody)
		if err != nil {
			return fmt.Errorf("sync llm key: %w", err)
		}
		body, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
			if bifrostKeySyncAlreadyExists(body) && c.providerKeyExists(ctx, provider, llm.ID.String()) {
				return nil
			}
			return fmt.Errorf("sync llm key: status %d: %s", resp.StatusCode, body)
		}
		return nil
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		if bifrostKeySyncAlreadyExists(body) && c.providerKeyExists(ctx, provider, llm.ID.String()) {
			return nil
		}
		return fmt.Errorf("sync llm key: status %d: %s", resp.StatusCode, body)
	}
	return nil
}

// bifrostKeySyncNeedsCreate reports whether PUT failed because the key is
// missing. Bifrost v1.5 sometimes returns 500 with "not found" instead of 404.
func bifrostKeySyncNeedsCreate(status int, body []byte) bool {
	if status == http.StatusNotFound {
		return true
	}
	if status != http.StatusInternalServerError {
		return false
	}
	s := strings.ToLower(string(body))
	return strings.Contains(s, "not found") ||
		strings.Contains(s, "failed to get created provider key")
}

func bifrostKeySyncAlreadyExists(body []byte) bool {
	s := strings.ToLower(string(body))
	return strings.Contains(s, "already exists")
}

func (c *BifrostClient) providerKeyExists(ctx context.Context, provider, keyID string) bool {
	resp, err := c.doRequest(ctx, http.MethodGet, "/api/providers/"+provider+"/keys/"+keyID, nil)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func recordSyncFailure(ctx context.Context, q *db.Queries, id [16]byte, err error) {
	_ = q.UpdateBifrostSyncState(ctx, db.UpdateBifrostSyncStateParams{
		EntityType:   "llm",
		EntityID:     id,
		SyncStatus:   "failed",
		ErrorMessage: pgtype.Text{String: err.Error(), Valid: true},
	})
}

// resolveProviderKeyForSync fetches the shared credential secret for the
// LLM's provider. Returns the trimmed key or a resolution error.
func resolveProviderKeyForSync(ctx context.Context, q *db.Queries, llm db.GratiaLLM) (string, error) {
	resolved, err := ResolveLLMAPIKey(ctx, q, llm)
	if err != nil {
		return "", err
	}
	return resolved.Value, nil
}

// enrichAzureLLMFromProvider fills BaseURL / azure_deployments from the shared
// provider credential config when the LLM row omitted them.
func enrichAzureLLMFromProvider(ctx context.Context, q *db.Queries, llm db.GratiaLLM) db.GratiaLLM {
	if BifrostProviderName(llm.Provider) != "azure" || q == nil {
		return llm
	}
	p, err := q.GetLLMProviderByName(ctx, llm.Provider)
	if err != nil {
		return llm
	}
	var cfg map[string]interface{}
	if len(p.Config) == 0 {
		return llm
	}
	if err := json.Unmarshal(p.Config, &cfg); err != nil {
		return llm
	}
	if !llm.BaseURL.Valid || strings.TrimSpace(llm.BaseURL.String) == "" {
		if ep, ok := cfg["base_url"].(string); ok && strings.TrimSpace(ep) != "" {
			llm.BaseURL = pgtype.Text{String: strings.TrimRight(strings.TrimSpace(ep), "/"), Valid: true}
		} else if ep, ok := cfg["endpoint"].(string); ok && strings.TrimSpace(ep) != "" {
			llm.BaseURL = pgtype.Text{String: strings.TrimRight(strings.TrimSpace(ep), "/"), Valid: true}
		}
	}
	if deps, ok := cfg["azure_deployments"].(map[string]interface{}); ok && len(deps) > 0 {
		extra := map[string]interface{}{}
		if len(llm.Extra) > 0 {
			_ = json.Unmarshal(llm.Extra, &extra)
		}
		if _, has := extra["azure_deployments"]; !has {
			extra["azure_deployments"] = deps
			if b, err := json.Marshal(extra); err == nil {
				llm.Extra = b
			}
		}
	}
	return llm
}

// azureKeyConfigFromLLM builds Bifrost azure_key_config when provider is azure.
// Endpoint comes from BaseURL / Extra.base_url; deployments from Extra.azure_deployments
// (map model→deployment) with a fallback of modelName→modelName.
func azureKeyConfigFromLLM(llm db.GratiaLLM, modelName string) map[string]interface{} {
	if BifrostProviderName(llm.Provider) != "azure" {
		return nil
	}
	endpoint := ""
	if llm.BaseURL.Valid {
		endpoint = strings.TrimRight(strings.TrimSpace(llm.BaseURL.String), "/")
	}
	deployments := map[string]string{}
	if len(llm.Extra) > 0 {
		var extra map[string]interface{}
		if err := json.Unmarshal(llm.Extra, &extra); err == nil {
			if endpoint == "" {
				if s, ok := extra["base_url"].(string); ok {
					endpoint = strings.TrimRight(strings.TrimSpace(s), "/")
				}
			}
			if m, ok := extra["azure_deployments"].(map[string]interface{}); ok {
				for k, v := range m {
					if s, ok := v.(string); ok && strings.TrimSpace(k) != "" && strings.TrimSpace(s) != "" {
						deployments[strings.TrimSpace(k)] = strings.TrimSpace(s)
					}
				}
			}
		}
	}
	if endpoint == "" {
		return nil
	}
	if len(deployments) == 0 && modelName != "" {
		deployments[modelName] = modelName
	}
	cfg := map[string]interface{}{
		"endpoint":    endpoint,
		"deployments": deployments,
	}
	return cfg
}

// DeleteLLMFromBifrost removes the LLM's key from every relevant
// provider alias. The provider itself stays (it may host other LLMs);
// the cleanup helper handles every known provider name variant.
func (c *BifrostClient) DeleteLLMFromBifrost(ctx context.Context, llm db.GratiaLLM) error {
	c.cleanupBifrostKeysBeforeSync(ctx, llm)
	return nil
}
