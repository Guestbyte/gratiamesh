//go:build duckdb

package dataagent

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/marcboeker/go-duckdb/v2"

	"gratia/internal/db"
)

// DuckDBBackend runs the agent's SQL against a per-agent in-process
// DuckDB instance. The V1 contract is "one agent, one DuckDB,
// one logical table named 'data'". The source is materialised at boot
// (Parquet / CSV file path or a knowledge_id pulled from the DB).
//
// DuckDB is embedded in the same process as the worker. The instance
// is created on NewDuckDBBackend and closed on Close; queries are
// read-only thanks to the validator in agent.go.
type DuckDBBackend struct {
	conn *sql.DB
	path string // empty for :memory:
}

// newDuckDBBackend opens a DuckDB instance and loads the source. The
// returned error is the same one Boot() will surface, so a misconfigured
// source fails the data agent boot and the loader marks it failed.
func newDuckDBBackend(row db.GratiaDataAgent) (Backend, error) {
	// Resolve the DuckDB file path. The DUCKDB_DATA_PATH env var is
	// the one the Helm chart exports (it points at an emptyDir mount
	// shared with the pod). GRATIA_DUCKDB_PATH is the developer
	// override for the exact file path; if both are empty, fall back
	// to ":memory:".
	dataRoot := os.Getenv("DUCKDB_DATA_PATH")
	dbPath := os.Getenv("GRATIA_DUCKDB_PATH")
	if dbPath == "" {
		if dataRoot == "" {
			dbPath = ":memory:"
		} else {
			if err := os.MkdirAll(dataRoot, 0o755); err != nil {
				return nil, fmt.Errorf("duckdb: ensure data path %s: %w", dataRoot, err)
			}
			dbPath = filepath.Join(dataRoot, "agent-"+row.ID.String()+".duckdb")
		}
	}
	dsn := dbPath
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("duckdb: mkdir: %w", err)
		}
		dsn = dbPath
	}

	// enable_external_access is immutable after open. It is disabled unless
	// an operator explicitly enables file-backed sources; those paths are
	// separately confined to DUCKDB_SOURCE_PATH before reading.
	allowExternal := duckDBExternalAccessEnabled()
	dsn = buildDuckDBDSN(dbPath, allowExternal)

	conn, err := sql.Open("duckdb", dsn)
	if err != nil {
		return nil, fmt.Errorf("duckdb: open: %w", err)
	}
	// DuckDB is single-writer; serialise queries to keep the
	// connection pool simple. With MaxOpenConns=1 we trade a little
	// concurrency for a much smaller surface area.
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	conn.SetConnMaxLifetime(0)

	b := &DuckDBBackend{conn: conn, path: dbPath}

	// 4 of 5 hardening flags from DATA_AGENT_PLAN §F0.3. The fifth
	// (enable_external_access) is set via DSN above.
	if err := b.applyHardening(); err != nil {
		_ = conn.Close()
		return nil, err
	}

	// Materialise the source as a single 'data' table so the validator
	// and the rest of the agent can use a stable name.
	if err := b.materialise(row); err != nil {
		_ = conn.Close()
		return nil, err
	}

	return b, nil
}

// applyHardening sets 4 of the 5 DuckDB pragmas defined in
// DATA_AGENT_PLAN §F0.3. enable_external_access is set in the DSN by
// newDuckDBBackend because DuckDB rejects post-open changes to it.
func (b *DuckDBBackend) applyHardening() error {
	pragmas := []string{
		// No new persistent databases from this connection.
		"SET allow_persistent_secrets = false",
		// Bound memory; 256 MB is generous for the V1 sources we
		// expect and stops a runaway query from eating the pod.
		"SET memory_limit = '256MB'",
		// Cap expression depth and thread workers under contention.
		"SET max_expression_depth = 1000",
		"SET threads TO 2",
		// Object cache off: each query rebuilds the catalog from
		// scratch. Cheap for our scale, no stale plan bugs.
		"SET enable_object_cache = false",
		// Lock settings after safe values are applied.
		"SET lock_configuration = true",
	}
	for _, p := range pragmas {
		if _, err := b.conn.Exec(p); err != nil {
			return fmt.Errorf("duckdb: harden %q: %w", p, err)
		}
	}
	return nil
}

