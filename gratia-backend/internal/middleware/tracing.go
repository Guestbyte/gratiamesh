package middleware

import (
	"net/http"
	"strings"
)

var traceExcludedExact = []string{
	"/health",
	"/livez",
	"/api/v1/footer/status",
	"/api/v1/auth/me",
	"/v1/chat/completions",
}

var traceExcludedPrefix = []string{
	"/api/v1/admin/background-jobs",
	"/api/v1/branding",
	"/api/v1/llm",
}

// Prefixes whose HTTP spans are owned by handlers (agent/playground /run creates
// the LangSmith root span with thread_id). List/CRUD under these prefixes are
// also skipped here to avoid noisy empty traces.
var traceExcludedPrefixDeep = []string{
	"/api/v1/playground/sessions",
	"/api/v1/agents",
}

// ShouldTraceHTTPRequest reports whether HTTP middleware should create a span for r.
// GETs are skipped by default (UI polling drowns agent/LLM traces in LangSmith).
func ShouldTraceHTTPRequest(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return false
	}
	path := r.URL.Path
	for _, p := range traceExcludedExact {
		if path == p {
			return false
		}
	}
	for _, p := range traceExcludedPrefix {
		if path == p || strings.HasPrefix(path, p+"/") {
			return false
		}
	}
	for _, p := range traceExcludedPrefixDeep {
		if path == p || strings.HasPrefix(path, p+"/") {
			return false
		}
	}
	return true
}
