package vectorrepo

import (
	"strings"
	"testing"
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
