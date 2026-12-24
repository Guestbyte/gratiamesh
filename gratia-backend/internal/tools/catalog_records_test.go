package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/dataproducts"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func toolByName(t *testing.T, list []agents.Tool, name string) agents.Tool {
	t.Helper()
	for _, tl := range list {
		if tl.Name == name {
			return tl
		}
	}
	t.Fatalf("tool %s not registered", name)
	return agents.Tool{}
}

func toolNames(list []agents.Tool) []string {
	var out []string
	for _, tl := range list {
		out = append(out, tl.Name)
	}
	return out
}

func TestRecordToolsReadOnlyByDefault(t *testing.T) {
	deps := CatalogToolDeps{DataProductIDs: []uuid.UUID{uuid.New()}}
	if got := toolNames(RecordTools(deps)); !reflect.DeepEqual(got, []string{"list_records", "get_record", "aggregate_records"}) {
		t.Fatalf("default tools=%v", got)
	}
	deps.AllowRecordWrite = true
	if got := toolNames(RecordTools(deps)); !reflect.DeepEqual(got, []string{"list_records", "get_record", "aggregate_records", "upsert_record", "delete_record"}) {
		t.Fatalf("write tools=%v", got)
	}
	if RecordTools(CatalogToolDeps{AllowRecordWrite: true}) != nil {
		t.Fatal("no bound DPs must yield no record tools")
	}
}

func TestStringFilters(t *testing.T) {
	got := stringFilters(map[string]any{"policy_number": "COM-1", "n": float64(3), "ok": true, "nil": nil})
	if !reflect.DeepEqual(got, map[string]string{"policy_number": "COM-1", "n": "3", "ok": "true"}) {
		t.Fatalf("filters=%v", got)
	}
}

func TestRecordSchemaSummary(t *testing.T) {
	dp := db.GratiaDataProduct{AttributeSchema: []byte(`{"version":1,"natural_key":["policy_number"],"fields":[{"name":"policy_number","type":"text"},{"name":"premium","type":"numeric"}]}`)}
	if recordSchemaSummary(dp) != nil {
		t.Fatal("DP without records table must not expose record schema")
	}
	dp.RecordsRelation = pgtype.Text{String: "gratia_records.dp_x", Valid: true}
	got := recordSchemaSummary(dp)
	b, _ := json.Marshal(got)
	want := `{"columns":[{"name":"policy_number","type":"text"},{"name":"premium","type":"numeric"}],"has_records":true,"natural_key":["policy_number"]}`
	if string(b) != want {
		t.Fatalf("summary=%s", b)
	}
}

