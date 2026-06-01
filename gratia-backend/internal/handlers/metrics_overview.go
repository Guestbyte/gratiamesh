package handlers

import (
	"encoding/json"
	"net/http"
	"os"

	"gratia/internal/db"
	"gratia/internal/metrics"
)

// MetricsOverview returns the consolidated dashboard payload.
//
// This handler is pure transport: it resolves the deployment version,
// gathers the dependency health probes, converts them to the metrics
// package shape, and delegates the actual aggregation to metrics.BuildOverview.
// All counters, chat windows, and top-tables logic live in internal/metrics/.
func MetricsOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	version := os.Getenv("GRATIA_VERSION")
	if version == "" {
		version = os.Getenv("APP_VERSION")
	}
	if version == "" {
		version = "dev"
	}

	rawHealth := collectHealthComponents(ctx)
	health := make(map[string]metrics.HealthComponent, len(rawHealth))
	for k, v := range rawHealth {
		health[k] = metrics.HealthComponent(v)
	}

	out := metrics.BuildOverview(ctx, queries, version, health)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
