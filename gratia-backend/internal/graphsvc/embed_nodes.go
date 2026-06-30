package graphsvc

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/repository/graphrepo"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// EmbedNodeTexts embeds graph nodes and persists vectors when entity
// embedding is enabled for the collection.
func EmbedNodeTexts(
	ctx context.Context,
	q *db.Queries,
	pool *pgxpool.Pool,
	knowledgeID uuid.UUID,
	nodes []db.GratiaKnowledgeGraphNode,
) error {
	if len(nodes) == 0 || pool == nil || q == nil {
		return nil
	}
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return fmt.Errorf("embed nodes: get knowledge: %w", err)
	}
	cfg := ParseConfig(k.GraphConfig)
	if !cfg.EntityEmbeddingEnabled {
		return nil
	}
	spec, err := embedding.ResolveForKnowledge(ctx, q, k)
	if err != nil {
		return fmt.Errorf("embed nodes: resolve embedding: %w", err)
	}
	emb := embedding.NewEmbedderFromGateway(spec.BifrostModel)
	if emb == nil {
		return fmt.Errorf("embed nodes: embedder not configured")
	}
	repo := graphrepo.New(pool)
	for _, n := range nodes {
		text := nodeEmbeddingText(n.Name, n.Label, n.Properties)
		vec, err := emb.Embed(ctx, text)
		if err != nil {
			log.Printf("[graphsvc] embed node %s knowledge=%s: %v", n.ID, knowledgeID, err)
			continue
		}
		slice := vec.Slice()
		dim := len(slice)
		if dim == 0 {
			continue
		}
		doubles := make([]float64, dim)
		for i, v := range slice {
			doubles[i] = float64(v)
		}
		if err := repo.UpsertNodeEmbedding(ctx, knowledgeID, n.ID, doubles, spec.StorageKey, dim); err != nil {
			log.Printf("[graphsvc] upsert node embedding %s: %v", n.ID, err)
		}
	}
	return nil
}

func nodeEmbeddingText(name, label string, props []byte) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(name))
	if l := strings.TrimSpace(label); l != "" {
		b.WriteString(" ")
		b.WriteString(l)
	}
	if len(props) > 0 {
		var m map[string]any
		if json.Unmarshal(props, &m) == nil && len(m) > 0 {
			if raw, err := json.Marshal(m); err == nil {
				b.WriteString(" ")
				b.Write(raw)
			}
		}
	}
	return strings.TrimSpace(b.String())
}

// ReembedAllNodes re-embeds every node in a graph collection.
func ReembedAllNodes(ctx context.Context, q *db.Queries, pool *pgxpool.Pool, knowledgeID uuid.UUID) error {
	if pool == nil || q == nil {
		return fmt.Errorf("db not configured")
	}
	const page = 500
	var offset int32
	for {
		rows, err := q.ListGraphNodes(ctx, db.ListGraphNodesParams{
			KnowledgeID: knowledgeID,
			Limit:       page,
			Offset:      offset,
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		if err := EmbedNodeTexts(ctx, q, pool, knowledgeID, rows); err != nil {
			return err
		}
		if len(rows) < page {
			return nil
		}
		offset += page
	}
}
