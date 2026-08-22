package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/httpx"
	"gratia/internal/metrics"
	"gratia/internal/repository/graphrepo"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// ListGraphEdges GET /api/v1/knowledge/{id}/graph/edges
func ListGraphEdges(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	limit, offset := graphPagination(r)

	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireGraphKnowledge(ctx, q, knowledgeID); !ok {
		http.NotFound(w, r)
		return
	}

	rows, err := q.ListGraphEdges(ctx, db.ListGraphEdgesParams{
		KnowledgeID: knowledgeID,
		Limit:       int32(limit),
		Offset:      int32(offset),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK,  rows)
}

type createGraphEdgeRequest struct {
	SourceNodeID string         `json:"source_node_id"`
	TargetNodeID string         `json:"target_node_id"`
	RelType      string         `json:"rel_type"`
	Properties   map[string]any `json:"properties"`
	Weight       float32        `json:"weight"`
}

// CreateGraphEdge POST /api/v1/knowledge/{id}/graph/edges
func CreateGraphEdge(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	var req createGraphEdgeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	src, err := uuid.Parse(strings.TrimSpace(req.SourceNodeID))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "source_node_id required")
		return
	}
	tgt, err := uuid.Parse(strings.TrimSpace(req.TargetNodeID))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "target_node_id required")
		return
	}
	relType := strings.TrimSpace(req.RelType)
	if relType == "" {
		httpx.WriteError(w, http.StatusBadRequest, "rel_type required")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	k, ok := requireGraphKnowledge(ctx, q, knowledgeID)
	if !ok {
		http.NotFound(w, r)
		return
	}
	cfg := graphsvc.ParseConfig(k.GraphConfig)
	if !cfg.RelTypeAllowed(relType) {
		httpx.WriteError(w, http.StatusBadRequest, "rel_type not allowed")
		return
	}

	props, err := graphrepo.PropertiesJSON(req.Properties)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	weight := req.Weight
	if weight <= 0 {
		weight = 1
	}

	if db.Pool == nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", nil)
		return
	}
	repo := graphrepo.New(db.Pool)
	tx, err := db.Pool.Begin(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := repo.UpsertEdge(ctx, tx, knowledgeID, src, tgt, relType, props, weight, nil, nil); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"knowledge_id":   knowledgeID,
		"source_node_id": src,
		"target_node_id": tgt,
		"rel_type":       relType,
		"properties":     json.RawMessage(props),
		"weight":         weight,
	})
}

// DeleteGraphEdge DELETE /api/v1/knowledge/{id}/graph/edges/{edge_id}
func DeleteGraphEdge(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	edgeID, err := uuid.Parse(chi.URLParam(r, "edge_id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid edge_id")
		return
	}

	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireGraphKnowledge(ctx, q, knowledgeID); !ok {
		http.NotFound(w, r)
		return
	}

	if err := q.DeleteGraphEdge(ctx, db.DeleteGraphEdgeParams{ID: edgeID, KnowledgeID: knowledgeID}); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type traverseGraphRequest struct {
	StartNodeID string   `json:"start_node_id"`
	StartName   string   `json:"start_name"`
	Depth       int      `json:"depth"`
	RelTypes    []string `json:"rel_types"`
}

// TraverseGraph POST /api/v1/knowledge/{id}/graph/traverse
func TraverseGraph(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	var req traverseGraphRequest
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

	startID, err := resolveGraphStartNode(ctx, q, knowledgeID, req.StartNodeID, req.StartName)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	cfg := graphsvc.ParseConfig(k.GraphConfig)
	depth := req.Depth
	if depth <= 0 {
		depth = cfg.MaxTraversalDepth
	}

	if db.Pool == nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", nil)
		return
	}
	repo := graphrepo.New(db.Pool)
	start := time.Now()
	walk, err := repo.TraverseBFS(ctx, knowledgeID, startID, depth, req.RelTypes)
	metrics.ObserveGraphTraversal(time.Since(start))
	if err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK,  walk)
}
