package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/metrics"
	"gratia/internal/repository/graphrepo"

	"github.com/google/uuid"
)

// GraphToolDeps wires graph memory tools for an agent run.
type GraphToolDeps struct {
	Queries    *db.Queries
	Repo       *graphrepo.Repo
	AgentID    uuid.UUID
	RunID      uuid.UUID
	GraphIDs   []uuid.UUID
	WriteGraph bool
}

// GraphTools returns search, get, traverse, describe, and optional mutate tools.
func GraphTools(deps GraphToolDeps) []agents.Tool {
	if len(deps.GraphIDs) == 0 || deps.Repo == nil {
		return nil
	}
	out := []agents.Tool{
		searchGraphNodesTool(deps),
		getGraphNodeTool(deps),
		traverseGraphTool(deps),
		describeGraphEdgesTool(deps),
	}
	if deps.WriteGraph {
		out = append(out, mutateGraphTool(deps))
	}
	return out
}

func searchGraphNodesTool(deps GraphToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "search_graph_nodes",
		Description: "Search shared graph memory nodes by name (trigram) and optional semantic embedding when enabled on the collection. Each hit includes label, name, and node id — use get_graph_node to read properties. Graph memory holds extracted, uncertified relationships; use lookup_definition for certified definitions and metrics.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"query": map[string]interface{}{
					"type":        "string",
					"description": "Node name or substring to search",
				},
				"knowledge_id": map[string]interface{}{
					"type":        "string",
					"description": "Optional graph collection UUID; defaults to all linked graphs",
				},
				"limit": map[string]interface{}{
					"type":        "integer",
					"description": "Max results (default 20, hard cap 20)",
				},
			},
			"required": []string{"query"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var params struct {
				Query       string `json:"query"`
				KnowledgeID string `json:"knowledge_id"`
				Limit       int    `json:"limit"`
			}
			if err := json.Unmarshal(args, &params); err != nil {
				return "", err
			}
			ids, err := filterGraphIDs(deps.GraphIDs, params.KnowledgeID)
			if err != nil {
				return "", err
			}
			limit := params.Limit
			if limit <= 0 || limit > 20 {
				limit = 20
			}
			hits, err := HybridSearchGraphNodes(
				ctx,
				deps.Queries,
				deps.Repo,
				ids,
				strings.TrimSpace(params.Query),
				limit,
				nil,
			)
			if err != nil {
				return "", err
			}
			b, _ := json.Marshal(hits)
			return string(b), nil
		},
	}
}

func getGraphNodeTool(deps GraphToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "get_graph_node",
		Description: "Read one graph node by id or by name (+ optional label). Returns type (label), name, and properties. Prefer this after search_graph_nodes when you need attribute values. Graph memory holds extracted, uncertified relationships; use lookup_definition for certified definitions and metrics.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"knowledge_id": map[string]interface{}{"type": "string"},
				"node_id":      map[string]interface{}{"type": "string"},
				"name":         map[string]interface{}{"type": "string"},
				"label":        map[string]interface{}{"type": "string", "description": "Optional entity type filter when resolving by name"},
			},
			"required": []string{"knowledge_id"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var params struct {
				KnowledgeID string `json:"knowledge_id"`
				NodeID      string `json:"node_id"`
				Name        string `json:"name"`
				Label       string `json:"label"`
			}
			if err := json.Unmarshal(args, &params); err != nil {
				return "", err
			}
			kid, err := uuid.Parse(strings.TrimSpace(params.KnowledgeID))
			if err != nil {
				return "", fmt.Errorf("invalid knowledge_id")
			}
			if !containsUUID(deps.GraphIDs, kid) {
				return "", fmt.Errorf("graph not linked to agent")
			}
			nodeID, err := resolveStartNode(ctx, deps.Queries, kid, params.NodeID, params.Name)
			if err != nil {
				return "", err
			}
			n, err := deps.Repo.GetNode(ctx, kid, nodeID)
			if err != nil {
				return "", err
			}
			if lbl := strings.TrimSpace(params.Label); lbl != "" && !strings.EqualFold(n.Label, lbl) {
				out, _ := json.Marshal(map[string]any{
					"found":          false,
					"reason":         "label_mismatch",
					"expected_label": lbl,
					"actual_label":   n.Label,
					"node_id":        n.ID,
					"name":           n.Name,
				})
				return string(out), nil
			}
			var props any
			if len(n.Properties) > 0 {
				_ = json.Unmarshal(n.Properties, &props)
			}
			if props == nil {
				props = map[string]any{}
			}
			out, _ := json.Marshal(map[string]any{
				"found":        true,
				"node_id":      n.ID,
				"knowledge_id": n.KnowledgeID,
				"label":        n.Label,
				"name":         n.Name,
				"properties":   props,
				"version":      n.Version,
			})
			return string(out), nil
		},
	}
}

