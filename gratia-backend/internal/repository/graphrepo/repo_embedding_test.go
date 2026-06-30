package graphrepo

import (
	"context"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
)

func TestListNodeEmbeddings_filtersByKnowledgeAndModel(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	repo := New(pool)
	kid := setupGraphKnowledge(t, q)
	ctx := context.Background()

	node, err := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: kid,
		Label:       "Service",
		Name:        "api-gateway",
		Properties:  []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}

	const model = "openai/text-embedding-3-small/1536"
	_, err = pool.Exec(ctx, `
		INSERT INTO gratia.knowledge_graph_node_embeddings
			(knowledge_id, node_id, embedding, model, dim)
		VALUES ($1, $2, $3, $4, $5)
	`, kid, node.ID, []float64{0.9, 0.1, 0.0}, model, 3)
	if err != nil {
		t.Fatalf("insert embedding: %v", err)
	}

	rows, err := repo.ListNodeEmbeddings(ctx, []uuid.UUID{kid}, model)
	if err != nil {
		t.Fatalf("ListNodeEmbeddings: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0].NodeID != node.ID || rows[0].Name != "api-gateway" {
		t.Fatalf("unexpected row: %+v", rows[0])
	}

	miss, err := repo.ListNodeEmbeddings(ctx, []uuid.UUID{kid}, "other/model")
	if err != nil {
		t.Fatalf("ListNodeEmbeddings other model: %v", err)
	}
	if len(miss) != 0 {
		t.Fatalf("expected 0 rows for other model, got %d", len(miss))
	}
}

func TestUpsertNodeEmbedding_listRoundTrip(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	repo := New(pool)
	kid := setupGraphKnowledge(t, q)
	ctx := context.Background()

	node, err := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: kid,
		Label:       "Person",
		Name:        "Alice",
		Properties:  []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	const model = "openai/text-embedding-3-small/1536"
	emb := []float64{0.5, 0.5, 0.0}
	if err := repo.UpsertNodeEmbedding(ctx, kid, node.ID, emb, model, 3); err != nil {
		t.Fatalf("UpsertNodeEmbedding: %v", err)
	}
	rows, err := repo.ListNodeEmbeddings(ctx, []uuid.UUID{kid}, model)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Name != "Alice" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}

func TestListNodeEmbeddings_emptyIDs(t *testing.T) {
	pool := testPool(t)
	repo := New(pool)
	rows, err := repo.ListNodeEmbeddings(context.Background(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("expected nil slice, got %d", len(rows))
	}
}
