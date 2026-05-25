package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"gratia/internal/db"
)

func Health(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := map[string]interface{}{"status": "ok"}

	// Database
	if db.Pool == nil {
		out["db"] = "not_connected"
		out["status"] = "degraded"
	} else if err := db.Pool.Ping(ctx); err != nil {
		out["db"] = "unavailable"
		out["db_error"] = err.Error()
		out["status"] = "degraded"
	} else {
		out["db"] = "ok"
	}

	// Bifrost
	bifrostStart := time.Now()
	bifrostResp, bifrostErr := bifrostAPI(http.MethodGet, "/v1/models", nil)
	if bifrostErr != nil {
		out["bifrost"] = "error"
		out["bifrost_error"] = bifrostErr.Error()
		out["status"] = "degraded"
	} else {
		bifrostResp.Body.Close()
		if bifrostResp.StatusCode >= 200 && bifrostResp.StatusCode < 300 {
			out["bifrost"] = "ok"
			out["bifrost_latency_ms"] = time.Since(bifrostStart).Milliseconds()
		} else {
			out["bifrost"] = "error"
			out["bifrost_error"] = bifrostResp.Status
			out["status"] = "degraded"
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
