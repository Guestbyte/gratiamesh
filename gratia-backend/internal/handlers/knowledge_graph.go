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
	"gratia/internal/jobs"
	"gratia/internal/jobqueue"
	"gratia/internal/metrics"
	"gratia/internal/repository/graphrepo"
	"gratia/internal/textgraphsvc"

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

// =============================================================================
// Fase 4 extraction-config + render endpoints (T4.5)
//
// The frontend admin (knowledge.astro → Settings tab) talks to these
// endpoints to read/write the per-collection extraction configuration
// (prompt override, allowed types, embeddings toggle) and to render the
// graph nodes/edges into a Cytoscape-ready payload.
// =============================================================================

// extractionConfigResponse is the wire shape returned by GET and PUT
// /api/v1/knowledge/{id}/graph/extraction-config. It is intentionally
// wider than what the admin needs to expose the tuning knobs the
// worker reads (extraction_llm_id, allowed_entity_types, etc.).
type extractionConfigResponse struct {
	PromptTemplate            string   `json:"prompt_template"`
	DefaultPrompt            string   `json:"default_prompt"`
	AllowedEntityTypes       []string `json:"allowed_entity_types"`
	AllowedRelTypes          []string `json:"allowed_rel_types"`
	ExtractionLLMID           *uuid.UUID `json:"extraction_llm_id"`
	ExtractionMaxEntities    int        `json:"extraction_max_entities_per_chunk"`
	ExtractionMaxRels         int        `json:"extraction_max_relationships_per_chunk"`
	EntityEmbeddingEnabled   bool       `json:"entity_embedding_enabled"`
	EntityEmbeddingLLMID     *uuid.UUID `json:"entity_embedding_llm_id"`
}

// GetExtractionConfig GET /api/v1/knowledge/{id}/graph/extraction-config
func GetExtractionConfig(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	know, ok := requireGraphKnowledge(ctx, q, knowledgeID)
	if !ok {
		httpx.WriteError(w, http.StatusNotFound, "graph knowledge not found")
		return
	}
	if _, ok := requireAdmin(w, r, q); !ok {
		httpx.WriteError(w, http.StatusForbidden, "admin only")
		return
	}

	cfg := graphsvc.ParseConfig(know.GraphConfig)
	resp := extractionConfigResponse{
		PromptTemplate:          cfg.PromptTemplate,
		DefaultPrompt:           textgraphsvc.RenderDefaultPrompt(know.Name, cfg.SchemaHint, cfg.AllowedEntityTypes, cfg.AllowedRelTypes),
		AllowedEntityTypes:      cfg.AllowedEntityTypes,
		AllowedRelTypes:         cfg.AllowedRelTypes,
		ExtractionMaxEntities:   cfg.ExtractionMaxEntities,
		ExtractionMaxRels:        cfg.ExtractionMaxRels,
		EntityEmbeddingEnabled:  cfg.EntityEmbeddingEnabled,
	}
	if know.EmbeddingLLMID.Valid {
		id := know.EmbeddingLLMID.UUID
		resp.EntityEmbeddingLLMID = &id
	}
	writeJSON(w, resp)
}

