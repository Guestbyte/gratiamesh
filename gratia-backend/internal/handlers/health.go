package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/storage"
)

func Livez(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func Health(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	out := map[string]interface{}{"status": "ok"}

	// Database — status labels only (no raw error strings; H8).
	if db.Pool == nil {
		out["db"] = "not_connected"
		out["status"] = "degraded"
	} else if err := db.Pool.Ping(ctx); err != nil {
		out["db"] = "unavailable"
		out["status"] = "degraded"
	} else {
		out["db"] = "ok"
	}

	// Object storage (SeaweedFS / S3) — live HeadBucket probe
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	st, detail, lat := storage.Probe(probeCtx)
	cancel()
	out["storage"] = st
	if st == "ok" && detail != "" {
		// Endpoint/bucket label is useful for ops; omit error payloads.
		out["storage_detail"] = detail
	}
	if lat > 0 {
		out["storage_latency_ms"] = lat
	}
	if st == "unavailable" {
		out["status"] = "degraded"
	}

	// Bifrost — only when at least one provider uses the bifrost route.
	needBifrost := true
	if db.Pool != nil {
		queries := db.New(db.Pool)
		if ok, berr := llmgateway.AnyProviderRequiresBifrost(ctx, queries); berr == nil {
			needBifrost = ok
		}
	}
	if needBifrost {
		bifrostStart := time.Now()
		bifrostResp, bifrostErr := bifrostAPI(http.MethodGet, "/v1/models", nil)
		if bifrostErr != nil {
			out["bifrost"] = "error"
			out["status"] = "degraded"
		} else {
			bifrostResp.Body.Close()
			if bifrostResp.StatusCode >= 200 && bifrostResp.StatusCode < 300 {
				out["bifrost"] = "ok"
				out["bifrost_latency_ms"] = time.Since(bifrostStart).Milliseconds()
			} else {
				out["bifrost"] = "error"
				out["status"] = "degraded"
			}
		}
	} else {
		out["bifrost"] = "skipped"
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
