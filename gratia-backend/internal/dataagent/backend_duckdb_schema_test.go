//go:build duckdb

package dataagent

import (
	"context"
	"strings"
	"testing"

	"gratia/internal/db"
)

func TestDuckDBBackend_UnknownColumnListsColumns(t *testing.T) {
	t.Setenv("DUCKDB_DATA_PATH", "")
	t.Setenv("GRATIA_DUCKDB_PATH", "")
	b, err := newDuckDBBackend(db.GratiaDataAgent{SourceType: "knowledge"})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	_, err = b.Query(context.Background(), "SELECT missing_column FROM data")
	if err == nil || !strings.Contains(err.Error(), "available columns in data: id, name, amount") {
		t.Fatalf("unexpected error: %v", err)
	}
	rows, err := b.Query(context.Background(), "SELECT id FROM data")
	if err != nil {
		t.Fatalf("connection not released or valid query failed: %v", err)
	}
	rows.Close()
}
