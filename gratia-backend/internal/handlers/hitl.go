package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"gratia/internal/agentrun"
	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/httpx"
	"gratia/internal/metrics"
	"gratia/internal/rbac"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ListPendingHITL returns tool calls waiting for an operator.
func ListPendingHITL(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	expireAndResume(r.Context(), queries)
	rows, err := queries.ListPendingHITLRequests(r.Context(), 50)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/hitl", err)
		return
	}
	uidStr, _ := auth.CurrentUserID(r.Context())
	uid, _ := uuid.Parse(uidStr)
	svc := rbac.Shared(queries)
	sessionFilter := strings.TrimSpace(r.URL.Query().Get("session_id"))
	runFilter := strings.TrimSpace(r.URL.Query().Get("run_id"))
	canRead, _ := svc.HasPermission(r.Context(), uid, "hitl.read")
	canGlobalDecide, _ := svc.HasPermission(r.Context(), uid, "hitl.decide")
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if runFilter != "" && (!row.RunID.Valid || row.RunID.UUID.String() != runFilter) {
			continue
		}
		sid := hitlCheckpointSessionID(row.Checkpoint)
		if sessionFilter != "" && sid != sessionFilter {
			continue
		}
		agent, aerr := queries.GetAgentByID(r.Context(), row.AgentID)
		if aerr != nil {
			continue
		}
		owner := isHITLRunOwner(r.Context(), queries, row, uid)
		canDecide := owner || canDecideHITL(r, svc, uid, agent)
		if !canDecide && !canRead && !canGlobalDecide {
			continue
		}
		item := hitlItemMap(row, agent.Name, canDecide, sid)
		items = append(items, item)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// CountPendingHITL returns pending queue depth for Operate badge.
func CountPendingHITL(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	expireAndResume(r.Context(), queries)
	n, err := queries.CountPendingHITLRequests(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/hitl", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"pending": n})
}

// DecideHITL approves or rejects a pending tool call.
func DecideHITL(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	var body struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	status := ""
	switch body.Decision {
	case "approve", "approved":
		status = "approved"
	case "reject", "rejected":
		status = "rejected"
	default:
		httpx.WriteError(w, http.StatusBadRequest, "decision must be approve or reject")
		return
	}
	queries := db.New(db.Pool)
	row, err := queries.GetHITLRequest(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/hitl", err)
		return
	}
	agent, err := queries.GetAgentByID(r.Context(), row.AgentID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/hitl", err)
		return
	}
	uidStr, _ := auth.CurrentUserID(r.Context())
	uid, _ := uuid.Parse(uidStr)
	svc := rbac.Shared(queries)
	if !isHITLRunOwner(r.Context(), queries, row, uid) && !canDecideHITL(r, svc, uid, agent) {
		httpx.WriteError(w, http.StatusForbidden, "not allowed to decide this request")
		return
	}
	var decidedBy uuid.NullUUID
	if uid != uuid.Nil {
		decidedBy = uuid.NullUUID{UUID: uid, Valid: true}
	}
	row, err = queries.DecideHITLRequest(r.Context(), db.DecideHITLRequestParams{
		ID:             id,
		Status:         status,
		DecidedBy:      decidedBy,
		DecisionReason: strings.TrimSpace(body.Reason),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusConflict, "request is not pending")
			return
		}
		httpx.WriteInternalError(w, "handlers/hitl", err)
		return
	}
	metrics.IncHITL(status)
	audit.Record(r.Context(), queries, audit.Event{
		Action:       "hitl_" + status,
		ResourceType: "hitl_request",
		ResourceID:   row.ID.String(),
		ResourceName: row.ToolName,
		Summary:      "operator " + status + " tool " + row.ToolName,
	})
	if row.RunID.Valid {
		_ = agentrun.MaybeEnqueueHITLResume(r.Context(), queries, row.RunID.UUID)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"id":     row.ID.String(),
		"status": row.Status,
	})
}

func expireAndResume(ctx context.Context, q *db.Queries) {
	expired, err := q.ExpireHITLRequests(ctx)
	if err != nil {
		return
	}
	seen := map[uuid.UUID]struct{}{}
	for _, row := range expired {
		metrics.IncHITL("expired")
		if !row.RunID.Valid {
			continue
		}
		if _, ok := seen[row.RunID.UUID]; ok {
			continue
		}
		seen[row.RunID.UUID] = struct{}{}
		_ = agentrun.MaybeEnqueueHITLResume(ctx, q, row.RunID.UUID)
	}
}

func canDecideHITL(r *http.Request, svc *rbac.Service, userID uuid.UUID, agent db.GratiaAgent) bool {
	if svc == nil || userID == uuid.Nil {
		return false
	}
	policy := guardrails.ParseToolHITL(agent.ToolHitl)
	floor := policy.EffectiveApproverPerm()
	if ok, _ := svc.HasPermission(r.Context(), userID, floor); ok {
		return true
	}
	switch policy.EffectiveApproverPolicy() {
	case guardrails.ApproverAnyWithPerm:
		return false // floor already checked
	case guardrails.ApproverNamed:
		uid := userID.String()
		for _, id := range policy.ApproverUserIDs {
			if strings.EqualFold(strings.TrimSpace(id), uid) {
				return true
			}
		}
		return false
	default: // sponsor
		return agent.SponsorID != uuid.Nil && agent.SponsorID == userID
	}
}

func hitlCheckpointSessionID(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var cp struct {
		SessionID string `json:"session_id"`
	}
	if json.Unmarshal(raw, &cp) != nil {
		return ""
	}
	return strings.TrimSpace(cp.SessionID)
}

func isHITLRunOwner(ctx context.Context, q *db.Queries, row db.GratiaHitlRequest, userID uuid.UUID) bool {
	if q == nil || userID == uuid.Nil || !row.RunID.Valid {
		return false
	}
	run, err := q.GetAgentRunByID(ctx, row.RunID.UUID)
	if err != nil {
		return false
	}
	return run.UserID != uuid.Nil && run.UserID == userID
}

func hitlItemMap(row db.GratiaHitlRequest, agentName string, canDecide bool, sessionID string) map[string]any {
	item := map[string]any{
		"id":          row.ID.String(),
		"agentId":     row.AgentID.String(),
		"agentName":   agentName,
		"toolName":    row.ToolName,
		"riskTier":    row.RiskTier,
		"argsPreview": row.ArgsPreview,
		"expiresAt":   row.ExpiresAt,
		"createdAt":   row.CreatedAt,
		"canDecide":   canDecide,
	}
	if row.RunID.Valid {
		item["runId"] = row.RunID.UUID.String()
	}
	if sessionID != "" {
		item["sessionId"] = sessionID
	}
	return item
}

func pendingHITLForRun(ctx context.Context, q *db.Queries, runID uuid.UUID) []map[string]any {
	rows, err := q.ListHITLRequestsByRun(ctx, uuid.NullUUID{UUID: runID, Valid: true})
	if err != nil || len(rows) == 0 {
		return nil
	}
	now := time.Now().UTC()
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		if row.Status != "pending" || !row.ExpiresAt.Valid || !row.ExpiresAt.Time.After(now) {
			continue
		}
		out = append(out, hitlItemMap(row, "", true, hitlCheckpointSessionID(row.Checkpoint)))
	}
	return out
}
