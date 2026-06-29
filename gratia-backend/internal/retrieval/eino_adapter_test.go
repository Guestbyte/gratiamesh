package retrieval

import (
	"context"
	"os"
	"testing"

	"gratia/internal/repository/vectorrepo"

	"github.com/cloudwego/eino/schema"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
)

type stubEmbedder struct{}

func (stubEmbedder) Embed(context.Context, string) (pgvector.Vector, error) {
	return pgvector.NewVector([]float32{0.1}), nil
}

func (stubEmbedder) EmbedBatch(context.Context, []string) ([]pgvector.Vector, error) {
	return nil, nil
}

// stubReranker marks the retriever as rerank-capable without importing llmgateway.
type stubReranker struct{}

func (stubReranker) Rerank(context.Context, string, []*schema.Document, int) ([]*schema.Document, error) {
	return nil, nil
}

func testVectorRepo(t *testing.T) *vectorrepo.VectorRepo {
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
	return vectorrepo.NewVectorRepo(pool)
}

func TestNewEinoHybridRetrieverWithOptions_rerankerWidensPool(t *testing.T) {
	t.Parallel()
	ret, err := NewEinoHybridRetrieverWithOptions(HybridRetrieverOptions{
		Vectors:  testVectorRepo(t),
		Embedder: stubEmbedder{},
		TopK:     10,
		Reranker: stubReranker{},
	})
	if err != nil {
		t.Fatalf("NewEinoHybridRetrieverWithOptions: %v", err)
	}
	if ret.CandidatePoolSize() != 50 {
		t.Fatalf("candidateK = %d, want 50 (5× topK)", ret.CandidatePoolSize())
	}
}

func TestNewEinoHybridRetrieverWithOptions_withoutRerankerUsesNarrowPool(t *testing.T) {
	t.Parallel()
	ret, err := NewEinoHybridRetrieverWithOptions(HybridRetrieverOptions{
		Vectors:  testVectorRepo(t),
		Embedder: stubEmbedder{},
		TopK:     10,
	})
	if err != nil {
		t.Fatalf("NewEinoHybridRetrieverWithOptions: %v", err)
	}
	if ret.CandidatePoolSize() != 20 {
		t.Fatalf("candidateK = %d, want 20 (2× topK)", ret.CandidatePoolSize())
	}
}
