//go:build duckdb

// Package dataagent: end-to-end smoke test for the DuckDB backend against
// a real PostgreSQL via the port-forward started by make dev. Runs only
// when compiled with -tags duckdb and when DATABASE_URL points at a live
// cluster. Skips otherwise.
package dataagent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"gratia/internal/db"
)

const smokeIndicator = "smoke-duckdb-e2e"

func TestDuckDBBackend_E2E_ClusterSmoke(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set; cluster port-forward needed")
	}

	// Use a per-test source root so DuckDB's file-source path jail is
	// exercised without relying on shared host directories.
	sourceRoot := t.TempDir()
	csv := filepath.Join(sourceRoot, "sales.csv")
	want := []byte("id,product,amount\n1,alpha,100\n2,beta,250\n3,gamma,175\n4,delta,300\n5,epsilon,425\n")
	if err := os.WriteFile(csv, want, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("CSV at: %s (size=%d bytes)", csv, len(want))

	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("postgres not reachable: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(context.Background()); err != nil {
		t.Skipf("postgres ping: %v", err)
	}

	q := db.New(pool)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	id := uuid.New()

	// Make sure there's a parent LLM (data_agents.llm_id is NOT NULL FK).
	// The smoke test is self-contained: create a throw-away LLM row, link
	// the agent to it, then drop both on cleanup.
	llmRow, err := q.CreateLLM(ctx, db.CreateLLMParams{
		Name:      "smoke-llm-" + uuid.NewString()[:8],
		Provider:  "openrouter",
		ModelName: "smoke/model",
		BaseURL:   pgtype.Text{String: "https://openrouter.ai/api/v1", Valid: true},
		Enabled:   true,
	})
	if err != nil {
		t.Fatalf("seed LLM: %v", err)
	}
	llmID := llmRow.ID
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(c, `DELETE FROM gratia.llms WHERE id = $1`, llmID)
	})

	cfgJSON, _ := json.Marshal(map[string]string{"path": csv, "delimiter": ","})
	row, err := q.CreateDataAgent(ctx, db.CreateDataAgentParams{
		Name:         "smoke duckdb e2e",
		Indicator:    smokeIndicator + "-" + uuid.NewString()[:8],
		Description:  pgtype.Text{String: "automated smoke", Valid: true},
		SourceType:   "csv",
		SourceConfig: cfgJSON,
		LLMID:        llmID,
		Enabled:      true,
	})
	if err != nil {
		t.Fatalf("CreateDataAgent: %v", err)
	}
	id = row.ID
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(c, `DELETE FROM gratia.data_agent_invocations WHERE data_agent_id = $1`, id)
		_, _ = pool.Exec(c, `DELETE FROM gratia.data_agent_schemas WHERE data_agent_id = $1`, id)
		_, _ = pool.Exec(c, `DELETE FROM gratia.data_agents WHERE id = $1`, id)
	})

	r := NewRegistry(q)
	// Force the duckdb backend regardless of source_type so we test
	// the integration end-to-end (the test was already skipping
	// when env GRATIA_DATA_AGENT_BACKEND is unset; explicit is safer).
	t.Setenv("GRATIA_DATA_AGENT_BACKEND", "duckdb")
	t.Setenv(duckDBExternalAccessEnv, "true")
	t.Setenv(duckDBSourcePathEnv, sourceRoot)
	// Pin a per-test persistent DuckDB file so we are not at the
	// mercy of :memory: connection sharing semantics inside the
	// sql.DB pool. Each test gets a fresh path.
	duckDir := t.TempDir()
	t.Setenv("DUCKDB_DATA_PATH", duckDir)
	if err := r.LoadAll(ctx); err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if r.Len() == 0 {
		// Diagnose: there might be other data agents on the cluster
		// that the registry loaded; ours should be one of them.
		allRows, _ := q.ListEnabledDataAgents(ctx)
		t.Logf("registry empty: %d enabled data agents on the cluster", len(allRows))
		for _, r := range allRows {
			t.Logf("  - id=%s name=%s indicator=%s source_type=%s status=%s last_error=%q",
				r.ID, r.Name, r.Indicator, r.SourceType, r.Status, r.LastError.String)
		}
		t.Fatal("registry empty after LoadAll (ours + any pre-existing)")
	}

	agent, err := r.Get(id)
	if err != nil {
		t.Fatalf("Get(%s): %v", id, err)
	}
	if agent.backend.Name() != "duckdb" {
		t.Fatalf("backend: got %q, want duckdb", agent.backend.Name())
	}

	res, err := agent.Answer(ctx, "dame los primeros 3")
	if err != nil {
		t.Fatalf("Answer: %v", err)
	}
	t.Logf("ctx.Err() after Answer: %v", ctx.Err())
	t.Logf("Answer: SQLValid=%v SQL=%q Error=%q Cols=%v Rows=%d",
		res.SQLValid, res.GeneratedSQL, res.Error, res.Columns, len(res.Rows))
	if !res.SQLValid {
		t.Fatalf("SQL invalid: %s", res.SQLError)
	}
	if res.Error != "" {
		t.Fatalf("Answer.Error: %s", res.Error)
	}
	if len(res.Rows) == 0 {
		t.Fatal("Answer returned 0 rows")
	}
	t.Logf("Answer OK: %d rows, %d cols, %dms",
		len(res.Rows), len(res.Columns), res.DurationMs)

	// Verify the first row has the expected columns and a real value
	// (not the MemoryBackend stub).
	first := res.Rows[0]
	if _, ok := first["id"]; !ok {
		t.Fatalf("first row missing 'id' col: %+v", first)
	}
	if _, ok := first["product"]; !ok {
		t.Fatalf("first row missing 'product' col (DuckDB source had product,alpha,...)")
	}
}
