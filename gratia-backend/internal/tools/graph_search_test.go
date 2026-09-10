package tools

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/repository/graphrepo"
	"gratia/internal/slugutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func graphTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("postgres: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		t.Skipf("ping: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}

type fixedQueryEmbedder struct {
	vec []float32
}

func (f fixedQueryEmbedder) Embed(context.Context, string) ([]float32, error) {
	return f.vec, nil
}

func TestHybridSearchGraphNodes_lexicalOnlyWhenEmbeddingDisabled(t *testing.T) {
	pool := graphTestPool(t)
	ctx := context.Background()
	q := db.New(pool)
	repo := graphrepo.New(pool)

	name := "hybrid-lex-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name:        name,
		Slug:        slugutil.FromName(name, "knowledge"),
		Description: pgtype.Text{Valid: false},
		GraphConfig: []byte(`{"entity_embedding_enabled":false}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()

	node, err := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: k.ID,
		Label:       "Person",
		Name:        "AliceHybrid",
		Properties:  []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}

	hits, err := HybridSearchGraphNodes(ctx, q, repo, []uuid.UUID{k.ID}, "Alice", 10, nil)
	if err != nil {
		t.Fatalf("HybridSearchGraphNodes: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits = %d, want 1", len(hits))
	}
	if hits[0].ID != node.ID {
		t.Fatalf("hit id = %s, want %s", hits[0].ID, node.ID)
	}
	if hits[0].Semantic {
		t.Fatal("expected lexical-only hit")
	}
}

func TestHybridSearchGraphNodes_semanticFusionWithStubEmbedder(t *testing.T) {
	pool := graphTestPool(t)
	ctx := context.Background()
	q := db.New(pool)
	repo := graphrepo.New(pool)

	name := "hybrid-sem-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name:        name,
		Slug:        slugutil.FromName(name, "knowledge"),
		Description: pgtype.Text{Valid: false},
		GraphConfig: []byte(`{"entity_embedding_enabled":true}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()

	node, err := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: k.ID,
		Label:       "Service",
		Name:        "payment-service",
		Properties:  []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}

	nodeVec := []float64{1, 0, 0}
	_, err = pool.Exec(ctx, `
		INSERT INTO gratia.knowledge_graph_node_embeddings
			(knowledge_id, node_id, embedding, model, dim)
		VALUES ($1, $2, $3, 'test/model', 3)
	`, k.ID, node.ID, nodeVec)
	if err != nil {
		t.Fatalf("insert embedding: %v", err)
	}

	hits, err := HybridSearchGraphNodes(
		ctx, q, repo, []uuid.UUID{k.ID}, "payment", 5,
		fixedQueryEmbedder{vec: []float32{1, 0, 0}},
	)
	if err != nil {
		t.Fatalf("HybridSearchGraphNodes: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits = %d, want 1", len(hits))
	}
	if hits[0].ID != node.ID {
		t.Fatalf("hit id = %s, want %s", hits[0].ID, node.ID)
	}
	if !hits[0].Semantic {
		t.Fatal("expected semantic-ranked hit")
	}
	if hits[0].Score <= 0 {
		t.Fatalf("expected positive fused score, got %v", hits[0].Score)
	}
}

func TestHybridSearchGraphNodes_rejectsEmptyQuery(t *testing.T) {
	pool := graphTestPool(t)
	repo := graphrepo.New(pool)
	_, err := HybridSearchGraphNodes(context.Background(), nil, repo, nil, "  ", 10, nil)
	if err == nil {
		t.Fatal("expected error for empty query")
	}
}
