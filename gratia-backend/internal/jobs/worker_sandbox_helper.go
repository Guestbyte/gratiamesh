package jobs

import (
	"context"
	"encoding/json"
	"fmt"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/metrics"
	sandboxruntime "gratia/internal/sandbox/runtime"

	"github.com/google/uuid"
)

// SandboxHelperInvokeWorker runs async sandbox-runtime helpers.
type SandboxHelperInvokeWorker struct {
	Queries *db.Queries
}

type sandboxHelperArgs struct {
	SandboxID   string          `json:"sandbox_id"`
	Kind        string          `json:"kind"`
	Name        string          `json:"name"`
	Input       json.RawMessage `json:"input"`
	Depth       int             `json:"depth"`
	TriggeredBy string          `json:"triggered_by"`
}

func (w *SandboxHelperInvokeWorker) Work(ctx context.Context, job *Job) error {
	if w == nil || w.Queries == nil {
		return fmt.Errorf("%w: sandbox helper worker missing queries", ErrPermanent)
	}
	var args sandboxHelperArgs
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: invalid args: %v", ErrPermanent, err)
	}
	sandboxID, err := uuid.Parse(args.SandboxID)
	if err != nil {
		return fmt.Errorf("%w: sandbox_id: %v", ErrPermanent, err)
	}
	sandbox, err := w.Queries.GetSandboxByID(ctx, sandboxID)
	if err != nil {
		return fmt.Errorf("%w: sandbox: %v", ErrPermanent, err)
	}
	ctx = auth.WithSandboxID(ctx, sandboxID)
	ctx = auth.WithSandboxDepth(ctx, args.Depth)
	if args.TriggeredBy != "" {
		ctx = auth.WithSandboxTriggeredBy(ctx, args.TriggeredBy)
	}
	res, err := sandboxruntime.Invoke(ctx, w.Queries, sandbox, sandboxruntime.Request{
		Kind:  args.Kind,
		Name:  args.Name,
		Input: args.Input,
		Depth: args.Depth,
	})
	if err != nil {
		metrics.IncSandboxHelper(args.Kind, "error")
		return err
	}
	if !res.OK {
		metrics.IncSandboxHelper(args.Kind, "error")
		return fmt.Errorf("%w: %s", ErrPermanent, res.Error)
	}
	metrics.IncSandboxHelper(args.Kind, "ok")
	return nil
}
