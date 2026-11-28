package knowledgesvc

import (
	"context"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/discovery"
	"gratia/internal/jobqueue"

	"github.com/google/uuid"
)

const discoverKnowledgeJobKind = "DiscoverKnowledgeJob"

// DiscoverKnowledgeJobArgs is stored on DiscoverKnowledgeJob.
type DiscoverKnowledgeJobArgs struct {
	KnowledgeID uuid.UUID `json:"knowledge_id"`
	Profile     string    `json:"profile,omitempty"`
	Force       bool      `json:"force,omitempty"`
	Trigger     string    `json:"trigger,omitempty"`
	Mode        string    `json:"mode,omitempty"` // full | schema_only
}

// EnqueueDiscoverKnowledge schedules L0+L1 discovery when profile ≠ off.
func EnqueueDiscoverKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, profile, trigger string) error {
	return EnqueueDiscoverKnowledgeMode(ctx, q, knowledgeID, profile, trigger, "full")
}

// EnqueueDiscoverKnowledgeMode is EnqueueDiscoverKnowledge with mode full|schema_only.
// The worker reads the live knowledge row for the scan tier, so the profile is
// only used as the enqueue gate and is not forwarded (a forwarded "deep" would
// degrade to lite).
func EnqueueDiscoverKnowledgeMode(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, profile, trigger, mode string) error {
	if knowledgeID == uuid.Nil {
		return fmt.Errorf("knowledge_id required")
	}
	profile, err := discovery.NormalizeProfile(profile)
	if err != nil {
		return err
	}
	// Allow enqueue when legacy profile runs OR caller already mapped DI→deep.
	if !discovery.ProfileRunsDiscovery(profile) {
		return nil
	}
	pending, err := q.CountPendingDiscoveryJobsForKnowledge(ctx, knowledgeID)
	if err != nil {
		return err
	}
	if pending > 0 {
		return nil
	}
	active, err := q.CountActiveDiscoveryRunsForKnowledge(ctx, knowledgeID)
	if err != nil {
		return err
	}
	if active > 0 {
		return nil
	}
	if trigger == "" {
		trigger = "post_ingest"
	}
	// Pass the struct; jobqueue.Enqueue marshals args itself (do not pre-Marshal).
	if mode == "" {
		mode = "full"
	}
	return jobqueue.Enqueue(ctx, q, discoverKnowledgeJobKind, DiscoverKnowledgeJobArgs{
		KnowledgeID: knowledgeID,
		Trigger:     trigger,
		Mode:        mode,
	}, 3)
}

// MaybeEnqueueDiscoverKnowledge loads the knowledge row and enqueues discovery if eligible.
func MaybeEnqueueDiscoverKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, trigger string) {
	if q == nil || knowledgeID == uuid.Nil {
		return
	}
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		log.Printf("[knowledgesvc] discovery enqueue load knowledge=%s: %v", knowledgeID, err)
		return
	}
	if k.Status != "ready" && k.Status != "degraded" {
		return
	}
	profile := k.DiscoveryProfile
	if discovery.KnowledgeDIOn(k) {
		profile = "deep"
	}
	if err := EnqueueDiscoverKnowledge(ctx, q, knowledgeID, profile, trigger); err != nil {
		log.Printf("[knowledgesvc] discovery enqueue knowledge=%s: %v", knowledgeID, err)
	}
}
