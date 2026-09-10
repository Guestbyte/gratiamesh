//go:build integration

package dataagent_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"gratia/internal/db"
)

// TestCRUDFlow seeds a data agent, fetches it back, lists it, updates the
// status, inserts an invocation, and cleans up. Marked build tag
// 'integration'; the default `go test ./...` gate never sees it.
func TestCRUDFlow(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set; skipping integration test")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.Ping(context.Background()); err != nil {
		t.Skipf("ping: %v", err)
	}
	db.Pool = pool
	q := db.New(pool)
	ctx := context.Background()

	owner, err := q.GetUserByEmail(ctx, "root")
	if err != nil {
		t.Skipf("no seed user found: %v", err)
	}
	ownerID := owner.ID

	llms, err := q.ListLLMs(ctx)
	if err != nil || len(llms) == 0 {
		t.Skipf("no LLM in DB: %v", err)
	}
	llmID := llms[0].ID

	indicator := "test-data-agent-" + uuid.New().String()[:8]
	created, err := q.CreateDataAgent(ctx, db.CreateDataAgentParams{
		Name:               "Test Data Agent",
		Indicator:          indicator,
		Description:        pgtype.Text{String: "smoke test", Valid: true},
		SourceType:         "parquet",
		LLMID:              llmID,
		SourceConfig:       []byte(`{"path":"/tmp/test.parquet"}`),
		SQLValidatorConfig: []byte(`{"max_rows":100,"max_query_time_ms":1000}`),
		Status:             "draft",
		LastError:          pgtype.Text{Valid: false},
		Enabled:            true,
		CreatedBy:          uuid.NullUUID{UUID: ownerID, Valid: true},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer func() { _ = q.DeleteDataAgent(ctx, created.ID) }()

	if created.Indicator != indicator {
		t.Fatalf("indicator: got %q want %q", created.Indicator, indicator)
	}
	if created.Status != "draft" {
		t.Fatalf("status: got %q want draft", created.Status)
	}

	got, err := q.GetDataAgentByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Name != "Test Data Agent" {
		t.Fatalf("name mismatch: %q", got.Name)
	}

	updated, err := q.UpdateDataAgentStatus(ctx, db.UpdateDataAgentStatusParams{
		ID:        created.ID,
		Status:    "ready",
		LastError: pgtype.Text{Valid: false},
	})
	if err != nil {
		t.Fatalf("update status: %v", err)
	}
	if updated.Status != "ready" {
		t.Fatalf("status after update: %q", updated.Status)
	}

	schemaJSON := []byte(`{"tables":[{"name":"data","columns":[{"name":"id","type":"BIGINT"}]}]}`)
	_, err = q.UpsertDataAgentSchema(ctx, db.UpsertDataAgentSchemaParams{
		DataAgentID: created.ID,
		SchemaJSON:  schemaJSON,
		RowCount:    pgtype.Int8{Int64: 42, Valid: true},
	})
	if err != nil {
		t.Fatalf("upsert schema: %v", err)
	}
	sch, err := q.GetDataAgentSchema(ctx, created.ID)
	if err != nil {
		t.Fatalf("get schema: %v", err)
	}
	if sch.RowCount.Int64 != 42 {
		t.Fatalf("row count: %d", sch.RowCount.Int64)
	}

	inv, err := q.CreateDataAgentInvocation(ctx, db.CreateDataAgentInvocationParams{
		DataAgentID:  created.ID,
		UserID:       uuid.NullUUID{UUID: ownerID, Valid: true},
		Question:     "how many rows?",
		GeneratedSQL: pgtype.Text{String: "SELECT COUNT(*) FROM data", Valid: true},
		SQLValid:     true,
		ResultRows:   pgtype.Int4{Int32: 1, Valid: true},
		DurationMs:   12,
		StartedAt:    pgtype.Timestamptz{Time: time.Now(), Valid: true},
		FinishedAt:   pgtype.Timestamptz{Time: time.Now().Add(12 * time.Millisecond), Valid: true},
	})
	if err != nil {
		t.Fatalf("create invocation: %v", err)
	}
	if inv.Question != "how many rows?" {
		t.Fatalf("invocation question: %q", inv.Question)
	}
	list, err := q.ListDataAgentInvocations(ctx, db.ListDataAgentInvocationsParams{
		DataAgentID: created.ID,
		Limit:       10,
		Offset:      0,
	})
	if err != nil {
		t.Fatalf("list invocations: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 invocation, got %d", len(list))
	}

	n, err := q.CountDataAgents(ctx)
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if n < 1 {
		t.Fatalf("count < 1: %d", n)
	}
}