// materialise brings the source into the 'data' table. Supports:
//   - parquet / csv: Path on the worker filesystem.
//   - knowledge: KnowledgeID is resolved at boot (V1 stub: empty
//     table; the data agent for knowledge will be wired in F1).
func (b *DuckDBBackend) materialise(row db.GratiaDataAgent) error {
	var cfg struct {
		Path        string `json:"path,omitempty"`
		Delimiter   string `json:"delimiter,omitempty"`
		KnowledgeID string `json:"knowledge_id,omitempty"`
	}
	if len(row.SourceConfig) > 0 {
		_ = json.Unmarshal(row.SourceConfig, &cfg)
	}

	switch strings.ToLower(row.SourceType) {
	case "parquet":
		if cfg.Path == "" {
			return fmt.Errorf("duckdb: parquet source requires source_config.path")
		}
		safePath, err := validateDuckDBFileSource(cfg.Path)
		if err != nil {
			return err
		}
		cfg.Path = safePath
		// DuckDB's read_parquet auto-detects schema and column types.
		_, err = b.conn.Exec(fmt.Sprintf(
			"CREATE OR REPLACE TABLE data AS SELECT * FROM read_parquet(%s)",
			quoteString(cfg.Path),
		))
		return err
	case "csv":
		if cfg.Path == "" {
			return fmt.Errorf("duckdb: csv source requires source_config.path")
		}
		safePath, err := validateDuckDBFileSource(cfg.Path)
		if err != nil {
			return err
		}
		cfg.Path = safePath
		delim := cfg.Delimiter
		if delim == "" {
			delim = ","
		}
		stmt := fmt.Sprintf(
			"CREATE OR REPLACE TABLE data AS SELECT * FROM read_csv(%s, delim=%s, header=true)",
			quoteString(cfg.Path),
			quoteString(delim),
		)
		_, err = b.conn.Exec(stmt)
		if err != nil {
			return err
		}
		// Verify the table has rows: if read_csv silently returned 0
		// rows (path mismatch, permissions), the agent would still
		// "boot" but every Answer would return [].
		var n int64
		if err := b.conn.QueryRow("SELECT COUNT(*) FROM data").Scan(&n); err != nil {
			return fmt.Errorf("duckdb: verify materialise: %w", err)
		}
		if n == 0 {
			return fmt.Errorf("duckdb: source materialised to 0 rows (path=%s)", cfg.Path)
		}
		return nil
	case "knowledge":
		// V1 stub: create an empty table so the agent is "ready" and
		// the rest of the wiring (loader, schema persistence, REST)
		// is exercised end-to-end. The actual knowledge_id → SQL
		// materialisation lands in F1 with the data agent
		// integration.
		_, err := b.conn.Exec("CREATE OR REPLACE TABLE data (id BIGINT, name VARCHAR, amount BIGINT)")
		return err
	default:
		return fmt.Errorf("duckdb: unsupported source_type %q", row.SourceType)
	}
}

func (b *DuckDBBackend) Name() string { return "duckdb" }
func (b *DuckDBBackend) Close() error {
	if b.conn == nil {
		return nil
	}
	err := b.conn.Close()
	b.conn = nil
	return err
}

// Query runs the validated SQL and returns the result as a DuckDBRows
// adapter. The default Agent.Answer() caps rows by Validator.MaxRows
// after the SQL is run, so we don't need a hard LIMIT here; the
// validator's own LIMIT clause is honoured.
func (b *DuckDBBackend) Query(ctx context.Context, q string) (Rows, error) {
	// Validate again at the engine boundary so direct calls and any future
	// execution path cannot bypass the Agent-level validator.
	validated, err := Validate(q, DefaultConfig())
	if err != nil {
		return nil, fmt.Errorf("duckdb: query rejected: %w", err)
	}

	// Defensive 30s ceiling in case the caller's query time config is not
	// propagated; the data-agent validator also bounds rows.
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	rows, err := b.conn.QueryContext(c, validated)
	if err != nil {
		return nil, fmt.Errorf("duckdb: query: %w", err)
	}
	cols, err := rows.Columns()
	if err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("duckdb: columns: %w", err)
	}
	return &duckDBRows{rows: rows, cols: cols}, nil
}

type duckDBRows struct {
	rows    *sql.Rows
	cols    []string
	cur     map[string]any
	scanErr error
}

func (r *duckDBRows) Columns() []string { return r.cols }
func (r *duckDBRows) Err() error {
	if r.scanErr != nil {
		return r.scanErr
	}
	return r.rows.Err()
}
func (r *duckDBRows) Close() error { return r.rows.Close() }

func (r *duckDBRows) Next() bool {
	if !r.rows.Next() {
		r.cur = nil
		return false
	}
	// Build a map[string]any by reading the row into a []any and
	// pairing with the column names. We do not type-assert beyond what
	// database/sql returns; the data agent layer treats every value
	// as any.
	dest := make([]any, len(r.cols))
	ptrs := make([]any, len(r.cols))
	for i := range dest {
		ptrs[i] = &dest[i]
	}
	if err := r.rows.Scan(ptrs...); err != nil {
		// We can't return the error from Next; the caller must check
		// Err() after the loop. The row is dropped.
		r.cur = nil
		r.scanErr = err
		return false
	}
	row := make(map[string]any, len(r.cols))
	for i, c := range r.cols {
		// Convert []byte (TEXT/BLOB) to string so JSON encoding is
		// useful; everything else passes through.
		switch v := dest[i].(type) {
		case []byte:
			row[c] = string(v)
		default:
			row[c] = v
		}
	}
	r.cur = row
	return true
}

func (r *duckDBRows) Scan() (map[string]any, error) {
	if r.cur == nil {
		return nil, fmt.Errorf("duckdb: Scan called without Next")
	}
	return r.cur, nil
}

// quoteString returns s as a SQL string literal, escaping embedded
// single quotes. Used for path / delimiter parameters passed to
// read_parquet / read_csv.
func quoteString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// buildDuckDBDSN composes the DuckDB connection string. For a file path
// it appends "?enable_external_access=…". For ":memory:" it returns
// just the query string, which DuckDB treats as a flag-set on a
// transient DB.
func buildDuckDBDSN(path string, allowExternal bool) string {
	flag := "enable_external_access=" + boolStr(allowExternal)
	if path == ":memory:" {
		return "?" + flag
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	return path + sep + flag
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
