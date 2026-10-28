package vectorrepo

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
	pgxvector "github.com/pgvector/pgvector-go/pgx"
)

const testEmbeddingModel = "test/hybrid/3"

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia"
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		var oid uint32
		if err := conn.QueryRow(ctx, "SELECT oid FROM pg_type WHERE typname = 'vector'").Scan(&oid); err != nil {
			return err
		}
		conn.TypeMap().RegisterType(&pgtype.Type{
			Name:  "vector",
			OID:   oid,
			Codec: pgxvector.VectorCodec{},
		})
		return nil
	}
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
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

func setupVectorKnowledge(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	var kid uuid.UUID
	name := "vector-test-" + uuid.New().String()[:8]
	err := pool.QueryRow(ctx, `
INSERT INTO gratia.knowledge (name, slug, source_type, status)
VALUES ($1, $1, 'files', 'ready')
RETURNING id`, name).Scan(&kid)
	if err != nil {
		t.Fatalf("create knowledge: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.knowledge WHERE id = $1`, kid)
	})
	return kid
}

func TestBulkUpsertEmbeddings_andSearchHybrid(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	repo := NewVectorRepo(pool)
	ctx := context.Background()
	kid := setupVectorKnowledge(t, pool)

	hit, err := q.CreateChunk(ctx, db.CreateChunkParams{
		KnowledgeID: kid,
		Ord:         0,
		Content:     "GratiaMesh hybrid retrieval demo for knowledge search",
		CharCount:   52,
	})
	if err != nil {
		t.Fatalf("create hit chunk: %v", err)
	}
	miss, err := q.CreateChunk(ctx, db.CreateChunkParams{
		KnowledgeID: kid,
		Ord:         1,
		Content:     "unrelated cooking recipe with flour and eggs",
		CharCount:   44,
	})
	if err != nil {
		t.Fatalf("create miss chunk: %v", err)
	}

	hitVec := pgvector.NewVector([]float32{1, 0, 0})
	missVec := pgvector.NewVector([]float32{0, 1, 0})
	if err := repo.BulkUpsertEmbeddings(ctx, kid,
		[]uuid.UUID{hit.ID, miss.ID},
		testEmbeddingModel,
		[]pgvector.Vector{hitVec, missVec},
	); err != nil {
		t.Fatalf("bulk upsert: %v", err)
	}

	// Upsert again to exercise ON CONFLICT path.
	if err := repo.BulkUpsertEmbeddings(ctx, kid,
		[]uuid.UUID{hit.ID},
		testEmbeddingModel,
		[]pgvector.Vector{hitVec},
	); err != nil {
		t.Fatalf("bulk upsert conflict: %v", err)
	}

	query := "hybrid retrieval"
	chunks, err := repo.SearchHybridChunks(ctx, hitVec, testEmbeddingModel, []uuid.UUID{kid}, query, 5)
	if err != nil {
		t.Fatalf("search hybrid: %v", err)
	}
	if len(chunks) == 0 {
		t.Fatal("expected at least one hybrid hit")
	}
	if chunks[0].ID != hit.ID {
		t.Fatalf("expected hit chunk first, got %s content=%q", chunks[0].ID, chunks[0].Content)
	}
	if chunks[0].Score <= 0 {
		t.Fatalf("expected positive RRF score, got %v", chunks[0].Score)
	}
	if chunks[0].VectorScore <= 0 {
		t.Fatalf("expected positive vector score, got %v", chunks[0].VectorScore)
	}
}

func TestBulkUpsertEmbeddings_lengthMismatch(t *testing.T) {
	repo := NewVectorRepo(nil)
	err := repo.BulkUpsertEmbeddings(context.Background(), uuid.New(),
		[]uuid.UUID{uuid.New()},
		testEmbeddingModel,
		nil,
	)
	if err == nil {
		t.Fatal("expected length mismatch error")
	}
}

func TestSearchHybridChunks_filtersByKnowledge(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	repo := NewVectorRepo(pool)
	ctx := context.Background()
	kidA := setupVectorKnowledge(t, pool)
	kidB := setupVectorKnowledge(t, pool)

	chunkA, err := q.CreateChunk(ctx, db.CreateChunkParams{
		KnowledgeID: kidA, Ord: 0, Content: "alpha hybrid retrieval marker", CharCount: 29,
	})
	if err != nil {
		t.Fatal(err)
	}
	chunkB, err := q.CreateChunk(ctx, db.CreateChunkParams{
		KnowledgeID: kidB, Ord: 0, Content: "beta hybrid retrieval marker", CharCount: 28,
	})
	if err != nil {
		t.Fatal(err)
	}
	vec := pgvector.NewVector([]float32{0.2, 0.3, 0.4})
	if err := repo.BulkUpsertEmbeddings(ctx, kidA, []uuid.UUID{chunkA.ID}, testEmbeddingModel, []pgvector.Vector{vec}); err != nil {
		t.Fatal(err)
	}
	if err := repo.BulkUpsertEmbeddings(ctx, kidB, []uuid.UUID{chunkB.ID}, testEmbeddingModel, []pgvector.Vector{vec}); err != nil {
		t.Fatal(err)
	}

	chunks, err := repo.SearchHybridChunks(ctx, vec, testEmbeddingModel, []uuid.UUID{kidA}, "hybrid retrieval", 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range chunks {
		if c.KnowledgeID != kidA {
			t.Fatalf("leaked knowledge %s into filter for %s", c.KnowledgeID, kidA)
		}
	}
	if len(chunks) == 0 {
		t.Fatal("expected results for knowledge A")
	}
}

func TestPartialHNSWUsedForSingleKnowledge(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	repo := NewVectorRepo(pool)
	ctx := context.Background()
	kid := setupVectorKnowledge(t, pool)
	prev := PartialMinChunks
	PartialMinChunks = 1
	t.Cleanup(func() { PartialMinChunks = prev })

	chunk, err := q.CreateChunk(ctx, db.CreateChunkParams{
		KnowledgeID: kid, Ord: 0, Content: "partial hnsw isolation marker", CharCount: 28,
	})
	if err != nil {
		t.Fatal(err)
	}
	vec := pgvector.NewVector([]float32{1, 0, 0})
	if err := repo.BulkUpsertEmbeddings(ctx, kid, []uuid.UUID{chunk.ID}, testEmbeddingModel, []pgvector.Vector{vec}); err != nil {
		t.Fatal(err)
	}
	if err := EnsureForKnowledge(ctx, pool, kid, 16, 64); err != nil {
		t.Fatal(err)
	}
	name, err := KnowledgeIndexName(kid, testEmbeddingModel, 3)
	if err != nil {
		t.Fatal(err)
	}
	var exists bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM pg_indexes
			WHERE schemaname = 'gratia' AND indexname = $1
		)`, name).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatalf("missing partial index %s", name)
	}
	chunks, err := repo.SearchHybridChunks(ctx, vec, testEmbeddingModel, []uuid.UUID{kid}, "partial hnsw", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) == 0 || chunks[0].ID != chunk.ID {
		t.Fatalf("search after partial index: %+v", chunks)
	}
}
