package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// llmResponse serializes gratia.llms rows with extra as JSON object (not base64 []byte).
type llmResponse struct {
	ID              uuid.UUID          `json:"id"`
	Name            string             `json:"name"`
	Provider        string             `json:"provider"`
	ModelName       string             `json:"modelName"`
	BaseURL         pgtype.Text        `json:"baseURL"`
	APIKey          pgtype.Text        `json:"apiKey"`
	Enabled         bool               `json:"enabled"`
	MaxInputTokens  pgtype.Int4        `json:"maxInputTokens"`
	MaxOutputTokens pgtype.Int4        `json:"maxOutputTokens"`
	Temperature     pgtype.Float8      `json:"temperature"`
	Extra           json.RawMessage    `json:"extra,omitempty"`
	CreatedAt       pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt       pgtype.Timestamptz `json:"updatedAt"`
}

func newLLMResponse(l db.GratiaLLM) llmResponse {
	r := llmResponse{
		ID:              l.ID,
		Name:            l.Name,
		Provider:        l.Provider,
		ModelName:       l.ModelName,
		BaseURL:         l.BaseURL,
		APIKey:          l.APIKey,
		Enabled:         l.Enabled,
		MaxInputTokens:  l.MaxInputTokens,
		MaxOutputTokens: l.MaxOutputTokens,
		Temperature:     l.Temperature,
		CreatedAt:       l.CreatedAt,
		UpdatedAt:       l.UpdatedAt,
	}
	if len(l.Extra) > 0 {
		r.Extra = json.RawMessage(l.Extra)
	}
	return r
}

func writeLLMJSON(w http.ResponseWriter, status int, llm db.GratiaLLM) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(newLLMResponse(llm))
}

func writeLLMsJSON(w http.ResponseWriter, llms []db.GratiaLLM) {
	out := make([]llmResponse, len(llms))
	for i, l := range llms {
		out[i] = newLLMResponse(l)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
