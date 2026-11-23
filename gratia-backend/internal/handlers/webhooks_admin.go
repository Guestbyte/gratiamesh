package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/webhooks"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type webhookTriggerCreateReq struct {
	Name               string          `json:"name"`
	Description        string          `json:"description"`
	AgentID            string          `json:"agent_id"`
	ActionType         string          `json:"action_type"`
	MessageTemplate    string          `json:"message_template"`
	ActionConfig       json.RawMessage `json:"action_config"`
	SystemPrefix       string          `json:"system_prefix"`
	Enabled            *bool           `json:"enabled"`
	MaxBodyBytes       *int32          `json:"max_body_bytes"`
	RateLimitPerMinute *int32          `json:"rate_limit_per_minute"`
	IPAllowlist        []string        `json:"ip_allowlist"`
}

type webhookTriggerPatchReq struct {
	Name               *string         `json:"name"`
	Description        *string         `json:"description"`
	AgentID            *string         `json:"agent_id"`
	ActionType         *string         `json:"action_type"`
	MessageTemplate    *string         `json:"message_template"`
	ActionConfig       json.RawMessage `json:"action_config"`
	SystemPrefix       *string         `json:"system_prefix"`
	Enabled            *bool           `json:"enabled"`
	MaxBodyBytes       *int32          `json:"max_body_bytes"`
	RateLimitPerMinute *int32          `json:"rate_limit_per_minute"`
	IPAllowlist        *[]string       `json:"ip_allowlist"`
}

// ListWebhookTriggers handles GET /api/v1/webhooks/triggers.
func ListWebhookTriggers(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	items, err := q.ListWebhookTriggers(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, t := range items {
		out = append(out, webhookTriggerPublic(t))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

// CreateWebhookTrigger handles POST /api/v1/webhooks/triggers.
func CreateWebhookTrigger(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	user, ok := requireAdmin(w, r, q)
	if !ok {
		return
	}
	var req webhookTriggerCreateReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}
	agentID, err := uuid.Parse(strings.TrimSpace(req.AgentID))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent_id")
		return
	}
	if _, err := q.GetAgentByID(r.Context(), agentID); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "agent not found")
		return
	}
	actionType := strings.TrimSpace(req.ActionType)
	if actionType == "" {
		actionType = "agent_prompt"
	}
	if err := validateInboundActionType(actionType); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg, err := mergeActionConfig(req.ActionConfig, req.SystemPrefix)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid action_config")
		return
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
	tpl := req.MessageTemplate
	if strings.TrimSpace(tpl) == "" {
		tpl = "{{body}}"
	}
	if actionType == "agent_prompt" {
		if err := webhooks.ValidateTemplate(tpl); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	maxBody := int32(262144)
	if req.MaxBodyBytes != nil && *req.MaxBodyBytes > 0 {
		maxBody = *req.MaxBodyBytes
	}
	rate := int32(60)
	if req.RateLimitPerMinute != nil && *req.RateLimitPerMinute > 0 {
		rate = *req.RateLimitPerMinute
	}
	allow, err := normalizeIPAllowlist(req.IPAllowlist)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	sec, err := webhooks.GenerateSecret()
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	row, err := q.CreateWebhookTrigger(r.Context(), db.CreateWebhookTriggerParams{
		Name:               name,
		Description:        strings.TrimSpace(req.Description),
		SecretHash:         sec.Hash,
		SecretEnc:          sec.Enc,
		SecretPrefix:       sec.Prefix,
		AgentID:            agentID,
		ActionType:         actionType,
		MessageTemplate:    tpl,
		ActionConfig:       cfg,
		Enabled:            enabled,
		MaxBodyBytes:       maxBody,
		RateLimitPerMinute: rate,
		IPAllowlist:        allow,
		CreatedBy:          uuid.NullUUID{UUID: user.ID, Valid: true},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: "create", ResourceType: "webhook_trigger",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "created inbound webhook trigger",
	})
	pub := webhookTriggerPublic(row)
	pub["secret"] = sec.Plain
	httpx.WriteJSON(w, http.StatusCreated, pub)
}

// GetWebhookTrigger handles GET /api/v1/webhooks/triggers/{id}.
func GetWebhookTrigger(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := q.GetWebhookTriggerByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, webhookTriggerPublic(row))
}

// WebhooksSummary handles GET /api/v1/webhooks/summary.
func WebhooksSummary(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	counts, err := q.CountWebhookTriggers(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	del, err := q.WebhookDeliveriesSummary24h(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	outDel, err := q.WebhookOutboundDeliveriesSummary24h(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	subCounts, err := q.CountWebhookSubscriptions(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"triggers_total":          counts.Total,
		"triggers_enabled":        counts.Enabled,
		"deliveries_24h":          del.Total,
		"failed_24h":              del.Failed,
		"accepted_24h":            del.Accepted,
		"succeeded_24h":           del.Succeeded,
		"rejected_24h":            del.Rejected,
		"subscriptions_total":     subCounts.Total,
		"subscriptions_enabled":   subCounts.Enabled,
		"outbound_deliveries_24h": outDel.Total,
		"outbound_failed_24h":     outDel.Failed,
		"outbound_succeeded_24h":  outDel.Succeeded,
		"outbound_pending_24h":    outDel.Pending,
	})
}
