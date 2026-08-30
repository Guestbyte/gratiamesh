package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/webhooks"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// PatchWebhookTrigger handles PATCH /api/v1/webhooks/triggers/{id}.
func PatchWebhookTrigger(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	existing, err := q.GetWebhookTriggerByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	var req webhookTriggerPatchReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := existing.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" {
			httpx.WriteError(w, http.StatusBadRequest, "name is required")
			return
		}
	}
	desc := existing.Description
	if req.Description != nil {
		desc = strings.TrimSpace(*req.Description)
	}
	agentID := existing.AgentID
	if req.AgentID != nil {
		aid, err := uuid.Parse(strings.TrimSpace(*req.AgentID))
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid agent_id")
			return
		}
		if _, err := q.GetAgentByID(r.Context(), aid); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "agent not found")
			return
		}
		agentID = aid
	}
	actionType := existing.ActionType
	if req.ActionType != nil {
		actionType = strings.TrimSpace(*req.ActionType)
		if err := validateInboundActionType(actionType); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	tpl := existing.MessageTemplate
	if req.MessageTemplate != nil {
		tpl = *req.MessageTemplate
		if strings.TrimSpace(tpl) == "" {
			tpl = "{{body}}"
		}
	}
	if actionType == "agent_prompt" {
		if err := webhooks.ValidateTemplate(tpl); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	cfg := existing.ActionConfig
	if len(req.ActionConfig) > 0 || req.SystemPrefix != nil {
		base := existing.ActionConfig
		if len(req.ActionConfig) > 0 {
			base = req.ActionConfig
		}
		var merged []byte
		var mErr error
		if req.SystemPrefix != nil {
			if strings.TrimSpace(*req.SystemPrefix) == "" {
				merged, mErr = mergeActionConfigClearPrefix(base)
			} else {
				merged, mErr = mergeActionConfig(base, *req.SystemPrefix)
			}
		} else {
			merged, mErr = mergeActionConfig(base, webhooks.SystemPrefixFromConfig(existing.ActionConfig))
		}
		if mErr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid action_config")
			return
		}
		cfg = merged
	}
	if actionType == "tool_invoke" {
		toolID, _, err := parseToolInvokeActionConfig(cfg)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		if _, err := q.GetToolByID(r.Context(), toolID); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "action_config.tool_id not found")
			return
		}
	}
	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	maxBody := existing.MaxBodyBytes
	if req.MaxBodyBytes != nil && *req.MaxBodyBytes > 0 {
		maxBody = *req.MaxBodyBytes
	}
	rate := existing.RateLimitPerMinute
	if req.RateLimitPerMinute != nil && *req.RateLimitPerMinute > 0 {
		rate = *req.RateLimitPerMinute
	}
	allow := existing.IPAllowlist
	if req.IPAllowlist != nil {
		normalized, err := normalizeIPAllowlist(*req.IPAllowlist)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		allow = normalized
	}
	row, err := q.UpdateWebhookTrigger(r.Context(), db.UpdateWebhookTriggerParams{
		ID:                 id,
		Name:               name,
		Description:        desc,
		AgentID:            agentID,
		ActionType:         actionType,
		MessageTemplate:    tpl,
		ActionConfig:       cfg,
		Enabled:            enabled,
		MaxBodyBytes:       maxBody,
		RateLimitPerMinute: rate,
		IPAllowlist:        allow,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: "update", ResourceType: "webhook_trigger",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "updated inbound webhook trigger",
	})
	httpx.WriteJSON(w, http.StatusOK, webhookTriggerPublic(row))
}

// RotateWebhookTriggerSecret handles POST /api/v1/webhooks/triggers/{id}/rotate-secret.
func RotateWebhookTriggerSecret(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := q.GetWebhookTriggerByID(r.Context(), id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	sec, err := webhooks.GenerateSecret()
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	row, err := q.RotateWebhookTriggerSecret(r.Context(), db.RotateWebhookTriggerSecretParams{
		ID:           id,
		SecretHash:   sec.Hash,
		SecretEnc:    sec.Enc,
		SecretPrefix: sec.Prefix,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: "rotate_secret", ResourceType: "webhook_trigger",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "rotated inbound webhook secret",
	})
	pub := webhookTriggerPublic(row)
	pub["secret"] = sec.Plain
	httpx.WriteJSON(w, http.StatusOK, pub)
}

// DeleteWebhookTrigger handles DELETE /api/v1/webhooks/triggers/{id}.
func DeleteWebhookTrigger(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	existing, err := q.GetWebhookTriggerByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if err := q.DeleteWebhookTrigger(r.Context(), id); err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: "delete", ResourceType: "webhook_trigger",
		ResourceID: existing.ID.String(), ResourceName: existing.Name,
		Summary: "deleted inbound webhook trigger",
	})
	w.WriteHeader(http.StatusNoContent)
}

// ListWebhookDeliveries handles GET /api/v1/webhooks/triggers/{id}/deliveries.
func ListWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := q.GetWebhookTriggerByID(r.Context(), id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	limit := int32(50)
	offset := int32(0)
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = int32(n)
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = int32(n)
		}
	}
	items, err := q.ListWebhookDeliveriesByTrigger(r.Context(), db.ListWebhookDeliveriesByTriggerParams{
		TriggerID: id, Limit: limit, Offset: offset,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	total, _ := q.CountWebhookDeliveriesByTrigger(r.Context(), id)
	out := make([]map[string]any, 0, len(items))
	for _, d := range items {
		out = append(out, webhookDeliveryPublic(d, false))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out, "total": total})
}

// GetWebhookDelivery handles GET /api/v1/webhooks/deliveries/{id}.
func GetWebhookDelivery(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := q.GetWebhookDeliveryByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	pub := webhookDeliveryPublic(row, true)
	if row.AgentRunID.Valid {
		if run, runErr := q.GetAgentRunByID(r.Context(), row.AgentRunID.UUID); runErr == nil {
			pub["agent_run"] = webhookAgentRunPublic(run)
		}
	}
	httpx.WriteJSON(w, http.StatusOK, pub)
}