func traverseGraphTool(deps GraphToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "traverse_graph",
		Description: "BFS traverse outgoing edges from a graph node up to max depth (default from collection config). Neighbor lists are capped at 30. If rel_types are unknown for this graph, returns an error naming available types (not an empty walk). Graph memory holds extracted, uncertified relationships; use lookup_definition for certified definitions and metrics.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"knowledge_id":  map[string]interface{}{"type": "string"},
				"start_node_id": map[string]interface{}{"type": "string"},
				"start_name":    map[string]interface{}{"type": "string"},
				"depth":         map[string]interface{}{"type": "integer"},
				"rel_types": map[string]interface{}{
					"type":  "array",
					"items": map[string]interface{}{"type": "string"},
				},
			},
			"required": []string{"knowledge_id"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var params struct {
				KnowledgeID string   `json:"knowledge_id"`
				StartNodeID string   `json:"start_node_id"`
				StartName   string   `json:"start_name"`
				Depth       int      `json:"depth"`
				RelTypes    []string `json:"rel_types"`
			}
			if err := json.Unmarshal(args, &params); err != nil {
				return "", err
			}
			kid, err := uuid.Parse(strings.TrimSpace(params.KnowledgeID))
			if err != nil {
				return "", fmt.Errorf("invalid knowledge_id")
			}
			if !containsUUID(deps.GraphIDs, kid) {
				return "", fmt.Errorf("graph not linked to agent")
			}
			if err := validateRelTypes(ctx, deps.Repo, kid, params.RelTypes); err != nil {
				return "", err
			}
			startID, err := resolveStartNode(ctx, deps.Queries, kid, params.StartNodeID, params.StartName)
			if err != nil {
				return "", err
			}
			k, err := deps.Queries.GetKnowledgeByID(ctx, kid)
			if err != nil {
				return "", err
			}
			cfg := graphsvc.ParseConfig(k.GraphConfig)
			depth := params.Depth
			if depth <= 0 {
				depth = cfg.MaxTraversalDepth
			}
			start := time.Now()
			walk, err := deps.Repo.TraverseBFS(ctx, kid, startID, depth, params.RelTypes)
			metrics.ObserveGraphTraversal(time.Since(start))
			if err != nil {
				return "", err
			}
			if len(walk) > 30 {
				walk = walk[:30]
			}
			b, _ := json.Marshal(map[string]any{
				"nodes":  walk,
				"count":  len(walk),
				"capped": len(walk) >= 30,
			})
			return string(b), nil
		},
	}
}

func describeGraphEdgesTool(deps GraphToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "describe_graph_edges",
		Description: "List named edge types (rel_type) and counts from a node, outgoing and incoming. Use this as the menu of moves before traverse_graph. derived_count marks shortcut edges that add no new facts. Graph memory holds extracted, uncertified relationships; use lookup_definition for certified definitions and metrics.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"knowledge_id": map[string]interface{}{"type": "string"},
				"node_id":      map[string]interface{}{"type": "string"},
				"name":         map[string]interface{}{"type": "string"},
			},
			"required": []string{"knowledge_id"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var params struct {
				KnowledgeID string `json:"knowledge_id"`
				NodeID      string `json:"node_id"`
				Name        string `json:"name"`
			}
			if err := json.Unmarshal(args, &params); err != nil {
				return "", err
			}
			kid, err := uuid.Parse(strings.TrimSpace(params.KnowledgeID))
			if err != nil {
				return "", fmt.Errorf("invalid knowledge_id")
			}
			if !containsUUID(deps.GraphIDs, kid) {
				return "", fmt.Errorf("graph not linked to agent")
			}
			startID, err := resolveStartNode(ctx, deps.Queries, kid, params.NodeID, params.Name)
			if err != nil {
				return "", err
			}
			edges, err := deps.Repo.DescribeEdges(ctx, kid, startID)
			if err != nil {
				return "", err
			}
			available, _ := deps.Repo.ListDistinctRelTypes(ctx, kid)
			out, _ := json.Marshal(map[string]any{
				"node_id":             startID,
				"edge_types":          edges,
				"available_rel_types": available,
			})
			return string(out), nil
		},
	}
}

