package dataagent

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"gratia/internal/db"
)

func TestRegistry_LoadAllAndGet(t *testing.T) {
	row := db.GratiaDataAgent{
		ID:                 uuid.New(),
		Indicator:          "test-agent",
		SourceType:         "parquet",
		SourceConfig:       []byte(`{"path":"/tmp/x.parquet"}`),
		SQLValidatorConfig: []byte(`{"max_rows":7,"max_query_time_ms":1000}`),
		Status:             "draft",
		Enabled:            true,
	}
	rows := []db.GratiaDataAgent{row}

	q := &fakeQueries{
		listEnabled: rows,
	}
	r := NewRegistry(q)
	if err := r.LoadAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.Len() != 1 {
		t.Fatalf("expected 1 agent loaded, got %d", r.Len())
	}
	got, err := r.Get(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.cfg.Validator.MaxRows != 7 {
		t.Fatalf("MaxRows: got %d want 7", got.cfg.Validator.MaxRows)
	}
}

func TestRegistry_GetMissingReturnsErrNotFound(t *testing.T) {
	r := NewRegistry(&fakeQueries{})
	if _, err := r.Get(uuid.New()); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestRegistry_MarksFailedAgent(t *testing.T) {
	good := uuid.New()
	bad := uuid.New()
	q := &fakeQueries{
		listEnabled: []db.GratiaDataAgent{
			{ID: good, Indicator: "good", SourceType: "parquet", Enabled: true, Status: "draft"},
			{ID: bad, Indicator: "bad", SourceType: "parquet", Enabled: true, Status: "draft"},
		},
	}
	r := NewRegistry(q)
	// Force a failure for the "bad" agent by giving it a custom backend
	// that returns an error on Boot.
	r.SetBackendOf(func(a db.GratiaDataAgent) (Backend, error) {
		if a.ID == bad {
			return bootFailingBackend{}, nil
		}
		return NewMemoryBackend(), nil
	})
	if err := r.LoadAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.Len() != 1 {
		t.Fatalf("expected 1 agent after partial failure, got %d", r.Len())
	}
	if _, err := r.Get(bad); err != ErrNotFound {
		t.Fatalf("bad agent should not be loaded, got %v", err)
	}
	// The fake recorded the failure status.
	if q.statusOf[bad] != "failed" {
		t.Fatalf("bad agent status: got %q want failed", q.statusOf[bad])
	}
	if q.statusOf[good] != "ready" {
		t.Fatalf("good agent status: got %q want ready", q.statusOf[good])
	}
}

type bootFailingBackend struct{}

func (bootFailingBackend) Name() string                            { return "failing" }
func (bootFailingBackend) Close() error                            { return nil }
func (bootFailingBackend) Query(ctx context.Context, sql string) (Rows, error) {
	return nil, errBoot
}

var errBoot = &fakeErr{msg: "boot failed"}

type fakeErr struct{ msg string }

func (e *fakeErr) Error() string { return e.msg }

// fakeQueries implements the small slice of db.Queries the registry
// uses, so we can unit-test without a real database.
type fakeQueries struct {
	listEnabled []db.GratiaDataAgent
	statusOf    map[uuid.UUID]string
	schemaOf    map[uuid.UUID]bool
}

func (f *fakeQueries) ListEnabledDataAgents(ctx context.Context) ([]db.GratiaDataAgent, error) {
	return f.listEnabled, nil
}
func (f *fakeQueries) UpdateDataAgentStatus(ctx context.Context, arg db.UpdateDataAgentStatusParams) (db.GratiaDataAgent, error) {
	if f.statusOf == nil {
		f.statusOf = map[uuid.UUID]string{}
	}
	f.statusOf[arg.ID] = arg.Status
	return db.GratiaDataAgent{ID: arg.ID, Status: arg.Status, LastError: arg.LastError}, nil
}
func (f *fakeQueries) UpsertDataAgentSchema(ctx context.Context, arg db.UpsertDataAgentSchemaParams) (db.GratiaDataAgentSchema, error) {
	if f.schemaOf == nil {
		f.schemaOf = map[uuid.UUID]bool{}
	}
	f.schemaOf[arg.DataAgentID] = true
	return db.GratiaDataAgentSchema{DataAgentID: arg.DataAgentID, SchemaJSON: arg.SchemaJSON, RowCount: arg.RowCount}, nil
}

// Sanity: pgtype import survives even if the test doesn't use it
// directly (the registry helpers do).
var _ = pgtype.Text{}
