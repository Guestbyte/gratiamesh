package knowledgesvc

import (
	"context"
	"encoding/json"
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
}

// EnqueueDiscoverKnowledge schedules L0+L1 discovery when profile ≠ off.
func EnqueueDiscoverKnowledge(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID, profile, trigger string) error {
	if knowledgeID == uuid.Nil {
		return fmt.Errorf("knowledge_id required")
	}
	profile, err := discovery.NormalizeProfile(profile)
	if err != nil {
		return err
	}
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
	args, err := json.Marshal(DiscoverKnowledgeJobArgs{
		KnowledgeID: knowledgeID,
		Profile:     profile,
		Trigger:     trigger,
	})
	if err != nil {
		return err
	}
	return jobqueue.Enqueue(ctx, q, discoverKnowledgeJobKind, args, 3)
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
	if err := EnqueueDiscoverKnowledge(ctx, q, knowledgeID, k.DiscoveryProfile, trigger); err != nil {
		log.Printf("[knowledgesvc] discovery enqueue knowledge=%s: %v", knowledgeID, err)
	}
}
