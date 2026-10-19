package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobs"
	"gratia/internal/llmcatalog"
	"gratia/internal/llmgateway"
	"gratia/internal/llmutil"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

var validLLMProviderKinds = map[string]struct{}{
	"openai": {}, "anthropic": {}, "google": {}, "gemini": {}, "azure": {},
	"groq": {}, "ollama": {}, "openrouter": {}, "bedrock": {}, "cohere": {},
	"mistral": {}, "custom": {},
}

// LLMProviderRequest is the JSON body for POST/PUT /api/v1/llm/providers.
type LLMProviderRequest struct {
	Name    string                 `json:"name"`
	Kind    string                 `json:"kind,omitempty"`
	Config  map[string]interface{} `json:"config,omitempty"`
	Enabled *bool                  `json:"enabled,omitempty"`
	APIKey  string                 `json:"api_key,omitempty"`
}

type llmProviderResponse struct {
	ID           uuid.UUID          `json:"id"`
	Name         string             `json:"name"`
	Kind         string             `json:"kind"`
	Config       json.RawMessage    `json:"config,omitempty"`
	Enabled      bool               `json:"enabled"`
	HasAPIKey    bool               `json:"has_api_key"`
	LastSyncedAt pgtype.Timestamptz `json:"lastSyncedAt"`
	CreatedAt    pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt    pgtype.Timestamptz `json:"updatedAt"`
}

func ListLLMProviders(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	rows, err := queries.ListLLMProviders(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_provider", err)
		return
	}
	writeLLMProvidersJSON(w, rows)
}

func GetLLMProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMProviderID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	row, err := queries.GetLLMProviderByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	writeLLMProviderJSON(w, http.StatusOK, row)
}

func CreateLLMProvider(w http.ResponseWriter, r *http.Request) {
	var req LLMProviderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := llmgateway.BifrostProviderName(strings.TrimSpace(req.Name))
	if name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}
	kind := normalizeLLMProviderKind(req.Kind, name)
	if !isValidLLMProviderKind(kind) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid kind")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	configJSON, err := encodeLLMProviderConfig(req.Config)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid config")
		return
	}
	if strings.TrimSpace(req.APIKey) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "api_key is required for shared provider credentials")
		return
	}
	apiKey, apiKeyEnc, sealErr := llmgateway.SealAPIKey(req.APIKey)
	if sealErr != nil {
		httpx.WriteError(w, http.StatusBadRequest, "cannot seal api_key")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	row, err := queries.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:      name,
		Kind:      kind,
		Config:    configJSON,
		Enabled:   enabled,
		APIKey:    apiKey,
		APIKeyEnc: apiKeyEnc,
	})
	if err != nil {
		if db.IsUniqueViolation(err) {
			httpx.WriteError(w, http.StatusConflict, fmt.Sprintf("provider %q already exists", name))
			return
		}
		httpx.WriteInternalError(w, "handlers/llm_provider", err)
		return
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "llm_provider",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "created LLM provider via API",
	})
	afterLLMProviderCredentialChange(ctx, queries)
	writeLLMProviderJSON(w, http.StatusCreated, row)
}

func UpdateLLMProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMProviderID(w, r)
	if !ok {
		return
	}
	var req LLMProviderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	existing, err := queries.GetLLMProviderByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	name := existing.Name
	if s := strings.TrimSpace(req.Name); s != "" {
		name = llmgateway.BifrostProviderName(s)
	}
	kind := existing.Kind
	if s := strings.TrimSpace(req.Kind); s != "" {
		kind = normalizeLLMProviderKind(s, name)
	}
	if !isValidLLMProviderKind(kind) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid kind")
		return
	}
	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	configJSON := existing.Config
	if req.Config != nil {
		configJSON, err = encodeLLMProviderConfig(req.Config)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid config")
			return
		}
	}
	apiKey := existing.APIKey
	apiKeyEnc := existing.APIKeyEnc
	if strings.TrimSpace(req.APIKey) != "" {
		sealed, enc, sealErr := llmgateway.SealAPIKey(req.APIKey)
		if sealErr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "cannot seal api_key")
			return
		}
		apiKey = sealed
		apiKeyEnc = enc
	}

	row, err := queries.UpdateLLMProvider(ctx, db.UpdateLLMProviderParams{
		ID:        id,
		Name:      name,
		Kind:      kind,
		Config:    configJSON,
		Enabled:   enabled,
		APIKey:    apiKey,
		APIKeyEnc: apiKeyEnc,
	})
	if err != nil {
		if db.IsUniqueViolation(err) {
			httpx.WriteError(w, http.StatusConflict, fmt.Sprintf("provider %q already exists", name))
			return
		}
		httpx.WriteInternalError(w, "handlers/llm_provider", err)
		return
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "llm_provider",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "updated LLM provider via API",
	})
	afterLLMProviderCredentialChange(ctx, queries)
	writeLLMProviderJSON(w, http.StatusOK, row)
}

