package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/azuresearch"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// TestKnowledgeAzureSearch runs a live query against a remote azure_ai_search collection.
func TestKnowledgeAzureSearch(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		Query string `json:"query"`
		Top   int    `json:"top"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	q := strings.TrimSpace(req.Query)
	if q == "" {
		q = "test"
	}
	top := req.Top
	if top <= 0 {
		top = 3
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	k, err := queries.GetKnowledgeByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if k.SourceType != "azure_ai_search" {
		httpx.WriteError(w, http.StatusBadRequest, "knowledge source is not azure_ai_search")
		return
	}
	conn, err := azuresearch.ResolveAzureSearchConnection(ctx, queries, k)
	if err != nil {
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	client := azuresearch.NewAzureSearchClient(conn)
	if client == nil {
		httpx.WriteError(w, http.StatusBadRequest, "azure search client unavailable")
		return
	}
	out, err := client.TestQuery(ctx, q, top)
	if err != nil {
		httpx.WriteErrorFromErr(w, http.StatusBadRequest, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
