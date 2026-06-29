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

// GraphTools returns search, traverse, and optional mutate tools.
func GraphTools(deps GraphToolDeps) []agents.Tool {
	if len(deps.GraphIDs) == 0 || deps.Repo == nil {
		return nil
	}
	out := []agents.Tool{
		searchGraphNodesTool(deps),
		traverseGraphTool(deps),
	}
	if deps.WriteGraph {
		out = append(out, mutateGraphTool(deps))
	}
	return out
}

func searchGraphNodesTool(deps GraphToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "search_graph_nodes",
		Description: "Search shared graph memory nodes by name (trigram) and optional semantic embedding when enabled on the collection.",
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
					"description": "Max results (default 20)",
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
			hits, err := HybridSearchGraphNodes(
				ctx,
				deps.Queries,
				deps.Repo,
				ids,
				strings.TrimSpace(params.Query),
				params.Limit,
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

func traverseGraphTool(deps GraphToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "traverse_graph",
		Description: "BFS traverse outgoing edges from a graph node up to max depth.",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"knowledge_id": map[string]interface{}{"type": "string"},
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
			b, _ := json.Marshal(walk)
			return string(b), nil
		},
	}
}

func mutateGraphTool(deps GraphToolDeps) agents.Tool {
	return agents.Tool{
		Name:        "mutate_graph",
		Description: "Queue async graph memory updates (add_node, add_edge, update_node, delete_*).",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"knowledge_id": map[string]interface{}{"type": "string"},
				"ops": map[string]interface{}{
					"type": "array",
					"items": map[string]interface{}{
						"type": "object",
					},
				},
			},
			"required": []string{"knowledge_id", "ops"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var params struct {
				KnowledgeID string                `json:"knowledge_id"`
				Ops         []graphrepo.GraphOp   `json:"ops"`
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
