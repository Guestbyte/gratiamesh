package sqlaccess

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSchemaErrors(t *testing.T) {
	opts := meridianOpts()
	opts.TableColumns["meridian.secret"] = []string{"hidden_column"}
	opts.AllowedRelations["private.denied"] = false
	opts.TableColumns["private.denied"] = []string{"denied_column"}
	req := ExecuteRequest{ValidateOpts: opts}
	pg := func(code string) error {
		return fmt.Errorf("wrapped: %w", &pgconn.PgError{Code: code, Message: "raw database detail"})
	}

	col := pgSchemaError(pg("42703"), "failed", req, []string{"meridian.claims", "meridian.policies"})
	want := "failed: unknown column; available columns: meridian.claims (id, policy_id, status, amount, region); meridian.policies (id, policyholder_id, line, premium). Retry with these tables and columns."
	if col != want {
		t.Fatalf("column error = %q, want %q", col, want)
	}
	pii := pgSchemaError(pg("42703"), "failed", req, []string{"meridian.policyholders"})
	if !strings.Contains(pii, "meridian.policyholders (id, full_name, email, phone)") || strings.Contains(pii, "ssn") {
		t.Fatalf("unexpected PII-aware error: %q", pii)
	}
	for _, err := range []error{pg("22P02"), pg("57014"), errors.New("other")} {
		if got := pgSchemaError(err, "failed", req, []string{"meridian.claims"}); got != "failed" {
			t.Fatalf("unrelated error changed: %q", got)
		}
	}

	messages := []string{pgSchemaError(pg("42P01"), "failed", req, []string{"meridian.claims"})}
	for _, q := range []string{"SELECT id FROM meridian.unknown", "SELECT id FROM unknown", "SELECT id FROM other.unknown"} {
		out, _ := Execute(context.Background(), ExecuteRequest{RawSQL: q, ValidateOpts: opts, Limits: EffectiveLimits(SQLAccessConfig{}, AgentSQLOverride{}, 0)})
		var resp ExecuteErrorResponse
		if err := json.Unmarshal([]byte(out), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.OK || (resp.Error.Code != ErrCodeTableNotAllowed && resp.Error.Code != ErrCodeSchemaNotAllowed) {
			t.Fatalf("unexpected response for %q: %s", q, out)
		}
		messages = append(messages, resp.Error.Message)
	}
	for _, m := range messages {
		if !strings.Contains(m, "available columns: meridian.claims (id, policy_id") || !strings.Contains(m, "meridian.policies") {
			t.Fatalf("missing allowed tables: %q", m)
		}
		for _, hidden := range []string{"secret", "hidden_column", "private.denied", "ssn", "raw database detail"} {
			if strings.Contains(m, hidden) {
				t.Fatalf("error exposes %q: %q", hidden, m)
			}
		}
	}
}

func TestSchemaErrorsPostgres(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	schema := fmt.Sprintf("sqlaccess_test_%d", os.Getpid())
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema+"; CREATE TABLE "+schema+".claims (id text, paid int); INSERT INTO "+schema+".claims VALUES ('C-1', 10)"); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")

	rel := schema + ".claims"
	missing := schema + ".missing"
	req := ExecuteRequest{
		PoolOverride: pool,
		ValidateOpts: ValidateOptions{
			AllowedSchemas:   []string{schema},
			AllowedRelations: map[string]bool{rel: true, missing: true},
			TableColumns:     map[string][]string{rel: {"id", "paid"}, missing: {"id"}},
		},
		Limits: EffectiveLimits(SQLAccessConfig{}, AgentSQLOverride{}, 0),
	}
	run := func(q string) string {
		req.RawSQL = q
		out, _ := Execute(ctx, req)
		return out
	}
	if out := run("SELECT settlement_amount FROM " + rel); !strings.Contains(out, "unknown column; available columns: "+rel+" (id, paid).") {
		t.Fatalf("unexpected column error: %s", out)
	}
	if out := run("SELECT 1 / (paid - paid) FROM " + rel); !strings.Contains(out, "SQL query execution failed") && !strings.Contains(out, "SQL stream error") {
		t.Fatalf("unrelated error changed: %s", out)
	} else if strings.Contains(out, "available columns") {
		t.Fatalf("unrelated error got schema hint: %s", out)
	}
	if out := run("SELECT id FROM " + missing); !strings.Contains(out, "unknown table; available columns: "+rel+" (id, paid)") {
		t.Fatalf("unexpected table error: %s", out)
	}
	if out := run("SELECT id, paid FROM " + rel); !strings.Contains(out, "C-1") || strings.Contains(out, "available columns") {
		t.Fatalf("unexpected success response: %s", out)
	}
}
