package graphrepo

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repo runs graph traversal queries with pgx (no sqlc).
type Repo struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

// SearchNodes finds nodes by trigram similarity on name.
func (r *Repo) SearchNodes(ctx context.Context, knowledgeIDs []uuid.UUID, query string, limit int) ([]Node, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id, knowledge_id, label, name, properties, version, created_at, updated_at
		FROM gratia.knowledge_graph_nodes
		WHERE knowledge_id = ANY($1)
		  AND name % $2
		ORDER BY similarity(name, $2) DESC
		LIMIT $3
	`, knowledgeIDs, query, limit)
	if err != nil {
		return nil, fmt.Errorf("search graph nodes: %w", err)
	}
	defer rows.Close()
	return scanNodes(rows)
}

// TraverseBFS walks outgoing edges up to maxDepth from startNodeID.
func (r *Repo) TraverseBFS(
	ctx context.Context,
	knowledgeID, startNodeID uuid.UUID,
	maxDepth int,
	relTypes []string,
) ([]WalkNode, error) {
	if maxDepth <= 0 {
		maxDepth = 5
	}
	var rows pgx.Rows
	var err error
	if len(relTypes) == 0 {
		rows, err = r.pool.Query(ctx, `
			WITH RECURSIVE walk AS (
				SELECT n.id, n.name, n.label, 0 AS depth, ARRAY[n.id] AS path
				FROM gratia.knowledge_graph_nodes n
				WHERE n.knowledge_id = $1 AND n.id = $2
			  UNION ALL
				SELECT n2.id, n2.name, n2.label, w.depth + 1, w.path || n2.id
				FROM walk w
				JOIN gratia.knowledge_graph_edges e
				  ON e.source_node_id = w.id AND e.knowledge_id = $1
				JOIN gratia.knowledge_graph_nodes n2 ON n2.id = e.target_node_id
				WHERE w.depth < $3 AND NOT n2.id = ANY(w.path)
			)
			CYCLE id SET is_cycle USING path
			SELECT id, name, label, depth FROM walk WHERE NOT is_cycle
			ORDER BY depth, name
		`, knowledgeID, startNodeID, maxDepth)
	} else {
		rows, err = r.pool.Query(ctx, `
			WITH RECURSIVE walk AS (
				SELECT n.id, n.name, n.label, 0 AS depth, ARRAY[n.id] AS path
				FROM gratia.knowledge_graph_nodes n
				WHERE n.knowledge_id = $1 AND n.id = $2
			  UNION ALL
				SELECT n2.id, n2.name, n2.label, w.depth + 1, w.path || n2.id
				FROM walk w
				JOIN gratia.knowledge_graph_edges e
				  ON e.source_node_id = w.id AND e.knowledge_id = $1
				JOIN gratia.knowledge_graph_nodes n2 ON n2.id = e.target_node_id
				WHERE w.depth < $3
				  AND NOT n2.id = ANY(w.path)
				  AND e.rel_type = ANY($4)
			)
			CYCLE id SET is_cycle USING path
			SELECT id, name, label, depth FROM walk WHERE NOT is_cycle
			ORDER BY depth, name
		`, knowledgeID, startNodeID, maxDepth, relTypes)
	}
	if err != nil {
		return nil, fmt.Errorf("traverse graph: %w", err)
	}
	defer rows.Close()

	var out []WalkNode
	for rows.Next() {
		var w WalkNode
		if err := rows.Scan(&w.ID, &w.Name, &w.Label, &w.Depth); err != nil {
			return nil, fmt.Errorf("scan walk node: %w", err)
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// UpsertEdge inserts or updates an edge on conflict.
func (r *Repo) UpsertEdge(
	ctx context.Context,
	tx pgx.Tx,
	knowledgeID, sourceID, targetID uuid.UUID,
	relType string,
	props []byte,
	weight float32,
	agentID, runID *uuid.UUID,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO gratia.knowledge_graph_edges (
			knowledge_id, source_node_id, target_node_id, rel_type, properties, weight,
			source_agent_id, source_run_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (knowledge_id, source_node_id, target_node_id, rel_type)
		DO UPDATE SET
			properties = EXCLUDED.properties,
			weight = EXCLUDED.weight,
			source_agent_id = EXCLUDED.source_agent_id,
			source_run_id = EXCLUDED.source_run_id
	`, knowledgeID, sourceID, targetID, relType, props, weight, agentID, runID)
	if err != nil {
		return fmt.Errorf("upsert edge: %w", err)
	}
	return nil
}

func scanNodes(rows pgx.Rows) ([]Node, error) {
	var out []Node
	for rows.Next() {
		var n Node
		if err := rows.Scan(
			&n.ID, &n.KnowledgeID, &n.Label, &n.Name, &n.Properties, &n.Version,
			&n.CreatedAt, &n.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan node: %w", err)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// PropertiesJSON marshals properties or returns empty object bytes.
func PropertiesJSON(m map[string]any) ([]byte, error) {
	if m == nil {
		return []byte("{}"), nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("marshal properties: %w", err)
	}
	return b, nil
}
