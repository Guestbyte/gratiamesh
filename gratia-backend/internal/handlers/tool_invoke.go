package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/tools"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const adminInvokeTimeout = 60 * time.Second

// ToolInvoke handles POST /api/v1/tools/{id}/invoke (admin JWT/session).
// Sync try path — same tools.Invoke as Function URL; not Bearer-sl_* only.
func ToolInvoke(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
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

	body, err := io.ReadAll(io.LimitReader(r.Body, 65536+1))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	if len(body) > 65536 {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "body too large")
		return
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		body = []byte("{}")
	}

	tool, err := q.GetToolByID(ctx, toolID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if tool.ToolType != "mcp" {
		httpx.WriteError(w, http.StatusBadRequest, "only mcp tools support invoke")
		return
	}
	if !tool.Enabled {
		httpx.WriteError(w, http.StatusBadRequest, "tool is disabled")
		return
	}

	schema := tools.InputSchemaFromToolConfig(tool.Config)
	if err := tools.ValidateInvokeArgs(body, schema); err != nil {
		httpx.WriteError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	callCtx, cancel := context.WithTimeout(ctx, adminInvokeTimeout)
	defer cancel()
	callCtx = tools.WithAdminTryScope(callCtx, user.ID, tool.ID, tool.Name)

	res, err := tools.Invoke(callCtx, q, tool.ID, body)
	if err != nil {
		writeToolHTTPInvokeError(w, err)
		return
	}

	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"tool":       tool.Name,
		"latency_ms": res.LatencyMS,
		"result":     res.Result,
		"request_id": "ttry:" + user.ID.String(),
	})
}

// parseToolInvokeActionConfig reads tool_id (+ optional fixed_args) from webhook action_config.
func parseToolInvokeActionConfig(cfg json.RawMessage) (toolID uuid.UUID, fixedArgs json.RawMessage, err error) {
	var m struct {
		ToolID    string          `json:"tool_id"`
		FixedArgs json.RawMessage `json:"fixed_args"`
		Args      json.RawMessage `json:"args"` // alias for fixed_args
	}
	if len(cfg) == 0 {
		return uuid.Nil, nil, errors.New("action_config.tool_id is required")
	}
	if err := json.Unmarshal(cfg, &m); err != nil {
		return uuid.Nil, nil, errors.New("invalid action_config")
	}
	id, err := uuid.Parse(strings.TrimSpace(m.ToolID))
	if err != nil {
		return uuid.Nil, nil, errors.New("action_config.tool_id is required")
	}
	fixed := m.FixedArgs
	if len(fixed) == 0 {
		fixed = m.Args
	}
	return id, fixed, nil
}

func mergeInvokeArgs(body, fixed json.RawMessage) (json.RawMessage, error) {
	if len(strings.TrimSpace(string(body))) == 0 {
		body = []byte("{}")
	}
	var base map[string]any
	if err := json.Unmarshal(body, &base); err != nil {
		return nil, errors.New("body must be a JSON object")
	}
	if base == nil {
		base = map[string]any{}
	}
	if len(fixed) > 0 {
		var over map[string]any
		if err := json.Unmarshal(fixed, &over); err != nil {
			return nil, errors.New("fixed_args must be a JSON object")
		}
		for k, v := range over {
			base[k] = v
		}
	}
	return json.Marshal(base)
}
