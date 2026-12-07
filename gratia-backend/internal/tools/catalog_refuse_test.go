package tools

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRecordToolsRefuseWhenContractFailed(t *testing.T) {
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
	q := db.New(pool)
	dp, err := q.InsertDataProduct(ctx, db.InsertDataProductParams{
		Name: "refuse_" + uuid.NewString()[:8], DisplayName: "Refuse", Version: "1.0.0", Status: "production",
		Kind: "entity", SourceType: "knowledge", SourceConfig: []byte("{}"), QualityRules: []byte("[]"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM gratia.data_products WHERE id=$1`, dp.ID) })
	if _, err := q.UpdateDataProductQuality(ctx, db.UpdateDataProductQualityParams{
		ID: dp.ID, ValidationStatus: pgtype.Text{String: "failed", Valid: true},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.UpdateDataProductContractOps(ctx, db.UpdateDataProductContractOpsParams{
		ID: dp.ID, ConsumptionPolicy: pgtype.Text{String: "refuse", Valid: true},
	}); err != nil {
		t.Fatal(err)
	}
	deps := CatalogToolDeps{Queries: q, DataProductIDs: []uuid.UUID{dp.ID}}
	for _, tool := range RecordTools(deps) {
		args := `{"data_product":"` + dp.Name + `","id":"x","values":{}}`
		out, err := tool.Run(ctx, json.RawMessage(args))
		if err != nil {
			t.Fatalf("%s: refusal must be a tool result, got error %v", tool.Name, err)
		}
		if !strings.Contains(out, `"code":"data_contract_failed"`) || !strings.Contains(out, `"ok":false`) {
			t.Fatalf("%s: %s", tool.Name, out)
		}
	}
	out, err := CatalogTools(deps)[1].Run(ctx, json.RawMessage(`{}`))
	if err != nil || !strings.Contains(out, `"refused"`) || !strings.Contains(out, `"count":0`) {
		t.Fatalf("list_certified_objects: %s err=%v", out, err)
	}
}
