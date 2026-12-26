package handlers

import (
	"context"
	"fmt"

	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/jobs"

	"github.com/google/uuid"
)

func enqueueMaterializeRecords(ctx context.Context, q *db.Queries, dataProductID uuid.UUID, knowledgeID *uuid.UUID) (int64, error) {
	ids, err := enqueueMaterializeRecordsAll(ctx, q, dataProductID, knowledgeID)
	if err != nil || len(ids) == 0 {
		return 0, err
	}
	return ids[0], nil
}

// enqueueMaterializeRecordsAll enqueues MaterializeRecordsJob for the specified knowledgeID
// or, when knowledgeID is nil, for EVERY knowledge base linked to the data product.
func enqueueMaterializeRecordsAll(ctx context.Context, q *db.Queries, dataProductID uuid.UUID, knowledgeID *uuid.UUID) ([]int64, error) {
	dp, err := q.GetDataProductByID(ctx, dataProductID)
	if err != nil {
		return nil, fmt.Errorf("data product not found")
	}
	if dataproducts.IsSQLDataProduct(dp) {
		return nil, fmt.Errorf("sql_query data products are queried live and do not use materialization")
	}
	if !dp.RecordsEnabled {
		return nil, fmt.Errorf("records not enabled; open Schema and enable Records")
	}
	if !dp.RecordsRelation.Valid {
		schema, perr := dataproducts.ParseAttributeSchema(dp.AttributeSchema)
		if perr != nil {
			return nil, fmt.Errorf("attribute schema: %w", perr)
		}
		if _, cerr := ensureRecordsRelation(ctx, q, dp, schema); cerr != nil {
			return nil, fmt.Errorf("create records table: %w", cerr)
		}
		dp, err = q.GetDataProductByID(ctx, dataProductID)
		if err != nil || !dp.RecordsRelation.Valid {
			return nil, fmt.Errorf("data product has no records relation")
		}
	}

	var targets []uuid.UUID
	if knowledgeID != nil {
		targets = []uuid.UUID{*knowledgeID}
	} else {
		links, lerr := q.ListDataProductKnowledgeLinks(ctx, dataProductID)
		if lerr == nil {
			for _, l := range links {
				targets = append(targets, l.KnowledgeID)
			}
		}
		if len(targets) == 0 && dp.KnowledgeID.Valid {
			targets = []uuid.UUID{dp.KnowledgeID.UUID}
		}
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("knowledge_id required to materialize")
	}

	jobIDs := make([]int64, 0, len(targets))
	for _, kid := range targets {
		job, err := jobs.EnqueueReturning(ctx, q, jobs.KindMaterializeRecords, map[string]any{
			"data_product_id": dataProductID.String(),
			"knowledge_id":    kid.String(),
		}, 3)
		if err != nil {
			return nil, err
		}
		jobIDs = append(jobIDs, job.ID)
	}
	return jobIDs, nil
}
