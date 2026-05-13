package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
)

func Health(w http.ResponseWriter, r *http.Request) {
	out := map[string]string{"status": "ok"}
	if db.Pool == nil {
		out["db"] = "not_connected"
	} else if err := db.Pool.Ping(r.Context()); err != nil {
		out["db"] = "unavailable"
		out["db_error"] = err.Error()
	} else {
		out["db"] = "ok"
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}
