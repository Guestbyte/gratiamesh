package dataagent

import (
	"errors"
	"strings"
	"testing"
)

func TestValidate_AllowsSelect(t *testing.T) {
	q, err := Validate("SELECT id, name FROM data", ValidatorConfig{MaxRows: 100})
	if err != nil {
		t.Fatalf("expected allow, got %v", err)
	}
	if !strings.Contains(q, "LIMIT 100") {
		t.Fatalf("missing LIMIT: %q", q)
	}
}

func TestValidate_AllowsWithCTE(t *testing.T) {
	// CTE (WITH) is rejected in V1: the chosen sqlparser fork does not
	// support it. Document the behaviour: callers asking "with a CTE"
	// will be told to expand the query into a sub-select.
	if _, err := Validate("WITH x AS (SELECT a FROM t) SELECT * FROM x", ValidatorConfig{MaxRows: 50}); err == nil {
		t.Fatalf("WITH is not supported in V1; expected an error")
	}
}

func TestValidate_RejectsNonDataTablesAndExternalTableFunctions(t *testing.T) {
	for _, query := range []string{
		"SELECT * FROM secrets",
		"SELECT * FROM read_csv('/etc/passwd')",
		"SELECT read_text('/etc/passwd') FROM data",
		"SELECT read_future_extension('/etc/passwd') FROM data",
		"SELECT (SELECT file_name FROM parquet_metadata('/outside/root/file.parquet')) FROM data",
		"SELECT * FROM data JOIN information_schema.tables ON true",
		"SELECT (SELECT password FROM secrets) FROM data",
	} {
		if _, err := Validate(query, DefaultConfig()); err == nil {
			t.Errorf("expected query source to be rejected: %s", query)
		}
	}
}

func TestValidate_RejectsDrop(t *testing.T) {
	cases := []string{
		"DROP TABLE users",
		"select 1; DROP TABLE users",
		"/* hi */ drop view v",
		"-- bye\nDELETE FROM users",
		"INSERT INTO t VALUES (1)",
		"UPDATE t SET a = 1",
		"ATTACH DATABASE '/etc/passwd' AS pwn",
		"CALL evil()",
		"PRAGMA enable_profiling",
		"COPY (SELECT 1) TO '/etc/passwd'",
		"LOAD 'evil'",
		"INSTALL evil",
		"SET search_path = evil",
	}
	for _, q := range cases {
		t.Run(q, func(t *testing.T) {
			if _, err := Validate(q, DefaultConfig()); err == nil {
				t.Fatalf("expected reject for %q", q)
			}
		})
	}
}

func TestValidate_RejectsMultipleStatements(t *testing.T) {
	if _, err := Validate("SELECT 1; SELECT 2", DefaultConfig()); !errors.Is(err, ErrMultipleStatements) {
		t.Fatalf("expected ErrMultipleStatements, got %v", err)
	}
	if _, err := Validate("SELECT 1; ", DefaultConfig()); err != nil {
		t.Fatalf("trailing semicolon should be OK: %v", err)
	}
}

func TestValidate_RejectsEmpty(t *testing.T) {
	if _, err := Validate("", DefaultConfig()); !errors.Is(err, ErrEmpty) {
		t.Fatalf("expected ErrEmpty, got %v", err)
	}
	if _, err := Validate("   -- only comment\n", DefaultConfig()); !errors.Is(err, ErrEmpty) {
		t.Fatalf("comment-only should be empty, got %v", err)
	}
}

func TestValidate_RejectsNonSelect(t *testing.T) {
	// parseable but not SELECT.
	if _, err := Validate("EXPLAIN SELECT 1", DefaultConfig()); !errors.Is(err, ErrNotReadOnly) {
		t.Fatalf("EXPLAIN should be rejected as non-SELECT, got %v", err)
	}
}

func TestEnsureLimit_AppendsWhenMissing(t *testing.T) {
	got := ensureLimit("SELECT * FROM t", 10)
	if !strings.HasSuffix(got, "LIMIT 10") {
		t.Fatalf("expected trailing LIMIT 10, got %q", got)
	}
}

func TestEnsureLimit_ClampsExisting(t *testing.T) {
	got := ensureLimit("SELECT * FROM t LIMIT 999999", 10)
	if !strings.Contains(got, "LIMIT 10") || strings.Contains(got, "LIMIT 999999") {
		t.Fatalf("expected LIMIT 10 (clamped), got %q", got)
	}
}

func TestEnsureLimit_KeepsSmaller(t *testing.T) {
	got := ensureLimit("SELECT * FROM t LIMIT 5", 10)
	if !strings.Contains(got, "LIMIT 5") {
		t.Fatalf("expected LIMIT 5 (smaller kept), got %q", got)
	}
}

func TestValidate_DefaultConfigWhenZero(t *testing.T) {
	q, err := Validate("SELECT 1", ValidatorConfig{MaxRows: 0})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(q, "LIMIT 1000") {
		t.Fatalf("expected default LIMIT 1000, got %q", q)
	}
}
