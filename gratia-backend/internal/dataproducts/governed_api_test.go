package dataproducts

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestValidateRecordValuesAndTypedFilters(t *testing.T) {
	schema := AttributeSchema{
		Version: 1,
		Fields: []AttributeField{
			{Name: "sku", Type: "text", Required: true, Unique: true},
			{Name: "qty", Type: "int", Index: "btree"},
			{Name: "price", Type: "numeric"},
			{Name: "active", Type: "boolean"},
			{Name: "born_on", Type: "date"},
			{Name: "ref_id", Type: "uuid"},
			{Name: "notes", Type: "text", Index: "trgm"},
			{Name: "meta", Type: "jsonb", Index: "gin"},
		},
	}

	if _, err := ValidateRecordValues(schema, map[string]any{"qty": 5}, true); err == nil {
		t.Fatal("expected missing required field error on insert")
	}
	if _, err := ValidateRecordValues(schema, map[string]any{"sku": "A1", "unknown_col": "x"}, true); err == nil {
		t.Fatal("expected unknown field error")
	}
	if _, err := ValidateRecordValues(schema, map[string]any{"sku": "A1", "qty": "not-an-int"}, true); err == nil {
		t.Fatal("expected invalid int error")
	}
	if _, err := ValidateRecordValues(schema, map[string]any{"sku": "A1", "born_on": "31/12/2026"}, true); err == nil {
		t.Fatal("expected invalid date error")
	}
	uid := uuid.New().String()
	vals, err := ValidateRecordValues(schema, map[string]any{
		"sku": "A1", "qty": 12, "price": "19.95", "active": "true", "born_on": "2026-12-26", "ref_id": uid,
	}, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if vals["qty"] != int32(12) || vals["active"] != true {
		t.Fatalf("unexpected coerced values: %#v", vals)
	}
	if _, err := ValidateRecordValues(schema, map[string]any{"qty": 20}, false); err != nil {
		t.Fatalf("partial update failed: %v", err)
	}

	store := RecordStore{Relation: "dp_typed", Schema: schema}
	where, args, err := store.recordWhere(map[string]string{"qty__gte": "10", "active": "true"}, "", false, true)
	if err != nil {
		t.Fatalf("recordWhere: %v", err)
	}
	if strings.Contains(where, "::text") {
		t.Fatalf("typed filter must not cast ::text, got: %s", where)
	}
	if !strings.Contains(where, `"qty" >= $`) || !strings.Contains(where, `"active" = $`) {
		t.Fatalf("unexpected where: %s", where)
	}
	if len(args) != 2 {
		t.Fatalf("expected 2 args, got %d", len(args))
	}

	ddls, err := BuildRecordsIndexSQL("dp_typed", schema)
	if err != nil {
		t.Fatalf("BuildRecordsIndexSQL: %v", err)
	}
	joined := strings.Join(ddls, "\n")
	for _, want := range []string{
		"(updated_at DESC, id DESC) WHERE deleted_at IS NULL",
		"CREATE UNIQUE INDEX IF NOT EXISTS",
		`USING GIN ("meta" jsonb_path_ops) WHERE deleted_at IS NULL`,
		`USING GIN ("notes" gin_trgm_ops) WHERE deleted_at IS NULL`,
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected DDL %q in:\n%s", want, joined)
		}
	}
}

