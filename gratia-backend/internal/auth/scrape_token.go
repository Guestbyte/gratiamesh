package auth

import (
	"crypto/subtle"
	"net/http"
	"os"
	"strings"
)

// EnvMetricsScrapeToken is the dedicated Bearer for Prometheus scrape of /metrics.
// Prefer this over a user API key so Helm can inject a Secret without DB bootstrap.
const EnvMetricsScrapeToken = "GRATIA_METRICS_SCRAPE_TOKEN"

// ScrapeTokenAuthorized reports whether Authorization Bearer matches the scrape token.
// Empty env → never authorized via this path (fall through to session/API key + RBAC).
func ScrapeTokenAuthorized(r *http.Request) bool {
	want := strings.TrimSpace(os.Getenv(EnvMetricsScrapeToken))
	if want == "" {
		return false
	}
	got := extractBearerToken(r)
	if got == "" {
		return false
	}
	if len(got) != len(want) {
		// Length mismatch: still compare against want to reduce timing leaks of length.
		_ = subtle.ConstantTimeCompare([]byte(want), []byte(want))
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func extractBearerToken(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if h == "" {
		return ""
	}
	const prefix = "Bearer "
	if len(h) < len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}
