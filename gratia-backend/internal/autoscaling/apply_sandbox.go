package autoscaling

import (
	"context"
	"fmt"
	"log"
	"strings"

	"gratia/internal/db"
	"gratia/internal/sandbox/operator"
)

// ReconcileSandboxes scales running sandboxes whose effective autoscaling policy is enabled.
// Opt-in: sandbox_defaults.enabled=false by default; a sandbox must set config.autoscaling.enabled=true
// (or enable defaults globally) to be reconciled.
func ReconcileSandboxes(ctx context.Context, q *db.Queries, scaler Scaler, cfg Config) error {
	if !cfg.Enabled {
		return nil
	}
	list, err := q.ListRunningSandboxes(ctx)
	if err != nil {
		return fmt.Errorf("list running sandboxes: %w", err)
	}
	var firstErr error
	for _, sb := range list {
		if err := reconcileOneSandbox(ctx, q, scaler, cfg, sb); err != nil {
			log.Printf("[Autoscale] sandbox %s: %v", sb.Name, err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func reconcileOneSandbox(ctx context.Context, q *db.Queries, scaler Scaler, cfg Config, sb db.GratiaSandbox) error {
	override, hasOverride := ParseSandboxOverride(sb.Config)
	pol := MergeSandboxPolicy(cfg.SandboxDefaults, override, hasOverride)
	if !pol.Enabled {
		return nil
	}

	baseURL := ""
	if sb.InternalBaseURL.Valid {
		baseURL = sb.InternalBaseURL.String
	}
	deploy := operator.ParseDeployConfig(sb.Config, sb.Name, baseURL, sb.RuntimeLanguage)
	name := strings.TrimSpace(deploy.K8sName)
	if name == "" {
		return nil
	}

	mcpName := resolveMCPServerName(ctx, q, sb)
	if mcpName == "" {
		return nil
	}

	windowSec := pol.WindowSec
	if windowSec <= 0 {
		windowSec = 60
	}
	idleSec := pol.IdleWindowSec
	if idleSec <= 0 {
		idleSec = windowSec
	}

	win, err := q.SandboxInvocationWindowStats(ctx, db.SandboxInvocationWindowStatsParams{
		MCPServer: mcpName,
		WindowSec: int32(windowSec),
	})
	if err != nil {
		return fmt.Errorf("invocation window: %w", err)
	}
	idle, err := q.SandboxInvocationWindowStats(ctx, db.SandboxInvocationWindowStatsParams{
		MCPServer: mcpName,
		WindowSec: int32(idleSec),
	})
	if err != nil {
		return fmt.Errorf("idle window: %w", err)
	}

	current := deploy.Replicas
	if current < 0 {
		current = 0
	}
	var ready int32
	var cpu, mem float64
	metricsOK := false
	if scaler != nil && scaler.Enabled() {
		if n, err := scaler.GetReplicas(ctx, name); err == nil {
			current = n
		}
		if st, err := scaler.RuntimeStats(ctx, name); err == nil {
			ready = st.PodsReady
			if st.MetricsAvailable {
				cpu = st.CPUPercent
				mem = st.MemoryPercent
				metricsOK = true
			}
		}
	}
	if ready < 1 && current > 0 {
		ready = current
	}

	sig := SandboxSignal{
		CurrentReplicas:  current,
		ReadyPods:        ready,
		InvokesInWindow:  win.Invokes,
		InvokesInIdle:    idle.Invokes,
		WindowSec:        windowSec,
		P95LatencyMs:     win.P95LatencyMs,
		ErrorRate:        win.ErrorRate,
		CPUPercent:       cpu,
		MemoryPercent:    mem,
		MetricsAvailable: metricsOK,
	}
	dec := DecideSandbox(sig, pol, cfg.ScaleUpStep, cfg.ScaleDownStep)
	if !dec.Changed {
		return nil
	}

	tid := sb.ID
	if blocked, why := shouldBlock(ctx, q, TargetSandbox, name, current, dec.DesiredReplicas, cfg); blocked {
		_, err := insertEvent(ctx, q, EventParams{
			TargetType:       TargetSandbox,
			TargetID:         &tid,
			TargetName:       name,
			Observed:         sig,
			PreviousReplicas: &current,
			DesiredReplicas:  dec.DesiredReplicas,
			Reason:           why + "; " + dec.Reason,
			DryRun:           cfg.DryRun,
		})
		return err
	}

	applied := (*int32)(nil)
	reason := dec.Reason
	dry := cfg.DryRun
	if dry {
		reason = "dry_run: " + reason
	} else if scaler == nil || !scaler.Enabled() {
		reason = "operator_disabled: " + reason
		dry = true
	} else if err := scaler.Scale(ctx, name, dec.DesiredReplicas); err != nil {
		reason = fmt.Sprintf("scale_error: %v; %s", err, dec.Reason)
		dry = true
	} else {
		v := dec.DesiredReplicas
		applied = &v
		if err := persistSandboxReplicas(ctx, q, sb, dec.DesiredReplicas); err != nil {
			log.Printf("[Autoscale] sandbox %s persist replicas: %v", sb.Name, err)
		}
	}

	_, err = insertEvent(ctx, q, EventParams{
		TargetType:       TargetSandbox,
		TargetID:         &tid,
		TargetName:       name,
		Observed:         sig,
		PreviousReplicas: &current,
		DesiredReplicas:  dec.DesiredReplicas,
		AppliedReplicas:  applied,
		Reason:           reason,
		DryRun:           dry,
	})
	return err
}

func persistSandboxReplicas(ctx context.Context, q *db.Queries, sb db.GratiaSandbox, replicas int32) error {
	cfgJSON := PatchConfigReplicas(sb.Config, replicas)
	_, err := q.UpdateSandbox(ctx, db.UpdateSandboxParams{
		ID:              sb.ID,
		Name:            sb.Name,
		RuntimeLanguage: sb.RuntimeLanguage,
		Status:          sb.Status,
		MCPServerID:     sb.MCPServerID,
		InternalBaseURL: sb.InternalBaseURL,
		Config:          cfgJSON,
	})
	return err
}

func resolveMCPServerName(ctx context.Context, q *db.Queries, sb db.GratiaSandbox) string {
	if sb.MCPServerID.Valid {
		m, err := q.GetMCPServerByID(ctx, sb.MCPServerID.UUID)
		if err == nil && strings.TrimSpace(m.Name) != "" {
			return strings.TrimSpace(m.Name)
		}
	}
	return MCPServerNameFromSandbox(sb.Name, "")
}
