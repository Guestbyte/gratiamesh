package dataagent

import (
	"os"
	"strings"

	"gratia/internal/db"
)

// backendFor returns the Backend instance to use for a given data agent
// row. The default (V1) backend is the in-memory table. The worker
// build, compiled with `-tags duckdb`, supports an additional
// "duckdb" backend selected by GRATIA_DATA_AGENT_BACKEND=duckdb or by
// source_type=parquet|csv.
//
// This file is the build-tag-free dispatcher; the actual DuckDB
// implementation lives in backend_duckdb.go (//go:build duckdb). On
// builds without that tag, the duckdb helpers are compiled to no-ops
// and any request for source_type=parquet falls back to the memory
// backend (which is the safe V1 behaviour).
func backendFor(row db.GratiaDataAgent) (Backend, error) {
	want := strings.ToLower(strings.TrimSpace(os.Getenv("GRATIA_DATA_AGENT_BACKEND")))
	if want == "" {
		want = pickBackendBySource(row.SourceType)
	}

	switch want {
	case "duckdb":
		return newDuckDBBackend(row)
	default:
		return NewMemoryBackend(), nil
	}
}

// pickBackendBySource suggests a backend from the source_type column.
// Used only when GRATIA_DATA_AGENT_BACKEND is unset.
func pickBackendBySource(sourceType string) string {
	switch strings.ToLower(strings.TrimSpace(sourceType)) {
	case "parquet", "csv", "knowledge":
		// The "real" backends. In a non-duckdb build, fallbackToMemory
		// below substitutes MemoryBackend so the system keeps working.
		return "duckdb"
	default:
		return "memory"
	}
}
