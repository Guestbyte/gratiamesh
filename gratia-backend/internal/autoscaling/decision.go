package autoscaling

import "fmt"

// WorkerSignal is the observed load for the worker Deployment.
type WorkerSignal struct {
	CurrentReplicas     int32   `json:"current_replicas"`
	QueueDepth          int64   `json:"queue_depth"`
	OldestPendingAgeSec int64   `json:"oldest_pending_age_sec"`
	CPUPercent          float64 `json:"cpu_percent,omitempty"`
	MetricsAvailable    bool    `json:"metrics_available"`
}

// Decision is the pure output of DecideWorker.
type Decision struct {
	DesiredReplicas int32  `json:"desired_replicas"`
	Reason          string `json:"reason"`
	Changed         bool   `json:"changed"`
}

// DecideWorker computes desired replicas from queue (+ optional CPU) signals.
// It is pure: no I/O, no time, no flapping guards (caller applies cooldown).
func DecideWorker(sig WorkerSignal, pol WorkerPolicy, upStep, downStep int32) Decision {
	if upStep <= 0 {
		upStep = 1
	}
	if downStep <= 0 {
		downStep = 1
	}
	minR := pol.MinReplicas
	if minR < 1 {
		minR = 1 // worker never scale-to-zero in phase 1
	}
	maxR := pol.MaxReplicas
	if maxR < minR {
		maxR = minR
	}
	target := pol.TargetJobsPerReplica
	if target <= 0 {
		target = 2
	}

	current := sig.CurrentReplicas
	if current < 0 {
		current = 0
	}

	fromQueue := int32(0)
	if sig.QueueDepth > 0 {
		fromQueue = int32((sig.QueueDepth + int64(target) - 1) / int64(target))
	}
	desired := fromQueue
	if desired < minR {
		desired = minR
	}
	if desired > maxR {
		desired = maxR
	}
	reason := fmt.Sprintf("queue=%d target_per_replica=%d → %d", sig.QueueDepth, target, desired)

	if pol.OldestPendingAgeSec > 0 && sig.OldestPendingAgeSec > pol.OldestPendingAgeSec && sig.QueueDepth > 0 {
		bumped := current + upStep
		if bumped > maxR {
			bumped = maxR
		}
		if bumped > desired {
			desired = bumped
			reason = fmt.Sprintf("oldest_pending_age_sec=%d>%d bump to %d", sig.OldestPendingAgeSec, pol.OldestPendingAgeSec, desired)
		}
	}

	if sig.MetricsAvailable && pol.ScaleUpCPUPercent > 0 &&
		sig.CPUPercent >= pol.ScaleUpCPUPercent && sig.QueueDepth > 0 {
		bumped := current + upStep
		if bumped > maxR {
			bumped = maxR
		}
		if bumped > desired {
			desired = bumped
			reason = fmt.Sprintf("cpu=%.1f%%>=%.0f%% with queue bump to %d", sig.CPUPercent, pol.ScaleUpCPUPercent, desired)
		}
	}

	// Cap step size relative to current (anti-jump).
	if desired > current {
		cap := current + upStep
		if cap > maxR {
			cap = maxR
		}
		if desired > cap {
			desired = cap
			reason += fmt.Sprintf(" (capped +%d)", upStep)
		}
	} else if desired < current {
		floor := current - downStep
		if floor < minR {
			floor = minR
		}
		if desired < floor {
			desired = floor
			reason += fmt.Sprintf(" (capped -%d)", downStep)
		}
	}

	return Decision{
		DesiredReplicas: desired,
		Reason:          reason,
		Changed:         desired != current,
	}
}

// SandboxSignal is the observed load for one MCP sandbox Deployment.
type SandboxSignal struct {
	CurrentReplicas   int32   `json:"current_replicas"`
	ReadyPods         int32   `json:"ready_pods"`
	InvokesInWindow   int64   `json:"invokes_in_window"`
	InvokesInIdle     int64   `json:"invokes_in_idle_window"`
	WindowSec         int     `json:"window_sec"`
	P95LatencyMs      float64 `json:"p95_latency_ms"`
	ErrorRate         float64 `json:"error_rate"`
	CPUPercent        float64 `json:"cpu_percent,omitempty"`
	MemoryPercent     float64 `json:"memory_percent,omitempty"`
	MetricsAvailable  bool    `json:"metrics_available"`
}

