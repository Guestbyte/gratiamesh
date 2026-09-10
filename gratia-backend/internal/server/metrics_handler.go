package server

import (
	"net/http"
	"os"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/handlers"
)

// newMetricsHandler serves Prometheus text: scrape token OR metrics.view.
func newMetricsHandler(deps routeDeps) http.Handler {
	secured := deps.withPerm("metrics.view")(http.HandlerFunc(handlers.Metrics))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth.ScrapeTokenAuthorized(r) {
			handlers.Metrics(w, r)
			return
		}
		secured.ServeHTTP(w, r)
	})
}

// metricsListenAddr returns the worker metrics bind address (default :9091).
func metricsListenAddr() string {
	port := strings.TrimSpace(os.Getenv("METRICS_PORT"))
	if port == "" {
		port = "9091"
	}
	if strings.HasPrefix(port, ":") {
		return port
	}
	return ":" + port
}
