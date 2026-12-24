package evalrunner

import (
	"context"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
)

// withEvalActor attaches the effective user so RAG, tools, and platform gm_* tools
// see an authenticated caller. Prefers run.RunAsUserID (RBAC testing) over run.CreatedBy.
func withEvalActor(ctx context.Context, run db.GratiaEvalRun) context.Context {
	if run.RunAsUserID.Valid && run.RunAsUserID.UUID != uuid.Nil {
		return auth.ContextWithUserID(ctx, run.RunAsUserID.UUID)
	}
	if !run.CreatedBy.Valid || run.CreatedBy.UUID == uuid.Nil {
		return ctx
	}
	return auth.ContextWithUserID(ctx, run.CreatedBy.UUID)
}
