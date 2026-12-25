package dataproducts

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestUpsertRecordIngest_MultiKB(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()

	_, _ = pool.Exec(ctx, "CREATE SCHEMA IF NOT EXISTS gratia_records")
	rel := "dp_test_multikb_" + uuid.NewString()[:8]
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DROP TABLE IF EXISTS gratia_records."+rel)
	})

	schema := AttributeSchema{
		Version:    1,
		NaturalKey: []string{"policy_number"},
		Fields: []AttributeField{
			{Name: "policy_number", Type: "text", Required: true},
			{Name: "insured_name", Type: "text", Required: true},
			{Name: "region", Type: "text"},
			{Name: "reserve_amount", Type: "numeric", Required: true},
			{Name: "adjuster", Type: "text"},
		},
	}
	if err := CreateRecordsTable(ctx, pool, rel, schema); err != nil {
		t.Fatalf("create table: %v", err)
	}
	store := RecordStore{Pool: pool, Relation: rel, Schema: schema}
	docA := uuid.New()
	docB := uuid.New()

	cfgA := ExtractConfig{TargetFields: []string{"policy_number", "insured_name", "region"}, Mode: LinkModeUpsert}
	cfgB := ExtractConfig{TargetFields: []string{"reserve_amount", "adjuster"}, Mode: LinkModeEnrichOnly}

	ek1 := ExternalKeyFromValuesNormalized(schema, map[string]any{"policy_number": "COM-0000053"}, docA.String(), 0, KeyNormalizeTrimUpper)
	ek1Lower := ExternalKeyFromValuesNormalized(schema, map[string]any{"policy_number": "com-0000053"}, docB.String(), 0, KeyNormalizeTrimUpper)
	if ek1 != ek1Lower {
		t.Fatalf("normalized keys differ: %q vs %q", ek1, ek1Lower)
	}

	// Order B before A: enrich_only must NOT create orphan row
	act, err := store.UpsertRecordIngest(ctx, ek1Lower, map[string]any{"policy_number": "com-0000053", "reserve_amount": 1500.0, "adjuster": "Ana"}, &docB, IngestOpts{
		AllowedFields: cfgB.AllowedFieldSet(schema),
		EnrichOnly:    true,
	})
	if err != nil || act != "skipped_no_match" {
		t.Fatalf("B before A: act=%q err=%v want skipped_no_match", act, err)
	}

	// Dry-run of A must project "inserted" without writing
	act, err = store.UpsertRecordIngest(ctx, ek1, map[string]any{"policy_number": "COM-0000053", "insured_name": "Acme", "region": "Norte"}, &docA, IngestOpts{
		AllowedFields: cfgA.AllowedFieldSet(schema),
		DryRun:        true,
	})
	if err != nil || act != "inserted" {
		t.Fatalf("dry-run A: act=%q err=%v", act, err)
	}
	rows, _ := store.ListRecords(ctx, 10, 0, false, nil)
	if len(rows) != 0 {
		t.Fatalf("dry-run must not write, got %d rows", len(rows))
	}

	// Real A insert
	act, err = store.UpsertRecordIngest(ctx, ek1, map[string]any{"policy_number": "COM-0000053", "insured_name": "Acme", "region": "Norte"}, &docA, IngestOpts{
		AllowedFields: cfgA.AllowedFieldSet(schema),
	})
	if err != nil || act != "inserted" {
		t.Fatalf("real A: act=%q err=%v", act, err)
	}

	// Incomplete rows = 1 (reserve_amount still NULL)
	inc, err := store.CountIncompleteRows(ctx)
	if err != nil || inc != 1 {
		t.Fatalf("incomplete=%d err=%v want 1", inc, err)
	}

	// Real B enrich_only: tries to pass region="WRONG" (outside target_fields) — must NOT overwrite region
	act, err = store.UpsertRecordIngest(ctx, ek1Lower, map[string]any{
		"policy_number":  "COM-0000053",
		"region":         "WRONG",
		"reserve_amount": 1500.0,
		"adjuster":       "Ana",
	}, &docB, IngestOpts{
		AllowedFields: cfgB.AllowedFieldSet(schema),
		EnrichOnly:    true,
	})
	if err != nil || act != "updated" {
		t.Fatalf("real B: act=%q err=%v want updated", act, err)
	}

	rec, err := store.GetRecord(ctx, ek1, false)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if rec["region"] != "Norte" || rec["adjuster"] != "Ana" {
		t.Fatalf("cross-KB overwrite check failed: %#v", rec)
	}

	// Incomplete rows = 0 now
	inc, err = store.CountIncompleteRows(ctx)
	if err != nil || inc != 0 {
		t.Fatalf("incomplete after B=%d err=%v want 0", inc, err)
	}

	// Manual API edit on region locks override_fields; re-ingest of A must not overwrite
	if _, err := store.UpsertRecord(ctx, ek1, map[string]any{"region": "Sur"}, "api", nil, nil); err != nil {
		t.Fatalf("api override: %v", err)
	}
	_, err = store.UpsertRecordIngest(ctx, ek1, map[string]any{"policy_number": "COM-0000053", "insured_name": "Acme", "region": "Norte"}, &docA, IngestOpts{
		AllowedFields: cfgA.AllowedFieldSet(schema),
	})
	if err != nil {
		t.Fatalf("re-ingest A: %v", err)
	}
	rec, _ = store.GetRecord(ctx, ek1, false)
	if rec["region"] != "Sur" {
		t.Fatalf("override_fields violated: region=%v want Sur", rec["region"])
	}

	// Soft-deleted row must NOT be resurrected by enrich_only
	if err := store.SoftDelete(ctx, ek1); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	act, err = store.UpsertRecordIngest(ctx, ek1Lower, map[string]any{"reserve_amount": 2000.0}, &docB, IngestOpts{
		AllowedFields: cfgB.AllowedFieldSet(schema),
		EnrichOnly:    true,
	})
	if err != nil || act != "skipped_no_match" {
		t.Fatalf("enrich_only on soft-deleted: act=%q err=%v want skipped_no_match", act, err)
	}
}
