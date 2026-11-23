package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/knowledgesvc"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// ReextractKnowledgeHandler re-enqueues ingestion for every document in a
// knowledge collection. Useful when an admin flips
// knowledge.extraction_mode and wants existing documents re-processed by
// the new backend. Admin-only because it triggers significant worker load.
//
// Responds 202 Accepted with the number of jobs enqueued. Per-document
// failures are visible through the background_jobs admin UI.
func ReextractKnowledgeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := q.GetKnowledgeByID(ctx, id); err != nil {
		http.NotFound(w, r)
		return
	}
	enqueued, err := knowledgesvc.ReextractKnowledge(ctx, q, id)
	if err != nil {
		httpx.WriteErrorFromErr(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]int{"documents_enqueued": enqueued})
}
