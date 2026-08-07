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

// Prefixes skipped except paths ending in /run (agent or playground execution).
var traceExcludedPrefixExceptRun = []string{
	"/api/v1/playground/sessions",
	"/api/v1/agents",
}

// ShouldTraceHTTPRequest reports whether HTTP middleware should create a span for r.
func ShouldTraceHTTPRequest(r *http.Request) bool {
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
	for _, p := range traceExcludedPrefixExceptRun {
		if path == p || strings.HasPrefix(path, p+"/") {
			return strings.HasSuffix(path, "/run")
		}
	}
	return true
}
