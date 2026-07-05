//go:build !duckdb

package dataagent

import (
	"gratia/internal/db"
)

// newDuckDBBackend is a no-op stub for builds compiled without the
// `duckdb` build tag (the default API image). The real implementation
// lives in backend_duckdb.go. When the agent asks for the duckdb
// backend in a non-duckdb build, we fall back to the in-memory
// backend so the rest of the system keeps working in V1.
func newDuckDBBackend(_ db.GratiaDataAgent) (Backend, error) {
	return NewMemoryBackend(), nil
}