func TestRecordStoreHardeningAndKeysetDB(t *testing.T) {
	pool := testRecordsPool(t)
	ctx := context.Background()
	rel := fmt.Sprintf("dp_gov_%s", uuid.New().String()[:8])
	schema := AttributeSchema{
		Version: 1,
		Fields: []AttributeField{
			{Name: "region", Type: "text", Required: true, Index: "btree"},
			{Name: "email", Type: "text", PIIHandling: "mask"},
			{Name: "amount", Type: "int", Index: "btree"},
		},
	}
	if err := CreateRecordsTable(ctx, pool, rel, schema); err != nil {
		t.Fatalf("create table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS gratia_records.%q", rel))
	})

	if err := EnsureRowRuleIndexes(ctx, pool, "gratia_records."+rel, []string{"region"}); err != nil {
		t.Fatalf("EnsureRowRuleIndexes: %v", err)
	}

	adminStore := RecordStore{Pool: pool, Relation: rel, Schema: schema}
	for i := 1; i <= 5; i++ {
		reg := "ES"
		if i == 5 {
			reg = "US"
		}
		if _, err := adminStore.UpsertRecordWithOpts(ctx, fmt.Sprintf("ek-%d", i), map[string]any{
			"region": reg, "email": fmt.Sprintf("u%d@acme.com", i), "amount": i * 10,
		}, "api", nil, nil, UpsertOpts{StrictSchema: true}); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
		time.Sleep(2 * time.Millisecond)
	}

	p1, err := adminStore.ListRecordsKeyset(ctx, ListRecordsOpts{
		Limit: 2, Filters: map[string]string{"region": "ES"}, IncludeTotal: false,
	})
	if err != nil || len(p1.Items) != 2 || !p1.HasMore || p1.NextCursor == "" || p1.Total != nil {
		t.Fatalf("page 1 unexpected: len=%d hasMore=%v cursor=%q total=%v err=%v", len(p1.Items), p1.HasMore, p1.NextCursor, p1.Total, err)
	}
	p2, err := adminStore.ListRecordsKeyset(ctx, ListRecordsOpts{
		Limit: 2, Cursor: p1.NextCursor, Filters: map[string]string{"region": "ES"}, IncludeTotal: true,
	})
	if err != nil || len(p2.Items) != 2 || p2.HasMore || p2.Total == nil || *p2.Total != 4 {
		t.Fatalf("page 2 unexpected: len=%d hasMore=%v total=%v err=%v", len(p2.Items), p2.HasMore, p2.Total, err)
	}
	if p1.Items[0]["id"] == p2.Items[0]["id"] {
		t.Fatal("keyset cursor returned overlapping rows")
	}

	row1, err := adminStore.GetRecord(ctx, "ek-1", false)
	if err != nil {
		t.Fatal(err)
	}
	etag1 := RecordETag(row1)
	if etag1 == "" {
		t.Fatal("expected non-empty ETag")
	}
	if _, err := adminStore.UpsertRecordWithOpts(ctx, "ek-1", map[string]any{"amount": 99}, "api", nil, nil, UpsertOpts{
		IfMatch: `"stale-etag"`, StrictSchema: true,
	}); !errors.Is(err, ErrPreconditionFailed) {
		t.Fatalf("expected ErrPreconditionFailed, got %v", err)
	}
	row1Updated, err := adminStore.UpsertRecordWithOpts(ctx, "ek-1", map[string]any{"amount": 99}, "api", nil, nil, UpsertOpts{
		IfMatch: etag1, StrictSchema: true,
	})
	if err != nil || RecordETag(row1Updated) == etag1 {
		t.Fatalf("expected ETag update, err=%v", err)
	}

	if err := adminStore.SoftDelete(ctx, "ek-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := adminStore.UpsertRecordWithOpts(ctx, "ek-2", map[string]any{"amount": 55}, "api", nil, nil, UpsertOpts{
		NoResurrect: true, StrictSchema: true,
	}); !errors.Is(err, ErrRecordDeleted) {
		t.Fatalf("expected ErrRecordDeleted on PATCH of soft-deleted row, got %v", err)
	}

	esVal := "ES"
	euScope := CompileRecordScope(schema, []RowRule{
		{SubjectType: "any", ColumnName: "region", Operator: "eq", Value: &esVal},
	}, nil, &UserIdentity{UserID: uuid.New(), Email: "eu@acme.com"})
	euStore := RecordStore{Pool: pool, Relation: rel, Schema: schema, Scope: euScope}
	if err := euStore.ClearOverrides(ctx, "ek-5", nil); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("expected ErrNoRows clearing overrides on US row from ES scope, got %v", err)
	}
}
