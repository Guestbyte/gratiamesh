package autoscaling

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"gratia/internal/db"
)

// ReconcileAPI scales the API Deployment from flushed HTTP load + optional CPU.
func ReconcileAPI(ctx context.Context, q *db.Queries, scaler Scaler, cfg Config) error {
	if !cfg.Enabled || !cfg.API.Enabled {
		return nil
	}
	name := strings.TrimSpace(cfg.API.DeploymentName)
	if name == "" {
		name = strings.TrimSpace(os.Getenv("GRATIA_API_DEPLOYMENT_NAME"))
	}
	if name == "" {
		_, err := insertEvent(ctx, q, EventParams{
			TargetType:      TargetAPI,
			TargetName:      "(unset)",
			Observed:        map[string]any{"error": "deployment_name_unset"},
			DesiredReplicas: 0,
			Reason:          "deployment_name_unset",
			DryRun:          true,
		})
		return err
	}

	snap, updated, err := LoadAPISignal(ctx, q)
	if err != nil {
		// No signal yet — skip quietly (API flush may not have run).
		return nil
	}

	staleSec := cfg.API.SignalStaleSec
	if staleSec <= 0 {
		staleSec = 90
	}
	age := time.Since(updated).Seconds()
	fresh := !updated.IsZero() && age <= float64(staleSec)

	var current int32 = cfg.API.MinReplicas
	if current < 1 {
		current = 1
	}
	var cpu float64
	metricsOK := false
	if scaler != nil && scaler.Enabled() {
		if n, err := scaler.GetReplicas(ctx, name); err == nil {
			current = n
		}
		if st, err := scaler.RuntimeStats(ctx, name); err == nil && st.MetricsAvailable {
			cpu = st.CPUPercent
			metricsOK = true
		}
	}

	sig := APISignal{
		CurrentReplicas:  current,
		RPS:              snap.RPS,
		P95LatencyMs:     snap.P95LatencyMs,
		Rate5xx:          snap.Rate5xx,
		Rate429:          snap.Rate429,
		Requests:         snap.Requests,
		CPUPercent:       cpu,
		MetricsAvailable: metricsOK,
		SignalAgeSec:     age,
		SignalFresh:      fresh,
	}
	dec := DecideAPI(sig, cfg.API, cfg.ScaleUpStep, cfg.ScaleDownStep)
	if !dec.Changed {
		return nil
	}

	if blocked, why := shouldBlock(ctx, q, TargetAPI, name, current, dec.DesiredReplicas, cfg); blocked {
		_, err := insertEvent(ctx, q, EventParams{
			TargetType:       TargetAPI,
			TargetName:       name,
			Observed:         map[string]any{"signal": sig, "snapshot": snap},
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
	}

	_, err = insertEvent(ctx, q, EventParams{
		TargetType:       TargetAPI,
		TargetName:       name,
		Observed:         map[string]any{"signal": sig, "snapshot": snap},
		PreviousReplicas: &current,
		DesiredReplicas:  dec.DesiredReplicas,
		AppliedReplicas:  applied,
		Reason:           reason,
		DryRun:           dry,
	})
	return err
}
