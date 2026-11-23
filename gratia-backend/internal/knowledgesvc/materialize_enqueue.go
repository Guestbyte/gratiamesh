package knowledgesvc

import (
	"context"
	"log"

	"gratia/internal/db"
	"gratia/internal/jobqueue"

	"github.com/google/uuid"
)

const materializeRecordsJobKind = "MaterializeRecordsJob"

// MaybeEnqueueMaterializeRecords enqueues MaterializeRecordsJob for each
// knowledge↔DP link with materialize_on_reindex after RAG reindex finishes.
func MaybeEnqueueMaterializeRecords(ctx context.Context, q *db.Queries, knowledgeID uuid.UUID) {
	links, err := q.ListMaterializeLinksForKnowledge(ctx, knowledgeID)
	if err != nil {
		log.Printf("[materialize] list links knowledge=%s: %v", knowledgeID, err)
		return
	}
	for _, link := range links {
		if err := jobqueue.Enqueue(ctx, q, materializeRecordsJobKind, map[string]any{
			"data_product_id": link.DataProductID.String(),
			"knowledge_id":    knowledgeID.String(),
		}, 3); err != nil {
			log.Printf("[materialize] enqueue dp=%s: %v", link.DataProductID, err)
		}
	}
}
