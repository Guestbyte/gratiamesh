package llmgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func providerSpecFromLLM(llm db.GratiaLLM) ProviderSpec {
	network := map[string]interface{}{}
	if llm.BaseURL.Valid && strings.TrimSpace(llm.BaseURL.String) != "" {
		network["base_url"] = strings.TrimRight(strings.TrimSpace(llm.BaseURL.String), "/")
	}
	if len(llm.Extra) > 0 {
		var extra map[string]interface{}
		if err := json.Unmarshal(llm.Extra, &extra); err == nil {
			for k, v := range extra {
				if k == "base_url" || k == "sofia" {
					if k == "base_url" {
						if s, ok := v.(string); ok && s != "" {
							network["base_url"] = strings.TrimRight(s, "/")
						}
					}
					continue
				}
				network[k] = v
			}
		}
	}
	spec := ProviderSpec{Provider: BifrostProviderName(llm.Provider)}
	if len(network) > 0 {
		spec.NetworkConfig = network
	}
	return spec
}

// bifrostKeyName is the globally-unique Bifrost key name (distinct from gratia.llms.name).
func bifrostKeyName(llm db.GratiaLLM) string {
	return llm.ID.String()
}

func (c *BifrostClient) deleteProviderKey(ctx context.Context, provider, keyID string) {
	resp, err := c.doRequest(ctx, http.MethodDelete, "/api/providers/"+provider+"/keys/"+keyID, nil)
	if err != nil {
		return
	}
	resp.Body.Close()
}

// cleanupBifrostKeysBeforeSync removes stale keys (same id or legacy display-name orphans).
func (c *BifrostClient) cleanupBifrostKeysBeforeSync(ctx context.Context, llm db.GratiaLLM) {
	keyID := llm.ID.String()
	displayName := strings.TrimSpace(llm.Name)
	for _, provider := range BifrostProviderCleanupNames(llm.Provider) {
		c.deleteProviderKey(ctx, provider, keyID)
		if displayName != "" && displayName != keyID {
			c.deleteProviderKeysByDisplayName(ctx, provider, displayName, keyID)
		}
	}
}

func (c *BifrostClient) deleteProviderKeysByDisplayName(ctx context.Context, provider, displayName, keepKeyID string) {
	resp, err := c.doRequest(ctx, http.MethodGet, "/api/providers/"+provider+"/keys", nil)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	var payload struct {
		Keys []struct {
			Name  string `json:"name"`
			KeyID string `json:"key_id"`
			ID    string `json:"id"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return
	}
	for _, k := range payload.Keys {
		if k.Name != displayName {
			continue
		}
		id := k.KeyID
		if id == "" {
			id = k.ID
		}
		if id == "" || id == keepKeyID {
			continue
		}
		c.deleteProviderKey(ctx, provider, id)
	}
}

// SyncLLM pushes provider + API key to Bifrost for a gratia.llms row.
func (c *BifrostClient) SyncLLM(ctx context.Context, q *db.Queries, llm db.GratiaLLM) error {
	provider := BifrostProviderName(llm.Provider)
	if provider == "" {
		return fmt.Errorf("llm %s: provider is required", llm.Name)
	}
	modelName := EffectiveModelName(llm.ModelName, llm.Name)
	if modelName == "" {
		return fmt.Errorf("llm %s: model_name is required", llm.Name)
	}
	if !llm.APIKey.Valid || strings.TrimSpace(llm.APIKey.String) == "" {
		return fmt.Errorf("llm %s: api_key is required for Bifrost sync", llm.Name)
	}

	spec := providerSpecFromLLM(llm)
	if err := c.EnsureProvider(ctx, spec); err != nil {
		_ = q.UpdateBifrostSyncState(ctx, db.UpdateBifrostSyncStateParams{
			EntityType:   "llm",
			EntityID:     llm.ID,
			SyncStatus:   "failed",
			ErrorMessage: pgtype.Text{String: err.Error(), Valid: true},
		})
		return err
	}

	c.cleanupBifrostKeysBeforeSync(ctx, llm)

	// Bifrost expects value as {value, env_var, from_env} — not a plain string (see v2/README.md).
	keyBody, err := json.Marshal(map[string]interface{}{
		"id":   llm.ID.String(),
		"name": bifrostKeyName(llm),
		"value": map[string]interface{}{
			"value":    strings.TrimSpace(llm.APIKey.String),
			"env_var":  "",
			"from_env": false,
		},
		"models":  []string{modelName},
		"weight":  1.0,
		"enabled": llm.Enabled,
	})
	if err != nil {
		return fmt.Errorf("marshal key: %w", err)
	}
	keyPath := "/api/providers/" + provider + "/keys/" + llm.ID.String()
	resp, err := c.doRequest(ctx, http.MethodPut, keyPath, keyBody)
	if err != nil {
		return fmt.Errorf("sync llm key: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		resp, err = c.doRequest(ctx, http.MethodPost, "/api/providers/"+provider+"/keys", keyBody)
		if err != nil {
			return fmt.Errorf("sync llm key: %w", err)
		}
		defer resp.Body.Close()
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		err := fmt.Errorf("sync llm key: status %d: %s", resp.StatusCode, body)
		_ = q.UpdateBifrostSyncState(ctx, db.UpdateBifrostSyncStateParams{
			EntityType:   "llm",
			EntityID:     llm.ID,
			SyncStatus:   "failed",
			ErrorMessage: pgtype.Text{String: err.Error(), Valid: true},
		})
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

// SyncAllLLMs reconciles every row in gratia.llms to Bifrost.
func (c *BifrostClient) SyncAllLLMs(ctx context.Context, q *db.Queries) error {
	llms, err := q.ListLLMs(ctx)
	if err != nil {
		return err
	}
	for _, llm := range llms {
		if err := c.SyncLLM(ctx, q, llm); err != nil {
			return fmt.Errorf("sync llm %s: %w", llm.Name, err)
		}
	}
	return nil
}

// DeleteLLMFromBifrost removes the provider key; provider may remain if shared.
func (c *BifrostClient) DeleteLLMFromBifrost(ctx context.Context, llm db.GratiaLLM) error {
	c.cleanupBifrostKeysBeforeSync(ctx, llm)
	return nil
}

// LLMSyncer syncs gratia.llms rows to Bifrost after CRUD.
type LLMSyncer struct {
	Client *BifrostClient
}

func NewLLMSyncer() *LLMSyncer {
	gw, ok := NewBifrostClient(BifrostHTTPBase()).(*BifrostClient)
	if !ok {
		return &LLMSyncer{}
	}
	return &LLMSyncer{Client: gw}
}

func (s *LLMSyncer) Sync(ctx context.Context, q *db.Queries, llm db.GratiaLLM) error {
	if s.Client == nil {
		return fmt.Errorf("bifrost client not available")
	}
	return s.Client.SyncLLM(ctx, q, llm)
}

func (s *LLMSyncer) AfterCreate(ctx context.Context, q *db.Queries, llm db.GratiaLLM) error {
	return s.Sync(ctx, q, llm)
}

func (s *LLMSyncer) AfterUpdate(ctx context.Context, q *db.Queries, llm db.GratiaLLM) error {
	return s.Sync(ctx, q, llm)
}

func (s *LLMSyncer) AfterDelete(ctx context.Context, llm db.GratiaLLM) error {
	if s.Client == nil {
		return nil
	}
	return s.Client.DeleteLLMFromBifrost(ctx, llm)
}

// ResolveLLMID returns the LLM row for an agent (prefers llm_id).
func ResolveLLMID(agent db.GratiaAgent) uuid.NullUUID {
	return agent.LLMID
}
