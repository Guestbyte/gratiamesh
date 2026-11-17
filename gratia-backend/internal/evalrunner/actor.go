package evalrunner

import (
	"context"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
)

// withEvalActor attaches run.CreatedBy so platform gm_* tools see an authenticated user.
// EvalRunJob runs without HTTP JWT; without this, requirePerm returns "not authenticated".
func withEvalActor(ctx context.Context, run db.GratiaEvalRun) context.Context {
	if !run.CreatedBy.Valid || run.CreatedBy.UUID == uuid.Nil {
		return ctx
	}
	return auth.ContextWithUserID(ctx, run.CreatedBy.UUID)
}
