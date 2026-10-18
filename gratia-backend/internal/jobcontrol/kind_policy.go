package jobcontrol

import (
	"context"
	"errors"
	"fmt"

	"gratia/internal/db"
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
		if ok {
			paused = p.Paused
			if p.Description != "" {
				desc = p.Description
			}
		}
		c := countMap[meta.Kind]
		out = append(out, KindPolicyView{
			Kind:        meta.Kind,
			Description: desc,
			Paused:      paused,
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
	Pending     int64  `json:"pending"`
	Running     int64  `json:"running"`
	Failed      int64  `json:"failed"`
	Completed   int64  `json:"completed"`
}

// SetPaused updates pause flag for a kind (upserts if missing).
func SetPaused(ctx context.Context, q *db.Queries, kind string, paused bool) (db.GratiaBackgroundJobKindPolicy, error) {
	desc := ""
	for _, m := range KnownKinds {
		if m.Kind == kind {
			desc = m.Description
			break
		}
	}
	return q.UpsertBackgroundJobKindPolicy(ctx, db.UpsertBackgroundJobKindPolicyParams{
		Kind:   kind,
		Paused: paused,
		Btrim:  desc,
	})
}