// DecideSandbox computes desired replicas from invocation + optional CPU/RAM signals.
func DecideSandbox(sig SandboxSignal, pol SandboxPolicy, upStep, downStep int32) Decision {
	if upStep <= 0 {
		upStep = 1
	}
	if downStep <= 0 {
		downStep = 1
	}
	minR := pol.MinReplicas
	if minR < 0 {
		minR = 0
	}
	maxR := pol.MaxReplicas
	if maxR < minR {
		maxR = minR
	}
	target := pol.TargetInvocationsPerReplicaPerMin
	if target <= 0 {
		target = 20
	}
	windowSec := sig.WindowSec
	if windowSec <= 0 {
		windowSec = pol.WindowSec
	}
	if windowSec <= 0 {
		windowSec = 60
	}

	current := sig.CurrentReplicas
	if current < 0 {
		current = 0
	}
	denom := sig.ReadyPods
	if denom < 1 {
		denom = current
	}
	if denom < 1 {
		denom = 1
	}

	invokesPerMin := float64(sig.InvokesInWindow) * (60.0 / float64(windowSec))
	fromInvokes := int32(0)
	if invokesPerMin > 0 {
		fromInvokes = int32((invokesPerMin + target - 1e-9) / target)
		if fromInvokes < 1 {
			fromInvokes = 1
		}
	}
	desired := fromInvokes
	reason := fmt.Sprintf("invokes_per_min=%.1f target=%.0f → %d", invokesPerMin, target, desired)

	if pol.TargetP95LatencyMs > 0 && sig.InvokesInWindow > 0 && sig.P95LatencyMs > pol.TargetP95LatencyMs {
		bumped := current + upStep
		if bumped > maxR {
			bumped = maxR
		}
		if bumped > desired {
			desired = bumped
			reason = fmt.Sprintf("p95=%.0fms>%.0fms bump to %d", sig.P95LatencyMs, pol.TargetP95LatencyMs, desired)
		}
	}

	if sig.MetricsAvailable && sig.InvokesInWindow > 0 {
		if pol.ScaleUpCPUPercent > 0 && sig.CPUPercent >= pol.ScaleUpCPUPercent {
			bumped := current + upStep
			if bumped > maxR {
				bumped = maxR
			}
			if bumped > desired {
				desired = bumped
				reason = fmt.Sprintf("cpu=%.1f%%>=%.0f%% with invokes bump to %d", sig.CPUPercent, pol.ScaleUpCPUPercent, desired)
			}
		}
		if pol.ScaleUpMemoryPercent > 0 && sig.MemoryPercent >= pol.ScaleUpMemoryPercent {
			bumped := current + upStep
			if bumped > maxR {
				bumped = maxR
			}
			if bumped > desired {
				desired = bumped
				reason = fmt.Sprintf("mem=%.1f%%>=%.0f%% with invokes bump to %d", sig.MemoryPercent, pol.ScaleUpMemoryPercent, desired)
			}
		}
	}

	// Idle scale-to-zero only when min allows 0 and no invokes in idle window.
	if desired == 0 && minR == 0 && pol.IdleWindowSec > 0 && sig.InvokesInIdle == 0 {
		reason = fmt.Sprintf("idle %ds no invokes → 0", pol.IdleWindowSec)
	} else if desired < minR {
		desired = minR
		if fromInvokes == 0 {
			reason = fmt.Sprintf("idle → min=%d", minR)
		}
	}
	if desired > maxR {
		desired = maxR
	}

	// Scale-down hysteresis: only step down when under load and CPU cool (if metrics).
	if desired < current {
		underLoad := invokesPerMin < target*0.5
		cpuCool := !sig.MetricsAvailable || pol.ScaleDownCPUPercent <= 0 || sig.CPUPercent <= pol.ScaleDownCPUPercent
		if !underLoad || !cpuCool {
			desired = current
			reason = fmt.Sprintf("hold scale-down (load/cpu); %s", reason)
		}
	}

	if desired > current {
		cap := current + upStep
		if cap > maxR {
			cap = maxR
		}
		if desired > cap {
			desired = cap
			reason += fmt.Sprintf(" (capped +%d)", upStep)
		}
	} else if desired < current {
		floor := current - downStep
		if floor < minR {
			floor = minR
		}
		if desired < floor {
			desired = floor
			reason += fmt.Sprintf(" (capped -%d)", downStep)
		}
	}

	return Decision{
		DesiredReplicas: desired,
		Reason:          reason,
		Changed:         desired != current,
	}
}

