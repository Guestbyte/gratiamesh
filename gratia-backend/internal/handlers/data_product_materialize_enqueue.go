package handlers

import (
	"context"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/jobs"

	"github.com/google/uuid"
)

func enqueueMaterializeRecords(ctx context.Context, q *db.Queries, dataProductID uuid.UUID, knowledgeID *uuid.UUID) (int64, error) {
	dp, err := q.GetDataProductByID(ctx, dataProductID)
	if err != nil {
		return 0, fmt.Errorf("data product not found")
	}
	if !dp.RecordsEnabled || !dp.RecordsRelation.Valid {
		return 0, fmt.Errorf("data product has no records relation")
	}
	payload := map[string]any{
		"data_product_id": dataProductID.String(),
	}
	if knowledgeID != nil {
		payload["knowledge_id"] = knowledgeID.String()
	} else if dp.KnowledgeID.Valid {
		payload["knowledge_id"] = dp.KnowledgeID.UUID.String()
	} else {
		links, lerr := q.ListDataProductKnowledgeLinks(ctx, dataProductID)
		if lerr == nil && len(links) > 0 {
			payload["knowledge_id"] = links[0].KnowledgeID.String()
		}
	}
	if _, ok := payload["knowledge_id"]; !ok {
		return 0, fmt.Errorf("knowledge_id required to materialize")
	}
	job, err := jobs.EnqueueReturning(ctx, q, jobs.KindMaterializeRecords, payload, 3)
	if err != nil {
		return 0, err
	}
	return job.ID, nil
}
