package graphrepo

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/slugutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("postgres ping failed: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}

func setupGraphKnowledge(t *testing.T, q *db.Queries) uuid.UUID {
	t.Helper()
	name := "graph-test-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(context.Background(), db.CreateGraphKnowledgeCollectionParams{
		Name:        name,
		Slug:        slugutil.FromName(name, "knowledge"),
		Description: pgtype.Text{Valid: false},
		GraphConfig: []byte(`{"max_traversal_depth":3}`),
	})
	if err != nil {
		t.Fatalf("create graph knowledge: %v", err)
	}
	t.Cleanup(func() {
		_, _ = q.DeleteKnowledge(context.Background(), k.ID)
	})
	return k.ID
}

func TestGraphRepo_createNodeAndEdge(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	repo := New(pool)
	kid := setupGraphKnowledge(t, q)
	ctx := context.Background()

	n, err := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: kid,
		Label:       "Person",
		Name:        "Alice",
		Properties:  []byte("{}"),
	})
	if err != nil {
		t.Fatalf("insert node: %v", err)
	}
	n2, err := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: kid,
		Label:       "Team",
		Name:        "Engineering",
		Properties:  []byte("{}"),
	})
	if err != nil {
		t.Fatalf("insert node2: %v", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.UpsertEdge(ctx, tx, kid, n.ID, n2.ID, "member_of", []byte("{}"), 1, nil, nil); err != nil {
		t.Fatalf("upsert edge: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	found, err := repo.SearchNodes(ctx, []uuid.UUID{kid}, "Alice", 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(found) != 1 || found[0].Name != "Alice" {
		t.Fatalf("search nodes: %+v", found)
	}
}

func TestGraphRepo_uniqueNamePerKnowledge(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	kid := setupGraphKnowledge(t, q)
	ctx := context.Background()

	_, err := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: kid, Label: "Entity", Name: "dup", Properties: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: kid, Label: "Entity", Name: "dup", Properties: []byte("{}"),
	})
	if err == nil {
		t.Fatal("expected unique violation on duplicate name")
	}
}

func TestGraphRepo_traverseBFS_depth2(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	repo := New(pool)
	kid := setupGraphKnowledge(t, q)
	ctx := context.Background()

	a, _ := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{KnowledgeID: kid, Label: "A", Name: "root", Properties: []byte("{}")})
	b, _ := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{KnowledgeID: kid, Label: "B", Name: "child", Properties: []byte("{}")})
	c, _ := q.InsertGraphNode(ctx, db.InsertGraphNodeParams{KnowledgeID: kid, Label: "C", Name: "grand", Properties: []byte("{}")})

	tx, _ := pool.Begin(ctx)
	_ = repo.UpsertEdge(ctx, tx, kid, a.ID, b.ID, "link", []byte("{}"), 1, nil, nil)
	_ = repo.UpsertEdge(ctx, tx, kid, b.ID, c.ID, "link", []byte("{}"), 1, nil, nil)
	_ = tx.Commit(ctx)

	walk, err := repo.TraverseBFS(ctx, kid, a.ID, 2, nil)
	if err != nil {
		t.Fatalf("traverse: %v", err)
	}
	if len(walk) < 3 {
		t.Fatalf("expected at least 3 nodes in BFS, got %d: %+v", len(walk), walk)
	}
}
