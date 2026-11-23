package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/tools"
	"gratia/internal/webhooks"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ToolHTTPInvoke handles POST /api/v1/t/{id} (Bearer sl_* or tk_*).
func ToolHTTPInvoke(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := db.New(db.Pool)

	endpointID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	userID, err := uuid.Parse(mustUserID(r))
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid api key")
		return
	}

	ep, err := q.GetToolHTTPEndpointByID(ctx, endpointID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if !ep.Enabled {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	// Scoped tk_* keys may only invoke their bound endpoint.
	if bound, ok := auth.ToolHTTPEndpointIDFromContext(ctx); ok && bound != ep.ID {
		httpx.WriteError(w, http.StatusForbidden, "key not valid for this endpoint")
		return
	}

	if !clientIPAllowed(r, ep.IPAllowlist) {
		httpx.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}

	if !webhooks.DefaultLimiter.Allow("toolhttp:"+ep.ID.String(), int(ep.RateLimitPerMinute), time.Now()) {
		httpx.WriteError(w, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}

	maxBody := int64(ep.MaxBodyBytes)
	if maxBody <= 0 {
		maxBody = 65536
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	if int64(len(body)) > maxBody {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "body too large")
		return
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		body = []byte("{}")
	}

	tool, err := q.GetToolByID(ctx, ep.ToolID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if tool.ToolType != "mcp" {
		httpx.WriteError(w, http.StatusForbidden, "tool type not allowed")
		return
	}
	if !tool.Enabled {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}

	schema := tools.InputSchemaFromToolConfig(tool.Config)
	if err := tools.ValidateInvokeArgs(body, schema); err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	idemKey := toolHTTPIdempotencyKey(r.Header)
	if tryReplayToolHTTPIdempotency(w, q, r, ep.ID, idemKey, body) {
		return
	}

	timeout := time.Duration(ep.TimeoutMs) * time.Millisecond
	if timeout < time.Second {
		timeout = 30 * time.Second
	}
	if timeout > 60*time.Second {
		timeout = 60 * time.Second
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	callCtx = tools.WithHTTPInvokeScope(callCtx, userID, tool.ID, tool.Name)
	reqID := "thttp:" + userID.String()

	res, err := tools.Invoke(callCtx, q, tool.ID, body)
	if err != nil {
		writeToolHTTPInvokeError(w, err)
		return
	}

	payload := map[string]any{
		"ok":         true,
		"tool":       tool.Name,
		"latency_ms": res.LatencyMS,
		"result":     res.Result,
		"request_id": reqID,
	}
	saveToolHTTPIdempotency(q, r, ep.ID, idemKey, body, http.StatusOK, payload)
	httpx.WriteJSON(w, http.StatusOK, payload)
}

func mustUserID(r *http.Request) string {
	id, err := auth.CurrentUserID(r.Context())
	if err != nil {
		return ""
	}
	return id
}

func writeToolHTTPInvokeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, tools.ErrToolNotFound), errors.Is(err, tools.ErrToolDisabled):
		httpx.WriteError(w, http.StatusNotFound, "not found")
	case errors.Is(err, tools.ErrToolTypeUnsupported):
		httpx.WriteError(w, http.StatusForbidden, "tool type not allowed")
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		httpx.WriteError(w, http.StatusGatewayTimeout, "timeout")
	default:
		msg := err.Error()
		if strings.Contains(msg, "deadline exceeded") || strings.Contains(msg, "timeout") {
			httpx.WriteError(w, http.StatusGatewayTimeout, "timeout")
			return
		}
		httpx.WriteError(w, http.StatusBadGateway, "tool execution failed")
	}
}

type toolHTTPPutReq struct {
	Enabled            *bool     `json:"enabled"`
	RateLimitPerMinute *int32    `json:"rate_limit_per_minute"`
	MaxBodyBytes       *int32    `json:"max_body_bytes"`
	TimeoutMs          *int32    `json:"timeout_ms"`
	IPAllowlist        *[]string `json:"ip_allowlist"`
}

// ListToolHTTPSummaries handles GET /api/v1/tools/http-endpoints (auth).
func ListToolHTTPSummaries(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	rows, err := q.ListToolHTTPEndpointSummaries(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_http", err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{
			"id":      row.ID.String(),
			"tool_id": row.ToolID.String(),
			"enabled": row.Enabled,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// GetToolHTTP handles GET /api/v1/tools/{id}/http (admin).
func GetToolHTTP(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	toolID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	tool, err := q.GetToolByID(r.Context(), toolID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	ep, err := q.GetToolHTTPEndpointByToolID(r.Context(), toolID)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteJSON(w, http.StatusOK, toolHTTPPublic(nil, tool))
		return
	}
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_http", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toolHTTPPublic(&ep, tool))
}

// PutToolHTTP handles PUT /api/v1/tools/{id}/http (admin).
func PutToolHTTP(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	user, ok := requireAdmin(w, r, q)
	if !ok {
		return
	}
	toolID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	tool, err := q.GetToolByID(r.Context(), toolID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if tool.ToolType != "mcp" {
		httpx.WriteError(w, http.StatusBadRequest, "http access is only supported for mcp tools")
		return
	}

	var req toolHTTPPutReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	existing, err := q.GetToolHTTPEndpointByToolID(r.Context(), toolID)
	hasExisting := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteInternalError(w, "handlers/tool_http", err)
		return
	}

	enabled := false
	rate := int32(60)
	maxBody := int32(65536)
	timeout := int32(30000)
	var allow []string
	if hasExisting {
		enabled = existing.Enabled
		rate = existing.RateLimitPerMinute
		maxBody = existing.MaxBodyBytes
		timeout = existing.TimeoutMs
		allow = existing.IPAllowlist
	}
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if req.RateLimitPerMinute != nil {
		rate = *req.RateLimitPerMinute
		if rate < 0 {
			rate = 0
		}
	}
	if req.MaxBodyBytes != nil {
		maxBody = *req.MaxBodyBytes
		if maxBody < 1024 {
			maxBody = 1024
		}
		if maxBody > 1024*1024 {
			maxBody = 1024 * 1024
		}
	}
	if req.TimeoutMs != nil {
		timeout = *req.TimeoutMs
		if timeout < 1000 {
			timeout = 1000
		}
		if timeout > 60000 {
			timeout = 60000
		}
	}
	if req.IPAllowlist != nil {
		normalized, nerr := normalizeIPAllowlist(*req.IPAllowlist)
		if nerr != nil {
			httpx.WriteError(w, http.StatusBadRequest, nerr.Error())
			return
		}
		allow = normalized
	}

	createdBy := uuid.NullUUID{UUID: user.ID, Valid: true}
	if hasExisting && existing.CreatedBy.Valid {
		createdBy = existing.CreatedBy
	}

	ep, err := q.UpsertToolHTTPEndpoint(r.Context(), db.UpsertToolHTTPEndpointParams{
		ToolID:             toolID,
		Enabled:            enabled,
		RateLimitPerMinute: rate,
		MaxBodyBytes:       maxBody,
		TimeoutMs:          timeout,
		IPAllowlist:        allow,
		CreatedBy:          createdBy,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_http", err)
		return
	}

	action := "update"
	if !hasExisting {
		action = "create"
	}
	audit.Record(r.Context(), q, audit.Event{
		Action: action, ResourceType: "tool_http_endpoint",
		ResourceID: ep.ID.String(), ResourceName: tool.Name,
		Summary: "tool http endpoint " + action,
	})
	httpx.WriteJSON(w, http.StatusOK, toolHTTPPublic(&ep, tool))
}

// ListToolHTTPInvocations handles GET /api/v1/tools/{id}/http/invocations (admin).
func ListToolHTTPInvocations(w http.ResponseWriter, r *http.Request) {
	q := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, q); !ok {
		return
	}
	toolID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	limit := int32(50)
	rows, err := q.ListToolInvocationsByToolID(r.Context(), db.ListToolInvocationsByToolIDParams{
		ToolID:   uuid.NullUUID{UUID: toolID, Valid: true},
		RowLimit: limit,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_http", err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		item := map[string]any{
			"id":         row.ID.String(),
			"tool_name":  row.ToolName,
			"ok":         row.Ok,
			"latency_ms": row.LatencyMs,
			"created_at": row.CreatedAt.Time,
		}
		if row.RequestID.Valid {
			item["request_id"] = row.RequestID.String
		}
		if row.ErrorMessage.Valid {
			item["error_message"] = row.ErrorMessage.String
		}
		out = append(out, item)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func toolHTTPPublic(ep *db.GratiaToolHTTPEndpoint, tool db.GratiaTool) map[string]any {
	m := map[string]any{
		"tool_id":   tool.ID.String(),
		"tool_name": tool.Name,
		"tool_type": tool.ToolType,
		"enabled":   false,
	}
	if ep == nil {
		m["endpoint_path"] = ""
		m["rate_limit_per_minute"] = 60
		m["max_body_bytes"] = 65536
		m["timeout_ms"] = 30000
		m["ip_allowlist"] = []string{}
		return m
	}
	m["id"] = ep.ID.String()
	m["enabled"] = ep.Enabled
	m["endpoint_path"] = "/api/v1/t/" + ep.ID.String()
	m["rate_limit_per_minute"] = ep.RateLimitPerMinute
	m["max_body_bytes"] = ep.MaxBodyBytes
	m["timeout_ms"] = ep.TimeoutMs
	allow := ep.IPAllowlist
	if allow == nil {
		allow = []string{}
	}
	m["ip_allowlist"] = allow
	return m
}
