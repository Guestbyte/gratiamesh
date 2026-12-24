package dataproducts

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var querySchema = AttributeSchema{
	Version: 1, NaturalKey: []string{"policy_number"},
	Fields: []AttributeField{
		{Name: "policy_number", Type: "text"},
		{Name: "holder", Type: "text"},
		{Name: "premium", Type: "text"},
		{Name: "status", Type: "text"},
		{Name: "signed_on", Type: "date"},
	},
}

func TestRecordWhere(t *testing.T) {
	s := RecordStore{Relation: "dp_x", Schema: querySchema}
	where, args, err := s.recordWhere(map[string]string{"Policy_Number": "COM-1"}, "50%_a", false, true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(where, "deleted_at IS NULL") || !strings.Contains(where, `"policy_number"::text = $1`) ||
		!strings.Contains(where, `"external_key"::text ILIKE $2`) || !strings.Contains(where, " OR ") {
		t.Fatalf("where=%s", where)
	}
	if !reflect.DeepEqual(args, []any{"COM-1", `%50\%\_a%`}) {
		t.Fatalf("args=%q", args)
	}
	if _, _, err := s.recordWhere(map[string]string{"nope": "x"}, "", false, true); err == nil {
		t.Fatal("strict: expected error for unknown filter")
	}
	if _, _, err := s.recordWhere(map[string]string{`x"; DROP TABLE t; --`: "x"}, "", false, true); err == nil {
		t.Fatal("strict: expected error for injection-like filter")
	}
	if w, a, err := s.recordWhere(map[string]string{"nope": "x"}, "", true, false); err != nil || w != "" || len(a) != 0 {
		t.Fatalf("legacy list must ignore unknown filters: %q %v %v", w, a, err)
	}
}

func TestCompactRecord(t *testing.T) {
	row := map[string]any{"id": "1", "external_key": "nk_a", "policy_number": "COM-1", "holder": "Ana", "source": "ingest", "override_fields": []string{}, "created_by": nil}
	got, err := CompactRecord(row, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, map[string]any{"id": "1", "external_key": "nk_a", "policy_number": "COM-1", "holder": "Ana"}) {
		t.Fatalf("compact=%v", got)
	}
	got, _ = CompactRecord(row, []string{"Holder"}, false)
	if !reflect.DeepEqual(got, map[string]any{"id": "1", "external_key": "nk_a", "holder": "Ana"}) {
		t.Fatalf("fields=%v", got)
	}
	if _, err := CompactRecord(row, []string{"missing"}, false); err == nil {
		t.Fatal("expected error for unknown field")
	}
	got, _ = CompactRecord(row, nil, true)
	if got["source"] != "ingest" {
		t.Fatalf("metadata=%v", got)
	}
}

func TestRecordsQueryStore(t *testing.T) {
	pool := testRecordsPool(t)
	ctx := context.Background()
	rel := fmt.Sprintf("dp_test_%s", uuid.New().String()[:8])
	if err := CreateRecordsTable(ctx, pool, rel, querySchema); err != nil {
		t.Fatalf("create table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS gratia_records.%q`, rel))
	})
	store := RecordStore{Pool: pool, Relation: rel, Schema: querySchema}
	seed := []map[string]any{
		{"policy_number": "COM-0000001", "holder": "Ana López", "premium": "€1,000.00", "status": "active", "signed_on": "2026-01-05"},
		{"policy_number": "COM-0000002", "holder": "Bob", "premium": "250.5", "status": "active", "signed_on": "2026-02-01"},
		{"policy_number": "COM-0000053", "holder": "Eliseo Cuervo", "premium": "n/a", "status": "cancelled", "signed_on": "2025-12-31"},
		{"policy_number": "COM-0000054", "holder": "Gone", "premium": "10", "status": "active"},
	}
	for i, v := range seed {
		if _, err := store.UpsertRecord(ctx, fmt.Sprintf("ek-%d", i), v, "ingest", nil, nil); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	if err := store.SoftDelete(ctx, "ek-3"); err != nil {
		t.Fatal(err)
	}

	rows, total, err := store.ListRecordsPage(ctx, 2, 0, nil, "")
	if err != nil || total != 3 || len(rows) != 2 {
		t.Fatalf("page: total=%d len=%d err=%v", total, len(rows), err)
	}
	rows, total, err = store.ListRecordsPage(ctx, 20, 0, map[string]string{"policy_number": "COM-0000053"}, "")
	if err != nil || total != 1 || len(rows) != 1 || rows[0]["holder"] != "Eliseo Cuervo" {
		t.Fatalf("filter: total=%d rows=%v err=%v", total, rows, err)
	}
	if _, total, err = store.ListRecordsPage(ctx, 20, 0, nil, "cuervo"); err != nil || total != 1 {
		t.Fatalf("search: total=%d err=%v", total, err)
	}
	if _, _, err = store.ListRecordsPage(ctx, 20, 0, map[string]string{"bogus": "x"}, ""); err == nil {
		t.Fatal("expected unknown filter error")
	}

	if _, err := store.GetRecord(ctx, "com-0000053", false); err != pgx.ErrNoRows {
		t.Fatalf("GetRecord must not match natural key (upsert relies on it): %v", err)
	}
	row, err := store.GetRecordByKey(ctx, "com-0000053", false)
	if err != nil || row["holder"] != "Eliseo Cuervo" {
		t.Fatalf("natural key lookup: %v %v", row, err)
	}
	if _, err := store.GetRecordByKey(ctx, "COM-0000054", false); err != pgx.ErrNoRows {
		t.Fatalf("soft-deleted natural key must not resolve: %v", err)
	}

	agg := func(op, field, group string) []map[string]any {
		t.Helper()
		r, err := store.AggregateRecords(ctx, op, field, group, nil, "", 0)
		if err != nil {
			t.Fatalf("%s(%s): %v", op, field, err)
		}
		return r
	}
	if v := agg("", "", ""); len(v) != 1 || fmt.Sprint(v[0]["value"]) != "3" {
		t.Fatalf("count=%v", v)
	}
	if v := agg("sum", "premium", ""); fmt.Sprint(v[0]["value"]) != "1250.5" {
		t.Fatalf("sum=%v (currency text must parse, n/a ignored)", v)
	}
	if v := agg("max", "signed_on", ""); !strings.HasPrefix(fmt.Sprint(v[0]["value"]), "2026-02-01") {
		t.Fatalf("max date=%v", v)
	}
	g := agg("count", "", "status")
	if len(g) != 2 || g[0]["group"] != "active" || fmt.Sprint(g[0]["value"]) != "2" {
		t.Fatalf("group=%v", g)
	}
	for _, bad := range [][3]string{{"median", "", ""}, {"sum", "", ""}, {"avg", "holder; --", ""}, {"count", "", "nope"}, {"count(*) from t; --", "", ""}} {
		if _, err := store.AggregateRecords(ctx, bad[0], bad[1], bad[2], nil, "", 0); err == nil {
			t.Fatalf("expected validation error for %v", bad)
		}
	}
}
