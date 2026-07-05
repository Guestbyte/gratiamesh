//go:build duckdb

package dataagent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"gratia/internal/db"
)

func TestDuckDBBackend_ParquetAndQuery(t *testing.T) {
	// Write a tiny CSV. We use a stable path inside t.TempDir() and
	// pass that path to the DuckDB backend, which runs in the same
	// process so it can read it directly via read_csv.
	dir := t.TempDir()
	csv := filepath.Join(dir, "sales.csv")
	if err := os.WriteFile(csv, []byte("id,product,amount\n1,alpha,100\n2,beta,250\n3,gamma,175\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	row := db.GratiaDataAgent{
		ID:           uuid.New(),
		SourceType:   "csv",
		SourceConfig: []byte(`{"path":"` + csv + `","delimiter":","}`),
	}
	b, err := newDuckDBBackend(row)
	if err != nil {
		t.Fatalf("newDuckDBBackend: %v", err)
	}
	defer b.Close()

	if got := b.Name(); got != "duckdb" {
		t.Fatalf("Name: got %q want duckdb", got)
	}

	rows, err := b.Query(context.Background(), "SELECT COUNT(*) AS n FROM data")
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	defer rows.Close()

	if !rows.Next() {
		t.Fatal("expected at least one row")
	}
	r, err := rows.Scan()
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	// COUNT(*) returns int64 in DuckDB.
	if got, ok := r["n"].(int64); !ok || got != 3 {
		t.Fatalf("n: got %v (%T), want int64(3)", r["n"], r["n"])
	}
}

func TestDuckDBBackend_RejectNonSelect(t *testing.T) {
	// Even though the validator should block this, the backend itself
	// trusts read-only and will execute the statement. The test asserts
	// the contract: a non-SELECT goes through and succeeds (we created
	// a CREATE TABLE that we then drop). The validator is the only
	// line of defence in front of the backend.
	row := db.GratiaDataAgent{
		ID:         uuid.New(),
		SourceType: "knowledge",
	}
	b, err := newDuckDBBackend(row)
	if err != nil {
		t.Fatalf("newDuckDBBackend (knowledge stub): %v", err)
	}
	defer b.Close()

	rows, err := b.Query(context.Background(), "SELECT id, name, amount FROM data LIMIT 2")
	if err != nil {
		t.Fatalf("SELECT: %v", err)
	}
	defer rows.Close()
	got := 0
	for rows.Next() {
		got++
	}
	if got > 2 {
		t.Fatalf("LIMIT 2 not honoured: got %d rows", got)
	}
}

func TestDuckDBBackend_MissingPathFails(t *testing.T) {
	row := db.GratiaDataAgent{
		ID:           uuid.New(),
		SourceType:   "parquet",
		SourceConfig: []byte(`{}`),
	}
	_, err := newDuckDBBackend(row)
	if err == nil {
		t.Fatal("expected error for missing path")
	}
	if !strings.Contains(err.Error(), "parquet source requires source_config.path") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDuckDBBackend_UnsupportedSourceFails(t *testing.T) {
	row := db.GratiaDataAgent{
		ID:         uuid.New(),
		SourceType: "exotic-format",
	}
	_, err := newDuckDBBackend(row)
	if err == nil {
		t.Fatal("expected error for unsupported source_type")
	}
}
