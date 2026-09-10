package handlers

import (
	"encoding/json"
	"net/http"
	"os"

	"gratia/internal/build"
	"gratia/internal/db"
)

func Version(w http.ResponseWriter, r *http.Request) {
	version := os.Getenv("GRATIA_VERSION")
	if version == "" {
		version = os.Getenv("APP_VERSION")
	}
	if version == "" {
		version = build.Info()["version"]
	}
	info := build.Info()
	info["version"] = version
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(info)
}

func Ready(w http.ResponseWriter, r *http.Request) {
	out := map[string]string{"status": "ok"}
	if db.Pool == nil {
		out["status"] = "not_ready"
		out["reason"] = "database_not_connected"
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	if err := db.Pool.Ping(r.Context()); err != nil {
		out["status"] = "not_ready"
		out["reason"] = "database_unavailable"
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(out)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
