package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestCatalogToolsNilWithoutBindings(t *testing.T) {
	if tools := CatalogTools(CatalogToolDeps{}); tools != nil {
		t.Fatalf("expected nil tools, got %d", len(tools))
	}
}

func TestLookupDefinitionRequiresTerm(t *testing.T) {
	deps := CatalogToolDeps{
		Queries:     nil,
		GlossaryIDs: []uuid.UUID{uuid.New()},
	}
	tools := CatalogTools(deps)
	if len(tools) != 2 {
		t.Fatalf("expected 2 tools, got %d", len(tools))
	}
	lookup := tools[0]
	if lookup.Name != "lookup_definition" {
		t.Fatalf("first tool = %s", lookup.Name)
	}
	// Queries nil will fail on DB call only when glossary bound and term set —
	// empty term should fail before DB.
	_, err := lookup.Run(context.Background(), json.RawMessage(`{"term":"  "}`))
	if err == nil {
		t.Fatal("expected error for empty term")
	}
}

func TestLookupDefinitionNoGlossaryBound(t *testing.T) {
	deps := CatalogToolDeps{
		Queries:        nil,
		DataProductIDs: []uuid.UUID{uuid.New()},
	}
	tools := CatalogTools(deps)
	out, err := tools[0].Run(context.Background(), json.RawMessage(`{"term":"GMV"}`))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	if m["found"] != false {
		t.Fatalf("expected found=false, got %v", m)
	}
	if m["reason"] != "no_glossary_bound" {
		t.Fatalf("reason=%v", m["reason"])
	}
}

func TestMetricContractMapAndAnchors(t *testing.T) {
	dp := db.GratiaDataProduct{
		Name:   "gmv_paid_q1",
		Kind:   "metric",
		Status: "production",
		Formula: pgtype.Text{String: "SUM(line_amount_eur) WHERE status=paid", Valid: true},
		Grain:   pgtype.Text{String: "one row per quarter", Valid: true},
		Anchors: []byte(`["entity_order","entity_customer"]`),
		OwnerFunction: pgtype.Text{String: "Finance", Valid: true},
	}
	m := metricContractMap(dp)
	if m == nil {
		t.Fatal("expected metric contract map")
	}
	if m["formula"] != dp.Formula.String || m["grain"] != dp.Grain.String {
		t.Fatalf("contract=%v", m)
	}
	anchors, ok := m["anchors"].([]any)
	if !ok || len(anchors) != 2 {
		t.Fatalf("anchors=%v", m["anchors"])
	}
	dp.Status = "in_review"
	if metricContractMap(dp) != nil {
		t.Fatal("non-production metric must not expose contract")
	}
}

func TestContractRefusal(t *testing.T) {
	dp := db.GratiaDataProduct{Name: "sales", ValidationStatus: "failed", ConsumptionPolicy: "refuse"}
	out, refused := contractRefusal(dp, "list_records")
	if !refused {
		t.Fatal("expected refusal")
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	if m["ok"] != false || m["error"].(map[string]any)["code"] != "data_contract_failed" {
		t.Fatalf("payload=%v", m)
	}
	dp.ConsumptionPolicy = "warn"
	if _, refused := contractRefusal(dp, "list_records"); refused {
		t.Fatal("warn must not refuse")
	}
	dp.ConsumptionPolicy, dp.ValidationStatus = "refuse", "degraded"
	if _, refused := contractRefusal(dp, "list_records"); refused {
		t.Fatal("degraded must not refuse")
	}
}

func TestListCertifiedObjectsAnnouncesTabularKind(t *testing.T) {
	tool := listCertifiedObjectsTool(CatalogToolDeps{DataProductIDs: []uuid.UUID{uuid.New()}})
	kind, _ := tool.Parameters["properties"].(map[string]interface{})["kind"].(map[string]interface{})
	for _, k := range []string{"tabular", "document"} {
		if !strings.Contains(tool.Description, k) || !strings.Contains(fmt.Sprint(kind["description"]), k) {
			t.Fatalf("list_certified_objects does not announce kind %q: %s / %v", k, tool.Description, kind["description"])
		}
	}
}
