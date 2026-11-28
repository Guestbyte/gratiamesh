package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func requireGraphKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) (db.GratiaKnowledge, bool) {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil || !graphsvc.IsGraphCapable(k) {
		return db.GratiaKnowledge{}, false
	}
	return k, true
}

func parseKnowledgeID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return uuid.Nil, false
	}
	return id, true
}

func graphPagination(r *http.Request) (limit, offset int) {
	return httpx.ParsePagination(r, 50, 200)
}

func resolveGraphStartNode(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, idStr, name string) (uuid.UUID, error) {
	if strings.TrimSpace(idStr) != "" {
		return uuid.Parse(strings.TrimSpace(idStr))
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return uuid.Nil, errStartNodeRequired
	}
	row, err := q.GetGraphNodeByName(ctx, db.GetGraphNodeByNameParams{
		KnowledgeID: knowledgeID,
		Name:        name,
	})
	if err != nil {
		return uuid.Nil, errStartNodeRequired
	}
	return row.ID, nil
}

var errStartNodeRequired = errors.New("start_node_id or start_name required")
