package llmgateway

import (
	"testing"

	"gratia/internal/db"
)

func TestValidateProviderUpstream(t *testing.T) {
	if err := ValidateProviderUpstream("openrouter", UpstreamDirect); err != nil {
		t.Fatalf("openrouter direct: %v", err)
	}
	if err := ValidateProviderUpstream("openai", UpstreamDirect); err == nil {
		t.Fatal("expected openai direct to fail")
	}
	if err := ValidateProviderUpstream("azure", UpstreamBifrost); err != nil {
		t.Fatalf("azure bifrost: %v", err)
	}
}

func TestDirectUpstreamModelID_noDoublePrefix(t *testing.T) {
	got := directUpstreamModelID("openrouter", "openrouter/openai/gpt-4o")
	want := "openai/gpt-4o"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	got = directUpstreamModelID("openrouter", "openai/gpt-4o")
	if got != "openai/gpt-4o" {
		t.Fatalf("got %q", got)
	}
}

func TestBifrostModelID_unchanged(t *testing.T) {
	got := BifrostModelID("openrouter", "openai/gpt-4o")
	if got != "openrouter/openai/gpt-4o" {
		t.Fatalf("got %q", got)
	}
}

func TestNormalizeUpstream(t *testing.T) {
	if normalizeUpstream("") != UpstreamBifrost {
		t.Fatal("empty should default bifrost")
	}
	if normalizeUpstream("direct") != UpstreamDirect {
		t.Fatal("direct")
	}
}

func TestOpenRouterDirectBase_default(t *testing.T) {
	base := openRouterDirectBase(db.GratiaLLMProvider{Kind: "openrouter", Config: []byte("{}")})
	if base != "https://openrouter.ai/api" {
		t.Fatalf("base=%q", base)
	}
}
