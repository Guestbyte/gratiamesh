package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/metrics"
	"gratia/internal/repository/graphrepo"

	"github.com/google/uuid"
)

// GraphMutationWorker applies queued graph memory mutations.
type GraphMutationWorker struct {
	Queries *db.Queries
}

func (w *GraphMutationWorker) Work(ctx context.Context, job *Job) error {
	var args graphsvc.GraphMutationJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}

	m, err := w.Queries.GetGraphMutationByID(ctx, db.GetGraphMutationByIDParams{
		ID:          args.MutationID,
		KnowledgeID: args.KnowledgeID,
	})
	if err != nil {
		return fmt.Errorf("%w: mutation not found: %w", ErrPermanent, err)
	}
	if m.Status == "applied" {
		return nil
	}

	k, err := w.Queries.GetKnowledgeByID(ctx, args.KnowledgeID)
	if err != nil {
		_ = graphsvc.FailMutation(ctx, w.Queries, m.ID, err.Error())
		return fmt.Errorf("%w: knowledge not found", ErrPermanent)
	}

	ops, err := graphsvc.OpsFromJSON(m.Ops)
	if err != nil {
		_ = graphsvc.FailMutation(ctx, w.Queries, m.ID, err.Error())
		return fmt.Errorf("%w: %v", ErrPermanent, err)
	}

	if db.Pool == nil {
		_ = graphsvc.FailMutation(ctx, w.Queries, m.ID, "db pool not initialised")
		return fmt.Errorf("db pool not initialised")
	}

	repo := graphrepo.New(db.Pool)
	var agentID, runID *uuid.UUID
	if args.AgentID != uuid.Nil {
		agentID = &args.AgentID
	}
	if args.RunID != uuid.Nil {
		runID = &args.RunID
	}

	applyErr := graphsvc.ApplyMutationBatch(ctx, db.Pool, w.Queries, repo, args.KnowledgeID, k, ops, agentID, runID)
	if applyErr != nil {
		_ = graphsvc.FailMutation(ctx, w.Queries, m.ID, applyErr.Error())
		metrics.AddGraphMutationFailed()
		if graphsvc.IsPermanent(applyErr) {
			return fmt.Errorf("%w: %v", ErrPermanent, applyErr)
		}
		return applyErr
	}

	if err := graphsvc.MarkMutationApplied(ctx, w.Queries, m.ID); err != nil {
		return fmt.Errorf("mark mutation applied: %w", err)
	}

	metrics.AddGraphMutationApplied()
	log.Printf("[GraphMutation] mutation_id=%s knowledge_id=%s ops=%d", m.ID, args.KnowledgeID, len(ops))
	return nil
}
