package dataagent

import (
	"encoding/json"
	"net/http"
	"time"
)

// HealthStatus is what /healthz returns. Status is one of
// "ready" / "loading" / "empty". The HTTP code is 200 for ready, 503
// otherwise. The body is always JSON so probes and humans can read it.
type HealthStatus struct {
	Status     string `json:"status"`
	Agents     int    `json:"agents"`
	Hardening  bool   `json:"hardeningApplied"`
	BootedAt   string `json:"bootedAt,omitempty"`
	LastError  string `json:"lastError,omitempty"`
}

// Healthz returns an http.HandlerFunc suitable to mount at /healthz
// (or any path) on the API/worker pod. The handler reads from r
// (the registry) and reports ready when at least one agent is loaded
// AND the registry is marked booted (SetBooted was called).
func Healthz(r *Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		status := HealthStatus{
			Agents:    r.Len(),
			BootedAt:  r.BootedAt().Format(time.RFC3339),
		}
		if !r.IsBooted() {
			status.Status = "loading"
			status.LastError = r.LastError()
			writeJSON(w, http.StatusServiceUnavailable, status)
			return
		}
		if r.Len() == 0 {
			// No data agents configured yet: still ready, but empty.
			status.Status = "empty"
			writeJSON(w, http.StatusOK, status)
			return
		}
		status.Status = "ready"
		writeJSON(w, http.StatusOK, status)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
