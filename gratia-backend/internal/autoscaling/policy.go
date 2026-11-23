// Package autoscaling implements GratiaMesh's internal horizontal autoscaler
// (docs/PLAN_INTERNAL_AUTOSCALER.md). Phase 0–2: worker + sandbox targets.
package autoscaling

import "encoding/json"

// TargetType identifies what is being scaled.
type TargetType string

const (
	TargetAPI     TargetType = "api"
	TargetWorker  TargetType = "worker"
	TargetSandbox TargetType = "sandbox"
)

// Config is the JSON stored in app_settings.autoscaling_config.
type Config struct {
	Enabled                   bool          `json:"enabled"`
	DryRun                    bool          `json:"dry_run"`
	PollIntervalSec           int           `json:"poll_interval_sec"`
	CooldownSec               int           `json:"cooldown_sec"`
	ScaleDownStabilizationSec int           `json:"scale_down_stabilization_sec"`
	ScaleUpStep               int32         `json:"scale_up_step"`
	ScaleDownStep             int32         `json:"scale_down_step"`
	Worker                    WorkerPolicy  `json:"worker"`
	SandboxDefaults           SandboxPolicy `json:"sandbox_defaults"`
	API                       APIPolicy     `json:"api"`
}

// APIPolicy configures API Deployment scaling from HTTP load signals.
type APIPolicy struct {
	Enabled               bool    `json:"enabled"`
	MinReplicas           int32   `json:"min_replicas"`
	MaxReplicas           int32   `json:"max_replicas"`
	TargetP95LatencyMs    float64 `json:"target_p95_latency_ms"`
	MinRPSForLatencyScale float64 `json:"min_rps_for_latency_scale"`
	ScaleUp5xxRate        float64 `json:"scale_up_5xx_rate"`
	ScaleUpCPUPercent     float64 `json:"scale_up_cpu_percent"`
	ScaleDownCPUPercent   float64 `json:"scale_down_cpu_percent"`
	WindowSec             int     `json:"window_sec"`
	SignalStaleSec        int     `json:"signal_stale_sec"`
	DeploymentName        string  `json:"deployment_name"`
}

// DefaultAPIPolicy returns safe API defaults (opt-in, never scale-to-zero).
func DefaultAPIPolicy() APIPolicy {
	return APIPolicy{
		Enabled:               false,
		MinReplicas:           1,
		MaxReplicas:           6,
		TargetP95LatencyMs:    800,
		MinRPSForLatencyScale: 1,
		ScaleUp5xxRate:        0.02,
		ScaleUpCPUPercent:     70,
		ScaleDownCPUPercent:   30,
		WindowSec:             60,
		SignalStaleSec:        90,
	}
}

// WorkerPolicy configures worker Deployment scaling from background_jobs queue.
type WorkerPolicy struct {
	Enabled              bool    `json:"enabled"`
	MinReplicas          int32   `json:"min_replicas"`
	MaxReplicas          int32   `json:"max_replicas"`
	TargetJobsPerReplica int32   `json:"target_jobs_per_replica"`
	OldestPendingAgeSec  int64   `json:"oldest_pending_age_sec"`
	ScaleUpCPUPercent    float64 `json:"scale_up_cpu_percent"`
	DeploymentName       string  `json:"deployment_name"`
}

// DefaultConfig returns safe defaults (off + dry_run).
func DefaultConfig() Config {
	return Config{
		Enabled:                   false,
		DryRun:                    true,
		PollIntervalSec:           30,
		CooldownSec:               120,
		ScaleDownStabilizationSec: 300,
		ScaleUpStep:               1,
		ScaleDownStep:             1,
		Worker: WorkerPolicy{
			Enabled:              true,
			MinReplicas:          1,
			MaxReplicas:          5,
			TargetJobsPerReplica: 2,
			OldestPendingAgeSec:  120,
			ScaleUpCPUPercent:    80,
		},
		SandboxDefaults: DefaultSandboxPolicy(),
		API:             DefaultAPIPolicy(),
	}
}

