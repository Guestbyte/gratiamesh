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
		  AND lower(name) LIKE '%' || lower($2) || '%'
		ORDER BY name ASC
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
				SELECT n.id, n.name, n.label, 0 AS depth, ARRAY[n.id] AS walk_path
				FROM gratia.knowledge_graph_nodes n
				WHERE n.knowledge_id = $1 AND n.id = $2
			  UNION ALL
				SELECT n2.id, n2.name, n2.label, w.depth + 1, w.walk_path || n2.id
				FROM walk w
				JOIN gratia.knowledge_graph_edges e
				  ON e.source_node_id = w.id AND e.knowledge_id = $1
				JOIN gratia.knowledge_graph_nodes n2 ON n2.id = e.target_node_id
				WHERE w.depth < $3 AND NOT n2.id = ANY(w.walk_path)
			)
			SELECT w.id, w.name, w.label, w.depth FROM walk w
			ORDER BY w.depth, w.name
		`, knowledgeID, startNodeID, maxDepth)
	} else {
		rows, err = r.pool.Query(ctx, `
			WITH RECURSIVE walk AS (
				SELECT n.id, n.name, n.label, 0 AS depth, ARRAY[n.id] AS walk_path
				FROM gratia.knowledge_graph_nodes n
				WHERE n.knowledge_id = $1 AND n.id = $2
			  UNION ALL
				SELECT n2.id, n2.name, n2.label, w.depth + 1, w.walk_path || n2.id
				FROM walk w
				JOIN gratia.knowledge_graph_edges e
				  ON e.source_node_id = w.id AND e.knowledge_id = $1
				JOIN gratia.knowledge_graph_nodes n2 ON n2.id = e.target_node_id
				WHERE w.depth < $3
				  AND NOT n2.id = ANY(w.walk_path)
				  AND e.rel_type = ANY($4)
			)
			SELECT w.id, w.name, w.label, w.depth FROM walk w
			ORDER BY w.depth, w.name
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

// GetNode loads one node by id within a knowledge collection.
func (r *Repo) GetNode(ctx context.Context, knowledgeID, nodeID uuid.UUID) (*Node, error) {
	var n Node
	err := r.pool.QueryRow(ctx, `
		SELECT id, knowledge_id, label, name, properties, version, created_at, updated_at
		FROM gratia.knowledge_graph_nodes
		WHERE knowledge_id = $1 AND id = $2
	`, knowledgeID, nodeID).Scan(
		&n.ID, &n.KnowledgeID, &n.Label, &n.Name, &n.Properties, &n.Version,
		&n.CreatedAt, &n.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("get graph node: %w", err)
	}
	return &n, nil
}

// EdgeTypeCount is one row of describe_edges: named rel_type with fan-out.
type EdgeTypeCount struct {
	RelType   string `json:"rel_type"`
	Direction string `json:"direction"` // out | in
	Count     int64  `json:"count"`
	Derived   int64  `json:"derived_count"`
}

// DescribeEdges lists distinct edge types reachable from a node (out + in),
// including how many are flagged derived in properties.
func (r *Repo) DescribeEdges(ctx context.Context, knowledgeID, nodeID uuid.UUID) ([]EdgeTypeCount, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT rel_type, direction, cnt, derived_cnt FROM (
			SELECT e.rel_type AS rel_type,
			       'out'::text AS direction,
			       COUNT(*)::bigint AS cnt,
			       COUNT(*) FILTER (
			         WHERE COALESCE((e.properties->>'derived')::boolean, false)
			       )::bigint AS derived_cnt
			FROM gratia.knowledge_graph_edges e
			WHERE e.knowledge_id = $1 AND e.source_node_id = $2
			GROUP BY e.rel_type
			UNION ALL
			SELECT e.rel_type,
			       'in'::text,
			       COUNT(*)::bigint,
			       COUNT(*) FILTER (
			         WHERE COALESCE((e.properties->>'derived')::boolean, false)
			       )::bigint
			FROM gratia.knowledge_graph_edges e
			WHERE e.knowledge_id = $1 AND e.target_node_id = $2
			GROUP BY e.rel_type
		) x
		ORDER BY direction, rel_type
	`, knowledgeID, nodeID)
	if err != nil {
		return nil, fmt.Errorf("describe edges: %w", err)
	}
	defer rows.Close()
	var out []EdgeTypeCount
	for rows.Next() {
		var e EdgeTypeCount
		if err := rows.Scan(&e.RelType, &e.Direction, &e.Count, &e.Derived); err != nil {
			return nil, fmt.Errorf("scan edge type: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListDistinctRelTypes returns every rel_type present in a graph collection.
func (r *Repo) ListDistinctRelTypes(ctx context.Context, knowledgeID uuid.UUID) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT rel_type FROM gratia.knowledge_graph_edges
		WHERE knowledge_id = $1
		ORDER BY rel_type
	`, knowledgeID)
	if err != nil {
		return nil, fmt.Errorf("list rel types: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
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
