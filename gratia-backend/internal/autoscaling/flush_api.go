package autoscaling

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"gratia/internal/db"
)

// FlushAPILoad writes the in-process HTTP snapshot to autoscaling_live_signals.
func FlushAPILoad(ctx context.Context, q *db.Queries, windowSec int) error {
	if q == nil {
		return nil
	}
	if windowSec <= 0 {
		windowSec = 60
	}
	snap := DefaultHTTPLoad.Snapshot(windowSec)
	raw, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	_, err = q.UpsertAutoscalingLiveSignal(ctx, db.UpsertAutoscalingLiveSignalParams{
		TargetType: string(TargetAPI),
		Observed:   raw,
	})
	return err
}

// ScheduleAPILoadFlush periodically persists HTTP load from API pods.
func ScheduleAPILoadFlush(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		if interval <= 0 {
			interval = 10 * time.Second
		}
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				cfg, err := LoadConfig(ctx, q)
				if err != nil || !cfg.Enabled || !cfg.API.Enabled {
					continue
				}
				win := cfg.API.WindowSec
				if win <= 0 {
					win = 60
				}
				if err := FlushAPILoad(ctx, q, win); err != nil {
					log.Printf("[Autoscale] flush api load: %v", err)
				}
			}
		}
	}()
}

// LoadAPISignal reads the latest flushed API load (+ age).
func LoadAPISignal(ctx context.Context, q *db.Queries) (APILoadSnapshot, time.Time, error) {
	row, err := q.GetAutoscalingLiveSignal(ctx, string(TargetAPI))
	if err != nil {
		return APILoadSnapshot{}, time.Time{}, err
	}
	var snap APILoadSnapshot
	if len(row.Observed) > 0 {
		_ = json.Unmarshal(row.Observed, &snap)
	}
	updated := time.Time{}
	if row.UpdatedAt.Valid {
		updated = row.UpdatedAt.Time
	}
	return snap, updated, nil
}

// FormatAPISignalAge is a helper for observed payloads.
func FormatAPISignalAge(updated time.Time) string {
	if updated.IsZero() {
		return "unknown"
	}
	return fmt.Sprintf("%.0fs", time.Since(updated).Seconds())
}
