package graphsvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// EmbeddedDIGraph is true when DI On + probed: the files KB stores its own graph.
func EmbeddedDIGraph(k db.GratiaKnowledge) bool {
	return k.DiEnabled && k.DiLLMProbed
}

// IsGraphCapable is true for legacy source_type=graph or embedded DI write-self.
func IsGraphCapable(k db.GratiaKnowledge) bool {
	return k.SourceType == "graph" || EmbeddedDIGraph(k)
}

// GraphExtractionTargets returns graph collection IDs that should receive
// entity extraction from chunks in sourceKnowledgeID.
//
//   - source_type=graph → the collection itself (documents uploaded to graph).
//   - other source types → graph collections linked via agents.knowledge_ids.
//   - DI On + probed → also the source itself (embedded graph).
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
	if EmbeddedDIGraph(k) {
		seen := map[uuid.UUID]struct{}{sourceKnowledgeID: {}}
		out := []uuid.UUID{sourceKnowledgeID}
		for _, id := range rows {
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
		return out, nil
	}
	return rows, nil
}
