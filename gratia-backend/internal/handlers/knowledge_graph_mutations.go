package handlers

import (
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/httpx"
	"gratia/internal/jobqueue"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ListGraphMutations GET /api/v1/knowledge/{id}/graph/mutations
func ListGraphMutations(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	limit, offset := graphPagination(r)
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))

	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireGraphKnowledge(ctx, q, knowledgeID); !ok {
		http.NotFound(w, r)
		return
	}

	rows, err := q.ListGraphMutations(ctx, db.ListGraphMutationsParams{
		KnowledgeID: knowledgeID,
		Limit:       int32(limit),
		Offset:      int32(offset),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}
	if statusFilter != "" {
		filtered := make([]db.GratiaKnowledgeGraphMutation, 0, len(rows))
		for _, row := range rows {
			if strings.EqualFold(row.Status, statusFilter) {
				filtered = append(filtered, row)
			}
		}
		httpx.WriteJSON(w, http.StatusOK,  filtered)
		return
	}
	httpx.WriteJSON(w, http.StatusOK,  rows)
}

// RetryGraphMutation POST /api/v1/knowledge/{id}/graph/mutations/{mid}/retry
func RetryGraphMutation(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	mutationID, err := uuid.Parse(chi.URLParam(r, "mid"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid mutation id")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireGraphKnowledge(ctx, q, knowledgeID); !ok {
		http.NotFound(w, r)
		return
	}

	m, err := q.GetGraphMutationByID(ctx, db.GetGraphMutationByIDParams{
		ID:          mutationID,
		KnowledgeID: knowledgeID,
	})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if m.Status != "failed" {
		httpx.WriteError(w, http.StatusConflict, "only failed mutations can be retried")
		return
	}

	if err := q.UpdateGraphMutationStatus(ctx, db.UpdateGraphMutationStatusParams{
		ID:     m.ID,
		Status: "pending",
		Error:  pgtype.Text{Valid: false},
	}); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}

	// Pass the struct; jobqueue.Enqueue marshals args itself (do not pre-Marshal).
	if err := jobqueue.Enqueue(ctx, q, graphsvc.KindGraphMutation, graphsvc.GraphMutationJobArgs{
		MutationID:  m.ID,
		KnowledgeID: knowledgeID,
		AgentID:     m.AgentID.UUID,
		RunID:       m.RunID.UUID,
	}, 5); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK,  map[string]string{"status": "queued", "mutation_id": m.ID.String()})
}
