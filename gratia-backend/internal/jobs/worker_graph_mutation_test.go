package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/repository/graphrepo"
	"gratia/internal/slugutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGraphMutationWorker_success(t *testing.T) {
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

	name := "worker-graph-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name: name,
		Slug: slugutil.FromName(name, "knowledge"), GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()

	_, err = q.UpdateGraphKnowledgeSettings(ctx, db.UpdateGraphKnowledgeSettingsParams{
		ID: k.ID, Name: k.Name, Description: k.Description,
		GraphWriteEnabled: true, GraphConfig: k.GraphConfig,
	})
	if err != nil {
		t.Fatal(err)
	}

	ops, _ := graphsvc.OpsToJSON([]graphrepo.GraphOp{
		{Op: graphrepo.OpAddNode, Name: "WorkerNode", Label: "Test"},
	})
	m, err := q.InsertGraphMutation(ctx, db.InsertGraphMutationParams{
		KnowledgeID:    k.ID,
		IdempotencyKey: uuid.New().String(),
		Ops:            ops,
	})
	if err != nil {
		t.Fatal(err)
	}

	args, _ := json.Marshal(graphsvc.GraphMutationJobArgs{
		MutationID: m.ID, KnowledgeID: k.ID,
	})
	worker := &GraphMutationWorker{Queries: q}
	job := &Job{Args: args}
	if err := worker.Work(ctx, job); err != nil {
		t.Fatalf("work: %v", err)
	}

	updated, err := q.GetGraphMutationByID(ctx, db.GetGraphMutationByIDParams{ID: m.ID, KnowledgeID: k.ID})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != "applied" {
		t.Fatalf("status=%q", updated.Status)
	}
}

// Second extract batch often re-emits add_node for an entity already inserted by
// another chunk; UNIQUE must not abort the mutation (edges in the same batch).
func TestGraphMutationWorker_addNodeConflictIsIdempotent(t *testing.T) {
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

	name := "worker-node-idem-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name: name, Slug: slugutil.FromName(name, "knowledge"), GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()
	_, err = q.UpdateGraphKnowledgeSettings(ctx, db.UpdateGraphKnowledgeSettingsParams{
		ID: k.ID, Name: k.Name, Description: k.Description,
		GraphWriteEnabled: true, GraphConfig: k.GraphConfig,
	})
	if err != nil {
		t.Fatal(err)
	}

	worker := &GraphMutationWorker{Queries: q}
	run := func(ops []graphrepo.GraphOp) {
		t.Helper()
		raw, err := graphsvc.OpsToJSON(ops)
		if err != nil {
			t.Fatal(err)
		}
		m, err := q.InsertGraphMutation(ctx, db.InsertGraphMutationParams{
			KnowledgeID: k.ID, IdempotencyKey: uuid.New().String(), Ops: raw,
		})
		if err != nil {
			t.Fatal(err)
		}
		args, _ := json.Marshal(graphsvc.GraphMutationJobArgs{MutationID: m.ID, KnowledgeID: k.ID})
		if err := worker.Work(ctx, &Job{Args: args}); err != nil {
			t.Fatalf("work: %v", err)
		}
		updated, err := q.GetGraphMutationByID(ctx, db.GetGraphMutationByIDParams{ID: m.ID, KnowledgeID: k.ID})
		if err != nil {
			t.Fatal(err)
		}
		if updated.Status != "applied" {
			t.Fatalf("status=%q want applied (error=%v)", updated.Status, updated.Error)
		}
	}

	run([]graphrepo.GraphOp{
		{Op: graphrepo.OpAddNode, Name: "Rioja", Label: "Denomination"},
	})
	run([]graphrepo.GraphOp{
		{Op: graphrepo.OpAddNode, Name: "Rioja", Label: "Denomination"},
		{Op: graphrepo.OpAddNode, Name: "Tempranillo", Label: "Variety"},
		{Op: graphrepo.OpAddEdge, RelType: "ALLOWS", SourceName: "Rioja", TargetName: "Tempranillo"},
	})

	nodes, err := q.ListGraphNodes(ctx, db.ListGraphNodesParams{KnowledgeID: k.ID, Limit: 10, Offset: 0})
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 {
		t.Fatalf("want 2 nodes after idempotent adds, got %d", len(nodes))
	}
}

func TestGraphMutationWorker_idempotentReplay(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("postgres: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("ping: %v", err)
	}
	defer pool.Close()
	db.Pool = pool
	q := db.New(pool)
	ctx := context.Background()

	name := "worker-idem-" + uuid.New().String()[:8]
	k, _ := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name: name,
		Slug: slugutil.FromName(name, "knowledge"), GraphConfig: []byte("{}"),
	})
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()

	ops, _ := graphsvc.OpsToJSON([]graphrepo.GraphOp{{Op: graphrepo.OpAddNode, Name: "Once", Label: "T"}})
	m, err := q.InsertGraphMutation(ctx, db.InsertGraphMutationParams{
		KnowledgeID: k.ID, IdempotencyKey: "idem-key-" + uuid.New().String()[:8], Ops: ops,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = q.UpdateGraphMutationStatus(ctx, db.UpdateGraphMutationStatusParams{
		ID: m.ID, Status: "applied", Error: pgtype.Text{Valid: false},
	})

	args, _ := json.Marshal(graphsvc.GraphMutationJobArgs{MutationID: m.ID, KnowledgeID: k.ID})
	worker := &GraphMutationWorker{Queries: q}
	if err := worker.Work(ctx, &Job{Args: args}); err != nil {
		t.Fatalf("replay applied: %v", err)
	}
}

func TestGraphMutationWorker_permanentInvalidRelType(t *testing.T) {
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

	name := "worker-reldeny-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name:        name,
		Slug:        slugutil.FromName(name, "knowledge"),
		GraphConfig: []byte(`{"allowed_rel_types":["knows"]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()

	_, err = q.UpdateGraphKnowledgeSettings(ctx, db.UpdateGraphKnowledgeSettingsParams{
		ID: k.ID, Name: k.Name, Description: k.Description,
		GraphWriteEnabled: true, GraphConfig: k.GraphConfig,
	})
	if err != nil {
		t.Fatal(err)
	}

	_, err = q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: k.ID, Label: "Person", Name: "Alice", Properties: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = q.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: k.ID, Label: "Org", Name: "Acme", Properties: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}

	ops, err := graphsvc.OpsToJSON([]graphrepo.GraphOp{{
		Op:         graphrepo.OpAddEdge,
		RelType:    "works_at",
		SourceName: "Alice",
		TargetName: "Acme",
	}})
	if err != nil {
		t.Fatal(err)
	}
	m, err := q.InsertGraphMutation(ctx, db.InsertGraphMutationParams{
		KnowledgeID:    k.ID,
		IdempotencyKey: uuid.New().String(),
		Ops:            ops,
	})
	if err != nil {
		t.Fatal(err)
	}

	args, _ := json.Marshal(graphsvc.GraphMutationJobArgs{
		MutationID: m.ID, KnowledgeID: k.ID,
	})
	worker := &GraphMutationWorker{Queries: q}
	err = worker.Work(ctx, &Job{Args: args})
	if err == nil {
		t.Fatal("expected permanent error")
	}
	if !errors.Is(err, ErrPermanent) {
		t.Fatalf("want ErrPermanent, got %v", err)
	}

	updated, err := q.GetGraphMutationByID(ctx, db.GetGraphMutationByIDParams{ID: m.ID, KnowledgeID: k.ID})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Status != "failed" {
		t.Fatalf("status=%q want failed", updated.Status)
	}
}
