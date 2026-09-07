package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobqueue"
	"gratia/internal/webhooks"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type webhookSubscriptionCreateReq struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	TargetURL   string   `json:"target_url"`
	Events      []string `json:"events"`
	FilterAgent string   `json:"filter_agent_id"`
	FilterKnow  string   `json:"filter_knowledge_id"`
	Enabled     *bool    `json:"enabled"`
	MaxAttempts *int32   `json:"max_attempts"`
}

type webhookSubscriptionPatchReq struct {
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	TargetURL   *string   `json:"target_url"`
	Events      *[]string `json:"events"`
	FilterAgent *string   `json:"filter_agent_id"`
	FilterKnow  *string   `json:"filter_knowledge_id"`
	Enabled     *bool     `json:"enabled"`
	MaxAttempts *int32    `json:"max_attempts"`
}

// ListWebhookSubscriptions handles GET /api/v1/webhooks/subscriptions.
func ListWebhookSubscriptions(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	items, err := q.ListWebhookSubscriptions(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, s := range items {
		out = append(out, webhookSubscriptionPublic(s))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

// CreateWebhookSubscription handles POST /api/v1/webhooks/subscriptions.
func CreateWebhookSubscription(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	user, ok := requireAdmin(w, r, q)
	if !ok {
		return
	}
	var req webhookSubscriptionCreateReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}
	targetURL, err := validateSubscriptionTargetURL(req.TargetURL)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	events := normalizeSubscriptionEvents(req.Events)
	if err := webhooks.ValidateSubscriptionEvents(events); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	filters, err := encodeSubscriptionFilters(req.FilterAgent, req.FilterKnow)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	maxAttempts := int32(8)
	if req.MaxAttempts != nil && *req.MaxAttempts > 0 {
		maxAttempts = *req.MaxAttempts
	}
	if maxAttempts > 32 {
		maxAttempts = 32
	}
	sec, err := webhooks.GenerateSecret()
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	row, err := q.CreateWebhookSubscription(r.Context(), db.CreateWebhookSubscriptionParams{
		Name:         name,
		Description:  strings.TrimSpace(req.Description),
		TargetURL:    targetURL,
		SecretHash:   sec.Hash,
		SecretEnc:    sec.Enc,
		SecretPrefix: sec.Prefix,
		Events:       events,
		Filters:      filters,
		Enabled:      enabled,
		MaxAttempts:  maxAttempts,
		CreatedBy:    uuid.NullUUID{UUID: user.ID, Valid: true},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: "create", ResourceType: "webhook_subscription",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "created outbound webhook subscription",
	})
	pub := webhookSubscriptionPublic(row)
	pub["secret"] = sec.Plain
	httpx.WriteJSON(w, http.StatusCreated, pub)
}

// GetWebhookSubscription handles GET /api/v1/webhooks/subscriptions/{id}.
func GetWebhookSubscription(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := q.GetWebhookSubscriptionByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, webhookSubscriptionPublic(row))
}

// PatchWebhookSubscription handles PATCH /api/v1/webhooks/subscriptions/{id}.
func PatchWebhookSubscription(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	existing, err := q.GetWebhookSubscriptionByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	var req webhookSubscriptionPatchReq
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
	targetURL := existing.TargetURL
	if req.TargetURL != nil {
		targetURL, err = validateSubscriptionTargetURL(*req.TargetURL)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	events := existing.Events
	if req.Events != nil {
		events = normalizeSubscriptionEvents(*req.Events)
		if err := webhooks.ValidateSubscriptionEvents(events); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	filters := existing.Filters
	if req.FilterAgent != nil || req.FilterKnow != nil {
		agentID, knowID := "", ""
		var cur map[string]string
		_ = json.Unmarshal(existing.Filters, &cur)
		if cur != nil {
			agentID, knowID = cur["agent_id"], cur["knowledge_id"]
		}
		if req.FilterAgent != nil {
			agentID = strings.TrimSpace(*req.FilterAgent)
		}
		if req.FilterKnow != nil {
			knowID = strings.TrimSpace(*req.FilterKnow)
		}
		filters, err = encodeSubscriptionFilters(agentID, knowID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	enabled := existing.Enabled
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	maxAttempts := existing.MaxAttempts
	if req.MaxAttempts != nil && *req.MaxAttempts > 0 {
		maxAttempts = *req.MaxAttempts
		if maxAttempts > 32 {
			maxAttempts = 32
		}
	}

	row, err := q.UpdateWebhookSubscription(r.Context(), db.UpdateWebhookSubscriptionParams{
		ID:          id,
		Name:        name,
		Description: desc,
		TargetURL:   targetURL,
		Events:      events,
		Filters:     filters,
		Enabled:     enabled,
		MaxAttempts: maxAttempts,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: "update", ResourceType: "webhook_subscription",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "updated outbound webhook subscription",
	})
	httpx.WriteJSON(w, http.StatusOK, webhookSubscriptionPublic(row))
}

// RotateWebhookSubscriptionSecret handles POST /api/v1/webhooks/subscriptions/{id}/rotate-secret.
func RotateWebhookSubscriptionSecret(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := q.GetWebhookSubscriptionByID(r.Context(), id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	sec, err := webhooks.GenerateSecret()
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	row, err := q.RotateWebhookSubscriptionSecret(r.Context(), db.RotateWebhookSubscriptionSecretParams{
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
		Action: "rotate_secret", ResourceType: "webhook_subscription",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "rotated outbound webhook secret",
	})
	pub := webhookSubscriptionPublic(row)
	pub["secret"] = sec.Plain
	httpx.WriteJSON(w, http.StatusOK, pub)
}

// DeleteWebhookSubscription handles DELETE /api/v1/webhooks/subscriptions/{id}.
func DeleteWebhookSubscription(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	existing, err := q.GetWebhookSubscriptionByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if err := q.DeleteWebhookSubscription(r.Context(), id); err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: "delete", ResourceType: "webhook_subscription",
		ResourceID: existing.ID.String(), ResourceName: existing.Name,
		Summary: "deleted outbound webhook subscription",
	})
	w.WriteHeader(http.StatusNoContent)
}

// TestWebhookSubscription handles POST /api/v1/webhooks/subscriptions/{id}/test.
func TestWebhookSubscription(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	sub, err := q.GetWebhookSubscriptionByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if !sub.Enabled {
		httpx.WriteError(w, http.StatusBadRequest, "subscription is disabled")
		return
	}
	if err := webhooks.EmitSubscriptionTest(r.Context(), q, id); err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"status": "accepted"})
}

// ListWebhookOutboundDeliveries handles GET /api/v1/webhooks/subscriptions/{id}/deliveries.
func ListWebhookOutboundDeliveries(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	if _, err := q.GetWebhookSubscriptionByID(r.Context(), id); err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	limit := int32(50)
	if v := strings.TrimSpace(r.URL.Query().Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 200 {
			limit = int32(n)
		}
	}
	offset := int32(0)
	if v := strings.TrimSpace(r.URL.Query().Get("offset")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = int32(n)
		}
	}
	rows, err := q.ListWebhookOutboundDeliveriesBySubscription(r.Context(), db.ListWebhookOutboundDeliveriesBySubscriptionParams{
		SubscriptionID: id,
		Limit:          limit,
		Offset:         offset,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, d := range rows {
		out = append(out, webhookOutboundDeliveryPublic(d, false))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

// GetWebhookOutboundDelivery handles GET /api/v1/webhooks/outbound-deliveries/{id}.
func GetWebhookOutboundDelivery(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	row, err := q.GetWebhookOutboundDeliveryByID(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, webhookOutboundDeliveryPublic(row, true))
}

// RetryWebhookOutboundDelivery handles POST /api/v1/webhooks/outbound-deliveries/{id}/retry.
func RetryWebhookOutboundDelivery(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	delivery, err := q.ResetWebhookOutboundDeliveryForRetry(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "delivery cannot be retried")
		return
	}
	sub, err := q.GetWebhookSubscriptionByID(r.Context(), delivery.SubscriptionID)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	if err := jobqueue.EnqueueWithOpts(r.Context(), q, jobqueue.KindWebhookDelivery, map[string]uuid.UUID{
		"delivery_id": delivery.ID,
	}, sub.MaxAttempts, jobqueue.EnqueueOpts{DedupeKey: "webhook:" + delivery.ID.String()}); err != nil {
		httpx.WriteInternalError(w, "handlers/webhooks", err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, webhookOutboundDeliveryPublic(delivery, false))
}
