package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/llmutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// LLMTestConnectionRequest probes provider connectivity via Bifrost without persisting.
type LLMTestConnectionRequest struct {
	LLMID     *uuid.UUID `json:"llm_id,omitempty"`
	Provider  string     `json:"provider,omitempty"`
	ModelName string     `json:"model_name,omitempty"`
	BaseURL   string     `json:"base_url,omitempty"`
	APIKey    string     `json:"api_key,omitempty"`
	Type      string     `json:"type,omitempty"`
}

// LLMTestConnectionResponse is always returned with HTTP 200 when the request is valid.
type LLMTestConnectionResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

func TestLLMConnection(w http.ResponseWriter, r *http.Request) {
	var req LLMTestConnectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpxWriteLLMTestConnection(w, http.StatusBadRequest, false, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	llm, ephemeral, err := mergeLLMForProbe(ctx, queries, req)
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

	if ephemeral {
		_ = client.DeleteLLMFromBifrost(ctx, llm)
	}

	httpxWriteLLMTestConnection(w, http.StatusOK, true, "")
}

func mergeLLMForProbe(ctx context.Context, q *db.Queries, req LLMTestConnectionRequest) (db.GratiaLLM, bool, error) {
	if req.LLMID != nil {
		existing, err := q.GetLLMByID(ctx, *req.LLMID)
		if err != nil {
			return db.GratiaLLM{}, false, errLLMNotFound()
		}
		llmReq := LLMRequest{
			Name:      existing.Name,
			Provider:  existing.Provider,
			ModelName: existing.ModelName,
			BaseURL:   pgTextString(existing.BaseURL),
			APIKey:    pgTextString(existing.APIKey),
			Enabled:   existing.Enabled,
			Type:      llmTypeFromExtraJSON(existing.Extra),
		}
		if s := strings.TrimSpace(req.Provider); s != "" {
			llmReq.Provider = s
		}
		if s := strings.TrimSpace(req.ModelName); s != "" {
			llmReq.ModelName = s
		}
		if s := strings.TrimSpace(req.BaseURL); s != "" {
			llmReq.BaseURL = s
		}
		if s := strings.TrimSpace(req.APIKey); s != "" {
			llmReq.APIKey = s
		}
		if s := strings.TrimSpace(req.Type); s != "" {
			llmReq.Type = s
		}
		llmReq.normalizeForUpdate(existing)
		extraJSON, err := buildLLMExtraJSON(llmReq, existing.Extra)
		if err != nil {
			return db.GratiaLLM{}, false, err
		}
		existing.Name = llmReq.Name
		existing.Provider = llmReq.Provider
		existing.ModelName = llmReq.ModelName
		existing.BaseURL = pgtype.Text{String: llmReq.BaseURL, Valid: llmReq.BaseURL != ""}
		existing.APIKey = pgtype.Text{String: llmReq.APIKey, Valid: strings.TrimSpace(llmReq.APIKey) != ""}
		existing.Extra = extraJSON
		if strings.TrimSpace(llmReq.APIKey) == "" {
			return db.GratiaLLM{}, false, errMissingAPIKeyForProbe()
		}
		return existing, false, nil
	}

	provider := strings.TrimSpace(req.Provider)
	modelName := strings.TrimSpace(req.ModelName)
	apiKey := strings.TrimSpace(req.APIKey)
	if provider == "" || modelName == "" {
		return db.GratiaLLM{}, false, errProbeNeedsProviderModel()
	}
	if apiKey == "" {
		return db.GratiaLLM{}, false, errMissingAPIKeyForProbe()
	}

	llmReq := LLMRequest{
		Name:      "probe-" + modelName,
		Provider:  provider,
		ModelName: modelName,
		BaseURL:   strings.TrimSpace(req.BaseURL),
		APIKey:    apiKey,
		Enabled:   true,
		Type:      req.Type,
	}
	llmReq.normalizeForCreate()
	extraJSON, err := buildLLMExtraJSON(llmReq, nil)
	if err != nil {
		return db.GratiaLLM{}, false, err
	}

	id := uuid.New()
	return db.GratiaLLM{
		ID:        id,
		Name:      llmReq.Name,
		Provider:  llmReq.Provider,
		ModelName: llmReq.ModelName,
		BaseURL:   pgtype.Text{String: llmReq.BaseURL, Valid: llmReq.BaseURL != ""},
		APIKey:    pgtype.Text{String: apiKey, Valid: true},
		Enabled:   true,
		Extra:     extraJSON,
	}, true, nil
}

func errLLMNotFound() error {
	return probeValidationError("LLM not found")
}

func errMissingAPIKeyForProbe() error {
	return probeValidationError("API key is required, or test while editing an existing LLM to use the stored key")
}

func errProbeNeedsProviderModel() error {
	return probeValidationError("llm_id or both provider and model_name are required")
}

type probeValidationError string

func (e probeValidationError) Error() string { return string(e) }

func pgTextString(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}

func httpxWriteLLMTestConnection(w http.ResponseWriter, status int, success bool, errMsg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	out := LLMTestConnectionResponse{Success: success}
	if !success && errMsg != "" {
		out.Error = errMsg
	}
	_ = json.NewEncoder(w).Encode(out)
}
