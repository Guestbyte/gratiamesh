// Package runtimeconfig owns the persisted global execution kill switch.
package runtimeconfig

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gratia/internal/db"
)

var (
	ErrExecutionDisabled  = errors.New("agent execution is disabled")
	ErrRuntimeUnavailable = errors.New("runtime configuration unavailable")
)

type Config struct {
	Enabled bool `json:"enabled"`
}

// ParseEnabled rejects missing or malformed settings so callers can fail closed.
func ParseEnabled(raw []byte) (bool, error) {
	var cfg struct {
		Enabled *bool `json:"enabled"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return false, fmt.Errorf("decode runtime config: %w", err)
	}
	if cfg.Enabled == nil {
		return false, errors.New("runtime config is missing enabled")
	}
	return *cfg.Enabled, nil
}

// Current loads the persisted switch. A missing pool, query error, or invalid
// JSON is treated as unavailable, never as permission to execute.
func Current(ctx context.Context) (Config, error) {
	if db.Pool == nil {
		return Config{}, ErrRuntimeUnavailable
	}
	var raw []byte
	if err := db.Pool.QueryRow(ctx, `SELECT runtime_config FROM gratia.app_settings LIMIT 1`).Scan(&raw); err != nil {
		return Config{}, fmt.Errorf("%w: %v", ErrRuntimeUnavailable, err)
	}
	enabled, err := ParseEnabled(raw)
	if err != nil {
		return Config{}, fmt.Errorf("%w: %v", ErrRuntimeUnavailable, err)
	}
	return Config{Enabled: enabled}, nil
}

// Check permits execution only when the persisted switch is explicitly on.
func Check(ctx context.Context) error {
	cfg, err := Current(ctx)
	if err != nil {
		return err
	}
	return CheckEnabled(cfg.Enabled)
}

// CheckEnabled is the fail-closed decision used by the persisted-config guard.
func CheckEnabled(enabled bool) error {
	if !enabled {
		return ErrExecutionDisabled
	}
	return nil
}

// SetEnabled persists a switch update and returns the canonical setting.
func SetEnabled(ctx context.Context, enabled bool) (Config, error) {
	if db.Pool == nil {
		return Config{}, ErrRuntimeUnavailable
	}
	var raw []byte
	err := db.Pool.QueryRow(ctx, `
		UPDATE gratia.app_settings
		SET runtime_config = jsonb_set(COALESCE(runtime_config, '{"enabled":true}'::jsonb), '{enabled}', to_jsonb($1::boolean), true),
		    updated_at = now()
		RETURNING runtime_config`, enabled).Scan(&raw)
	if err != nil {
		return Config{}, fmt.Errorf("%w: %v", ErrRuntimeUnavailable, err)
	}
	parsed, err := ParseEnabled(raw)
	if err != nil {
		return Config{}, fmt.Errorf("%w: %v", ErrRuntimeUnavailable, err)
	}
	return Config{Enabled: parsed}, nil
}
