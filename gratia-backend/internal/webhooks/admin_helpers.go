package webhooks

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"gratia/internal/ssrf"
)

// Admin helpers shared between the REST admin handlers (internal/handlers)
// and the platform assistant tools (internal/tools/platform). Both sides
// used to carry near-identical copies; these are the single source of truth.
// Errors are plain fmt.Errorf values — callers only read err.Error().

// MergeActionConfig merges a raw action_config JSON with an optional
// system_prefix override, returning compact JSON (or "{}" when empty).
func MergeActionConfig(raw json.RawMessage, systemPrefix string) ([]byte, error) {
	cfg := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, err
		}
	}
	if p := strings.TrimSpace(systemPrefix); p != "" {
		cfg["system_prefix"] = p
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 || string(out) == "null" {
		return []byte("{}"), nil
	}
	return out, nil
}

// ClearActionConfigPrefix removes the system_prefix key from a raw
// action_config JSON, returning compact JSON (or "{}" when empty).
func ClearActionConfigPrefix(raw json.RawMessage) ([]byte, error) {
	cfg := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, err
		}
	}
	delete(cfg, "system_prefix")
	out, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 || string(out) == "null" {
		return []byte("{}"), nil
	}
	return out, nil
}

// NormalizeIPAllowlist trims entries, drops empties and validates each one
// as a CIDR or plain IP. Returns nil when the input is empty.
func NormalizeIPAllowlist(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(s); err == nil {
			out = append(out, s)
			continue
		}
		if ip := net.ParseIP(s); ip != nil {
			out = append(out, s)
			continue
		}
		return nil, fmt.Errorf("invalid ip_allowlist entry: %s", s)
	}
	return out, nil
}

// ValidateTargetURL trims and SSRF-checks an outbound webhook target URL.
func ValidateTargetURL(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", fmt.Errorf("target_url is required")
	}
	if err := ssrf.AssertSafeHTTPURL(u); err != nil {
		return "", fmt.Errorf("target_url blocked: %w", err)
	}
	return u, nil
}
