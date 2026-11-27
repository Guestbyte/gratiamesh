package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"gratia/internal/agentrun"
	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/tools"
	"gratia/internal/webhooks"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// InboundWebhook handles POST /api/v1/hooks/{id} (HMAC auth, no JWT).
// agent_prompt → 202 + async agent run.
// tool_invoke → 200 sync tools.Invoke result (no LLM).
func InboundWebhook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)

	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	trigger, err := q.GetWebhookTriggerByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if !trigger.Enabled {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	maxBody := int64(trigger.MaxBodyBytes)
	if maxBody <= 0 {
		maxBody = 262144
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	if int64(len(body)) > maxBody {
		recordWebhookRejection(ctx, q, trigger.ID, body, r.Header, http.StatusRequestEntityTooLarge, "body too large")
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "body too large")
		return
	}

	if !clientIPAllowed(r, trigger.IPAllowlist) {
		recordWebhookRejection(ctx, q, trigger.ID, body, r.Header, http.StatusForbidden, "ip not allowed")
		httpx.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	if !webhooks.DefaultLimiter.Allow(trigger.ID.String(), int(trigger.RateLimitPerMinute), time.Now()) {
		recordWebhookRejection(ctx, q, trigger.ID, body, r.Header, http.StatusTooManyRequests, "rate limit exceeded")
		httpx.WriteError(w, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}

	plain, err := openWebhookTriggerSecret(r.Context(), trigger)
	if err != nil {
		slog.Error("webhook decrypt secret", "trigger_id", trigger.ID, "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal error")
		return
	}
	ver := webhooks.Verify(r.Header, body, plain, time.Now().UTC(), webhooks.DefaultSkew)
	if !ver.OK {
		slog.Info("webhook signature rejected",
			"trigger_id", trigger.ID,
			"reason", ver.Reason,
			"secret_fp", webhooks.Fingerprint(trigger.SecretHash),
		)
		recordWebhookRejection(ctx, q, trigger.ID, body, r.Header, http.StatusUnauthorized, ver.Reason)
		httpx.WriteError(w, http.StatusUnauthorized, "invalid signature")
		return
	}

	idemKey := webhooks.IdempotencyKeyFrom(r.Header, body, ver.Timestamp)
	if existing, err := q.GetWebhookDeliveryByIdempotency(ctx, db.GetWebhookDeliveryByIdempotencyParams{
		TriggerID: trigger.ID, IdempotencyKey: idemKey,
	}); err == nil {
		respondWebhookIdempotent(w, existing, trigger.ActionType)
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteInternalError(w, "handlers/hooks_inbound", err)
		return
	}

	switch trigger.ActionType {
	case "agent_prompt":
		inboundAgentPrompt(w, r, ctx, q, trigger, body, idemKey)
	case "tool_invoke":
		inboundToolInvoke(w, r, ctx, q, trigger, body, idemKey)
	default:
		httpx.WriteError(w, http.StatusNotImplemented, "action_type not supported")
	}
}

func inboundAgentPrompt(w http.ResponseWriter, r *http.Request, ctx context.Context, q *db.Queries, trigger db.GratiaWebhookTrigger, body []byte, idemKey string) {
	msg, err := webhooks.Render(
		trigger.MessageTemplate,
		body,
		r.Header,
		webhooks.SystemPrefixFromConfig(trigger.ActionConfig),
	)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "template render failed")
		return
	}

	userID, ok := placeholderUserID(trigger)
	if !ok {
		httpx.WriteError(w, http.StatusInternalServerError, "trigger has no created_by user")
		return
	}

	headersJSON, _ := json.Marshal(redactHeaders(r.Header))
	delivery, err := q.InsertWebhookDelivery(ctx, db.InsertWebhookDeliveryParams{
		TriggerID:      trigger.ID,
		IdempotencyKey: idemKey,
		Status:         "accepted",
		HTTPStatus:     pgtype.Int4{Int32: http.StatusAccepted, Valid: true},
		RequestHeaders: headersJSON,
		RequestBody:    body,
		ErrorMessage:   pgtype.Text{},
		AgentRunID:     uuid.NullUUID{},
	})
	if err != nil {
		if existing, getErr := q.GetWebhookDeliveryByIdempotency(ctx, db.GetWebhookDeliveryByIdempotencyParams{
			TriggerID: trigger.ID, IdempotencyKey: idemKey,
		}); getErr == nil {
			respondAccepted(w, existing)
			return
		}
		httpx.WriteInternalError(w, "handlers/hooks_inbound", err)
		return
	}

	sess, err := q.CreateChatSession(ctx, db.CreateChatSessionParams{
		UserID:   userID,
		AgentID:  uuid.NullUUID{UUID: trigger.AgentID, Valid: true},
		Title:    pgtype.Text{String: "webhook:" + trigger.Name, Valid: true},
		Metadata: []byte(`{"source":"webhook"}`),
	})
	if err != nil {
		_, _ = q.UpdateWebhookDeliveryStatus(ctx, db.UpdateWebhookDeliveryStatusParams{
			ID:           delivery.ID,
			Status:       "failed",
			HTTPStatus:   pgtype.Int4{Int32: http.StatusAccepted, Valid: true},
			ErrorMessage: pgtype.Text{String: "create session: " + err.Error(), Valid: true},
		})
		httpx.WriteInternalError(w, "handlers/hooks_inbound", err)
		return
	}

	runID, err := agentrun.ScheduleAsyncRunInput(ctx, q, trigger.AgentID, userID, agentrun.AsyncRunInput{
		SessionID:         sess.ID,
		Message:           msg,
		ActingMode:        "autonomous",
		TriggerKind:       "webhook",
		WebhookDeliveryID: delivery.ID.String(),
	})
	if err != nil {
		_, _ = q.UpdateWebhookDeliveryStatus(ctx, db.UpdateWebhookDeliveryStatusParams{
			ID:           delivery.ID,
			Status:       "failed",
			HTTPStatus:   pgtype.Int4{Int32: http.StatusAccepted, Valid: true},
			ErrorMessage: pgtype.Text{String: "schedule run: " + err.Error(), Valid: true},
		})
		httpx.WriteInternalError(w, "handlers/hooks_inbound", err)
		return
	}

	delivery, err = q.UpdateWebhookDeliveryStatus(ctx, db.UpdateWebhookDeliveryStatusParams{
		ID:         delivery.ID,
		Status:     "accepted",
		HTTPStatus: pgtype.Int4{Int32: http.StatusAccepted, Valid: true},
		AgentRunID: uuid.NullUUID{UUID: runID, Valid: true},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/hooks_inbound", err)
		return
	}
	respondAccepted(w, delivery)
}

func inboundToolInvoke(w http.ResponseWriter, r *http.Request, ctx context.Context, q *db.Queries, trigger db.GratiaWebhookTrigger, body []byte, idemKey string) {
	toolID, fixedArgs, err := parseToolInvokeActionConfig(trigger.ActionConfig)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	args, err := mergeInvokeArgs(body, fixedArgs)
	if err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	tool, err := q.GetToolByID(ctx, toolID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "action_config.tool_id not found")
		return
	}
	if tool.ToolType != "mcp" || !tool.Enabled {
		httpx.WriteError(w, http.StatusBadRequest, "tool not invokable")
		return
	}
	schema := tools.InputSchemaFromToolConfig(tool.Config)
	if err := tools.ValidateInvokeArgs(args, schema); err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	headersJSON, _ := json.Marshal(redactHeaders(r.Header))
	delivery, err := q.InsertWebhookDelivery(ctx, db.InsertWebhookDeliveryParams{
		TriggerID:      trigger.ID,
		IdempotencyKey: idemKey,
		Status:         "running",
		HTTPStatus:     pgtype.Int4{Int32: http.StatusOK, Valid: true},
		RequestHeaders: headersJSON,
		RequestBody:    body,
		ErrorMessage:   pgtype.Text{},
		AgentRunID:     uuid.NullUUID{},
	})
	if err != nil {
		if existing, getErr := q.GetWebhookDeliveryByIdempotency(ctx, db.GetWebhookDeliveryByIdempotencyParams{
			TriggerID: trigger.ID, IdempotencyKey: idemKey,
		}); getErr == nil {
			respondWebhookIdempotent(w, existing, trigger.ActionType)
			return
		}
		httpx.WriteInternalError(w, "handlers/hooks_inbound", err)
		return
	}

	timeout := 30 * time.Second
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	callCtx = tools.WithWebhookToolScope(callCtx, delivery.ID, tool.ID, tool.Name)

	res, invErr := tools.Invoke(callCtx, q, tool.ID, args)
	if invErr != nil {
		status := http.StatusBadGateway
		msg := "tool execution failed"
		if errors.Is(invErr, context.DeadlineExceeded) || strings.Contains(invErr.Error(), "timeout") || strings.Contains(invErr.Error(), "deadline exceeded") {
			status = http.StatusGatewayTimeout
			msg = "timeout"
		}
		_, _ = q.UpdateWebhookDeliveryStatus(ctx, db.UpdateWebhookDeliveryStatusParams{
			ID:           delivery.ID,
			Status:       "failed",
			HTTPStatus:   pgtype.Int4{Int32: int32(status), Valid: true},
			ErrorMessage: pgtype.Text{String: msg, Valid: true},
		})
		httpx.WriteError(w, status, msg)
		return
	}

	resultText := res.Result
	const maxStore = 256 * 1024
	if len(resultText) > maxStore {
		resultText = resultText[:maxStore]
	}
	delivery, err = q.UpdateWebhookDeliveryStatus(ctx, db.UpdateWebhookDeliveryStatusParams{
		ID:         delivery.ID,
		Status:     "succeeded",
		HTTPStatus: pgtype.Int4{Int32: http.StatusOK, Valid: true},
		ResultText: pgtype.Text{String: resultText, Valid: true},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/hooks_inbound", err)
		return
	}
	respondToolInvokeOK(w, delivery, tool.Name, res.LatencyMS)
}

func respondToolInvokeOK(w http.ResponseWriter, d db.GratiaWebhookDelivery, toolName string, latencyMS int64) {
	payload := map[string]any{
		"ok":          true,
		"delivery_id": d.ID.String(),
		"status":      "succeeded",
		"tool":        toolName,
		"latency_ms":  latencyMS,
		"result":      "",
	}
	if d.ResultText.Valid {
		payload["result"] = d.ResultText.String
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}

func respondWebhookIdempotent(w http.ResponseWriter, d db.GratiaWebhookDelivery, actionType string) {
	if actionType == "tool_invoke" {
		switch d.Status {
		case "succeeded":
			toolName := ""
			latency := int64(0)
			respondToolInvokeOK(w, d, toolName, latency)
			return
		case "failed":
			status := http.StatusBadGateway
			if d.HTTPStatus.Valid {
				status = int(d.HTTPStatus.Int32)
			}
			msg := "tool execution failed"
			if d.ErrorMessage.Valid && d.ErrorMessage.String != "" {
				msg = d.ErrorMessage.String
			}
			httpx.WriteError(w, status, msg)
			return
		}
	}
	respondAccepted(w, d)
}

func respondAccepted(w http.ResponseWriter, d db.GratiaWebhookDelivery) {
	payload := map[string]any{
		"delivery_id": d.ID.String(),
		"status":      "accepted",
	}
	if d.AgentRunID.Valid {
		payload["agent_run_id"] = d.AgentRunID.UUID.String()
	}
	httpx.WriteJSON(w, http.StatusAccepted, payload)
}

func placeholderUserID(t db.GratiaWebhookTrigger) (uuid.UUID, bool) {
	if t.CreatedBy.Valid {
		return t.CreatedBy.UUID, true
	}
	return uuid.Nil, false
}

func clientIPAllowed(r *http.Request, allowlist []string) bool {
	if len(allowlist) == 0 {
		return true
	}
	ipStr := clientIP(r)
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	for _, entry := range allowlist {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if _, network, err := net.ParseCIDR(entry); err == nil {
			if network.Contains(ip) {
				return true
			}
			continue
		}
		if allowed := net.ParseIP(entry); allowed != nil && allowed.Equal(ip) {
			return true
		}
	}
	return false
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func redactHeaders(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, vals := range h {
		lk := strings.ToLower(k)
		if lk == "authorization" || lk == "cookie" || strings.Contains(lk, "signature") {
			out[k] = "[redacted]"
			continue
		}
		if len(vals) > 0 {
			out[k] = vals[0]
		}
	}
	return out
}

func recordWebhookRejection(ctx context.Context, q *db.Queries, triggerID uuid.UUID, body []byte, headers http.Header, httpStatus int, reason string) {
	headersJSON, err := json.Marshal(redactHeaders(headers))
	if err != nil {
		headersJSON = []byte("{}")
	}
	storeBody := body
	const maxStore = 4096
	if len(storeBody) > maxStore {
		storeBody = storeBody[:maxStore]
	}
	_, err = q.InsertWebhookDelivery(ctx, db.InsertWebhookDeliveryParams{
		TriggerID:      triggerID,
		IdempotencyKey: "reject:" + uuid.New().String(),
		Status:         "rejected",
		HTTPStatus:     pgtype.Int4{Int32: int32(httpStatus), Valid: true},
		RequestHeaders: headersJSON,
		RequestBody:    storeBody,
		ErrorMessage:   pgtype.Text{String: reason, Valid: true},
		AgentRunID:     uuid.NullUUID{},
	})
	if err != nil {
		slog.Debug("webhook rejection delivery insert failed", "trigger_id", triggerID, "err", err)
	}
	if httpStatus == http.StatusUnauthorized || httpStatus == http.StatusForbidden {
		alerts.MaybeWebhookInboundAuthFailed(ctx, q, triggerID, reason)
	}
}
