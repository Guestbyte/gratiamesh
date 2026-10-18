package graphsvc

import (
	"context"
	"fmt"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// PartitionKnowledgeIDs splits linked collection IDs by source_type.
func PartitionKnowledgeIDs(ctx context.Context, q *db.Queries, ids []uuid.UUID) (vectorIDs, graphIDs []uuid.UUID, err error) {
	if len(ids) == 0 {
		return nil, nil, nil
	}
	rows, err := q.ListKnowledgeSourceTypesByIDs(ctx, ids)
	if err != nil {
		return nil, nil, fmt.Errorf("list knowledge source types: %w", err)
	}
	for _, row := range rows {
		if row.SourceType == "graph" {
			graphIDs = append(graphIDs, row.ID)
		} else {
			vectorIDs = append(vectorIDs, row.ID)
		}
	}
	return vectorIDs, graphIDs, nil
}

// IsGraphKnowledge returns true when the collection is source_type=graph.
func IsGraphKnowledge(k db.GratiaKnowledge) bool {
	return k.SourceType == "graph"
}
