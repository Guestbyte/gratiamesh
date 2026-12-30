package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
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
// Name is the Bifrost provider id models route on (openrouter/model).
// DisplayName is the list label; it is not sent to Bifrost.
type LLMProviderRequest struct {
	Name        string                 `json:"name"`
	DisplayName *string                `json:"display_name,omitempty"`
	Kind        string                 `json:"kind,omitempty"`
	Upstream    string                 `json:"upstream,omitempty"`
	Config      map[string]interface{} `json:"config,omitempty"`
	Enabled     *bool                  `json:"enabled,omitempty"`
	APIKey        string  `json:"api_key,omitempty"`
	VaultSecretID string  `json:"vault_secret_id,omitempty"`
	Region        *string `json:"region,omitempty"`
	ZDR           *bool   `json:"zdr,omitempty"`
	NoTraining    *bool   `json:"no_training,omitempty"`
	MaskPII       *bool   `json:"mask_pii,omitempty"`
}

type llmProviderResponse struct {
	ID           uuid.UUID          `json:"id"`
	Name         string             `json:"name"`
	DisplayName  string             `json:"display_name,omitempty"`
	Kind         string             `json:"kind"`
	Upstream     string             `json:"upstream"`
	Config       json.RawMessage    `json:"config,omitempty"`
	Enabled      bool               `json:"enabled"`
	HasAPIKey    bool               `json:"has_api_key"`
	Region       string             `json:"region,omitempty"`
	ZDR          bool               `json:"zdr"`
	NoTraining   bool               `json:"no_training"`
	MaskPII      bool               `json:"mask_pii"`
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
	if llmutil.IsPoolProvider(name) {
		httpx.WriteError(w, http.StatusBadRequest, "provider name \"gratia\" is reserved for virtual model pools")
		return
	}
	kind := normalizeLLMProviderKind(req.Kind, name)
	if !isValidLLMProviderKind(kind) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid kind")
		return
	}
	upstream, uerr := llmgateway.CanonicalUpstream(req.Upstream)
	if uerr != nil {
		httpx.WriteError(w, http.StatusBadRequest, uerr.Error())
		return
	}
	if err := llmgateway.ValidateProviderUpstream(kind, upstream); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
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
	configJSON, err = applyProviderDisplayName(configJSON, req.DisplayName)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid config")
		return
	}
	vaultID := strings.TrimSpace(req.VaultSecretID)
	if vaultID == "" && strings.TrimSpace(req.APIKey) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "api_key or vault_secret_id is required for shared provider credentials")
		return
	}
	var apiKey pgtype.Text
	var apiKeyEnc []byte
	if vaultID == "" {
		var sealErr error
		apiKey, apiKeyEnc, sealErr = llmgateway.SealAPIKey(req.APIKey)
		if sealErr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "cannot seal api_key")
			return
		}
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	var regionVal pgtype.Text
	if req.Region != nil {
		if nr := llmutil.NormalizeRegion(*req.Region); nr != "" {
			regionVal = pgtype.Text{String: nr, Valid: true}
		}
	}
	zdrVal := req.ZDR != nil && *req.ZDR
	noTrainVal := req.NoTraining != nil && *req.NoTraining
	maskPIIVal := req.MaskPII != nil && *req.MaskPII
	row, err := queries.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:       name,
		Kind:       kind,
		Config:     configJSON,
		Enabled:    enabled,
		APIKey:     apiKey,
		APIKeyEnc:  apiKeyEnc,
		Upstream:   upstream,
		Region:     regionVal,
		Zdr:        zdrVal,
		NoTraining: noTrainVal,
		MaskPii:    maskPIIVal,
	})
	if err != nil {
		if db.IsUniqueViolation(err) {
			httpx.WriteError(w, http.StatusConflict, fmt.Sprintf("provider %q already exists", name))
			return
		}
		httpx.WriteInternalError(w, "handlers/llm_provider", err)
		return
	}
	if vaultID != "" {
		vid, perr := uuid.Parse(vaultID)
		if perr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid vault_secret_id")
			return
		}
		if err := queries.SetLLMProviderVaultSecret(ctx, db.SetLLMProviderVaultSecretParams{
			ID: row.ID, VaultSecretID: uuid.NullUUID{UUID: vid, Valid: true},
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/llm_provider", err)
			return
		}
		row, _ = queries.GetLLMProviderByID(ctx, row.ID)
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
	upstream := existing.Upstream
	if strings.TrimSpace(req.Upstream) != "" {
		canon, uerr := llmgateway.CanonicalUpstream(req.Upstream)
		if uerr != nil {
			httpx.WriteError(w, http.StatusBadRequest, uerr.Error())
			return
		}
		upstream = canon
	}
	if upstream == "" {
		upstream = llmgateway.UpstreamBifrost
	}
	if err := llmgateway.ValidateProviderUpstream(kind, upstream); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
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
	configJSON, err = applyProviderDisplayName(configJSON, req.DisplayName)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid config")
		return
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

	if name != existing.Name {
		if err := queries.UpdateLLMsProviderName(ctx, db.UpdateLLMsProviderNameParams{
			Provider:   existing.Name,
			Provider_2: name,
		}); err != nil {
			httpx.WriteInternalError(w, "handlers/llm_provider", err)
			return
		}
	}

	regionVal := existing.Region
	if req.Region != nil {
		if nr := llmutil.NormalizeRegion(*req.Region); nr != "" {
			regionVal = pgtype.Text{String: nr, Valid: true}
		} else {
			regionVal = pgtype.Text{}
		}
	}
	zdrVal := existing.Zdr
	if req.ZDR != nil {
		zdrVal = *req.ZDR
	}
	noTrainVal := existing.NoTraining
	if req.NoTraining != nil {
		noTrainVal = *req.NoTraining
	}
	maskPIIVal := existing.MaskPii
	if req.MaskPII != nil {
		maskPIIVal = *req.MaskPII
	}
	row, err := queries.UpdateLLMProvider(ctx, db.UpdateLLMProviderParams{
		ID:         id,
		Name:       name,
		Kind:       kind,
		Config:     configJSON,
		Enabled:    enabled,
		APIKey:     apiKey,
		APIKeyEnc:  apiKeyEnc,
		Upstream:   upstream,
		Region:     regionVal,
		Zdr:        zdrVal,
		NoTraining: noTrainVal,
		MaskPii:    maskPIIVal,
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

// applyProviderDisplayName stores the human label in config.display_name.
// A nil display leaves config unchanged. An empty string removes the label.
// The Bifrost provider id stays in llm_providers.name; models use that column.
func applyProviderDisplayName(configJSON []byte, display *string) ([]byte, error) {
	if display == nil {
		if len(configJSON) == 0 {
			return []byte("{}"), nil
		}
		return configJSON, nil
	}
	cfg := map[string]interface{}{}
	if len(configJSON) > 0 && string(configJSON) != "null" {
		if err := json.Unmarshal(configJSON, &cfg); err != nil {
			return nil, err
		}
	}
	if cfg == nil {
		cfg = map[string]interface{}{}
	}
	label := strings.TrimSpace(*display)
	if label == "" {
		delete(cfg, "display_name")
	} else {
		cfg["display_name"] = label
	}
	return json.Marshal(cfg)
}

func providerDisplayName(configJSON []byte) string {
	if len(configJSON) == 0 {
		return ""
	}
	var cfg map[string]interface{}
	if err := json.Unmarshal(configJSON, &cfg); err != nil {
		return ""
	}
	s, _ := cfg["display_name"].(string)
	return strings.TrimSpace(s)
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
		DisplayName:  providerDisplayName(p.Config),
		Kind:         p.Kind,
		Upstream:     llmgateway.NormalizeUpstreamPublic(p.Upstream),
		Enabled:      p.Enabled,
		HasAPIKey:    llmProviderHasAPIKey(p),
		Region:       p.Region.String,
		ZDR:          p.Zdr,
		NoTraining:   p.NoTraining,
		MaskPII:      p.MaskPii,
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
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(newLLMProviderResponse(p))
}

func writeLLMProvidersJSON(w http.ResponseWriter, rows []db.GratiaLLMProvider) {
	out := make([]llmProviderResponse, len(rows))
	for i, p := range rows {
		out[i] = newLLMProviderResponse(p)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

// TestLLMProviderConnection probes a provider credential by running the
// same LLM probe used by /llm/test-connection (ResolveLLMUpstreamRoute —
// direct providers hit the provider API, bifrost goes through Bifrost).
// Body: { "llm_id": "<uuid>" } or { "model_name": "..." }; when omitted,
// registered chat models are tried, then a kind default model for a key check.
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

	// ProbeLLM resolves direct vs bifrost; Bifrost client is only required on bifrost route.
	client, _ := llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase()).(*llmgateway.BifrostClient)
	if client == nil {
		httpxWriteLLMTestConnection(w, http.StatusOK, false, "probe client not available")
		return
	}

	probeOne := func(probeReq LLMTestConnectionRequest) (bool, string) {
		llm, err := mergeLLMForProbe(ctx, queries, probeReq)
		if err != nil {
			return false, err.Error()
		}
		embedding := llmutil.IsEmbedding(llm.Extra)
		if err := client.ProbeLLM(ctx, queries, llm, embedding); err != nil {
			return false, llmgateway.FriendlyProbeError(err, embedding)
		}
		return true, ""
	}

	// Explicit llm_id / model_name: single probe.
	if req.LLMID != nil || strings.TrimSpace(req.ModelName) != "" {
		okProbe, msg := probeOne(req)
		httpxWriteLLMTestConnection(w, http.StatusOK, okProbe, msg)
		return
	}

	llms, lerr := queries.ListLLMs(ctx)
	if lerr != nil {
		httpxWriteLLMTestConnection(w, http.StatusOK, false, "failed to list LLMs")
		return
	}
	candidates := pickLLMsForProviderProbe(llms, provider.Name)
	var lastMsg string
	for _, cand := range candidates {
		probeID := cand.ID
		probeReq := req
		probeReq.LLMID = &probeID
		okProbe, msg := probeOne(probeReq)
		if okProbe {
			httpxWriteLLMTestConnection(w, http.StatusOK, true, "")
			return
		}
		lastMsg = msg
	}
	if lastMsg != "" {
		httpxWriteLLMTestConnection(w, http.StatusOK, false, lastMsg)
		return
	}
	httpxWriteLLMTestConnection(w, http.StatusOK, false, "no registered chat model for this provider; create a model or pass model_name to probe")
}

// pickLLMsForProviderProbe returns enabled non-embedding LLMs for a provider,
// best probe candidates first (catalog-style model ids, not E2E placeholders).
func pickLLMsForProviderProbe(llms []db.GratiaLLM, providerName string) []db.GratiaLLM {
	var out []db.GratiaLLM
	for _, l := range llms {
		if l.Provider != providerName || !l.Enabled || llmutil.IsEmbedding(l.Extra) || llmutil.IsDecisions(l.Extra) {
			continue
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := providerProbeLLMRank(out[i]), providerProbeLLMRank(out[j])
		if ri != rj {
			return ri > rj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func providerProbeLLMRank(l db.GratiaLLM) int {
	mn := strings.TrimSpace(l.ModelName)
	if mn == "" {
		return -20
	}
	low := strings.ToLower(mn)
	if low == "gpt-4o-test" || (strings.HasSuffix(low, "-test") && !strings.Contains(mn, "/")) {
		return -10
	}
	if strings.HasPrefix(l.Name, "v2-model-") {
		return 0
	}
	if strings.Contains(mn, "/") {
		return 10
	}
	return 5
}
