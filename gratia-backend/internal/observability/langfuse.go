package observability

import (
	"encoding/base64"
	"os"
	"strings"
)

type langfuseOTLPConfig struct {
	TracesURL string
	Headers   map[string]string
}

func langfuseOTLPConfigFromEnv() *langfuseOTLPConfig {
	if strings.EqualFold(os.Getenv("LANGFUSE_ENABLED"), "false") {
		return nil
	}
	publicKey := strings.TrimSpace(os.Getenv("LANGFUSE_PUBLIC_KEY"))
	secretKey := strings.TrimSpace(os.Getenv("LANGFUSE_SECRET_KEY"))
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("LANGFUSE_BASE_URL")), "/")
	if publicKey == "" || secretKey == "" || baseURL == "" {
		return nil
	}
	auth := base64.StdEncoding.EncodeToString([]byte(publicKey + ":" + secretKey))
	return &langfuseOTLPConfig{
		TracesURL: baseURL + "/api/public/otel/v1/traces",
		Headers: map[string]string{
			"Authorization":                "Basic " + auth,
			"x-langfuse-ingestion-version": "4",
		},
	}
}

func otlpTracesEndpointFromEnv() string {
	if v := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT")); v != "" {
		return v
	}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")), "/")
	if base == "" {
		return ""
	}
	if strings.HasSuffix(base, "/v1/traces") {
		return base
	}
	return base + "/v1/traces"
}
