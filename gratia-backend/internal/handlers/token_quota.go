package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/agents/contextpolicy"
	"gratia/internal/alerts"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/httpx"
	"gratia/internal/rbac"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
)

// enforceTokenQuotas runs the FinOps pre-check. Returns false if the
// response was already written (403 or 500).
// reserved is EstimateInputTokens for the pending user message / body (0 ok).
func enforceTokenQuotas(w http.ResponseWriter, ctx context.Context, queries *db.Queries, subjects guardrails.Subjects, reserved int64) bool {
	if queries == nil || db.Pool == nil {
		return true
	}
	d, err := guardrails.EvaluateTokenQuotas(ctx, queries, subjects, time.Now().UTC(), reserved)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/token_quota", err)
		return false
	}
	if d.Allow {
		alerts.MaybeQuotaWarning(ctx, queries, subjects, time.Now().UTC(), reserved)
		return true
	}
	webhooks.EmitUsageQuotaExceeded(ctx, d.Subject, d.Message, d.Period, d.Used, d.Limit, d.Reserved)
	writeTokenQuotaExceeded(w, d)
	return false
}

func writeTokenQuotaExceeded(w http.ResponseWriter, d guardrails.Decision) {
	payload := map[string]any{
		"error":   "token_quota_exceeded",
		"subject": d.Subject,
		"message": d.Message,
		"used":    d.Used,
		"limit":   d.Limit,
		"period":  d.Period,
	}
	if d.Reserved > 0 {
		payload["estimated_input"] = d.Reserved
	}
	if d.ResetsAt != nil {
		payload["resets_at"] = d.ResetsAt.UTC().Format(time.RFC3339)
	}
	httpx.WriteJSON(w, http.StatusForbidden, payload)
}

// encodeTokenQuotaForStore validates UI/API quota JSON. nil/null → SQL NULL (inherit).
func encodeTokenQuotaForStore(raw json.RawMessage, defaultTZ string) ([]byte, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	spec, err := guardrails.ParseSpec(raw)
	if err != nil {
		return nil, err
	}
	if spec == nil {
		return nil, nil
	}
	norm, err := guardrails.NormalizeSpec(spec, defaultTZ)
	if err != nil {
		return nil, err
	}
	return guardrails.SpecToJSON(norm)
}

func encodeRunBudgetForStore(raw json.RawMessage) ([]byte, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	b, err := guardrails.ParseRunBudget(raw)
	if err != nil {
		return nil, err
	}
	return guardrails.RunBudgetToJSON(b)
}

func encodeContextPolicyForStore(raw json.RawMessage) ([]byte, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	p, err := contextpolicy.Parse(raw)
	if err != nil {
		return nil, err
	}
	return json.Marshal(p)
}

func tokenQuotaAPI(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

func nullUUID(id uuid.UUID) uuid.NullUUID {
	return uuid.NullUUID{UUID: id, Valid: true}
}

// GetTokenQuotaStatus returns current-window usage % for the requested subjects.
// Query: optional agent_id, llm_id, user_id (admin or self). Always includes
// the authenticated user when no user_id is given (or when user_id=self).
func GetTokenQuotaStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	uidStr, _ := auth.CurrentUserID(ctx)
	callerID, _ := uuid.Parse(uidStr)

	subjects := guardrails.Subjects{}

	userIDRaw := strings.TrimSpace(r.URL.Query().Get("user_id"))
	switch {
	case userIDRaw == "" || userIDRaw == "me" || userIDRaw == "self":
		subjects.UserID = callerID
	default:
		uid, err := uuid.Parse(userIDRaw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid user_id")
			return
		}
		if uid != callerID {
			if callerID == uuid.Nil {
				httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
				return
			}
			ok, err := rbac.Shared(queries).HasPermission(ctx, callerID, rbac.PermUsersRead)
			if err != nil || !ok {
				// Fallback: ui.admin_access covers operators who can see quotas broadly.
				okAdmin, errAdmin := rbac.Shared(queries).HasPermission(ctx, callerID, rbac.PermUIAdminAccess)
				if errAdmin != nil || !okAdmin {
					httpx.WriteError(w, http.StatusForbidden, "forbidden")
					return
				}
			}
		}
		subjects.UserID = uid
	}

	if raw := strings.TrimSpace(r.URL.Query().Get("agent_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid agent_id")
			return
		}
		subjects.AgentID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("llm_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid llm_id")
			return
		}
		subjects.LLMID = uuid.NullUUID{UUID: id, Valid: true}
	}

	// Entity-only views (edit agent/llm/user): skip unrelated subjects when
	// only=agent|llm|user is set.
	only := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("only")))
	switch only {
	case "agent":
		subjects.UserID = uuid.Nil
		subjects.LLMID = uuid.NullUUID{}
	case "llm":
		subjects.UserID = uuid.Nil
		subjects.AgentID = uuid.NullUUID{}
	case "user":
		subjects.AgentID = uuid.NullUUID{}
		subjects.LLMID = uuid.NullUUID{}
	}

	statuses, err := guardrails.StatusTokenQuotas(ctx, queries, subjects, time.Now().UTC())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/token_quota_status", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"statuses": statuses})
}
