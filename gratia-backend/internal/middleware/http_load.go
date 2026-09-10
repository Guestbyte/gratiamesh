package middleware

import (
	"net/http"
	"strings"
	"time"

	"gratia/internal/autoscaling"

	chimw "github.com/go-chi/chi/v5/middleware"
)

var httpLoadSkipPrefixes = []string{
	"/health",
	"/livez",
	"/metrics",
	"/api/v1/ready",
	"/api/v1/footer/status",
	"/docs",
	"/openapi.json",
	"/_astro",
	"/favicon",
}

// HTTPLoadSampler records request latency/status for the internal API autoscaler.
func HTTPLoadSampler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if shouldSkipHTTPLoad(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		ww := chimw.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		autoscaling.DefaultHTTPLoad.Observe(ww.Status(), time.Since(start))
	})
}

func shouldSkipHTTPLoad(path string) bool {
	for _, p := range httpLoadSkipPrefixes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	// Static UI assets under /lib and /v2 without API.
	if strings.HasPrefix(path, "/lib/") {
		return true
	}
	return false
}
