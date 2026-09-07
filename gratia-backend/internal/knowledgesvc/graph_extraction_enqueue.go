package knowledgesvc

import (
	"context"
	"log"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/jobqueue"

	"github.com/google/uuid"
)

const extractEntitiesJobKind = "ExtractEntitiesJob"

type extractEntitiesJobPayload struct {
	GraphKnowledgeID  uuid.UUID `json:"graph_knowledge_id"`
	SourceKnowledgeID uuid.UUID `json:"source_knowledge_id"`
	ChunkID           uuid.UUID `json:"chunk_id"`
}

// enqueueGraphExtractionJobs schedules entity extraction for every chunk
// in a reindexed collection into linked graph memory targets.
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
	chunks, err := q.ListChunksByKnowledgeID(ctx, sourceKnowledgeID)
	if err != nil {
		log.Printf("[knowledgesvc] list chunks for extraction knowledge=%s: %v", sourceKnowledgeID, err)
		return
	}
	for _, graphID := range targets {
		for _, ch := range chunks {
			if err := enqueueExtractEntitiesJob(ctx, q, graphID, sourceKnowledgeID, ch.ID); err != nil {
				log.Printf("[knowledgesvc] enqueue extract graph=%s chunk=%s: %v", graphID, ch.ID, err)
			}
		}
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
