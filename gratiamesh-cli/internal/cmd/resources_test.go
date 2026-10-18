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
