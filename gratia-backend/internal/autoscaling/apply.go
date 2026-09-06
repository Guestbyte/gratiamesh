package autoscaling

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/metrics"
	"gratia/internal/sandbox/operator"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Scaler abstracts Deployment scale/get for tests.
type Scaler interface {
	Enabled() bool
	Scale(ctx context.Context, k8sName string, replicas int32) error
	GetReplicas(ctx context.Context, k8sName string) (int32, error)
	RuntimeStats(ctx context.Context, k8sName string) (operator.RuntimeStats, error)
}

// ReconcileWorker runs one worker-target reconcile cycle.
func ReconcileWorker(ctx context.Context, q *db.Queries, scaler Scaler, cfg Config) error {
	if !cfg.Enabled || !cfg.Worker.Enabled {
		return nil
	}
	name := strings.TrimSpace(cfg.Worker.DeploymentName)
	if name == "" {
		name = strings.TrimSpace(os.Getenv("GRATIA_WORKER_DEPLOYMENT_NAME"))
	}
	if name == "" {
		_, err := insertEvent(ctx, q, EventParams{
			TargetType:      TargetWorker,
			TargetName:      "(unset)",
			Observed:        map[string]any{"error": "deployment_name_unset"},
			DesiredReplicas: 0,
			Reason:          "deployment_name_unset",
			DryRun:          true,
		})
		return err
	}

	var current int32 = 1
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

	queue, err := q.CountAutoscalingQueueDepth(ctx)
	if err != nil {
		return fmt.Errorf("queue depth: %w", err)
	}
	age, err := q.OldestPendingJobAgeSeconds(ctx)
	if err != nil {
		return fmt.Errorf("oldest pending: %w", err)
	}

	sig := WorkerSignal{
		CurrentReplicas:     current,
		QueueDepth:          queue,
		OldestPendingAgeSec: age,
		CPUPercent:          cpu,
		MetricsAvailable:    metricsOK,
	}
	dec := DecideWorker(sig, cfg.Worker, cfg.ScaleUpStep, cfg.ScaleDownStep)

	if !dec.Changed {
		return nil
	}

	if blocked, why := shouldBlock(ctx, q, TargetWorker, name, current, dec.DesiredReplicas, cfg); blocked {
		_, err := insertEvent(ctx, q, EventParams{
			TargetType:       TargetWorker,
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
	}

	_, err = insertEvent(ctx, q, EventParams{
		TargetType:       TargetWorker,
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

func shouldBlock(ctx context.Context, q *db.Queries, target TargetType, name string, current, desired int32, cfg Config) (bool, string) {
	last, err := q.LastAutoscalingEventForTarget(ctx, db.LastAutoscalingEventForTargetParams{
		TargetType: string(target),
		TargetName: name,
	})
	if err != nil {
		return false, ""
	}
	if !last.CreatedAt.Valid || !isMeaningfulScaleEvent(last) {
		return false, ""
	}
	elapsed := time.Since(last.CreatedAt.Time)
	if desired > current {
		if cfg.CooldownSec > 0 && elapsed < time.Duration(cfg.CooldownSec)*time.Second {
			return true, fmt.Sprintf("cooldown %ds remaining", cfg.CooldownSec-int(elapsed.Seconds()))
		}
		return false, ""
	}
	if desired < current {
		stab := cfg.ScaleDownStabilizationSec
		if stab <= 0 {
			stab = cfg.CooldownSec
		}
		if stab > 0 && elapsed < time.Duration(stab)*time.Second {
			return true, fmt.Sprintf("scale_down_stabilization %ds remaining", stab-int(elapsed.Seconds()))
		}
	}
	return false, ""
}

func isMeaningfulScaleEvent(last db.GratiaAutoscalingEvent) bool {
	if last.AppliedReplicas.Valid {
		return true
	}
	r := last.Reason
	if strings.HasPrefix(r, "unchanged:") ||
		strings.Contains(r, "cooldown") ||
		strings.Contains(r, "stabilization") ||
		strings.Contains(r, "deployment_name_unset") {
		return false
	}
	if last.PreviousReplicas.Valid && last.DesiredReplicas != last.PreviousReplicas.Int32 {
		return true
	}
	return false
}

// EventParams is used by insertEvent.
type EventParams struct {
	TargetType       TargetType
	TargetID         *uuid.UUID
	TargetName       string
	Observed         any
	PreviousReplicas *int32
	DesiredReplicas  int32
	AppliedReplicas  *int32
	Reason           string
	DryRun           bool
}

func insertEvent(ctx context.Context, q *db.Queries, p EventParams) (db.GratiaAutoscalingEvent, error) {
	obs, err := json.Marshal(p.Observed)
	if err != nil {
		obs = []byte("{}")
	}
	var tid uuid.NullUUID
	if p.TargetID != nil {
		tid = uuid.NullUUID{UUID: *p.TargetID, Valid: true}
	}
	prev := pgtype.Int4{}
	if p.PreviousReplicas != nil {
		prev = pgtype.Int4{Int32: *p.PreviousReplicas, Valid: true}
	}
	applied := pgtype.Int4{}
	if p.AppliedReplicas != nil {
		applied = pgtype.Int4{Int32: *p.AppliedReplicas, Valid: true}
	}
	ev, err := q.InsertAutoscalingEvent(ctx, db.InsertAutoscalingEventParams{
		TargetType:       string(p.TargetType),
		TargetID:         tid,
		TargetName:       p.TargetName,
		Observed:         obs,
		PreviousReplicas: prev,
		DesiredReplicas:  p.DesiredReplicas,
		AppliedReplicas:  applied,
		Reason:           p.Reason,
		DryRun:           p.DryRun,
	})
	if err == nil {
		metrics.RecordAutoscalingEvent(eventResult(p))
		if p.AppliedReplicas != nil && !p.DryRun {
			prev := int32(0)
			if p.PreviousReplicas != nil {
				prev = *p.PreviousReplicas
			}
			webhooks.EmitAutoscalingScaled(ctx, ev.ID, string(p.TargetType), p.TargetName, prev, p.DesiredReplicas, p.Reason, p.DryRun)
			alerts.MaybeAutoscalingScaled(ctx, q, ev.ID, string(p.TargetType), p.TargetName, prev, p.DesiredReplicas, p.Reason)
		}
	}
	return ev, err
}

func eventResult(p EventParams) string {
	if p.AppliedReplicas != nil {
		return "applied"
	}
	if strings.Contains(p.Reason, "cooldown") || strings.Contains(p.Reason, "stabilization") {
		return "blocked"
	}
	if p.DryRun {
		return "dry_run"
	}
	return "other"
}

// LoadConfig reads autoscaling_config from app_settings.
func LoadConfig(ctx context.Context, q *db.Queries) (Config, error) {
	row, err := q.GetAppSettings(ctx)
	if err != nil {
		return DefaultConfig(), err
	}
	return ParseConfig(row.AutoscalingConfig), nil
}
