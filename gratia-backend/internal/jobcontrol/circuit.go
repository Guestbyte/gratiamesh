package jobcontrol

import (
	"context"
	"log"
	"strings"

	"gratia/internal/db"
	"gratia/internal/metrics"
)

const (
	PausedByAdmin   = "admin"
	PausedByCircuit = "circuit"
)

// TripCircuit pauses a job kind so ClaimNext and Enqueue skip it until an
// admin clears the pause. Idempotent when already circuit-paused.
func TripCircuit(ctx context.Context, q *db.Queries, kind, reason string) error {
	if q == nil || strings.TrimSpace(kind) == "" {
		return nil
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > 500 {
		reason = reason[:500]
	}
	if existing, err := q.GetBackgroundJobKindPolicy(ctx, kind); err == nil {
		if existing.Paused && existing.PausedBy == PausedByCircuit {
			return nil
		}
		// Admin pause wins: do not overwrite with circuit.
		if existing.Paused && existing.PausedBy == PausedByAdmin {
			return nil
		}
	}
	desc := ""
	for _, m := range KnownKinds {
		if m.Kind == kind {
			desc = m.Description
			break
		}
	}
	_, err := q.UpsertBackgroundJobKindPolicy(ctx, db.UpsertBackgroundJobKindPolicyParams{
		Kind:        kind,
		Paused:      true,
		Description: desc,
		PauseReason: reason,
		PausedBy:    PausedByCircuit,
	})
	if err != nil {
		return err
	}
	metrics.IncJobKindCircuitTrip(kind)
	log.Printf("[jobcontrol] circuit open kind=%s reason=%s", kind, reason)
	return nil
}

// TripLLMKinds pauses extract + discover together when the shared LLM/embed
// budget is exhausted. Ingest keeps running (text extract / chunk only).
func TripLLMKinds(ctx context.Context, q *db.Queries, reason string) {
	for _, kind := range []string{"ExtractEntitiesJob", "DiscoverKnowledgeJob"} {
		if err := TripCircuit(ctx, q, kind, reason); err != nil {
			log.Printf("[jobcontrol] trip %s: %v", kind, err)
		}
	}
}
