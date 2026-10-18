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

	t.Setenv(duckDBExternalAccessEnv, "true")
	t.Setenv(duckDBSourcePathEnv, dir)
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

func TestDuckDBBackendDisablesExternalAccessAfterSourceBootstrap(t *testing.T) {
	root := t.TempDir()
	csv := filepath.Join(root, "source.csv")
	if err := os.WriteFile(csv, []byte("id,value\n1,loaded\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(duckDBExternalAccessEnv, "true")
	t.Setenv(duckDBSourcePathEnv, root)
	t.Setenv("DUCKDB_DATA_PATH", t.TempDir())
	t.Setenv("GRATIA_DUCKDB_PATH", "")
	row := db.GratiaDataAgent{ID: uuid.New(), SourceType: "csv", SourceConfig: []byte(`{"path":"` + csv + `"}`)}
	backend, err := newDuckDBBackend(row)
	if err != nil {
		t.Fatalf("newDuckDBBackend: %v", err)
	}
	defer backend.Close()
	b := backend.(*DuckDBBackend)

	var enabled string
	if err := b.conn.QueryRow("SELECT current_setting('enable_external_access')").Scan(&enabled); err != nil {
		t.Fatal(err)
	}
	if strings.EqualFold(enabled, "true") {
		t.Fatalf("external access remains enabled after source materialisation: %q", enabled)
	}
	rows, err := b.Query(context.Background(), "SELECT COUNT(*) AS n FROM data")
	if err != nil {
		t.Fatalf("query materialised table: %v", err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatalf("materialised source is unavailable after reopen: %v", rows.Err())
	}
}

func TestDuckDBBackendTemporaryBootstrapFileRemovedOnClose(t *testing.T) {
	root := t.TempDir()
	csv := filepath.Join(root, "source.csv")
	if err := os.WriteFile(csv, []byte("id,value\n1,loaded\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(duckDBExternalAccessEnv, "true")
	t.Setenv(duckDBSourcePathEnv, root)
	t.Setenv("DUCKDB_DATA_PATH", "")
	t.Setenv("GRATIA_DUCKDB_PATH", "")
	row := db.GratiaDataAgent{ID: uuid.New(), SourceType: "csv", SourceConfig: []byte(`{"path":"` + csv + `"}`)}
	backend, err := newDuckDBBackend(row)
	if err != nil {
		t.Fatalf("newDuckDBBackend: %v", err)
	}
	b := backend.(*DuckDBBackend)
	tempDir := b.tempDir
	if tempDir == "" {
		t.Fatal("expected temporary persistent path for bootstrap")
	}
	if err := backend.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tempDir); !os.IsNotExist(err) {
		t.Fatalf("temporary DuckDB path remains after Close: %v", err)
	}
}

func TestDuckDBBackend_RejectNonSelectDirectly(t *testing.T) {
	row := db.GratiaDataAgent{
		ID:         uuid.New(),
		SourceType: "knowledge",
	}
	b, err := newDuckDBBackend(row)
	if err != nil {
		t.Fatalf("newDuckDBBackend (knowledge stub): %v", err)
	}
	defer b.Close()
	duckDB := b.(*DuckDBBackend)

	if _, err := b.Query(context.Background(), "CREATE TABLE pwned (x INTEGER)"); err == nil {
		t.Fatal("backend must reject writes even when called without Agent.Answer")
	}
	var count int
	if err := duckDB.conn.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_name = 'pwned'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("blocked write created a table")
	}
}

func TestDuckDBBackend_RejectsExternalTableSourceDirectly(t *testing.T) {
	row := db.GratiaDataAgent{ID: uuid.New(), SourceType: "knowledge"}
	b, err := newDuckDBBackend(row)
	if err != nil {
		t.Fatalf("newDuckDBBackend (knowledge stub): %v", err)
	}
	defer b.Close()
	if _, err := b.Query(context.Background(), "SELECT * FROM read_csv('/etc/passwd')"); err == nil {
		t.Fatal("backend must reject external table functions")
	}
}

func TestDuckDBBackend_FileSourceRequiresExplicitExternalAccess(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "source.csv")
	if err := os.WriteFile(path, []byte("id\n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(duckDBExternalAccessEnv, "")
	t.Setenv(duckDBSourcePathEnv, root)
	row := db.GratiaDataAgent{ID: uuid.New(), SourceType: "csv", SourceConfig: []byte(`{"path":"` + path + `"}`)}
	_, err := newDuckDBBackend(row)
	if err == nil || !strings.Contains(err.Error(), "external file access is disabled") {
		t.Fatalf("expected explicit external-access opt-in error, got %v", err)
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
