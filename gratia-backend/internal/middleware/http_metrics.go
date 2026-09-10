package middleware

import (
	"net/http"
	"strings"
	"time"

	"gratia/internal/metrics"

	"github.com/go-chi/chi/v5"
)

// HTTPMetrics records gratia_http_requests_total and gratia_http_duration_seconds.
func HTTPMetrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if skipHTTPMetrics(r) {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		path := chiRoutePattern(r)
		metrics.ObserveHTTP(r.Method, path, rec.status, time.Since(start))
	})
}

func chiRoutePattern(r *http.Request) string {
	if rc := chi.RouteContext(r.Context()); rc != nil {
		if p := strings.TrimSpace(rc.RoutePattern()); p != "" {
			return p
		}
	}
	return r.URL.Path
}

func skipHTTPMetrics(r *http.Request) bool {
	p := r.URL.Path
	switch {
	case p == "/metrics", p == "/health", p == "/livez", p == "/readyz":
		return true
	case strings.HasPrefix(p, "/assets/"), strings.HasPrefix(p, "/_astro/"):
		return true
	default:
		return false
	}
}
