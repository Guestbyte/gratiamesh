package observability

import (
	"os"
	"strings"
)

// langsmithOTLPConfigFromEnv builds OTLP export settings for LangSmith when
// LANGSMITH_TRACING is enabled (default true if API key is set) and
// LANGSMITH_API_KEY is present. Endpoint defaults to the US SaaS API.
//
// Platform vars (from LangSmith UI):
//
//	LANGSMITH_TRACING=true
//	LANGSMITH_ENDPOINT=https://api.smith.langchain.com
//	LANGSMITH_API_KEY=lsv2_pt_...
//	LANGSMITH_PROJECT=my-project
func langsmithOTLPConfigFromEnv() *otlpExporterConfig {
	key := strings.TrimSpace(os.Getenv("LANGSMITH_API_KEY"))
	if key == "" {
		return nil
	}
	tracing := strings.TrimSpace(os.Getenv("LANGSMITH_TRACING"))
	if tracing == "" {
		tracing = "true"
	}
	if strings.EqualFold(tracing, "false") || tracing == "0" || strings.EqualFold(tracing, "no") {
		return nil
	}

	endpoint := strings.TrimRight(strings.TrimSpace(os.Getenv("LANGSMITH_ENDPOINT")), "/")
	if endpoint == "" {
		endpoint = "https://api.smith.langchain.com"
	}
	tracesURL := langsmithTracesURL(endpoint)

	headers := map[string]string{
		"x-api-key": key,
	}
	if project := langsmithProjectFromEnv(); project != "" {
		headers["Langsmith-Project"] = project
	}
	return &otlpExporterConfig{
		Backend:   "langsmith",
		TracesURL: tracesURL,
		Headers:   headers,
	}
}

func langsmithTracesURL(endpoint string) string {
	e := strings.TrimRight(endpoint, "/")
	switch {
	case strings.HasSuffix(e, "/otel/v1/traces"):
		return e
	case strings.HasSuffix(e, "/otel"):
		return e + "/v1/traces"
	case strings.HasSuffix(e, "/api/v1"):
		// Self-hosted LangSmith often uses /api/v1 as base.
		return e + "/otel/v1/traces"
	default:
		return e + "/otel/v1/traces"
	}
}

func langsmithProjectFromEnv() string {
	p := strings.TrimSpace(os.Getenv("LANGSMITH_PROJECT"))
	return strings.Trim(p, `"'`)
}

// LangSmithConfigured reports whether LangSmith OTLP export is active from env.
func LangSmithConfigured() bool {
	return langsmithOTLPConfigFromEnv() != nil
}

// LangSmithStatus is a lightweight footer/health view of LangSmith config.
type LangSmithStatus struct {
	Connected bool   `json:"connected"`
	Project   string `json:"project,omitempty"`
	Endpoint  string `json:"endpoint,omitempty"`
}

// CheckLangSmith returns status when tracing is configured (no remote probe;
// export success is verified in the LangSmith UI after traffic).
func CheckLangSmith() *LangSmithStatus {
	cfg := langsmithOTLPConfigFromEnv()
	if cfg == nil {
		return nil
	}
	return &LangSmithStatus{
		Connected: true,
		Project:   langsmithProjectFromEnv(),
		Endpoint:  strings.TrimSpace(os.Getenv("LANGSMITH_ENDPOINT")),
	}
}
