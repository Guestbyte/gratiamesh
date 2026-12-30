package platform

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPlatformDataProductPolicyTools(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres unavailable")
	}
	t.Cleanup(pool.Close)
	prev := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = prev })
	q := db.New(pool)

	for _, a := range []string{"data_products.pii.get", "data_products.pii.set", "data_products.rls.get", "data_products.rls.set"} {
		if !HasAction(a) {
			t.Fatalf("action %s not registered", a)
		}
	}

	var dpID uuid.UUID
	schema := `{"fields":[{"name":"region","type":"text"},{"name":"email","type":"text"}]}`
	if err := pool.QueryRow(ctx, `INSERT INTO gratia.data_products (name, display_name, status, attribute_schema) VALUES ($1, 'GM57 DP', 'production', $2) RETURNING id`,
		"gm57_"+uuid.NewString()[:8], schema).Scan(&dpID); err != nil {
		t.Fatalf("insert dp: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM gratia.audit_events WHERE resource_id = $1`, dpID.String())
		_, _ = pool.Exec(context.Background(), `DELETE FROM gratia.data_products WHERE id = $1`, dpID.String())
	})
	var adminID uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT id FROM gratia.users ORDER BY (email = 'root') DESC, created_at ASC LIMIT 1").Scan(&adminID); err == nil {
		ctx = auth.ContextWithUserID(ctx, adminID)
	}
	idArg := `"id":"` + dpID.String() + `"`

	auditCount := func(action string) int {
		var n int
		_ = pool.QueryRow(ctx, `SELECT count(*) FROM gratia.audit_events WHERE action = $1 AND resource_id = $2`, action, dpID.String()).Scan(&n)
		return n
	}

	// read empty policies
	raw, err := actionGetDPPii(ctx, q, json.RawMessage(`{`+idArg+`}`))
	if err != nil || !strings.Contains(raw, `"entries":[]`) {
		t.Fatalf("pii.get empty: %v %s", err, raw)
	}
	raw, err = actionGetDPRls(ctx, q, json.RawMessage(`{`+idArg+`}`))
	if err != nil || !strings.Contains(raw, `"rules":[]`) {
		t.Fatalf("rls.get empty: %v %s", err, raw)
	}

	// writes without confirm rejected
	if _, err := actionSetDPPii(ctx, q, json.RawMessage(`{`+idArg+`,"entries":[{"column_name":"email","handling":"mask"}]}`)); err == nil || !strings.Contains(err.Error(), "confirm=true") {
		t.Fatalf("pii.set without confirm: %v", err)
	}
	if _, err := actionSetDPRls(ctx, q, json.RawMessage(`{`+idArg+`,"rules":[]}`)); err == nil || !strings.Contains(err.Error(), "confirm=true") {
		t.Fatalf("rls.set without confirm: %v", err)
	}

	// writes with confirm succeed and audit
	raw, err = actionSetDPPii(ctx, q, json.RawMessage(`{`+idArg+`,"entries":[{"column_name":"Email","pii_type":"email","handling":"mask"}],"confirm":true}`))
	if err != nil || !strings.Contains(raw, `"column_name":"email"`) || !strings.Contains(raw, `"handling":"mask"`) {
		t.Fatalf("pii.set: %v %s", err, raw)
	}
	raw, err = actionSetDPRls(ctx, q, json.RawMessage(`{"data_product_id":"`+dpID.String()+`","rules":[{"subject_type":"any","column_name":"region","operator":"eq","value":"ES"}],"confirm":true}`))
	if err != nil || !strings.Contains(raw, `"column_name":"region"`) {
		t.Fatalf("rls.set: %v %s", err, raw)
	}
	if auditCount("data_product.pii.update") != 1 || auditCount("data_product.row_rules.update") != 1 {
		t.Fatalf("audit events missing: pii=%d rls=%d", auditCount("data_product.pii.update"), auditCount("data_product.row_rules.update"))
	}
	raw, err = actionGetDPRls(ctx, q, json.RawMessage(`{`+idArg+`}`))
	if err != nil || !strings.Contains(raw, `"value":"ES"`) {
		t.Fatalf("rls.get after set: %v %s", err, raw)
	}

	// invalid input
	if _, err := actionSetDPPii(ctx, q, json.RawMessage(`{`+idArg+`,"entries":[{"column_name":"email","handling":"nope"}],"confirm":true}`)); err == nil || !strings.Contains(err.Error(), "invalid handling") {
		t.Fatalf("pii.set invalid handling: %v", err)
	}
	if _, err := actionSetDPPii(ctx, q, json.RawMessage(`{`+idArg+`,"confirm":true}`)); err == nil || !strings.Contains(err.Error(), "entries required") {
		t.Fatalf("pii.set missing entries: %v", err)
	}
	if _, err := actionSetDPRls(ctx, q, json.RawMessage(`{`+idArg+`,"rules":[{"subject_type":"any","column_name":"ghost","operator":"eq","value":"x"}],"confirm":true}`)); err == nil || !strings.Contains(err.Error(), "unknown column_name") {
		t.Fatalf("rls.set unknown column: %v", err)
	}
	if _, err := actionGetDPPii(ctx, q, json.RawMessage(`{"id":"not-a-uuid"}`)); err == nil {
		t.Fatal("pii.get invalid id should fail")
	}

	// missing data product
	missing := `"id":"` + uuid.NewString() + `"`
	if _, err := actionGetDPRls(ctx, q, json.RawMessage(`{`+missing+`}`)); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("rls.get missing dp: %v", err)
	}
	if _, err := actionSetDPPii(ctx, q, json.RawMessage(`{`+missing+`,"entries":[],"confirm":true}`)); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("pii.set missing dp: %v", err)
	}
}
