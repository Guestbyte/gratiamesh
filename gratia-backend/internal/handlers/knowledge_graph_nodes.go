package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/httpx"
	"gratia/internal/repository/graphrepo"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// ListGraphNodes GET /api/v1/knowledge/{id}/graph/nodes
func ListGraphNodes(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireGraphKnowledge(ctx, q, knowledgeID); !ok {
		http.NotFound(w, r)
		return
	}

	limit, offset := graphPagination(r)
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	if query != "" {
		if db.Pool == nil {
			httpx.WriteInternalError(w, "handlers/knowledge_graph", nil)
			return
		}
		repo := graphrepo.New(db.Pool)
		nodes, err := repo.SearchNodes(ctx, []uuid.UUID{knowledgeID}, query, limit)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, nodes)
		return
	}

	rows, err := q.ListGraphNodes(ctx, db.ListGraphNodesParams{
		KnowledgeID: knowledgeID,
		Limit:       int32(limit),
		Offset:      int32(offset),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rows)
}

type createGraphNodeRequest struct {
	Label      string         `json:"label"`
	Name       string         `json:"name"`
	Properties map[string]any `json:"properties"`
}

// CreateGraphNode POST /api/v1/knowledge/{id}/graph/nodes
func CreateGraphNode(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	var req createGraphNodeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name required")
		return
	}
	label := strings.TrimSpace(req.Label)
	if label == "" {
		label = "Entity"
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	k, ok := requireGraphKnowledge(ctx, q, knowledgeID)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if cfg := graphsvc.ParseConfig(k.GraphConfig); !cfg.EntityTypeAllowed(label) {
		httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("entity type %q not allowed (allowed: %s)", label, strings.Join(cfg.AllowedEntityTypes, ", ")))
		return
	}

	props, err := graphrepo.PropertiesJSON(req.Properties)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	node, err := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: knowledgeID,
		Label:       label,
		Name:        req.Name,
		Properties:  props,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(node)
}

type updateGraphNodeRequest struct {
	Label           string         `json:"label"`
	Name            string         `json:"name"`
	Properties      map[string]any `json:"properties"`
	ExpectedVersion int32          `json:"expected_version"`
}

// UpdateGraphNode PUT /api/v1/knowledge/{id}/graph/nodes/{node_id}
func UpdateGraphNode(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	nodeID, err := uuid.Parse(chi.URLParam(r, "node_id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid node_id")
		return
	}

	var req updateGraphNodeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	k, ok := requireGraphKnowledge(ctx, q, knowledgeID)
	if !ok {
		http.NotFound(w, r)
		return
	}

	current, err := q.GetGraphNodeByID(ctx, db.GetGraphNodeByIDParams{ID: nodeID, KnowledgeID: knowledgeID})
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if req.ExpectedVersion > 0 && current.Version != req.ExpectedVersion {
		httpx.WriteError(w, http.StatusConflict, "version mismatch")
		return
	}

	label := current.Label
	if s := strings.TrimSpace(req.Label); s != "" {
		if cfg := graphsvc.ParseConfig(k.GraphConfig); !cfg.EntityTypeAllowed(s) {
			httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("entity type %q not allowed (allowed: %s)", s, strings.Join(cfg.AllowedEntityTypes, ", ")))
			return
		}
		label = s
	}
	name := current.Name
	if s := strings.TrimSpace(req.Name); s != "" {
		name = s
	}
	props := current.Properties
	if req.Properties != nil {
		props, err = graphrepo.PropertiesJSON(req.Properties)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	node, err := q.UpdateGraphNode(ctx, db.UpdateGraphNodeParams{
		ID:          nodeID,
		KnowledgeID: knowledgeID,
		Label:       label,
		Name:        name,
		Properties:  props,
		Version:     current.Version,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, node)
}

// DeleteGraphNode DELETE /api/v1/knowledge/{id}/graph/nodes/{node_id}
func DeleteGraphNode(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	nodeID, err := uuid.Parse(chi.URLParam(r, "node_id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid node_id")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireGraphKnowledge(ctx, q, knowledgeID); !ok {
		http.NotFound(w, r)
		return
	}

	if err := q.DeleteGraphNode(ctx, db.DeleteGraphNodeParams{ID: nodeID, KnowledgeID: knowledgeID}); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
