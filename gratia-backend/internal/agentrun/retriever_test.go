package agentrun

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/retrieval"

	"github.com/jackc/pgx/v5/pgxpool"
)

func testDBPool(t *testing.T) *pgxpool.Pool {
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

func agentWithVectorKnowledge(t *testing.T, q *db.Queries) db.GratiaAgent {
	t.Helper()
	agents, err := q.ListAgents(context.Background(), db.ListAgentsParams{Limit: 50, Offset: 0})
	if err != nil {
		t.Fatalf("list agents: %v", err)
	}
	for _, a := range agents {
		if len(a.KnowledgeIds) > 0 && a.LLMID.Valid {
			ret, err := BuildRetriever(context.Background(), q, a)
			if err == nil && ret != nil {
				return a
			}
		}
	}
	t.Skip("no agent with vector knowledge and resolvable embedding model")
	return db.GratiaAgent{}
}

func TestBuildRetriever_rerankerEnvWidensCandidatePool(t *testing.T) {
	pool := testDBPool(t)
	db.Pool = pool
	q := db.New(pool)
	agent := agentWithVectorKnowledge(t, q)

	prev := os.Getenv("COHERE_API_KEY")
	t.Cleanup(func() {
		if prev == "" {
			_ = os.Unsetenv("COHERE_API_KEY")
		} else {
			_ = os.Setenv("COHERE_API_KEY", prev)
		}
	})

	_ = os.Unsetenv("COHERE_API_KEY")
	ret, err := BuildRetriever(context.Background(), q, agent)
	if err != nil || ret == nil {
		t.Fatalf("build without cohere: %v", err)
	}
	hybrid, ok := ret.(*retrieval.EinoHybridRetriever)
	if !ok {
		t.Fatalf("expected hybrid retriever, got %T", ret)
	}
	if hybrid.CandidatePoolSize() != 20 {
		t.Fatalf("pool without cohere = %d, want 20", hybrid.CandidatePoolSize())
	}

	_ = os.Setenv("COHERE_API_KEY", "unit-test-key")
	ret2, err := BuildRetriever(context.Background(), q, agent)
	if err != nil || ret2 == nil {
		t.Fatalf("build with cohere: %v", err)
	}
	hybrid2, ok := ret2.(*retrieval.EinoHybridRetriever)
	if !ok {
		t.Fatalf("expected hybrid retriever, got %T", ret2)
	}
	if hybrid2.CandidatePoolSize() != 50 {
		t.Fatalf("pool with cohere = %d, want 50", hybrid2.CandidatePoolSize())
	}
}
