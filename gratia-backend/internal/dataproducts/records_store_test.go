package dataproducts

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testRecordsPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("postgres: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		t.Skipf("ping: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}

func TestCreateRecordsTableAndOverrideMerge(t *testing.T) {
	pool := testRecordsPool(t)
	ctx := context.Background()
	rel := fmt.Sprintf("dp_test_%s", uuid.New().String()[:8])
	schema := AttributeSchema{
		Version:    1,
		PrimaryKey: []string{"external_key"},
		Fields: []AttributeField{
			{Name: "party_name", Type: "text"},
			{Name: "amount_eur", Type: "numeric"},
		},
	}
	if err := CreateRecordsTable(ctx, pool, rel, schema); err != nil {
		t.Fatalf("create table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS gratia_records.%q`, rel))
	})

	ok, err := RelationExists(ctx, pool, rel)
	if err != nil || !ok {
		t.Fatalf("relation exists: ok=%v err=%v", ok, err)
	}

	store := RecordStore{Pool: pool, Relation: rel, Schema: schema}
	row, err := store.UpsertRecord(ctx, "ek-1", map[string]any{"party_name": "Acme", "amount_eur": "10.5"}, "ingest", nil, nil)
	if err != nil {
		t.Fatalf("ingest insert: %v", err)
	}
	if row["party_name"] != "Acme" {
		t.Fatalf("party_name=%v", row["party_name"])
	}

	// API write locks override_fields.
	row, err = store.UpsertRecord(ctx, "ek-1", map[string]any{"party_name": "Acme Corp"}, "api", nil, nil)
	if err != nil {
		t.Fatalf("api update: %v", err)
	}
	ovs, _ := row["override_fields"].([]string)
	if len(ovs) == 0 {
		// pgx may decode text[] as []any
		if arr, ok := row["override_fields"].([]any); ok {
			for _, o := range arr {
				if s, ok := o.(string); ok {
					ovs = append(ovs, s)
				}
			}
		}
	}
	found := false
	for _, o := range ovs {
		if o == "party_name" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected party_name in override_fields, got %#v", row["override_fields"])
	}

	// Ingest must not overwrite locked column.
	row, err = store.UpsertRecord(ctx, "ek-1", map[string]any{"party_name": "INGEST_SHOULD_SKIP", "amount_eur": "99"}, "ingest", nil, nil)
	if err != nil {
		t.Fatalf("ingest skip: %v", err)
	}
	if fmt.Sprint(row["party_name"]) != "Acme Corp" {
		t.Fatalf("override ignored? party_name=%v", row["party_name"])
	}
	amt := fmt.Sprint(row["amount_eur"])
	if !strings.Contains(amt, "99") {
		t.Fatalf("amount_eur should update: %v", row["amount_eur"])
	}

	if err := store.SoftDelete(ctx, "ek-1"); err != nil {
		t.Fatalf("soft delete: %v", err)
	}
	_, err = store.GetRecord(ctx, "ek-1", false)
	if err != pgx.ErrNoRows {
		t.Fatalf("expected no rows after soft delete, err=%v", err)
	}
	row, err = store.GetRecord(ctx, "ek-1", true)
	if err != nil || row["deleted_at"] == nil {
		t.Fatalf("includeDeleted: err=%v deleted_at=%v", err, row["deleted_at"])
	}

	docID := uuid.New()
	_, err = store.UpsertRecord(ctx, "ek-2", map[string]any{"party_name": "Doc"}, "ingest", &docID, nil)
	if err != nil {
		t.Fatalf("doc insert: %v", err)
	}
	n, err := store.MarkSourceMissing(ctx, docID)
	if err != nil || n != 1 {
		t.Fatalf("mark missing: n=%d err=%v", n, err)
	}
	row, err = store.GetRecord(ctx, "ek-2", false)
	if err != nil {
		t.Fatalf("get ek-2: %v", err)
	}
	if row["source_missing"] != true {
		t.Fatalf("source_missing=%v", row["source_missing"])
	}
}

func TestAddAndDropColumn(t *testing.T) {
	pool := testRecordsPool(t)
	ctx := context.Background()
	rel := fmt.Sprintf("dp_ddl_%s", uuid.New().String()[:8])
	schema := AttributeSchema{
		Fields: []AttributeField{{Name: "title", Type: "text"}},
	}
	if err := CreateRecordsTable(ctx, pool, rel, schema); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS gratia_records.%q`, rel))
	})
	if err := AddColumn(ctx, pool, rel, "notes", "text"); err != nil {
		t.Fatalf("add: %v", err)
	}
	var typ string
	err := pool.QueryRow(ctx,
		`SELECT data_type FROM information_schema.columns
		 WHERE table_schema='gratia_records' AND table_name=$1 AND column_name='notes'`, rel).Scan(&typ)
	if err != nil || typ == "" {
		t.Fatalf("notes col: typ=%q err=%v", typ, err)
	}
	if err := DropColumn(ctx, pool, rel, "notes"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	err = pool.QueryRow(ctx,
		`SELECT 1 FROM information_schema.columns
		 WHERE table_schema='gratia_records' AND table_name=$1 AND column_name='notes'`, rel).Scan(new(int))
	if err != pgx.ErrNoRows {
		t.Fatalf("expected notes gone, err=%v", err)
	}
	// Warm path — table still usable.
	store := RecordStore{Pool: pool, Relation: rel, Schema: schema}
	if _, err := store.UpsertRecord(ctx, "x", map[string]any{"title": "t"}, "api", nil, nil); err != nil {
		t.Fatalf("upsert after ddl: %v", err)
	}
}
