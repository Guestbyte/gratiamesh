package handlers

import (
	"context"
	"net/http"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/rbac"

	"github.com/google/uuid"
)

func canReadAllRuns(ctx context.Context, userID uuid.UUID) bool {
	if _, scoped := auth.TokenScopes(ctx); scoped {
		return false
	}
	if _, channel := auth.EmbedChannelID(ctx); channel {
		return false
	}
	ok, err := rbac.Shared(db.New(db.Pool)).HasPermission(ctx, userID, rbac.PermRunsReadAll)
	return err == nil && ok
}

// authorizeRunRead hides other users' runs unless the caller can read all runs.
// Cross-user reads are audited without recording run contents.
func authorizeRunRead(w http.ResponseWriter, r *http.Request, run db.GratiaAgentRun, action string) bool {
	userID, err := authenticatedRunUserID(r)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return false
	}
	if run.UserID == userID {
		return true
	}
	if !canReadAllRuns(r.Context(), userID) {
		httpx.WriteError(w, http.StatusNotFound, "run not found")
		return false
	}
	audit.Record(r.Context(), db.New(db.Pool), audit.Event{
		Action:       action,
		ResourceType: "agent_run",
		ResourceID:   run.ID.String(),
		Summary:      "read another user's agent run",
		Detail: map[string]interface{}{
			"run_id":         run.ID.String(),
			"target_user_id": run.UserID.String(),
		},
	})
	return true
}

func addRunCost(ctx context.Context, runID uuid.UUID, out map[string]any) error {
	var cost *float64
	var costCenter *string
	var unpriced int64
	err := db.Pool.QueryRow(ctx, `
		SELECT SUM(cost_estimate)::float8, MAX(cost_center),
		       COUNT(*) FILTER (WHERE cost_estimate IS NULL)
		FROM gratia.usage_log WHERE run_id=$1`, runID).Scan(&cost, &costCenter, &unpriced)
	if err != nil {
		return err
	}
	out["cost_estimate"] = cost
	out["cost_center"] = costCenter
	out["unpriced_requests"] = unpriced
	return nil
}