func mutateGraphTool(deps GraphToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "mutate_graph",
		Description: "Queue async graph memory updates (1-20 ops per batch). Graph memory is uncertified extracted data (not official glossary/metric definitions; use lookup_definition for certified ones). Operations: " +
			"add_node {op:'add_node', name (required, <=256 chars), label (optional, default 'Entity', must match allowed_entity_types if set), properties (optional object, <=4KB)}; " +
			"add_edge {op:'add_edge', rel_type (required, must match allowed_rel_types if set), source_name or source_node_id, target_name or target_node_id, weight (optional, default 1), properties (optional object; set derived:true for shortcut edges)}; " +
			"update_node {op:'update_node', node_id or name (required), label (optional), properties (optional object), expected_version (optional int)}; " +
			"delete_node {op:'delete_node', node_id or name (required)}; " +
			"delete_edge {op:'delete_edge', edge_id OR (source_node_id, target_node_id, rel_type)}.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"knowledge_id": map[string]interface{}{"type": "string", "description": "UUID of the linked graph knowledge collection"},
				"ops": map[string]interface{}{
					"type":        "array",
					"description": "1 to 20 mutation operations applied in order",
					"minItems":    1,
					"maxItems":    20,
					"items": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"op":               map[string]interface{}{"type": "string", "enum": []string{"add_node", "add_edge", "update_node", "delete_node", "delete_edge"}},
							"name":             map[string]interface{}{"type": "string", "description": "Node name (add_node, update_node, delete_node)"},
							"label":            map[string]interface{}{"type": "string", "description": "Entity type label (add_node, update_node; default 'Entity')"},
							"node_id":          map[string]interface{}{"type": "string", "description": "Node UUID (update_node, delete_node)"},
							"source_name":      map[string]interface{}{"type": "string", "description": "Source node name (add_edge)"},
							"target_name":      map[string]interface{}{"type": "string", "description": "Target node name (add_edge)"},
							"source_node_id":   map[string]interface{}{"type": "string", "description": "Source node UUID (add_edge, delete_edge)"},
							"target_node_id":   map[string]interface{}{"type": "string", "description": "Target node UUID (add_edge, delete_edge)"},
							"rel_type":         map[string]interface{}{"type": "string", "description": "Edge relationship type (add_edge, delete_edge)"},
							"edge_id":          map[string]interface{}{"type": "string", "description": "Edge UUID (delete_edge)"},
							"properties":       map[string]interface{}{"type": "object", "description": "JSON attributes (<=4096 bytes; set derived:true for shortcut edges)"},
							"weight":           map[string]interface{}{"type": "number", "description": "Edge weight (add_edge, default 1)"},
							"expected_version": map[string]interface{}{"type": "integer", "description": "Optimistic lock version (update_node)"},
						},
						"required": []string{"op"},
					},
				},
			},
			"required": []string{"knowledge_id", "ops"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var params struct {
				KnowledgeID string              `json:"knowledge_id"`
				Ops         []graphrepo.GraphOp `json:"ops"`
			}
			if err := json.Unmarshal(args, &params); err != nil {
				return "", err
			}
			kid, err := uuid.Parse(strings.TrimSpace(params.KnowledgeID))
			if err != nil {
				return "", fmt.Errorf("invalid knowledge_id")
			}
			if !containsUUID(deps.GraphIDs, kid) {
				return "", fmt.Errorf("graph not linked to agent")
			}
			m, err := graphsvc.EnqueueMutation(ctx, deps.Queries, kid, deps.AgentID, deps.RunID, params.Ops)
			if err != nil {
				return "", err
			}
			out, _ := json.Marshal(map[string]interface{}{
				"mutation_id": m.ID.String(),
				"status":      "queued",
			})
			return string(out), nil
		},
	}
}

func validateRelTypes(ctx context.Context, repo *graphrepo.Repo, knowledgeID uuid.UUID, relTypes []string) error {
	if len(relTypes) == 0 {
		return nil
	}
	available, err := repo.ListDistinctRelTypes(ctx, knowledgeID)
	if err != nil {
		return err
	}
	availSet := make(map[string]struct{}, len(available))
	for _, a := range available {
		availSet[a] = struct{}{}
	}
	var unknown []string
	for _, rt := range relTypes {
		rt = strings.TrimSpace(rt)
		if rt == "" {
			continue
		}
		if _, ok := availSet[rt]; !ok {
			unknown = append(unknown, rt)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	return fmt.Errorf(
		"unknown rel_type(s) %v — available: %v (use describe_graph_edges); empty neighbors would be ambiguous",
		unknown, available,
	)
}

func filterGraphIDs(linked []uuid.UUID, knowledgeID string) ([]uuid.UUID, error) {
	kid := strings.TrimSpace(knowledgeID)
	if kid == "" {
		return linked, nil
	}
	id, err := uuid.Parse(kid)
	if err != nil {
		return nil, fmt.Errorf("invalid knowledge_id")
	}
	if !containsUUID(linked, id) {
		return nil, fmt.Errorf("graph not linked to agent")
	}
	return []uuid.UUID{id}, nil
}

func resolveStartNode(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, idStr, name string) (uuid.UUID, error) {
	if strings.TrimSpace(idStr) != "" {
		return uuid.Parse(strings.TrimSpace(idStr))
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return uuid.Nil, fmt.Errorf("start_node_id or start_name required")
	}
	row, err := q.GetGraphNodeByName(ctx, db.GetGraphNodeByNameParams{
		KnowledgeID: knowledgeID,
		Name:        name,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("start node not found")
	}
	return row.ID, nil
}

func containsUUID(ids []uuid.UUID, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}
