package handlers

import (
	"strings"
	"testing"
)

func TestApplyProviderDisplayName(t *testing.T) {
	got, err := applyProviderDisplayName([]byte(`{"base_url":"https://x"}`), strPtr("  Lab  "))
	if err != nil {
		t.Fatal(err)
	}
	if providerDisplayName(got) != "Lab" || !strings.Contains(string(got), "base_url") {
		t.Fatalf("got %s", got)
	}

	cleared, err := applyProviderDisplayName(got, strPtr("  "))
	if err != nil {
		t.Fatal(err)
	}
	if providerDisplayName(cleared) != "" || !strings.Contains(string(cleared), "base_url") {
		t.Fatalf("cleared %s", cleared)
	}

	same, err := applyProviderDisplayName([]byte(`{"display_name":"keep"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	if providerDisplayName(same) != "keep" {
		t.Fatalf("nil display mutated config: %s", same)
	}
}

func strPtr(s string) *string { return &s }
