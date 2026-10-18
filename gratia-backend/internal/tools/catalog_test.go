package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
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
