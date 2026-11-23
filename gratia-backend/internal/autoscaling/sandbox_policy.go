package autoscaling

import (
	"encoding/json"
	"strings"
)

// SandboxPolicy is the effective policy for one sandbox (defaults ⊕ config override).
type SandboxPolicy struct {
	Enabled                           bool    `json:"enabled"`
	MinReplicas                       int32   `json:"min_replicas"`
	MaxReplicas                       int32   `json:"max_replicas"`
	TargetInvocationsPerReplicaPerMin float64 `json:"target_invocations_per_replica_per_min"`
	TargetP95LatencyMs                float64 `json:"target_p95_latency_ms"`
	ScaleUpCPUPercent                 float64 `json:"scale_up_cpu_percent"`
	ScaleDownCPUPercent               float64 `json:"scale_down_cpu_percent"`
	ScaleUpMemoryPercent              float64 `json:"scale_up_memory_percent"`
	IdleWindowSec                     int     `json:"idle_window_sec"`
	WindowSec                         int     `json:"window_sec"` // primary signal window (default 60)
}

// DefaultSandboxPolicy returns global defaults (opt-in per sandbox via config).
func DefaultSandboxPolicy() SandboxPolicy {
	return SandboxPolicy{
		Enabled:                           false,
		MinReplicas:                       1,
		MaxReplicas:                       3,
		TargetInvocationsPerReplicaPerMin: 20,
		TargetP95LatencyMs:                2000,
		ScaleUpCPUPercent:                 70,
		ScaleDownCPUPercent:               30,
		ScaleUpMemoryPercent:              80,
		IdleWindowSec:                     600,
		WindowSec:                         60,
	}
}

// SandboxOverride is the optional sandboxes.config.autoscaling object.
type SandboxOverride struct {
	Enabled                           *bool    `json:"enabled"`
	MinReplicas                       *int32   `json:"min_replicas"`
	MaxReplicas                       *int32   `json:"max_replicas"`
	TargetInvocationsPerReplicaPerMin *float64 `json:"target_invocations_per_replica_per_min"`
	TargetP95LatencyMs                *float64 `json:"target_p95_latency_ms"`
	ScaleUpCPUPercent                 *float64 `json:"scale_up_cpu_percent"`
	ScaleDownCPUPercent               *float64 `json:"scale_down_cpu_percent"`
	ScaleUpMemoryPercent              *float64 `json:"scale_up_memory_percent"`
	IdleWindowSec                     *int     `json:"idle_window_sec"`
	WindowSec                         *int     `json:"window_sec"`
}

// ParseSandboxOverride extracts config.autoscaling from sandbox JSONB.
func ParseSandboxOverride(configJSON []byte) (SandboxOverride, bool) {
	var raw map[string]json.RawMessage
	if len(configJSON) == 0 || json.Unmarshal(configJSON, &raw) != nil {
		return SandboxOverride{}, false
	}
	as, ok := raw["autoscaling"]
	if !ok || len(as) == 0 || string(as) == "null" {
		return SandboxOverride{}, false
	}
	var o SandboxOverride
	if err := json.Unmarshal(as, &o); err != nil {
		return SandboxOverride{}, false
	}
	return o, true
}

// MergeSandboxPolicy overlays an optional sandbox override onto defaults.
func MergeSandboxPolicy(defaults SandboxPolicy, o SandboxOverride, hasOverride bool) SandboxPolicy {
	p := normalizeSandbox(defaults, DefaultSandboxPolicy())
	if !hasOverride {
		return p
	}
	if o.Enabled != nil {
		p.Enabled = *o.Enabled
	}
	if o.MinReplicas != nil {
		p.MinReplicas = *o.MinReplicas
	}
	if o.MaxReplicas != nil {
		p.MaxReplicas = *o.MaxReplicas
	}
	if o.TargetInvocationsPerReplicaPerMin != nil {
		p.TargetInvocationsPerReplicaPerMin = *o.TargetInvocationsPerReplicaPerMin
	}
	if o.TargetP95LatencyMs != nil {
		p.TargetP95LatencyMs = *o.TargetP95LatencyMs
	}
	if o.ScaleUpCPUPercent != nil {
		p.ScaleUpCPUPercent = *o.ScaleUpCPUPercent
	}
	if o.ScaleDownCPUPercent != nil {
		p.ScaleDownCPUPercent = *o.ScaleDownCPUPercent
	}
	if o.ScaleUpMemoryPercent != nil {
		p.ScaleUpMemoryPercent = *o.ScaleUpMemoryPercent
	}
	if o.IdleWindowSec != nil {
		p.IdleWindowSec = *o.IdleWindowSec
	}
	if o.WindowSec != nil {
		p.WindowSec = *o.WindowSec
	}
	return normalizeSandbox(p, DefaultSandboxPolicy())
}

func normalizeSandbox(p, d SandboxPolicy) SandboxPolicy {
	if p.MinReplicas < 0 {
		p.MinReplicas = d.MinReplicas
	}
	if p.MaxReplicas <= 0 {
		p.MaxReplicas = d.MaxReplicas
	}
	if p.MaxReplicas < p.MinReplicas {
		p.MaxReplicas = p.MinReplicas
	}
	if p.TargetInvocationsPerReplicaPerMin <= 0 {
		p.TargetInvocationsPerReplicaPerMin = d.TargetInvocationsPerReplicaPerMin
	}
	if p.TargetP95LatencyMs < 0 {
		p.TargetP95LatencyMs = d.TargetP95LatencyMs
	}
	if p.ScaleUpCPUPercent < 0 {
		p.ScaleUpCPUPercent = d.ScaleUpCPUPercent
	}
	if p.ScaleDownCPUPercent < 0 {
		p.ScaleDownCPUPercent = d.ScaleDownCPUPercent
	}
	if p.ScaleUpMemoryPercent < 0 {
		p.ScaleUpMemoryPercent = d.ScaleUpMemoryPercent
	}
	if p.IdleWindowSec < 0 {
		p.IdleWindowSec = d.IdleWindowSec
	}
	if p.WindowSec <= 0 {
		p.WindowSec = d.WindowSec
	}
	return p
}

// PatchConfigReplicas sets config.replicas while preserving other keys.
func PatchConfigReplicas(configJSON []byte, replicas int32) []byte {
	var raw map[string]any
	if len(configJSON) > 0 {
		_ = json.Unmarshal(configJSON, &raw)
	}
	if raw == nil {
		raw = map[string]any{}
	}
	raw["replicas"] = replicas
	out, err := json.Marshal(raw)
	if err != nil {
		return configJSON
	}
	return out
}

// PatchConfigAutoscaling merges autoscaling keys into sandbox config.
func PatchConfigAutoscaling(configJSON []byte, as map[string]any) []byte {
	var raw map[string]any
	if len(configJSON) > 0 {
		_ = json.Unmarshal(configJSON, &raw)
	}
	if raw == nil {
		raw = map[string]any{}
	}
	existing, _ := raw["autoscaling"].(map[string]any)
	if existing == nil {
		existing = map[string]any{}
	}
	for k, v := range as {
		if v == nil {
			continue
		}
		existing[k] = v
	}
	raw["autoscaling"] = existing
	out, err := json.Marshal(raw)
	if err != nil {
		return configJSON
	}
	return out
}

// MCPServerNameFromSandbox resolves the tool_invocations.mcp_server key.
func MCPServerNameFromSandbox(sandboxName, mcpServerName string) string {
	if s := strings.TrimSpace(mcpServerName); s != "" {
		return s
	}
	return strings.TrimSpace(sandboxName)
}
