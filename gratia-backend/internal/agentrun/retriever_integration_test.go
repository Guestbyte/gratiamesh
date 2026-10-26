//go:build integration

package agentrun

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestBuildRetrieverWithKnowledge(t *testing.T) {
	if os.Getenv("BIFROST_BASE_URL") == "" {
		t.Setenv("BIFROST_BASE_URL", "http://localhost:8082")
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()
	db.Pool = pool
	queries := db.New(pool)

	agents, err := queries.ListAgents(context.Background(), db.ListAgentsParams{Limit: 50, Offset: 0})
	if err != nil {
		t.Fatalf("list agents: %v", err)
	}
	var withKnowledge db.GratiaAgent
	for _, a := range agents {
		if len(a.KnowledgeIds) > 0 && a.LLMID.Valid {
			withKnowledge = a
			break
		}
	}
	if withKnowledge.ID.String() == "00000000-0000-0000-0000-000000000000" {
		t.Skip("no agent with knowledge and llm in DB")
	}

	ret, err := BuildRetriever(context.Background(), queries, withKnowledge)
	if err != nil {
		t.Fatalf("build retriever: %v", err)
	}
	if ret == nil {
		t.Fatal("expected retriever for agent with knowledge_ids")
	}

	docs, err := ret.Retrieve(context.Background(), "file attachment upload")
	if err != nil {
		if os.Getenv("CI") == "" {
			t.Skipf("retrieve needs Bifrost on localhost:8082: %v", err)
		}
		t.Fatalf("retrieve: %v", err)
	}
	if len(docs) == 0 {
		t.Fatal("expected hybrid retrieval hits for agent-linked knowledge")
	}
	t.Logf("retrieved %d chunks, first: %.80q...", len(docs), docs[0].Content)
}
