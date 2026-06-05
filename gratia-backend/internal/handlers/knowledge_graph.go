package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/httpx"
	"gratia/internal/jobqueue"
	"gratia/internal/metrics"
	"gratia/internal/repository/graphrepo"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func requireGraphKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) (db.GratiaKnowledge, bool) {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil || k.SourceType != "graph" {
		return db.GratiaKnowledge{}, false
	}
	return k, true
}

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
		writeJSON(w, nodes)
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
	writeJSON(w, rows)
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
	if _, ok := requireGraphKnowledge(ctx, q, knowledgeID); !ok {
		http.NotFound(w, r)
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
	if _, ok := requireGraphKnowledge(ctx, q, knowledgeID); !ok {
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
	writeJSON(w, node)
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
	writeJSON(w, rows)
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
	writeJSON(w, walk)
}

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
		writeJSON(w, filtered)
		return
	}
	writeJSON(w, rows)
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

	args, _ := json.Marshal(graphsvc.GraphMutationJobArgs{
		MutationID:  m.ID,
		KnowledgeID: knowledgeID,
		AgentID:     m.AgentID.UUID,
		RunID:       m.RunID.UUID,
	})
	if err := jobqueue.Enqueue(ctx, q, graphsvc.KindGraphMutation, args, 5); err != nil {
		httpx.WriteInternalError(w, "handlers/knowledge_graph", err)
		return
	}

	writeJSON(w, map[string]string{"status": "queued", "mutation_id": m.ID.String()})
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
	limit = 50
	offset = 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}
	return limit, offset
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

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
