package dataagent

import (
	"context"
	"testing"
)

func TestAgent_BootSmoke(t *testing.T) {
	a := New(AgentConfig{
		ID:         "test-1",
		Indicator:  "stub",
		SourceType: "parquet",
		Validator:  DefaultConfig(),
	}, NewMemoryBackend())
	defer a.Close()

	res, err := a.Boot(context.Background())
	if err != nil {
		t.Fatalf("boot: %v", err)
	}
	if res.SchemaJSON == nil {
		t.Fatal("expected schema json")
	}
	if res.RowCount != 1 {
		t.Fatalf("row count: got %d want 1", res.RowCount)
	}
}

func TestAgent_AnswerReturnsRows(t *testing.T) {
	a := New(AgentConfig{
		Indicator: "stub",
		Validator: ValidatorConfig{MaxRows: 10, MaxQueryTimeMs: 1000},
	}, NewMemoryBackend())
	defer a.Close()

	res, err := a.Answer(context.Background(), "list everything")
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	if !res.SQLValid {
		t.Fatalf("SQL must be valid, got error: %s", res.SQLError)
	}
	if len(res.Rows) != 3 {
		t.Fatalf("expected 3 rows, got %d (%+v)", len(res.Rows), res.Rows)
	}
	if len(res.Columns) != 3 {
		t.Fatalf("expected 3 columns, got %d", len(res.Columns))
	}
}

func TestAgent_AnswerRejectsEmptyQuestion(t *testing.T) {
	a := New(AgentConfig{Validator: DefaultConfig()}, NewMemoryBackend())
	defer a.Close()
	_, err := a.Answer(context.Background(), "   ")
	if err != ErrEmpty {
		t.Fatalf("expected ErrEmpty, got %v", err)
	}
}

func TestAgent_AnswerRespectsMaxRows(t *testing.T) {
	a := New(AgentConfig{
		Validator: ValidatorConfig{MaxRows: 1, MaxQueryTimeMs: 1000},
	}, NewMemoryBackend())
	defer a.Close()
	res, err := a.Answer(context.Background(), "list")
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	if len(res.Rows) != 1 {
		t.Fatalf("max_rows=1 should cap at 1, got %d", len(res.Rows))
	}
}

func TestAgent_AnswerBackendErrorPropagates(t *testing.T) {
	a := New(AgentConfig{Validator: DefaultConfig()}, &failingBackend{})
	defer a.Close()
	res, _ := a.Answer(context.Background(), "anything")
	if res.Error == "" {
		t.Fatal("expected error in result")
	}
	if res.SQLValid == false {
		t.Fatal("SQL was valid; the failure is at the backend, not the validator")
	}
}

type failingBackend struct{}

func (failingBackend) Name() string { return "failing" }
func (failingBackend) Close() error { return nil }
func (failingBackend) Query(ctx context.Context, sql string) (Rows, error) {
	return nil, errBoom
}

var errBoom = &boomErr{}

type boomErr struct{}

func (*boomErr) Error() string { return "boom" }