func TestRecordToolsQueryDB(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres unavailable")
	}
	defer pool.Close()
	prev := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = prev })
	q := db.New(pool)

	rel := "dp_tooltest_" + uuid.NewString()[:8]
	schema := []byte(`{"version":1,"natural_key":["policy_number"],"fields":[{"name":"policy_number","type":"text"},{"name":"holder","type":"text"},{"name":"status","type":"text"}]}`)
	parsed, _ := dataproducts.ParseAttributeSchema(schema)
	if err := dataproducts.CreateRecordsTable(ctx, pool, rel, parsed); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS gratia_records.%q`, rel))
	})
	store := dataproducts.RecordStore{Pool: pool, Relation: rel, Schema: parsed}
	for i := 1; i <= 25; i++ {
		st := "active"
		if i%5 == 0 {
			st = "cancelled"
		}
		if _, err := store.UpsertRecord(ctx, fmt.Sprintf("ek-%d", i), map[string]any{"policy_number": fmt.Sprintf("COM-%07d", i), "holder": fmt.Sprintf("Holder %d", i), "status": st}, "ingest", nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	dp, err := q.InsertDataProduct(ctx, db.InsertDataProductParams{
		Name: "toolq_" + uuid.NewString()[:8], DisplayName: "ToolQ", Version: "1.0.0", Status: "production",
		Kind: "entity", SourceType: "knowledge", SourceConfig: []byte("{}"), QualityRules: []byte("[]"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM gratia.data_products WHERE id=$1`, dp.ID) })
	if _, err := pool.Exec(ctx, `UPDATE gratia.data_products SET records_relation=$2, attribute_schema=$3 WHERE id=$1`, dp.ID, "gratia_records."+rel, schema); err != nil {
		t.Fatal(err)
	}
	deps := CatalogToolDeps{Queries: q, DataProductIDs: []uuid.UUID{dp.ID}}
	list := RecordTools(deps)
	run := func(name, args string) string {
		t.Helper()
		out, err := toolByName(t, list, name).Run(ctx, json.RawMessage(args))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return out
	}
	dpn := `"data_product":"` + dp.Name + `"`

	var res map[string]any
	_ = json.Unmarshal([]byte(run("list_records", "{"+dpn+"}")), &res)
	if res["total"] != float64(25) || res["count"] != float64(20) {
		t.Fatalf("default page=%v", res)
	}
	item := res["items"].([]any)[0].(map[string]any)
	if _, noisy := item["override_fields"]; noisy || item["policy_number"] == nil {
		t.Fatalf("item not compact: %v", item)
	}
	_ = json.Unmarshal([]byte(run("list_records", "{"+dpn+`,"limit":1}`)), &res)
	if res["total"] != float64(25) || res["count"] != float64(1) {
		t.Fatalf("limit 1 must not fake total: %v", res)
	}
	_ = json.Unmarshal([]byte(run("list_records", "{"+dpn+`,"filters":{"policy_number":"COM-0000023"}}`)), &res)
	if res["total"] != float64(1) || res["items"].([]any)[0].(map[string]any)["holder"] != "Holder 23" {
		t.Fatalf("filter=%v", res)
	}
	_ = json.Unmarshal([]byte(run("list_records", "{"+dpn+`,"offset":20,"fields":["holder"]}`)), &res)
	if res["count"] != float64(5) || res["offset"] != float64(20) {
		t.Fatalf("offset=%v", res)
	}
	if _, err := toolByName(t, list, "list_records").Run(ctx, json.RawMessage("{"+dpn+`,"filters":{"bogus":"x"}}`)); err == nil {
		t.Fatal("unknown filter must error")
	}

	out := run("get_record", "{"+dpn+`,"id":"com-0000023"}`)
	if !strings.Contains(out, `"found":true`) || !strings.Contains(out, "Holder 23") || strings.Contains(out, "created_at") {
		t.Fatalf("get by natural key=%s", out)
	}

	_ = json.Unmarshal([]byte(run("aggregate_records", "{"+dpn+"}")), &res)
	if res["value"] != float64(25) || res["op"] != "count" {
		t.Fatalf("count=%v", res)
	}
	_ = json.Unmarshal([]byte(run("aggregate_records", "{"+dpn+`,"group_by":"status"}`)), &res)
	if g := res["groups"].([]any); len(g) != 2 || g[0].(map[string]any)["group"] != "active" {
		t.Fatalf("group=%v", res)
	}

	out, err = CatalogTools(deps)[1].Run(ctx, json.RawMessage(`{}`))
	if err != nil || !strings.Contains(out, `"has_records":true`) || !strings.Contains(out, `"natural_key":["policy_number"]`) || !strings.Contains(out, `"name":"holder"`) {
		t.Fatalf("list_certified_objects=%s err=%v", out, err)
	}

	if _, err := q.UpdateDataProductQuality(ctx, db.UpdateDataProductQualityParams{ID: dp.ID, ValidationStatus: pgtype.Text{String: "failed", Valid: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.UpdateDataProductContractOps(ctx, db.UpdateDataProductContractOpsParams{ID: dp.ID, ConsumptionPolicy: pgtype.Text{String: "refuse", Valid: true}}); err != nil {
		t.Fatal(err)
	}
	if out := run("aggregate_records", "{"+dpn+"}"); !strings.Contains(out, `"code":"data_contract_failed"`) {
		t.Fatalf("aggregate must honor contract refusal: %s", out)
	}
}

func TestRecordToolsWritableDataProductIDs(t *testing.T) {
	dpWritable := uuid.New()
	dpReadOnly := uuid.New()
	deps := CatalogToolDeps{
		DataProductIDs:         []uuid.UUID{dpWritable, dpReadOnly},
		WritableDataProductIDs: map[uuid.UUID]bool{dpWritable: true},
	}
	got := toolNames(RecordTools(deps))
	want := []string{"list_records", "get_record", "aggregate_records", "upsert_record", "delete_record"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tools=%v want=%v", got, want)
	}
	if !canWriteDP(deps, dpWritable) || canWriteDP(deps, dpReadOnly) {
		t.Fatalf("canWriteDP mismatch: writable=%v readonly=%v", canWriteDP(deps, dpWritable), canWriteDP(deps, dpReadOnly))
	}
}
