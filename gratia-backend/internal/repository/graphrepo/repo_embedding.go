package graphrepo

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// NodeEmbeddingRow is one embedded graph node used for semantic search.
type NodeEmbeddingRow struct {
	NodeID      uuid.UUID
	KnowledgeID uuid.UUID
	Name        string
	Label       string
	Properties  []byte
	Embedding   []float64
}

// ListNodeEmbeddings returns embedded nodes for the given knowledge collections.
// When model is non-empty, rows are filtered to that embedding model key.
func (r *Repo) ListNodeEmbeddings(ctx context.Context, knowledgeIDs []uuid.UUID, model string) ([]NodeEmbeddingRow, error) {
	if r == nil || r.pool == nil {
		return nil, fmt.Errorf("graph repo not configured")
	}
	if len(knowledgeIDs) == 0 {
		return nil, nil
	}

	var rows pgx.Rows
	var err error
	if strings.TrimSpace(model) != "" {
		rows, err = r.pool.Query(ctx, `
			SELECT n.id, n.knowledge_id, n.name, n.label, n.properties, e.embedding
			FROM gratia.knowledge_graph_node_embeddings e
			JOIN gratia.knowledge_graph_nodes n
			  ON n.id = e.node_id AND n.knowledge_id = e.knowledge_id
			WHERE e.knowledge_id = ANY($1) AND e.model = $2
		`, knowledgeIDs, model)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT n.id, n.knowledge_id, n.name, n.label, n.properties, e.embedding
			FROM gratia.knowledge_graph_node_embeddings e
			JOIN gratia.knowledge_graph_nodes n
			  ON n.id = e.node_id AND n.knowledge_id = e.knowledge_id
			WHERE e.knowledge_id = ANY($1)
		`, knowledgeIDs)
	}
	if err != nil {
		return nil, fmt.Errorf("list graph node embeddings: %w", err)
	}
	defer rows.Close()

	out := make([]NodeEmbeddingRow, 0, 32)
	for rows.Next() {
		var row NodeEmbeddingRow
		if err := rows.Scan(
			&row.NodeID,
			&row.KnowledgeID,
			&row.Name,
			&row.Label,
			&row.Properties,
			&row.Embedding,
		); err != nil {
			return nil, fmt.Errorf("scan graph node embedding: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