// ParseConfig unmarshals JSONB; nil/empty yields DefaultConfig.
func ParseConfig(raw []byte) Config {
	cfg := DefaultConfig()
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "{}" {
		return cfg
	}
	_ = json.Unmarshal(raw, &cfg)
	return NormalizeConfig(cfg)
}

// NormalizeConfig clamps bounds and fills zeros with defaults.
func NormalizeConfig(cfg Config) Config {
	d := DefaultConfig()
	if cfg.PollIntervalSec <= 0 {
		cfg.PollIntervalSec = d.PollIntervalSec
	}
	if cfg.CooldownSec < 0 {
		cfg.CooldownSec = d.CooldownSec
	}
	if cfg.ScaleDownStabilizationSec < 0 {
		cfg.ScaleDownStabilizationSec = d.ScaleDownStabilizationSec
	}
	if cfg.ScaleUpStep <= 0 {
		cfg.ScaleUpStep = d.ScaleUpStep
	}
	if cfg.ScaleDownStep <= 0 {
		cfg.ScaleDownStep = d.ScaleDownStep
	}
	cfg.Worker = normalizeWorker(cfg.Worker, d.Worker)
	cfg.SandboxDefaults = normalizeSandbox(cfg.SandboxDefaults, d.SandboxDefaults)
	cfg.API = normalizeAPI(cfg.API, d.API)
	return cfg
}

func normalizeAPI(p, d APIPolicy) APIPolicy {
	if p.MinReplicas < 1 {
		p.MinReplicas = d.MinReplicas
		if p.MinReplicas < 1 {
			p.MinReplicas = 1
		}
	}
	if p.MaxReplicas <= 0 {
		p.MaxReplicas = d.MaxReplicas
	}
	if p.MaxReplicas < p.MinReplicas {
		p.MaxReplicas = p.MinReplicas
	}
	if p.TargetP95LatencyMs < 0 {
		p.TargetP95LatencyMs = d.TargetP95LatencyMs
	}
	if p.MinRPSForLatencyScale < 0 {
		p.MinRPSForLatencyScale = d.MinRPSForLatencyScale
	}
	if p.ScaleUp5xxRate < 0 {
		p.ScaleUp5xxRate = d.ScaleUp5xxRate
	}
	if p.ScaleUpCPUPercent < 0 {
		p.ScaleUpCPUPercent = d.ScaleUpCPUPercent
	}
	if p.ScaleDownCPUPercent < 0 {
		p.ScaleDownCPUPercent = d.ScaleDownCPUPercent
	}
	if p.WindowSec <= 0 {
		p.WindowSec = d.WindowSec
	}
	if p.SignalStaleSec <= 0 {
		p.SignalStaleSec = d.SignalStaleSec
	}
	return p
}

func normalizeWorker(w, d WorkerPolicy) WorkerPolicy {
	if w.MinReplicas < 0 {
		w.MinReplicas = d.MinReplicas
	}
	if w.MinReplicas == 0 && !w.Enabled {
		w.MinReplicas = d.MinReplicas
	}
	if w.MaxReplicas <= 0 {
		w.MaxReplicas = d.MaxReplicas
	}
	if w.MaxReplicas < w.MinReplicas {
		w.MaxReplicas = w.MinReplicas
	}
	if w.TargetJobsPerReplica <= 0 {
		w.TargetJobsPerReplica = d.TargetJobsPerReplica
	}
	if w.OldestPendingAgeSec < 0 {
		w.OldestPendingAgeSec = d.OldestPendingAgeSec
	}
	if w.ScaleUpCPUPercent < 0 {
		w.ScaleUpCPUPercent = d.ScaleUpCPUPercent
	}
	return w
}

// MarshalConfig encodes config for DB storage.
func MarshalConfig(cfg Config) ([]byte, error) {
	return json.Marshal(NormalizeConfig(cfg))
}
