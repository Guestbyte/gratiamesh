package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"

	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// LLMRequest — payload para crear/actualizar LLM
type LLMRequest struct {
	Name            string                 `json:"name"`
	Provider        string                 `json:"provider"`
	ModelName       string                 `json:"model_name"`
	BaseURL         string                 `json:"base_url,omitempty"`
	APIKey          string                 `json:"api_key,omitempty"`
	Enabled         bool                   `json:"enabled"`
	MaxInputTokens  int32                  `json:"max_input_tokens,omitempty"`
	MaxOutputTokens int32                  `json:"max_output_tokens,omitempty"`
	Temperature     float64                `json:"temperature,omitempty"`
	Extra           map[string]interface{} `json:"extra,omitempty"`
}

func ListLLMs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	llms, err := queries.ListLLMs(ctx)
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(llms)
}

func GetLLM(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	llm, err := queries.GetLLMByID(ctx, id)
	if err != nil {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(llm)
}

func CreateLLM(w http.ResponseWriter, r *http.Request) {
	var req LLMRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}
	if req.Name == "" || req.Provider == "" || req.ModelName == "" {
		http.Error(w, `{"error":"name, provider and model_name are required"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	extraJSON := []byte("{}")
	if req.Extra != nil {
		b, _ := json.Marshal(req.Extra)
		extraJSON = b
	}

	llm, err := queries.CreateLLM(ctx, db.CreateLLMParams{
		Name:            req.Name,
		Provider:        req.Provider,
		ModelName:       req.ModelName,
		BaseUrl:         pgtype.Text{String: req.BaseURL, Valid: req.BaseURL != ""},
		ApiKey:          pgtype.Text{String: req.APIKey, Valid: req.APIKey != ""},
		Enabled:         req.Enabled,
		MaxInputTokens:  pgtype.Int4{Int32: req.MaxInputTokens, Valid: req.MaxInputTokens > 0},
		MaxOutputTokens: pgtype.Int4{Int32: req.MaxOutputTokens, Valid: req.MaxOutputTokens > 0},
		Temperature:     pgtype.Float8{Float64: req.Temperature, Valid: req.Temperature != 0},
		Extra:           extraJSON,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(llm)
}

func UpdateLLM(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	var req LLMRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	extraJSON := []byte("{}")
	if req.Extra != nil {
		b, _ := json.Marshal(req.Extra)
		extraJSON = b
	}

	llm, err := queries.UpdateLLM(ctx, db.UpdateLLMParams{
		ID:              id,
		Name:            req.Name,
		Provider:        req.Provider,
		ModelName:       req.ModelName,
		BaseUrl:         pgtype.Text{String: req.BaseURL, Valid: req.BaseURL != ""},
		ApiKey:          pgtype.Text{String: req.APIKey, Valid: req.APIKey != ""},
		Enabled:         req.Enabled,
		MaxInputTokens:  pgtype.Int4{Int32: req.MaxInputTokens, Valid: req.MaxInputTokens > 0},
		MaxOutputTokens: pgtype.Int4{Int32: req.MaxOutputTokens, Valid: req.MaxOutputTokens > 0},
		Temperature:     pgtype.Float8{Float64: req.Temperature, Valid: req.Temperature != 0},
		Extra:           extraJSON,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(llm)
}

func DeleteLLM(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)

	// Check if any agent uses this LLM
	count, err := queries.CountAgentsUsingLLM(ctx, uuid.NullUUID{UUID: id, Valid: true})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}
	if count > 0 {
		http.Error(w, fmt.Sprintf(`{"error":"cannot delete: %d agent(s) use this LLM"}`, count), http.StatusConflict)
		return
	}

	if err := queries.DeleteLLM(ctx, id); err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func SetLLMEnabled(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	llm, err := queries.SetLLMEnabled(ctx, db.SetLLMEnabledParams{
		ID:      id,
		Enabled: req.Enabled,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(llm)
}
