package knowledgesnap

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
	pgxvector "github.com/pgvector/pgvector-go/pgx"
)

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
		conn.TypeMap().RegisterType(&pgtype.Type{Name: "vector", OID: oid, Codec: pgxvector.VectorCodec{}})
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
	t.Cleanup(pool.Close)
	return pool
}

func TestExportRestoreImportRoundTrip(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	q := db.New(pool)
	name := "snap-" + uuid.New().String()[:8]
	var kid uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO gratia.knowledge (name, slug, source_type, status)
		VALUES ($1, $1, 'files', 'ready') RETURNING id`, name).Scan(&kid); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM gratia.knowledge WHERE id = $1`, kid) })

	k, err := q.GetKnowledgeByID(ctx, kid)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := embedding.ResolveForKnowledge(ctx, q, k)
	if err != nil {
		t.Fatal(err)
	}
	chunk, err := q.CreateChunk(ctx, db.CreateChunkParams{
		KnowledgeID: kid, Ord: 0, Content: "snapshot marker alpha", CharCount: 21,
	})
	if err != nil {
		t.Fatal(err)
	}
	vec := pgvector.NewVector([]float32{0.25, -0.5, 0.75})
	if err := vectorrepo.NewVectorRepo(pool).BulkUpsertEmbeddings(ctx, kid, []uuid.UUID{chunk.ID}, spec.StorageKey, []pgvector.Vector{vec}); err != nil {
		t.Fatal(err)
	}

	store := storage.NewMapStore()
	snap, err := Export(ctx, pool, q, store, kid)
	if err != nil {
		t.Fatal(err)
	}
	if snap.RowCount != 1 || snap.EmbeddingModel != spec.StorageKey {
		t.Fatalf("snap %#v", snap)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM gratia.chunk_embeddings WHERE knowledge_id = $1`, kid); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, pool, q, store, kid, snap.Version); err != nil {
		t.Fatal(err)
	}
	var got pgvector.Vector
	if err := pool.QueryRow(ctx, `SELECT embedding FROM gratia.chunk_embeddings WHERE chunk_id = $1 AND embedding_model = $2`, chunk.ID, spec.StorageKey).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Slice()) != 3 || got.Slice()[0] != 0.25 || got.Slice()[2] != 0.75 {
		t.Fatalf("restored %#v", got.Slice())
	}

	bundle, err := Zip(ctx, store, kid, snap.Version)
	if err != nil {
		t.Fatal(err)
	}
	man, rows, err := OpenZip(bundle)
	if err != nil {
		t.Fatal(err)
	}
	// Import copies the parquet floats. There is no embedder argument.
	imported, err := Import(ctx, pool, q, "imported "+name, man, rows)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM gratia.knowledge WHERE id = $1`, imported.KnowledgeID) })
	if imported.RowCount != 1 || imported.KnowledgeID == kid {
		t.Fatalf("import %#v", imported)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM gratia.chunk_embeddings WHERE knowledge_id = $1`, imported.KnowledgeID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	var copied pgvector.Vector
	if err := pool.QueryRow(ctx, `SELECT embedding FROM gratia.chunk_embeddings WHERE knowledge_id = $1`, imported.KnowledgeID).Scan(&copied); err != nil {
		t.Fatal(err)
	}
	if n != 1 || copied.Slice()[1] != -0.5 {
		t.Fatalf("copied n=%d vec=%v status=%s", n, copied.Slice(), imported.Status)
	}
	if err := CheckRestore(ctx, pool, q, store, kid, snap.Version); err != nil {
		t.Fatal(err)
	}
	bad := man
	bad.EmbeddingModel = "definitely-not-the-destination-model"
	if err := Gate(bad, spec.StorageKey, snap.EmbeddingDim); err == nil {
		t.Fatal("expected mismatch")
	}
}
