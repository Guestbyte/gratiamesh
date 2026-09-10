package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"gratia/internal/db"
	"gratia/internal/httpx"
)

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
	httpx.WriteJSON(w, http.StatusOK,  map[string]any{
		"nodes":     nodesOut,
		"edges":     edgesOut,
		"center":    center,
		"truncated": truncated,
	})
}
