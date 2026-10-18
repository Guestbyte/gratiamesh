package jobs

import (
	"context"
	"encoding/json"

	"gratia/internal/agentmemory"
	"gratia/internal/db"

	"github.com/google/uuid"
)

type AgentMemorySyncJobArgs struct {
	MemoryID string `json:"memory_id"`
}

type AgentMemorySyncWorker struct {
	Queries *db.Queries
}

func (w *AgentMemorySyncWorker) Work(ctx context.Context, job *Job) error {
	var args AgentMemorySyncJobArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return err
	}
	id, err := uuid.Parse(args.MemoryID)
	if err != nil {
		return ErrPermanent
	}
	return agentmemory.SyncMemory(ctx, w.Queries, id)
}
