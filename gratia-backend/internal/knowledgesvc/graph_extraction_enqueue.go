package knowledgesvc

import (
	"context"
	"errors"
	"log"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/jobcontrol"
	"gratia/internal/jobqueue"

	"github.com/google/uuid"
)

const extractEntitiesJobKind = "ExtractEntitiesJob"

// MaxExtractEntitiesPending is the single-queue pending ceiling for
// ExtractEntitiesJob. Excess chunks are not deferred into a second queue;
// MaybeFillExtractEntities re-enqueues into the same kind when slots free.
const MaxExtractEntitiesPending = 200

type extractEntitiesJobPayload struct {
	GraphKnowledgeID  uuid.UUID `json:"graph_knowledge_id"`
	SourceKnowledgeID uuid.UUID `json:"source_knowledge_id"`
	ChunkID           uuid.UUID `json:"chunk_id"`
}

// enqueueGraphExtractionJobs schedules entity extraction for chunks that still
// need it, up to MaxExtractEntitiesPending across the kind (one queue).
func enqueueGraphExtractionJobs(ctx context.Context, q *db.Queries, sourceKnowledgeID uuid.UUID) {
	if q == nil || sourceKnowledgeID == uuid.Nil {
		return
	}
	targets, err := graphsvc.GraphExtractionTargets(ctx, q, sourceKnowledgeID)
	if err != nil {
		log.Printf("[knowledgesvc] graph extraction targets knowledge=%s: %v", sourceKnowledgeID, err)
		return
	}
	if len(targets) == 0 {
		return
	}
	for _, graphID := range targets {
		MaybeFillExtractEntities(ctx, q, graphID, sourceKnowledgeID)
	}
}

// MaybeFillExtractEntities enqueues up to the global pending ceiling for one
// (graph, source) pair. Same kind/table — not a parallel deferred queue.
func MaybeFillExtractEntities(ctx context.Context, q *db.Queries, graphKnowledgeID, sourceKnowledgeID uuid.UUID) {
	if q == nil || graphKnowledgeID == uuid.Nil || sourceKnowledgeID == uuid.Nil {
		return
	}
	pending, err := q.CountPendingBackgroundJobsByKind(ctx, extractEntitiesJobKind)
	if err != nil {
		log.Printf("[knowledgesvc] count pending extract: %v", err)
		return
	}
	budget := int32(MaxExtractEntitiesPending) - int32(pending)
	if budget <= 0 {
		return
	}
	ids, err := q.ListChunkIDsNeedingEntityExtraction(ctx, db.ListChunkIDsNeedingEntityExtractionParams{
		SourceKnowledgeID: sourceKnowledgeID,
		GraphKnowledgeID:  graphKnowledgeID.String(),
		Lim:               budget,
	})
	if err != nil {
		log.Printf("[knowledgesvc] list chunks needing extract graph=%s source=%s: %v", graphKnowledgeID, sourceKnowledgeID, err)
		return
	}
	var skipped int
	for _, chunkID := range ids {
		if err := enqueueExtractEntitiesJob(ctx, q, graphKnowledgeID, sourceKnowledgeID, chunkID); err != nil {
			if errors.Is(err, jobcontrol.ErrKindPaused) {
				return
			}
			skipped++
			log.Printf("[knowledgesvc] enqueue extract graph=%s chunk=%s: %v", graphKnowledgeID, chunkID, err)
		}
	}
	if n := len(ids); n > 0 {
		log.Printf("[knowledgesvc] extract fill graph=%s source=%s enqueued~=%d pending_kind=%d",
			graphKnowledgeID, sourceKnowledgeID, n-skipped, pending)
	}
}

func enqueueExtractEntitiesJob(
	ctx context.Context,
	q *db.Queries,
	graphKnowledgeID, sourceKnowledgeID, chunkID uuid.UUID,
) error {
	// Pass the struct; jobqueue.Enqueue marshals args itself (do not pre-Marshal).
	// Dedupe per (graph, chunk): a concurrent reindex of the same collection
	// must not extract the same chunk twice.
	return jobqueue.EnqueueWithOpts(ctx, q, extractEntitiesJobKind, extractEntitiesJobPayload{
		GraphKnowledgeID:  graphKnowledgeID,
		SourceKnowledgeID: sourceKnowledgeID,
		ChunkID:           chunkID,
	}, 5, jobqueue.EnqueueOpts{DedupeKey: "extract:" + graphKnowledgeID.String() + ":" + chunkID.String()})
}
