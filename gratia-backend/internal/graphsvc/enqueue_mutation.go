package graphsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/jobqueue"

	"gratia/internal/repository/graphrepo"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// KindGraphMutation is the background_jobs kind for graph memory writes.
const KindGraphMutation = "GraphMutationJob"

// GraphMutationJobArgs is the background_jobs payload.
type GraphMutationJobArgs struct {
	MutationID  uuid.UUID `json:"mutation_id"`
	KnowledgeID uuid.UUID `json:"knowledge_id"`
	AgentID     uuid.UUID `json:"agent_id"`
	RunID       uuid.UUID `json:"run_id"`
}

// EnqueueMutation persists a pending mutation and enqueues GraphMutationJob.
func EnqueueMutation(
	ctx context.Context,
	q *db.Queries,
	knowledgeID uuid.UUID,
	agentID, runID uuid.UUID,
	ops []graphrepo.GraphOp,
) (db.GratiaKnowledgeGraphMutation, error) {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("get knowledge: %w", err)
	}
	if k.SourceType != "graph" {
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("%w: not a graph collection", ErrPermanent)
	}
	if !k.GraphWriteEnabled {
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("%w: graph writes disabled", ErrPermanent)
	}
	cfg := ParseConfig(k.GraphConfig)
	if err := ValidateOps(ops, cfg); err != nil {
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("%w: %v", ErrPermanent, err)
	}

	key := MakeMutationIdempotencyKey(agentID, runID, ops)
	if existing, err := q.GetGraphMutationByIdempotencyKey(ctx, key); err == nil {
		return existing, nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("idempotency lookup: %w", err)
	}

	rawOps, err := OpsToJSON(ops)
	if err != nil {
		return db.GratiaKnowledgeGraphMutation{}, err
	}

	m, err := q.InsertGraphMutation(ctx, db.InsertGraphMutationParams{
		KnowledgeID:    knowledgeID,
		AgentID:        uuid.NullUUID{UUID: agentID, Valid: agentID != uuid.Nil},
		RunID:          uuid.NullUUID{UUID: runID, Valid: runID != uuid.Nil},
		IdempotencyKey: key,
		Ops:            rawOps,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return q.GetGraphMutationByIdempotencyKey(ctx, key)
		}
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("insert mutation: %w", err)
	}

	args, _ := json.Marshal(GraphMutationJobArgs{
		MutationID:  m.ID,
		KnowledgeID: knowledgeID,
		AgentID:     agentID,
		RunID:       runID,
	})
	if err := jobqueue.Enqueue(ctx, q, KindGraphMutation, args, 5); err != nil {
		_ = FailMutation(ctx, q, m.ID, err.Error())
		return db.GratiaKnowledgeGraphMutation{}, fmt.Errorf("enqueue graph mutation: %w", err)
	}

	return m, nil
}
