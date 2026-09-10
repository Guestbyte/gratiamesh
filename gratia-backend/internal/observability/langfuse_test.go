package observability

import (
	"testing"
)

func TestLangfuseOTLPConfigFromEnv(t *testing.T) {
	t.Setenv("LANGFUSE_ENABLED", "true")
	t.Setenv("LANGFUSE_PUBLIC_KEY", "pk-lf-test")
	t.Setenv("LANGFUSE_SECRET_KEY", "sk-lf-test")
	t.Setenv("LANGFUSE_BASE_URL", "https://langfuse.example.com")

	cfg := langfuseOTLPConfigFromEnv()
	if cfg == nil {
		t.Fatal("expected config")
	}
	if cfg.TracesURL != "https://langfuse.example.com/api/public/otel/v1/traces" {
		t.Fatalf("url = %q", cfg.TracesURL)
	}
	if cfg.Headers["Authorization"] == "" {
		t.Fatal("missing auth header")
	}
	if cfg.Headers["x-langfuse-ingestion-version"] != "4" {
		t.Fatalf("headers = %+v", cfg.Headers)
	}
}

func TestOTLPEndpointFromEnv(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://example.com/api/public/otel")
	if got := otlpTracesEndpointFromEnv(); got != "https://example.com/api/public/otel/v1/traces" {
		t.Fatalf("got %q", got)
	}
}

func TestParseOTLPHeadersFromEnv(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "Authorization=Basic abc123==,x-langfuse-ingestion-version=4")
	got := parseOTLPHeadersFromEnv()
	if got["Authorization"] != "Basic abc123==" {
		t.Fatalf("auth = %q", got["Authorization"])
	}
	if got["x-langfuse-ingestion-version"] != "4" {
		t.Fatalf("version = %q", got["x-langfuse-ingestion-version"])
	}
}
