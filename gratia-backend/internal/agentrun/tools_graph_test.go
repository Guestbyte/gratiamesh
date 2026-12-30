package agentrun

import (
	"context"
	"os"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/rbac"
	"gratia/internal/slugutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestBuildToolset_includesGraphTools(t *testing.T) {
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
	defer pool.Close()
	db.Pool = pool
	rbac.ResetShared()
	q := db.New(pool)
	ctx := context.Background()

	name := "toolset-graph-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name: name,
		Slug: slugutil.FromName(name, "knowledge"), GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()

	agent := db.GratiaAgent{
		ID:           uuid.New(),
		AgentType:    agents.TypeLeaf,
		KnowledgeIds: []uuid.UUID{k.ID},
	}
	var ownerID uuid.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO gratia.users (email, name, password_hash, enabled) VALUES ($1, 'GraphTest', 'x', true) RETURNING id", "graphtest-"+uuid.NewString()[:8]+"@test.local").Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id = $1", ownerID) }()
	_, _ = pool.Exec(ctx, "UPDATE gratia.knowledge SET owner_user_id = $1 WHERE id = $2", ownerID, k.ID)
	ctx = auth.ContextWithUserID(ctx, ownerID)
	tools, _, _ := BuildToolset(ctx, q, agent, nil, nil, uuid.Nil, "")
	names := map[string]bool{}
	for _, tool := range tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"search_graph_nodes", "get_graph_node", "traverse_graph", "describe_graph_edges"} {
		if !names[want] {
			t.Fatalf("missing tool %q in %v", want, names)
		}
	}
}

func TestBuildRetriever_graphOnly_returnsNil(t *testing.T) {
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
	defer pool.Close()
	db.Pool = pool
	q := db.New(pool)
	ctx := context.Background()

	name := "ret-graph-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name:        name,
		Slug:        slugutil.FromName(name, "knowledge"),
		Description: pgtype.Text{Valid: false},
		GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()

	agent := db.GratiaAgent{KnowledgeIds: []uuid.UUID{k.ID}}
	ret, err := BuildRetriever(ctx, q, agent)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ret != nil {
		t.Fatal("expected nil retriever for graph-only agent")
	}
}
