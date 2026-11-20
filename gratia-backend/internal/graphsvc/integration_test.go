package graphsvc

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

func testGraphPool(t *testing.T) (*pgxpool.Pool, *db.Queries) {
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
		t.Skipf("postgres ping: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool, db.New(pool)
}

func TestApplyMutationBatch_addNodeEdge(t *testing.T) {
	pool, q := testGraphPool(t)
	repo := graphrepo.New(pool)
	ctx := context.Background()

	name := "batch-graph-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name: name,
		Slug: slugutil.FromName(name, "knowledge"), GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = q.DeleteKnowledge(ctx, k.ID) })

	ops := []graphrepo.GraphOp{
		{Op: graphrepo.OpAddNode, Name: "Bob", Label: "Person"},
		{Op: graphrepo.OpAddNode, Name: "Acme", Label: "Org"},
		{Op: graphrepo.OpAddEdge, RelType: "works_at", SourceName: "Bob", TargetName: "Acme"},
	}
	if err := ApplyMutationBatch(ctx, pool, q, repo, k.ID, k, ops, nil, nil); err != nil {
		t.Fatalf("apply batch: %v", err)
	}

	nodes, err := repo.SearchNodes(ctx, []uuid.UUID{k.ID}, "Bob", 5)
	if err != nil || len(nodes) != 1 {
		t.Fatalf("bob node: err=%v nodes=%+v", err, nodes)
	}
}

func TestPartitionKnowledgeIDs_graphOnly(t *testing.T) {
	_, q := testGraphPool(t)
	ctx := context.Background()
	name := "part-only-" + uuid.New().String()[:8]
	g, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name:        name,
		Slug:        slugutil.FromName(name, "knowledge"),
		Description: pgtype.Text{Valid: false},
		GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = q.DeleteKnowledge(ctx, g.ID) })

	v, graphIDs, remote, err := PartitionKnowledgeIDs(ctx, q, []uuid.UUID{g.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(v) != 0 || len(graphIDs) != 1 || len(remote) != 0 {
		t.Fatalf("v=%v graph=%v remote=%v", v, graphIDs, remote)
	}
}

func TestPartitionKnowledgeIDs_mixed(t *testing.T) {
	_, q := testGraphPool(t)
	ctx := context.Background()

	name := "part-graph-" + uuid.New().String()[:8]
	g, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name: name,
		Slug: slugutil.FromName(name, "knowledge"), GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = q.DeleteKnowledge(ctx, g.ID) })

	files, err := q.ListKnowledge(ctx, db.ListKnowledgeParams{Limit: 20, Offset: 0})
	if err != nil {
		t.Fatal(err)
	}
	var vectorID uuid.UUID
	for _, k := range files {
		if k.SourceType == "files" || k.SourceType == "s3" {
			vectorID = k.ID
			break
		}
	}
	if vectorID == uuid.Nil {
		t.Skip("no vector knowledge in DB for mixed partition test")
	}

	vectorIDs, graphIDs, remoteIDs, err := PartitionKnowledgeIDs(ctx, q, []uuid.UUID{vectorID, g.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(graphIDs) != 1 || graphIDs[0] != g.ID {
		t.Fatalf("graphIDs=%v", graphIDs)
	}
	if len(vectorIDs) != 1 || vectorIDs[0] != vectorID {
		t.Fatalf("vectorIDs=%v", vectorIDs)
	}
	if len(remoteIDs) != 0 {
		t.Fatalf("remoteIDs=%v", remoteIDs)
	}
}
