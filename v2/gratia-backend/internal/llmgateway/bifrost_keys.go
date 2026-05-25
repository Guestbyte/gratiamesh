package llmgateway

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/db"
)

// Bifrost provider-keys helpers. Kept in their own file because key
// lifecycle (delete-by-id, delete-by-display-name, pre-sync cleanup) is
// orthogonal to the higher-level "sync an LLM row" flow in llm_sync.go.
//
// The cleanup dance exists because two failure modes leave orphan keys:
//  1. Renaming a gratia.llms row would leave the old display-name key in
//     Bifrost. We delete those by name on every sync.
//  2. A previous sync that crashed mid-write can leave an id-keyed entry
//     that conflicts with the new PUT. We always delete it first.

// bifrostKeyName is the globally-unique Bifrost key name (distinct from
// gratia.llms.name). Using the LLM row's UUID gives us a stable id
// across renames and a guaranteed-unique value across tenants.
func bifrostKeyName(llm db.GratiaLLM) string {
	return llm.ID.String()
}

// deleteProviderKey issues a DELETE on /api/providers/{provider}/keys/{keyID}.
// Best-effort: 404 is fine (already gone), any other failure is logged
// at the caller level — we don't want a stale-key cleanup to fail the
// whole sync.
func (c *BifrostClient) deleteProviderKey(ctx context.Context, provider, keyID string) {
	resp, err := c.doRequest(ctx, http.MethodDelete, "/api/providers/"+provider+"/keys/"+keyID, nil)
	if err != nil {
		return
	}
	resp.Body.Close()
}

// cleanupBifrostKeysBeforeSync removes stale keys for this LLM across
// every provider alias Bifrost knows about (azure-openai vs openai,
// for instance). It deletes both:
//   - keys with the same id (our normal sync target), AND
//   - keys with the same display name but a different id (legacy orphans).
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

// deleteProviderKeysByDisplayName scans the provider's key list and
// deletes every key whose display name matches and whose id is NOT
// keepKeyID. Used to clean up renames and pre-id-migration entries.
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
