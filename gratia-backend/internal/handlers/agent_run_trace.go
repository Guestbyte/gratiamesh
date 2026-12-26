package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const maxAgentRunListPageSize = 100

func GetAgentRunTrace(w http.ResponseWriter, r *http.Request) {
	runID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	_, err = authenticatedRunUserID(r)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	queries := db.New(db.Pool)
	run, err := queries.GetAgentRunByID(r.Context(), runID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "run not found")
		return
	}
	if !authorizeRunRead(w, r, run, "agent_run.trace.read_other") {
		return
	}

	trace := json.RawMessage(`{"tools":[],"knowledge_hits":[]}`)
	errorClass := ""
	doomLoop := false
	var storedTrace []byte
	traceErr := db.Pool.QueryRow(r.Context(), `
		SELECT trace, COALESCE(error_class, ''), COALESCE((trace->>'doom_loop')::boolean, false)
		FROM gratia.agent_run_traces WHERE run_id=$1`, runID).Scan(&storedTrace, &errorClass, &doomLoop)
	if traceErr != nil && !errors.Is(traceErr, pgx.ErrNoRows) {
		httpx.WriteInternalError(w, "handlers/agent_run_trace", traceErr)
		return
	}
	if traceErr == nil && len(storedTrace) > 0 {
		trace = enrichRunTraceKnowledge(r.Context(), storedTrace)
	}
	out := map[string]any{
		"run_id":      run.ID,
		"agent_id":    run.AgentID,
		"status":      run.Status,
		"error_class": errorClass,
		"doom_loop":   doomLoop,
		"trace":       trace,
	}
	if run.TokensIn.Valid {
		out["tokens_in"] = run.TokensIn.Int32
	}
	if run.TokensOut.Valid {
		out["tokens_out"] = run.TokensOut.Int32
	}
	if run.StartedAt.Valid {
		out["started_at"] = run.StartedAt.Time
	}
	if run.CompletedAt.Valid {
		out["completed_at"] = run.CompletedAt.Time
	}
	if run.StartedAt.Valid && run.CompletedAt.Valid {
		out["latency_ms"] = run.CompletedAt.Time.Sub(run.StartedAt.Time).Milliseconds()
	}
	out["user_id"] = run.UserID
	if err := addRunCost(r.Context(), run.ID, out); err != nil {
		httpx.WriteInternalError(w, "handlers/agent_run_trace", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// enrichRunTraceKnowledge attaches knowledge name + source_type onto knowledge_hits.
func enrichRunTraceKnowledge(ctx context.Context, raw []byte) json.RawMessage {
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return json.RawMessage(raw)
	}
	hitsRaw, ok := payload["knowledge_hits"]
	if !ok {
		return json.RawMessage(raw)
	}
	hits, ok := hitsRaw.([]any)
	if !ok || len(hits) == 0 {
		return json.RawMessage(raw)
	}
	ids := make([]uuid.UUID, 0, len(hits))
	for _, h := range hits {
		m, ok := h.(map[string]any)
		if !ok {
			continue
		}
		idStr, _ := m["ID"].(string)
		if idStr == "" {
			idStr, _ = m["id"].(string)
		}
		idStr = strings.TrimSpace(idStr)
		if id, err := uuid.Parse(idStr); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return json.RawMessage(raw)
	}
	q := db.New(db.Pool)
	type meta struct{ Name, SourceType string }
	byID := map[string]meta{}
	for _, id := range ids {
		k, err := q.GetKnowledgeByID(ctx, id)
		if err != nil {
			continue
		}
		byID[id.String()] = meta{Name: k.Name, SourceType: k.SourceType}
	}
	for i, h := range hits {
		m, ok := h.(map[string]any)
		if !ok {
			continue
		}
		idStr, _ := m["ID"].(string)
		if idStr == "" {
			idStr, _ = m["id"].(string)
		}
		if meta, ok := byID[strings.TrimSpace(idStr)]; ok {
			m["name"] = meta.Name
			m["source_type"] = meta.SourceType
			hits[i] = m
		}
	}
	payload["knowledge_hits"] = hits
	out, err := json.Marshal(payload)
	if err != nil {
		return json.RawMessage(raw)
	}
	return out
}

func ListAgentRuns(w http.ResponseWriter, r *http.Request) {
	userID, err := authenticatedRunUserID(r)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	query := r.URL.Query()
	limit := parseRunListParam(query.Get("limit"), 50, maxAgentRunListPageSize)
	offset := parseRunListParam(query.Get("offset"), 0, 1<<30)
	readAll := canReadAllRuns(r.Context(), userID)

	args := []any{}
	where := []string{"TRUE"}
	add := func(cond string, value any) {
		args = append(args, value)
		where = append(where, cond+"$"+strconv.Itoa(len(args)))
	}
	scope := uuid.NullUUID{UUID: userID, Valid: true}
	if readAll && query.Get("mine") != "true" {
		scope = uuid.NullUUID{}
	}
	if raw := query.Get("user_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid user_id")
			return
		}
		if !readAll && id != userID {
			httpx.WriteError(w, http.StatusNotFound, "run not found")
			return
		}
		if query.Get("mine") != "true" {
			scope = uuid.NullUUID{UUID: id, Valid: true}
		}
	}
	if scope.Valid {
		add("r.user_id=", scope.UUID)
	}
	if raw := query.Get("agent_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid agent_id")
			return
		}
		add("r.agent_id=", id)
	}
	if cc := strings.TrimSpace(query.Get("cost_center")); cc != "" {
		args = append(args, cc)
		where = append(where, "EXISTS (SELECT 1 FROM gratia.usage_log f WHERE f.run_id=r.id AND f.cost_center=$"+strconv.Itoa(len(args))+")")
	}
	filter := strings.Join(where, " AND ")

	var total int
	if err := db.Pool.QueryRow(r.Context(), "SELECT count(*) FROM gratia.agent_runs r WHERE "+filter, args...).Scan(&total); err != nil {
		httpx.WriteInternalError(w, "handlers/agent_run_trace", err)
		return
	}
	args = append(args, limit, offset)
	rows, err := db.Pool.Query(r.Context(), `
		SELECT r.id, r.agent_id, COALESCE(a.name, ''), r.status, r.tokens_in, r.tokens_out,
		       r.started_at, r.completed_at, r.created_at, COALESCE(t.error_class, ''),
		       COALESCE((t.trace->>'doom_loop')::boolean, false),
		       r.user_id, COALESCE(u.email, ''), c.cost_estimate, c.cost_center, COALESCE(c.unpriced, 0)
		FROM gratia.agent_runs r
		LEFT JOIN gratia.agents a ON a.id = r.agent_id
		LEFT JOIN gratia.agent_run_traces t ON t.run_id = r.id
		LEFT JOIN gratia.users u ON u.id = r.user_id
		LEFT JOIN LATERAL (
			SELECT SUM(ul.cost_estimate)::float8 AS cost_estimate, MAX(ul.cost_center) AS cost_center,
			       COUNT(*) FILTER (WHERE ul.cost_estimate IS NULL) AS unpriced
			FROM gratia.usage_log ul WHERE ul.run_id = r.id
		) c ON true
		WHERE `+filter+`
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_run_trace", err)
		return
	}
	defer rows.Close()
	type runItem struct {
		ID               uuid.UUID `json:"id"`
		AgentID          uuid.UUID `json:"agent_id"`
		AgentName        string    `json:"agent_name"`
		Status           string    `json:"status"`
		TokensIn         *int32    `json:"tokens_in"`
		TokensOut        *int32    `json:"tokens_out"`
		StartedAt        any       `json:"started_at"`
		CompletedAt      any       `json:"completed_at"`
		CreatedAt        any       `json:"created_at"`
		ErrorClass       string    `json:"error_class"`
		DoomLoop         bool      `json:"doom_loop"`
		UserID           uuid.UUID `json:"user_id"`
		UserEmail        string    `json:"user_email"`
		CostEstimate     *float64  `json:"cost_estimate"`
		CostCenter       *string   `json:"cost_center"`
		UnpricedRequests int64     `json:"unpriced_requests"`
	}
	items := make([]runItem, 0, limit)
	for rows.Next() {
		var item runItem
		if err := rows.Scan(&item.ID, &item.AgentID, &item.AgentName, &item.Status, &item.TokensIn, &item.TokensOut, &item.StartedAt, &item.CompletedAt, &item.CreatedAt, &item.ErrorClass, &item.DoomLoop,
			&item.UserID, &item.UserEmail, &item.CostEstimate, &item.CostCenter, &item.UnpricedRequests); err != nil {
			httpx.WriteInternalError(w, "handlers/agent_run_trace", err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		httpx.WriteInternalError(w, "handlers/agent_run_trace", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "total": total, "limit": limit, "offset": offset, "can_read_all": readAll})
}

func authenticatedRunUserID(r *http.Request) (uuid.UUID, error) {
	userIDRaw, err := auth.CurrentUserID(r.Context())
	if err != nil {
		return uuid.Nil, err
	}
	userID, err := uuid.Parse(userIDRaw)
	if err != nil {
		return uuid.Nil, err
	}
	return userID, nil
}

func parseRunListParam(raw string, fallback, max int) int {
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return fallback
	}
	if value > max {
		return max
	}
	return value
}
