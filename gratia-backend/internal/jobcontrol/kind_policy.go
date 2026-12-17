package jobcontrol

import (
	"context"
	"errors"
	"fmt"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

// ErrKindPaused is returned when enqueue is blocked by admin policy.
var ErrKindPaused = errors.New("background job kind is paused by admin")

// IsKindPaused reports whether workers and schedulers must skip this kind.
func IsKindPaused(ctx context.Context, q *db.Queries, kind string) (bool, error) {
	paused, err := q.IsBackgroundJobKindPaused(ctx, kind)
	if err != nil {
		return false, fmt.Errorf("kind policy: %w", err)
	}
	return paused, nil
}

// ListPolicies returns all kind policies merged with queue counts.
func ListPolicies(ctx context.Context, q *db.Queries) ([]KindPolicyView, error) {
	rows, err := q.ListBackgroundJobKindPolicies(ctx)
	if err != nil {
		return nil, err
	}
	byKind := make(map[string]db.GratiaBackgroundJobKindPolicy, len(rows))
	for _, r := range rows {
		byKind[r.Kind] = r
	}
	counts, err := q.BackgroundJobsCountByKind(ctx)
	if err != nil {
		return nil, err
	}
	countMap := make(map[string]db.BackgroundJobsCountByKindRow, len(counts))
	for _, c := range counts {
		countMap[c.Kind] = c
	}
	out := make([]KindPolicyView, 0, len(KnownKinds))
	for _, meta := range KnownKinds {
		p, ok := byKind[meta.Kind]
		paused := false
		desc := meta.Description
		var maxRunning *int32
		pauseReason := ""
		pausedBy := ""
		if ok {
			paused = p.Paused
			if p.Description != "" {
				desc = p.Description
			}
			if p.MaxRunning.Valid {
				v := p.MaxRunning.Int32
				maxRunning = &v
			}
			pauseReason = p.PauseReason
			pausedBy = p.PausedBy
		}
		c := countMap[meta.Kind]
		out = append(out, KindPolicyView{
			Kind:        meta.Kind,
			Description: desc,
			Paused:      paused,
			PauseReason: pauseReason,
			PausedBy:    pausedBy,
			MaxRunning:  maxRunning,
			Pending:     c.Pending,
			Running:     c.Running,
			Failed:      c.Failed,
			Completed:   c.Completed,
		})
	}
	return out, nil
}

// KindPolicyView is the admin API shape for one job kind.
type KindPolicyView struct {
	Kind        string `json:"kind"`
	Description string `json:"description"`
	Paused      bool   `json:"paused"`
	PauseReason string `json:"pause_reason,omitempty"`
	PausedBy    string `json:"paused_by,omitempty"`
	MaxRunning  *int32 `json:"max_running,omitempty"`
	Pending     int64  `json:"pending"`
	Running     int64  `json:"running"`
	Failed      int64  `json:"failed"`
	Completed   int64  `json:"completed"`
}

// SetPaused updates pause flag for a kind (upserts if missing).
// Clearing pause (paused=false) resets circuit metadata so ops can resume
// after quota recovery without a second API.
func SetPaused(ctx context.Context, q *db.Queries, kind string, paused bool) (db.GratiaBackgroundJobKindPolicy, error) {
	desc := ""
	for _, m := range KnownKinds {
		if m.Kind == kind {
			desc = m.Description
			break
		}
	}
	reason := ""
	by := ""
	if paused {
		by = PausedByAdmin
		reason = "paused by admin"
	}
	return q.UpsertBackgroundJobKindPolicy(ctx, db.UpsertBackgroundJobKindPolicyParams{
		Kind:        kind,
		Paused:      paused,
		Description: desc,
		PauseReason: reason,
		PausedBy:    by,
	})
}

const (
	MaxRunningFloor = int32(1)
	MaxRunningCeil  = int32(32)
)

// SetMaxRunning sets per-kind fleet concurrency. nil → unlimited (NULL).
func SetMaxRunning(ctx context.Context, q *db.Queries, kind string, maxRunning *int32) (db.GratiaBackgroundJobKindPolicy, error) {
	desc := ""
	for _, m := range KnownKinds {
		if m.Kind == kind {
			desc = m.Description
			break
		}
	}
	var mr pgtype.Int4
	if maxRunning != nil {
		v := *maxRunning
		if v < MaxRunningFloor {
			v = MaxRunningFloor
		}
		if v > MaxRunningCeil {
			v = MaxRunningCeil
		}
		mr = pgtype.Int4{Int32: v, Valid: true}
	}
	return q.UpsertBackgroundJobKindMaxRunning(ctx, db.UpsertBackgroundJobKindMaxRunningParams{
		Kind:        kind,
		Description: desc,
		MaxRunning:  mr,
	})
}
