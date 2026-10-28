package vectorrepo

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestCreateIndexSQLSanitizesModel(t *testing.T) {
	sql, err := CreateIndexSQL("text-embedding-3-small", 1536, 16, 64)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, "CREATE INDEX CONCURRENTLY IF NOT EXISTS chunk_emb_hnsw_") {
		t.Fatalf("sql = %s", sql)
	}
	if !strings.Contains(sql, "vector(1536)") || !strings.Contains(sql, "embedding_dim = 1536") {
		t.Fatalf("sql = %s", sql)
	}
	if !strings.Contains(sql, "m = 16") || !strings.Contains(sql, "ef_construction = 64") {
		t.Fatalf("sql = %s", sql)
	}
	if _, err := CreateIndexSQL("model'; DROP INDEX", 1536, 16, 64); err == nil {
		t.Fatal("expected reject")
	}
	if _, err := CreateIndexSQL("has space", 8, 16, 64); err == nil {
		t.Fatal("expected reject")
	}
}

func TestIndexNameStable(t *testing.T) {
	a, err := IndexName("m", 3)
	if err != nil {
		t.Fatal(err)
	}
	b, err := IndexName("m", 3)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("%s vs %s", a, b)
	}
	c, err := IndexName("m", 4)
	if err != nil {
		t.Fatal(err)
	}
	if a == c {
		t.Fatal("dim must change the name")
	}
}

func TestCreateKnowledgeIndexSQL(t *testing.T) {
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	sql, err := CreateKnowledgeIndexSQL(id, "text-embedding-3-small", 1536, 16, 64)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, "chunk_emb_hnsw_k_") || !strings.Contains(sql, id.String()) {
		t.Fatalf("sql = %s", sql)
	}
	if _, err := CreateKnowledgeIndexSQL(uuid.Nil, "m", 3, 16, 64); err == nil {
		t.Fatal("expected reject nil knowledge")
	}
	a, _ := KnowledgeIndexName(id, "m", 3)
	b, _ := IndexName("m", 3)
	if a == b {
		t.Fatal("per-knowledge name must differ from the shared index")
	}
}

func TestEfSearchFloor(t *testing.T) {
	if got := EfSearch(40, 30); got != 60 {
		t.Fatalf("ef = %d", got)
	}
	if got := EfSearch(80, 5); got != 80 {
		t.Fatalf("ef = %d", got)
	}
	if got := EfSearch(0, 1); got != 40 {
		t.Fatalf("default ef = %d", got)
	}
}