func DeleteLLMProvider(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMProviderID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	existing, err := queries.GetLLMProviderByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	count, err := queries.CountLLMsByProvider(ctx, existing.Name)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_provider", err)
		return
	}
	if count > 0 {
		httpx.WriteError(w, http.StatusConflict, fmt.Sprintf("cannot delete: %d LLM(s) still use provider %q", count, existing.Name))
		return
	}
	if err := queries.DeleteLLMProvider(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/llm_provider", err)
		return
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "llm_provider",
		ResourceID: id.String(), ResourceName: existing.Name,
		Summary: "deleted LLM provider via API",
	})
	llmcatalog.InvalidateCatalogCache()
	w.WriteHeader(http.StatusNoContent)
}

func afterLLMProviderCredentialChange(ctx context.Context, queries *db.Queries) {
	llmcatalog.InvalidateCatalogCache()
	_ = jobs.EnqueueReconcileBifrost(ctx, queries, 2)
}

func parseLLMProviderID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return uuid.Nil, false
	}
	return id, true
}

func normalizeLLMProviderKind(kind, name string) string {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "" {
		return kind
	}
	return name
}

func isValidLLMProviderKind(kind string) bool {
	_, ok := validLLMProviderKinds[kind]
	return ok
}

func encodeLLMProviderConfig(cfg map[string]interface{}) ([]byte, error) {
	if cfg == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(cfg)
}

func llmProviderHasAPIKey(p db.GratiaLLMProvider) bool {
	return llmgateway.ProviderHasAPIKey(p)
}

// llmgatewayProviderHasCredential reports whether the given provider name
// has an active shared credential. Cached for list rendering (ristretto
// cache from llmgateway; short TTL semantics handled by invalidation on
// provider CRUD).
func llmgatewayProviderHasCredential(provider string) bool {
	p := llmgateway.BifrostProviderName(provider)
	if p == "" {
		return false
	}
	queries := db.New(db.Pool)
	row, err := queries.GetLLMProviderByName(context.Background(), p)
	if err != nil {
		return false
	}
	return row.Enabled && llmProviderHasAPIKey(row)
}

func newLLMProviderResponse(p db.GratiaLLMProvider) llmProviderResponse {
	r := llmProviderResponse{
		ID:           p.ID,
		Name:         p.Name,
		Kind:         p.Kind,
		Enabled:      p.Enabled,
		HasAPIKey:    llmProviderHasAPIKey(p),
		LastSyncedAt: p.LastSyncedAt,
		CreatedAt:    p.CreatedAt,
		UpdatedAt:    p.UpdatedAt,
	}
	if len(p.Config) > 0 {
		r.Config = json.RawMessage(p.Config)
	}
	return r
}

func writeLLMProviderJSON(w http.ResponseWriter, status int, p db.GratiaLLMProvider) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(newLLMProviderResponse(p))
}

func writeLLMProvidersJSON(w http.ResponseWriter, rows []db.GratiaLLMProvider) {
	out := make([]llmProviderResponse, len(rows))
	for i, p := range rows {
		out[i] = newLLMProviderResponse(p)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// TestLLMProviderConnection probes a provider credential by running the
// same LLM probe used by /llm/test-connection. Body: { "llm_id": "<uuid>" }
// or { "model_name": "..." }; when omitted, the first registered LLM of
// this provider is probed.
func TestLLMProviderConnection(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMProviderID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	provider, err := queries.GetLLMProviderByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if !llmProviderHasAPIKey(provider) {
		httpxWriteLLMTestConnection(w, http.StatusOK, false, "provider has no shared credential configured")
		return
	}

	var req LLMTestConnectionRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	req.Provider = provider.Name
	if req.LLMID == nil {
		if llms, lerr := queries.ListLLMs(ctx); lerr == nil {
			for _, l := range llms {
				if l.Provider == provider.Name {
					probeID := l.ID
					req.LLMID = &probeID
					break
				}
			}
		}
	}
	if req.LLMID == nil && strings.TrimSpace(req.ModelName) == "" {
		httpxWriteLLMTestConnection(w, http.StatusOK, false, "no registered LLM for this provider; pass model_name to probe")
		return
	}

	llm, err := mergeLLMForProbe(ctx, queries, req)
	if err != nil {
		httpxWriteLLMTestConnection(w, http.StatusOK, false, err.Error())
		return
	}
	client, ok := llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase()).(*llmgateway.BifrostClient)
	if !ok || client == nil {
		httpxWriteLLMTestConnection(w, http.StatusOK, false, "bifrost client not available")
		return
	}
	embedding := llmutil.IsEmbedding(llm.Extra)
	if err := client.ProbeLLM(ctx, queries, llm, embedding); err != nil {
		httpxWriteLLMTestConnection(w, http.StatusOK, false, llmgateway.FriendlyProbeError(err, embedding))
		return
	}
	httpxWriteLLMTestConnection(w, http.StatusOK, true, "")
}
