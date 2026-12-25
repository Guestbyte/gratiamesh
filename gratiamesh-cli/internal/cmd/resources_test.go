package cmd

import "testing"

func TestLookupLLMProvidersResource(t *testing.T) {
	spec, err := lookupResource("llm-providers")
	if err != nil {
		t.Fatal(err)
	}
	if spec.ListPath != "/api/v1/llm/providers" {
		t.Fatalf("path=%q", spec.ListPath)
	}
	spec, err = lookupResource("llmproviders")
	if err != nil {
		t.Fatal(err)
	}
	if spec.ListPath != "/api/v1/llm/providers" {
		t.Fatalf("alias path=%q", spec.ListPath)
	}
}

func TestLookupConnectionsAndSQLIngest(t *testing.T) {
	spec, err := lookupResource("connections")
	if err != nil {
		t.Fatal(err)
	}
	if spec.ListPath != "/api/v1/datasources" {
		t.Fatalf("connections path=%q", spec.ListPath)
	}
	spec, err = lookupResource("sql-ingest")
	if err != nil {
		t.Fatal(err)
	}
	if spec.ListPath != "/api/v1/data-retrievers" {
		t.Fatalf("sql-ingest path=%q", spec.ListPath)
	}
}

func TestLookupGlossaryResource(t *testing.T) {
	for _, alias := range []string{"glossary", "glossaries"} {
		spec, err := lookupResource(alias)
		if err != nil {
			t.Fatalf("%s: %v", alias, err)
		}
		if spec.ListPath != "/api/v1/knowledge/catalog/glossary?status=all" {
			t.Fatalf("listPath=%q", spec.ListPath)
		}
		if spec.createPath() != "/api/v1/knowledge/catalog/glossary" {
			t.Fatalf("createPath=%q", spec.createPath())
		}
		if spec.idPath("abc") != "/api/v1/knowledge/catalog/glossary/abc" {
			t.Fatalf("idPath=%q", spec.idPath("abc"))
		}
		if spec.updateMethod() != "PATCH" {
			t.Fatalf("updateMethod=%q", spec.updateMethod())
		}
	}
}
