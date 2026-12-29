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
	conn    *sql.DB
	path    string // persistent path or empty for :memory:
	tempDir string // owned only when two-phase file bootstrap starts from :memory:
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
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("duckdb: mkdir: %w", err)
		}
	}

	sourceType := strings.ToLower(row.SourceType)
	bootstrapExternal := duckDBExternalAccessEnabled() && (sourceType == "csv" || sourceType == "parquet")
	tempDir := ""
	if bootstrapExternal && dbPath == ":memory:" {
		// A second, external-access-disabled connection must reopen the
		// materialised table. A transient file preserves the historical
		// in-memory default while allowing this two-phase bootstrap.
		var err error
		tempDir, err = os.MkdirTemp("", "gratia-duckdb-bootstrap-")
		if err != nil {
			return nil, fmt.Errorf("duckdb: create temporary bootstrap path: %w", err)
		}
		dbPath = filepath.Join(tempDir, "agent.duckdb")
	}
	cleanupTemp := func() {
		if tempDir != "" {
			_ = os.RemoveAll(tempDir)
		}
	}
	open := func(externalAccess bool) (*sql.DB, error) {
		conn, err := sql.Open("duckdb", buildDuckDBDSN(dbPath, externalAccess))
		if err != nil {
			return nil, err
		}
		conn.SetMaxOpenConns(1)
		conn.SetMaxIdleConns(1)
		conn.SetConnMaxLifetime(0)
		return conn, nil
	}

	if bootstrapExternal {
		bootstrapConn, err := open(true)
		if err != nil {
			cleanupTemp()
			return nil, fmt.Errorf("duckdb: open bootstrap: %w", err)
		}
		bootstrap := &DuckDBBackend{conn: bootstrapConn, path: dbPath}
		if err := bootstrap.applyHardening(); err != nil {
			_ = bootstrapConn.Close()
			cleanupTemp()
			return nil, err
		}
		if err := bootstrap.materialise(row); err != nil {
			_ = bootstrapConn.Close()
			cleanupTemp()
			return nil, err
		}
		if err := bootstrapConn.Close(); err != nil {
			cleanupTemp()
			return nil, fmt.Errorf("duckdb: close bootstrap: %w", err)
		}
	}

	// File access is needed only for the bootstrap connection. The live
	// query connection always opens with external access disabled.
	conn, err := open(false)
	if err != nil {
		cleanupTemp()
		return nil, fmt.Errorf("duckdb: open query connection: %w", err)
	}
	b := &DuckDBBackend{conn: conn, path: dbPath, tempDir: tempDir}
	if err := b.applyHardening(); err != nil {
		_ = conn.Close()
		cleanupTemp()
		return nil, err
	}
	if !bootstrapExternal {
		// Non-file sources do not need a privileged bootstrap; file-backed
		// sources with external access off fail closed here.
		if err := b.materialise(row); err != nil {
			_ = conn.Close()
			cleanupTemp()
			return nil, err
		}
	}
	return b, nil
}

// applyHardening applies per-connection limits. enable_external_access is
// selected in the DSN: only the short-lived bootstrap connection may enable
// it, while the long-lived query connection always disables it.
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
	var err error
	if b.conn != nil {
		err = b.conn.Close()
		b.conn = nil
	}
	if b.tempDir != "" {
		if cleanupErr := os.RemoveAll(b.tempDir); err == nil {
			err = cleanupErr
		}
		b.tempDir = ""
	}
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
	// propagated; the data-agent validator also bounds rows. Keep the context
	// alive with the returned rows and cancel it only when the cursor closes.
	c, cancel := context.WithTimeout(ctx, 30*time.Second)

	rows, err := b.conn.QueryContext(c, validated)
	if err != nil {
		defer cancel()
		msg := err.Error()
		if strings.Contains(msg, "Binder Error") && strings.Contains(msg, "column") {
			if meta, metaErr := b.conn.QueryContext(c, "SELECT * FROM data LIMIT 0"); metaErr == nil {
				cols, colsErr := meta.Columns()
				_ = meta.Close()
				if colsErr == nil && len(cols) > 0 {
					return nil, fmt.Errorf("duckdb: query: %w; available columns in data: %s. Retry with these columns", err, strings.Join(cols, ", "))
				}
			}
		}
		return nil, fmt.Errorf("duckdb: query: %w", err)
	}
	cols, err := rows.Columns()
	if err != nil {
		_ = rows.Close()
		cancel()
		return nil, fmt.Errorf("duckdb: columns: %w", err)
	}
	return &duckDBRows{rows: rows, cols: cols, cancel: cancel}, nil
}

type duckDBRows struct {
	rows    *sql.Rows
	cols    []string
	cur     map[string]any
	scanErr error
	cancel  context.CancelFunc
}

func (r *duckDBRows) Columns() []string { return r.cols }
func (r *duckDBRows) Err() error {
	if r.scanErr != nil {
		return r.scanErr
	}
	return r.rows.Err()
}
func (r *duckDBRows) Close() error {
	err := r.rows.Close()
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	return err
}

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
