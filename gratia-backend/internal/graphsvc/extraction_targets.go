package graphsvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// GraphExtractionTargets returns graph collection IDs that should receive
// entity extraction from chunks in sourceKnowledgeID.
//
//   - source_type=graph → the collection itself (documents uploaded to graph).
//   - other source types → graph collections linked via agents.knowledge_ids.
func GraphExtractionTargets(ctx context.Context, q *db.Queries, sourceKnowledgeID uuid.UUID) ([]uuid.UUID, error) {
	if q == nil || sourceKnowledgeID == uuid.Nil {
		return nil, nil
	}
	k, err := q.GetKnowledgeByID(ctx, sourceKnowledgeID)
	if err != nil {
		return nil, err
	}
	if k.SourceType == "graph" {
		return []uuid.UUID{sourceKnowledgeID}, nil
	}
	rows, err := q.ListGraphKnowledgeIDsLinkedTo(ctx, sourceKnowledgeID)
	if err != nil {
		return nil, err
	}
	return rows, nil
}