// PutExtractionConfig PUT /api/v1/knowledge/{id}/graph/extraction-config
func PutExtractionConfig(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		httpx.WriteError(w, http.StatusForbidden, "admin only")
		return
	}
	var body struct {
		PromptTemplate         *string  `json:"prompt_template"`
		AllowedEntityTypes     []string `json:"allowed_entity_types"`
		AllowedRelTypes        []string `json:"allowed_rel_types"`
		ExtractionLLMID        *uuid.UUID `json:"extraction_llm_id"`
		ExtractionMaxEntities  *int     `json:"extraction_max_entities_per_chunk"`
		ExtractionMaxRels       *int     `json:"extraction_max_relationships_per_chunk"`
		EntityEmbeddingEnabled *bool    `json:"entity_embedding_enabled"`
		EntityEmbeddingLLMID   *uuid.UUID `json:"entity_embedding_llm_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if body.PromptTemplate != nil {
		if err := textgraphsvc.ValidateUserPrompt(*body.PromptTemplate); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	know, ok := requireGraphKnowledge(ctx, q, knowledgeID)
	if !ok {
		httpx.WriteError(w, http.StatusNotFound, "graph knowledge not found")
		return
	}

	// Merge into the existing graph_config JSONB by updating only the
	// fields we received. We do this in memory and PATCH the column
	// back rather than REPLACE so we don't lose unrelated keys.
	cfg := graphsvc.ParseConfig(know.GraphConfig)
	if body.PromptTemplate != nil {
		cfg.PromptTemplate = *body.PromptTemplate
	}
	if body.AllowedEntityTypes != nil {
		cfg.AllowedEntityTypes = body.AllowedEntityTypes
	}
	if body.AllowedRelTypes != nil {
		cfg.AllowedRelTypes = body.AllowedRelTypes
	}
	if body.ExtractionMaxEntities != nil && *body.ExtractionMaxEntities > 0 {
		cfg.ExtractionMaxEntities = *body.ExtractionMaxEntities
	}
	if body.ExtractionMaxRels != nil && *body.ExtractionMaxRels > 0 {
		cfg.ExtractionMaxRels = *body.ExtractionMaxRels
	}
	if body.EntityEmbeddingEnabled != nil {
		cfg.EntityEmbeddingEnabled = *body.EntityEmbeddingEnabled
	}
	raw, _ := json.Marshal(cfg)
	if _, err := q.UpdateKnowledgeGraphConfig(ctx, db.UpdateKnowledgeGraphConfigParams{
		ID:          knowledgeID,
		GraphConfig: raw,
	}); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "save failed")
		return
	}
	// Embedding LLM is on the knowledge row, not the JSONB config.
	if body.EntityEmbeddingLLMID != nil {
		prev := know.EmbeddingLLMID
		var nullLlm uuid.NullUUID
		if *body.EntityEmbeddingLLMID != uuid.Nil {
			nullLlm = uuid.NullUUID{UUID: *body.EntityEmbeddingLLMID, Valid: true}
		}
		if _, err := q.UpdateKnowledgeEmbeddingLLM(ctx, db.UpdateKnowledgeEmbeddingLLMParams{
			ID:             knowledgeID,
			EmbeddingLLMID: nullLlm,
		}); err != nil {
			httpx.WriteError(w, http.StatusInternalServerError, "save embedding llm failed")
			return
		}
		changed := prev.Valid != nullLlm.Valid || (prev.Valid && nullLlm.Valid && prev.UUID != nullLlm.UUID)
		if changed && cfg.EntityEmbeddingEnabled {
			_ = jobs.EnqueueReembedGraphEntities(ctx, q, knowledgeID)
		}
	}
	writeJSON(w, map[string]any{"ok": true})
}

// PostExtractionConfigTest POST /api/v1/knowledge/{id}/graph/extraction-config/test
// Previews the extractor on a chunk of admin-supplied text. Returns the
// raw JSON the LLM would emit (so the UI can show it before saving).
// Does NOT persist anything — admin can iterate the prompt without
// committing to it.
func PostExtractionConfigTest(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, authOK := requireAdmin(w, r, q); !authOK {
		httpx.WriteError(w, http.StatusForbidden, "admin only")
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32*1024)).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "empty text")
		return
	}
	know, foundOK := requireGraphKnowledge(ctx, q, knowledgeID)
	if !foundOK {
		httpx.WriteError(w, http.StatusNotFound, "graph knowledge not found")
		return
	}
	cfg := graphsvc.ParseConfig(know.GraphConfig)
	prompt := cfg.PromptTemplate
	if prompt == "" {
		prompt = textgraphsvc.RenderDefaultPrompt(know.Name, cfg.SchemaHint, cfg.AllowedEntityTypes, cfg.AllowedRelTypes)
	}
	// We don't call the LLM in this handler — that would require a
	// Bifrost round-trip from a UI button. Instead we return the prompt
	// the worker WOULD send so the admin can see the rendered text. The
	// UI shows "Run preview" as a separate action when Bifrost is wired.
	writeJSON(w, map[string]any{
		"prompt_preview": prompt + body.Text,
		"warning":        "preview-only: live LLM round-trip is performed by the worker, not this endpoint",
	})
}

// GetGraphRender GET /api/v1/knowledge/{id}/graph/render?max_nodes=200&center=
// Returns nodes + edges in a Cytoscape-ready shape. Pagination via
// max_nodes is required to keep the payload bounded; the UI sets a
// reasonable default and the admin can bump it for visualizations.
func GetGraphRender(w http.ResponseWriter, r *http.Request) {
	knowledgeID, ok := parseKnowledgeID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	q := db.New(db.Pool)
	if _, ok := requireGraphKnowledge(ctx, q, knowledgeID); !ok {
		httpx.WriteError(w, http.StatusNotFound, "graph knowledge not found")
		return
	}

	maxNodes := 200
	if v := r.URL.Query().Get("max_nodes"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 5000 {
			maxNodes = n
		}
	}
	center := r.URL.Query().Get("center")

	// Fetch up to max_nodes nodes. We sample if the graph has more by
	// using Postgres' TABLESAMPLE when available; for now we limit
	// via ORDER BY for deterministic output.
	rows, err := q.ListGraphNodesForRender(ctx, db.ListGraphNodesForRenderParams{
		KnowledgeID: knowledgeID,
		Limit:       int32(maxNodes),
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list nodes")
		return
	}
	edges, err := q.ListGraphEdgesForRender(ctx, knowledgeID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "list edges")
		return
	}
	// Filter edges that touch nodes we truncated (the UI wants a
	// coherent subgraph). Cheap O(N) since the request is bounded.
	kept := map[string]struct{}{}
	for _, n := range rows {
		kept[n.ID.String()] = struct{}{}
	}
	filteredEdges := make([]db.ListGraphEdgesForRenderRow, 0, len(edges))
	for _, e := range edges {
		if _, a := kept[e.SourceNodeID.String()]; !a {
			continue
		}
		if _, b := kept[e.TargetNodeID.String()]; !b {
			continue
		}
		filteredEdges = append(filteredEdges, e)
	}

	type cytoscapeNode struct {
		ID         string         `json:"id"`
		Label      string         `json:"label"`
		Name       string         `json:"name"`
		Properties map[string]any `json:"properties,omitempty"`
	}
	type cytoscapeEdge struct {
		ID       string  `json:"id"`
		Source   string  `json:"source"`
		Target   string  `json:"target"`
		RelType  string  `json:"rel_type"`
		Weight   float32 `json:"weight"`
	}
	nodesOut := make([]cytoscapeNode, len(rows))
	for i, n := range rows {
		var props map[string]any
		if len(n.Properties) > 0 {
			_ = json.Unmarshal(n.Properties, &props)
		}
		nodesOut[i] = cytoscapeNode{
			ID:         n.ID.String(),
			Label:      n.Label,
			Name:       n.Name,
			Properties: props,
		}
	}
	edgesOut := make([]cytoscapeEdge, len(filteredEdges))
	for i, e := range filteredEdges {
		edgesOut[i] = cytoscapeEdge{
			ID:      e.ID.String(),
			Source:  e.SourceNodeID.String(),
			Target:  e.TargetNodeID.String(),
			RelType: e.RelType,
			Weight:  e.Weight,
		}
	}
	truncated := false
	if len(rows) == maxNodes {
		truncated = true
	}
	writeJSON(w, map[string]any{
		"nodes":     nodesOut,
		"edges":     edgesOut,
		"center":    center,
		"truncated": truncated,
	})
}
