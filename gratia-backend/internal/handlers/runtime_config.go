package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/llmgateway"
	"gratia/internal/runtimeconfig"
)

func bifrostBreakerApplicable(ctx context.Context) (bool, error) {
	if db.Pool == nil {
		return false, nil
	}
	return llmgateway.AnyProviderRequiresBifrost(ctx, db.New(db.Pool))
}

// GetRuntimeConfig returns the persisted global agent-run switch.
func GetRuntimeConfig(w http.ResponseWriter, r *http.Request) {
	cfg, err := runtimeconfig.Current(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "runtime configuration unavailable")
		return
	}
	out := map[string]any{"enabled": cfg.Enabled}
	if ok, err := bifrostBreakerApplicable(r.Context()); err == nil {
		out["bifrost_mirror_required"] = ok
	}
	writeJSON(w, http.StatusOK, out)
}

// PatchRuntimeConfig updates only the global execution switch.
func PatchRuntimeConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeStrictJSON(r, &req); err != nil || req.Enabled == nil {
		httpx.WriteError(w, http.StatusBadRequest, "enabled boolean is required")
		return
	}
	cfg, err := runtimeconfig.SetEnabled(r.Context(), *req.Enabled)
	if err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "runtime configuration unavailable")
		return
	}
	state := "disabled"
	if cfg.Enabled {
		state = "enabled"
	}
	audit.Record(r.Context(), db.New(db.Pool), audit.Event{
		Action: "runtime_config.update", ResourceType: "runtime_config", ResourceID: "global",
		ResourceName: "Agent execution", Summary: "Global agent execution switch set to " + state,
		Detail: map[string]interface{}{"enabled": cfg.Enabled},
	})
	writeJSON(w, http.StatusOK, cfg)
}

// GetBifrostBreakerConfig returns the persisted breaker policy.
func GetBifrostBreakerConfig(w http.ResponseWriter, r *http.Request) {
	if db.Pool == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "settings unavailable")
		return
	}
	applicable, err := bifrostBreakerApplicable(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "settings unavailable")
		return
	}
	if !applicable {
		writeJSON(w, http.StatusOK, breakerConfigResponse(llmgateway.DefaultCircuitBreakerConfig(), false))
		return
	}
	var raw []byte
	if err := db.Pool.QueryRow(r.Context(), `SELECT bifrost_breaker_config FROM gratia.app_settings LIMIT 1`).Scan(&raw); err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "settings unavailable")
		return
	}
	cfg, err := llmgateway.ParseCircuitBreakerConfig(raw)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "invalid Bifrost breaker configuration")
		return
	}
	writeJSON(w, http.StatusOK, breakerConfigResponse(cfg, true))
}

// PatchBifrostBreakerConfig persists and activates the Bifrost breaker policy.
func PatchBifrostBreakerConfig(w http.ResponseWriter, r *http.Request) {
	applicable, err := bifrostBreakerApplicable(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "settings unavailable")
		return
	}
	if !applicable {
		httpx.WriteError(w, http.StatusConflict, "Bifrost circuit breaker does not apply: no enabled provider uses upstream=bifrost")
		return
	}
	var req struct {
		Enabled          *bool `json:"enabled"`
		FailureThreshold *int  `json:"failure_threshold"`
		OpenTimeoutSec   *int  `json:"open_timeout_seconds"`
	}
	if err := decodeStrictJSON(r, &req); err != nil || req.Enabled == nil || req.FailureThreshold == nil || req.OpenTimeoutSec == nil {
		httpx.WriteError(w, http.StatusBadRequest, "enabled, failure_threshold, and open_timeout_seconds are required")
		return
	}
	cfg := llmgateway.NormalizeCircuitBreakerConfig(llmgateway.CircuitBreakerConfig{
		Enabled: *req.Enabled, FailureThreshold: *req.FailureThreshold,
		OpenTimeout: time.Duration(*req.OpenTimeoutSec) * time.Second,
	})
	raw, err := llmgateway.MarshalCircuitBreakerConfig(cfg)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid Bifrost breaker configuration")
		return
	}
	if db.Pool == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "settings unavailable")
		return
	}
	var saved []byte
	err = db.Pool.QueryRow(r.Context(), `
		UPDATE gratia.app_settings
		SET bifrost_breaker_config = $1::jsonb, updated_at = now()
		RETURNING bifrost_breaker_config`, raw).Scan(&saved)
	if err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "settings unavailable")
		return
	}
	canonical, err := llmgateway.ParseCircuitBreakerConfig(saved)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "saved Bifrost breaker configuration is invalid")
		return
	}
	llmgateway.ConfigureBifrostCircuitBreaker(canonical)
	audit.Record(r.Context(), db.New(db.Pool), audit.Event{
		Action: "llmgateway.breaker.update", ResourceType: "bifrost_breaker_config", ResourceID: "global",
		ResourceName: "Bifrost circuit breaker", Summary: "Bifrost circuit breaker policy updated",
		Detail: map[string]interface{}{
			"enabled": canonical.Enabled, "failure_threshold": canonical.FailureThreshold,
			"open_timeout_seconds": int(canonical.OpenTimeout / time.Second),
		},
	})
	writeJSON(w, http.StatusOK, breakerConfigResponse(canonical, true))
}

func breakerConfigResponse(cfg llmgateway.CircuitBreakerConfig, applicable bool) map[string]any {
	return map[string]any{
		"applicable":           applicable,
		"enabled":              cfg.Enabled,
		"failure_threshold":    cfg.FailureThreshold,
		"open_timeout_seconds": int(cfg.OpenTimeout / time.Second),
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func decodeStrictJSON(r *http.Request, value any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	return nil
}