// APISignal is observed HTTP + optional CPU for the API Deployment.
type APISignal struct {
	CurrentReplicas  int32   `json:"current_replicas"`
	RPS              float64 `json:"rps"`
	P95LatencyMs     float64 `json:"p95_latency_ms"`
	Rate5xx          float64 `json:"rate_5xx"`
	Rate429          float64 `json:"rate_429"`
	Requests         int64   `json:"requests"`
	CPUPercent       float64 `json:"cpu_percent,omitempty"`
	MetricsAvailable bool    `json:"metrics_available"`
	SignalAgeSec     float64 `json:"signal_age_sec"`
	SignalFresh      bool    `json:"signal_fresh"`
}

// DecideAPI computes desired API replicas. Never scale-to-zero (min ≥ 1).
func DecideAPI(sig APISignal, pol APIPolicy, upStep, downStep int32) Decision {
	if upStep <= 0 {
		upStep = 1
	}
	if downStep <= 0 {
		downStep = 1
	}
	minR := pol.MinReplicas
	if minR < 1 {
		minR = 1
	}
	maxR := pol.MaxReplicas
	if maxR < minR {
		maxR = minR
	}
	current := sig.CurrentReplicas
	if current < 1 {
		current = minR
	}

	desired := current
	reason := "hold"

	if !sig.SignalFresh {
		return Decision{DesiredReplicas: current, Reason: "signal_stale", Changed: false}
	}

	needUp := false
	if pol.TargetP95LatencyMs > 0 && sig.P95LatencyMs > pol.TargetP95LatencyMs &&
		sig.RPS >= pol.MinRPSForLatencyScale {
		needUp = true
		reason = fmt.Sprintf("p95=%.0fms>%.0fms rps=%.1f", sig.P95LatencyMs, pol.TargetP95LatencyMs, sig.RPS)
	}
	if pol.ScaleUp5xxRate > 0 && sig.Rate5xx >= pol.ScaleUp5xxRate && sig.Requests > 0 {
		needUp = true
		reason = fmt.Sprintf("5xx_rate=%.3f>=%.3f", sig.Rate5xx, pol.ScaleUp5xxRate)
	}
	if sig.MetricsAvailable && pol.ScaleUpCPUPercent > 0 && sig.CPUPercent >= pol.ScaleUpCPUPercent {
		needUp = true
		reason = fmt.Sprintf("cpu=%.1f%%>=%.0f%%", sig.CPUPercent, pol.ScaleUpCPUPercent)
	}

	if needUp {
		desired = current + upStep
		if desired > maxR {
			desired = maxR
		}
	} else {
		coolLatency := pol.TargetP95LatencyMs <= 0 || sig.P95LatencyMs < pol.TargetP95LatencyMs*0.6 || sig.RPS < pol.MinRPSForLatencyScale
		coolErr := pol.ScaleUp5xxRate <= 0 || sig.Rate5xx < pol.ScaleUp5xxRate*0.5
		coolCPU := !sig.MetricsAvailable || pol.ScaleDownCPUPercent <= 0 || sig.CPUPercent <= pol.ScaleDownCPUPercent
		if coolLatency && coolErr && coolCPU && current > minR {
			desired = current - downStep
			if desired < minR {
				desired = minR
			}
			reason = fmt.Sprintf("cool down toward min=%d", minR)
		}
	}

	if desired > maxR {
		desired = maxR
	}
	if desired < minR {
		desired = minR
	}

	return Decision{
		DesiredReplicas: desired,
		Reason:          reason,
		Changed:         desired != current,
	}
}
