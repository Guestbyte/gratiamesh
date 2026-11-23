package observability

import (
	"testing"
)

func TestLangsmithOTLPConfigFromEnv(t *testing.T) {
	t.Setenv("LANGSMITH_TRACING", "true")
	t.Setenv("LANGSMITH_API_KEY", "lsv2_pt_test")
	t.Setenv("LANGSMITH_ENDPOINT", "https://api.smith.langchain.com")
	t.Setenv("LANGSMITH_PROJECT", `"pr-glossy-gravel-46"`)

	cfg := langsmithOTLPConfigFromEnv()
	if cfg == nil {
		t.Fatal("expected config")
	}
	if cfg.Backend != "langsmith" {
		t.Fatalf("backend=%q", cfg.Backend)
	}
	wantURL := "https://api.smith.langchain.com/otel/v1/traces"
	if cfg.TracesURL != wantURL {
		t.Fatalf("url=%q want %q", cfg.TracesURL, wantURL)
	}
	if cfg.Headers["x-api-key"] != "lsv2_pt_test" {
		t.Fatalf("api key header missing: %+v", cfg.Headers)
	}
	if cfg.Headers["Langsmith-Project"] != "pr-glossy-gravel-46" {
		t.Fatalf("project=%q", cfg.Headers["Langsmith-Project"])
	}
}

func TestLangsmithOTLPConfigDisabled(t *testing.T) {
	t.Setenv("LANGSMITH_TRACING", "false")
	t.Setenv("LANGSMITH_API_KEY", "lsv2_pt_test")
	if cfg := langsmithOTLPConfigFromEnv(); cfg != nil {
		t.Fatal("expected nil when tracing disabled")
	}
}

func TestLangsmithTracesURL(t *testing.T) {
	cases := map[string]string{
		"https://api.smith.langchain.com":                "https://api.smith.langchain.com/otel/v1/traces",
		"https://api.smith.langchain.com/otel":           "https://api.smith.langchain.com/otel/v1/traces",
		"https://eu.api.smith.langchain.com":             "https://eu.api.smith.langchain.com/otel/v1/traces",
		"https://company.example/api/v1":                 "https://company.example/api/v1/otel/v1/traces",
		"https://api.smith.langchain.com/otel/v1/traces": "https://api.smith.langchain.com/otel/v1/traces",
	}
	for in, want := range cases {
		if got := langsmithTracesURL(in); got != want {
			t.Fatalf("%s → %q want %q", in, got, want)
		}
	}
}
