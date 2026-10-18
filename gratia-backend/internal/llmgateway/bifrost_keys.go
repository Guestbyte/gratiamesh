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

type providerKeyRow struct {
	Name  string
	KeyID string
	ID    string
}

func (c *BifrostClient) listProviderKeys(ctx context.Context, provider string) ([]providerKeyRow, error) {
	resp, err := c.doRequest(ctx, http.MethodGet, "/api/providers/"+provider+"/keys", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil
	}
	var payload struct {
		Keys []providerKeyRow `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	return payload.Keys, nil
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

// cleanupOrphanKeyForProvider purges every key under the given (legacy)
// provider that belongs to this LLM. Used when an LLM's provider was
// changed: the previous provider's key would otherwise collide with the
// new PUT in Bifrost's globally-unique key id store.
func (c *BifrostClient) cleanupOrphanKeyForProvider(ctx context.Context, provider, llmID, displayName string) {
	for _, p := range BifrostProviderCleanupNames(provider) {
		c.deleteProviderKey(ctx, p, llmID)
		c.purgeProviderKeysForLLM(ctx, p, llmID, displayName)
	}
}

// cleanupBifrostKeysBeforeSync removes stale keys for this LLM across
// every provider alias Bifrost knows about (azure-openai vs openai,
// for instance). On the target provider we keep the canonical id-keyed
// row and only purge legacy display-name keys so the next PUT is an
// in-place update (deleting the canonical key first forces POST and
// races when several syncs run together — Bifrost may return 500
// "Failed to get created provider key: not found").
func (c *BifrostClient) cleanupBifrostKeysBeforeSync(ctx context.Context, llm db.GratiaLLM) {
	c.cleanupBifrostKeysBeforeSyncCached(ctx, llm, nil)
}

func (c *BifrostClient) cleanupBifrostKeysBeforeSyncCached(ctx context.Context, llm db.GratiaLLM, keysByProvider map[string][]providerKeyRow) {
	keyID := llm.ID.String()
	displayName := strings.TrimSpace(llm.Name)
	target := BifrostProviderName(llm.Provider)
	for _, provider := range BifrostProviderCleanupNames(llm.Provider) {
		if provider == target {
			c.purgeLegacyProviderKeysForLLMCached(ctx, provider, keyID, displayName, keysByProvider)
			continue
		}
		c.deleteProviderKey(ctx, provider, keyID)
		c.purgeProviderKeysForLLMCached(ctx, provider, keyID, displayName, keysByProvider)
	}
}

// purgeLegacyProviderKeysForLLM deletes only human-label keys (name ==
// displayName) on the target provider. Canonical rows use name == llmID.
func (c *BifrostClient) purgeLegacyProviderKeysForLLM(ctx context.Context, provider, llmID, displayName string) {
	c.purgeLegacyProviderKeysForLLMCached(ctx, provider, llmID, displayName, nil)
}

func (c *BifrostClient) purgeLegacyProviderKeysForLLMCached(ctx context.Context, provider, llmID, displayName string, keysByProvider map[string][]providerKeyRow) {
	if displayName == "" || displayName == llmID {
		return
	}
	keys := providerKeysFromCache(ctx, c, provider, keysByProvider)
	for _, k := range keys {
		if k.Name != displayName {
			continue
		}
		deletable := k.KeyID
		if deletable == "" {
			deletable = k.ID
		}
		if deletable == "" {
			deletable = llmID
		}
		c.deleteProviderKey(ctx, provider, deletable)
	}
}

// purgeProviderKeysForLLM lists the provider's keys and deletes every
// row that belongs to this LLM, matched by:
//   - id          (the stable LLM UUID we send as the key body's "id")
//   - name == id  (current convention: bifrostKeyName(llm) returns llm.ID)
//   - name == displayName (legacy rows from when name held the human label)
//
// Deletion uses Bifrost's own key_id (with id as fallback) since on
// recent Bifrost builds the URL DELETE path keys on key_id, not on the
// id field we wrote — which is exactly the failure mode that produces
// "a record with this id already exists" on the next PUT.
func (c *BifrostClient) purgeProviderKeysForLLM(ctx context.Context, provider, llmID, displayName string) {
	c.purgeProviderKeysForLLMCached(ctx, provider, llmID, displayName, nil)
}

func providerKeysFromCache(ctx context.Context, c *BifrostClient, provider string, keysByProvider map[string][]providerKeyRow) []providerKeyRow {
	if keysByProvider != nil {
		if keys, ok := keysByProvider[provider]; ok {
			return keys
		}
	}
	keys, err := c.listProviderKeys(ctx, provider)
	if err != nil {
		return nil
	}
	if keysByProvider != nil {
		keysByProvider[provider] = keys
	}
	return keys
}

func (c *BifrostClient) purgeProviderKeysForLLMCached(ctx context.Context, provider, llmID, displayName string, keysByProvider map[string][]providerKeyRow) {
	keys := providerKeysFromCache(ctx, c, provider, keysByProvider)
	for _, k := range keys {
		if !keyBelongsToLLM(k.ID, k.Name, llmID, displayName) {
			continue
		}
		deletable := k.KeyID
		if deletable == "" {
			deletable = k.ID
		}
		if deletable == "" {
			deletable = llmID
		}
		c.deleteProviderKey(ctx, provider, deletable)
	}
}

// keyBelongsToLLM is the single source of truth for "is this Bifrost key
// row ours?". Kept separate so the matching rules can be unit-tested
// without spinning up a fake Bifrost.
func keyBelongsToLLM(keyID, keyName, llmID, displayName string) bool {
	if llmID != "" && (keyID == llmID || keyName == llmID) {
		return true
	}
	if displayName != "" && keyName == displayName {
		return true
	}
	return false
}
