package handlers

import (
	"errors"

	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/jackc/pgx/v5/pgtype"
)

var errInvalidReasoningEffort = errors.New("invalid reasoning_effort")

// Payload <-> sqlc parameter conversion for the LLM CRUD endpoints.
// Lives next to handlers/llm.go but is HTTP-free so it can be unit
// tested without a router.

// LLMRequest is the JSON body for POST/PUT /api/v1/llms.
//
// api_key is intentionally NOT accepted here: since migration 00094 the
// upstream secret lives only on gratia.llm_providers (one credential per
// provider name). Models resolve their key via llmgateway.ResolveLLMAPIKey.
type LLMRequest struct {
	Name            string                 `json:"name"`
	Provider        string                 `json:"provider"`
	ModelName       string                 `json:"model_name"`
	Type            string                 `json:"type,omitempty"` // llm | embeddings | decisions
	BaseURL         string                 `json:"base_url,omitempty"`
	Enabled         bool                   `json:"enabled"`
	MaxInputTokens  int32                  `json:"max_input_tokens,omitempty"`
	MaxOutputTokens int32                  `json:"max_output_tokens,omitempty"`
	Temperature     float64                `json:"temperature,omitempty"`
	ReasoningEffort *string                `json:"reasoning_effort,omitempty"`
	Extra           map[string]interface{} `json:"extra,omitempty"`
	TokenQuota      OptionalQuota          `json:"token_quota"`
	Region          *string                `json:"region,omitempty"`
	ZDR             *bool                  `json:"zdr,omitempty"`
	NoTraining      *bool                  `json:"no_training,omitempty"`
	MaskPII         *bool                  `json:"mask_pii,omitempty"`
}

// normalizeForCreate trims and normalises the request fields before
// persistence. Provider is mapped to its canonical Bifrost name so the
// rest of the system never has to deal with display-name aliases.
func (r *LLMRequest) normalizeForCreate() {
	r.Provider = llmgateway.BifrostProviderName(r.Provider)
}

// normalizeForUpdate is the same as the create flow but skips the
// provider name normalisation when the field is empty (so a "no-change"
// PATCH doesn't accidentally blank the provider).
func (r *LLMRequest) normalizeForUpdate(existing db.GratiaLLM) {
	if r.Provider != "" {
		r.Provider = llmgateway.BifrostProviderName(r.Provider)
	}
	_ = existing // kept for signature compatibility with probe merge logic
}

// buildCreateLLMParams returns the sqlc params for a new row. extraJSON
// is built by the caller because it depends on the existing Extra blob
// only on Update.
func buildCreateLLMParams(req LLMRequest, extraJSON []byte) (db.CreateLLMParams, error) {
	var tq []byte
	var err error
	if req.TokenQuota.Set {
		tq, err = encodeTokenQuotaForStore(req.TokenQuota.Raw, "UTC")
		if err != nil {
			return db.CreateLLMParams{}, err
		}
	}
	effort, ok := llmgateway.ReasoningEffortField(req.ReasoningEffort)
	if !ok {
		return db.CreateLLMParams{}, errInvalidReasoningEffort
	}
	return db.CreateLLMParams{
		Name:            req.Name,
		Provider:        req.Provider,
		ModelName:       req.ModelName,
		BaseURL:         pgtype.Text{String: req.BaseURL, Valid: req.BaseURL != ""},
		Enabled:         req.Enabled,
		MaxInputTokens:  pgtype.Int4{Int32: req.MaxInputTokens, Valid: req.MaxInputTokens > 0},
		MaxOutputTokens: pgtype.Int4{Int32: req.MaxOutputTokens, Valid: req.MaxOutputTokens > 0},
		Temperature:     pgtype.Float8{Float64: req.Temperature, Valid: req.Temperature != 0},
		Extra:           extraJSON,
		TokenQuota:      tq,
		ReasoningEffort: effort,
	}, nil
}

// buildUpdateLLMParams mirrors buildCreateLLMParams but adds the row id.
func buildUpdateLLMParams(id [16]byte, req LLMRequest, extraJSON, existingQuota []byte) (db.UpdateLLMParams, error) {
	tq := existingQuota
	if req.TokenQuota.Set {
		var err error
		tq, err = encodeTokenQuotaForStore(req.TokenQuota.Raw, "UTC")
		if err != nil {
			return db.UpdateLLMParams{}, err
		}
	}
	effort, ok := llmgateway.ReasoningEffortField(req.ReasoningEffort)
	if !ok {
		return db.UpdateLLMParams{}, errInvalidReasoningEffort
	}
	return db.UpdateLLMParams{
		ID:              id,
		Name:            req.Name,
		Provider:        req.Provider,
		ModelName:       req.ModelName,
		BaseURL:         pgtype.Text{String: req.BaseURL, Valid: req.BaseURL != ""},
		Enabled:         req.Enabled,
		MaxInputTokens:  pgtype.Int4{Int32: req.MaxInputTokens, Valid: req.MaxInputTokens > 0},
		MaxOutputTokens: pgtype.Int4{Int32: req.MaxOutputTokens, Valid: req.MaxOutputTokens > 0},
		Temperature:     pgtype.Float8{Float64: req.Temperature, Valid: req.Temperature != 0},
		Extra:           extraJSON,
		TokenQuota:      tq,
		ReasoningEffort: effort,
	}, nil
}

// providerCredentialHint returns the error message shown when the LLM's
// provider has no usable shared credential.
func providerCredentialHint(provider string) string {
	return "provider \"" + provider + "\" has no active shared credential; add one on the Providers tab (POST /api/v1/llm/providers) before creating or using this model"
}
