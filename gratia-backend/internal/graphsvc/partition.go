package graphsvc

import (
	"context"
	"fmt"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// PartitionKnowledgeIDs splits linked collection IDs by source_type.
func PartitionKnowledgeIDs(ctx context.Context, q *db.Queries, ids []uuid.UUID) (vectorIDs, graphIDs, remoteIDs []uuid.UUID, err error) {
	if len(ids) == 0 {
		return nil, nil, nil, nil
	}
	rows, err := q.ListKnowledgeSourceTypesByIDs(ctx, ids)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list knowledge source types: %w", err)
	}
	for _, row := range rows {
		switch row.SourceType {
		case "graph":
			graphIDs = append(graphIDs, row.ID)
		case "azure_ai_search":
			remoteIDs = append(remoteIDs, row.ID)
		default:
			vectorIDs = append(vectorIDs, row.ID)
		}
	}
	return vectorIDs, graphIDs, remoteIDs, nil
}

// IsGraphKnowledge returns true when the collection is source_type=graph.
func IsGraphKnowledge(k db.GratiaKnowledge) bool {
	return k.SourceType == "graph"
}
