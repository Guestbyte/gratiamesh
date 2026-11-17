package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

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
	userID, err := authenticatedRunUserID(r)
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
	if run.UserID != userID {
		httpx.WriteError(w, http.StatusForbidden, "forbidden")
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
		trace = json.RawMessage(storedTrace)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"run_id":      run.ID,
		"status":      run.Status,
		"error_class": errorClass,
		"doom_loop":   doomLoop,
		"trace":       trace,
	})
}

func ListAgentRuns(w http.ResponseWriter, r *http.Request) {
	userID, err := authenticatedRunUserID(r)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	limit := parseRunListParam(r.URL.Query().Get("limit"), 50, maxAgentRunListPageSize)
	offset := parseRunListParam(r.URL.Query().Get("offset"), 0, 1<<30)
	var total int
	if err := db.Pool.QueryRow(r.Context(), `SELECT count(*) FROM gratia.agent_runs WHERE user_id=$1`, userID).Scan(&total); err != nil {
		httpx.WriteInternalError(w, "handlers/agent_run_trace", err)
		return
	}
	rows, err := db.Pool.Query(r.Context(), `
		SELECT r.id, r.agent_id, COALESCE(a.name, ''), r.status, r.tokens_in, r.tokens_out,
		       r.started_at, r.completed_at, r.created_at, COALESCE(t.error_class, ''),
		       COALESCE((t.trace->>'doom_loop')::boolean, false)
		FROM gratia.agent_runs r
		LEFT JOIN gratia.agents a ON a.id = r.agent_id
		LEFT JOIN gratia.agent_run_traces t ON t.run_id = r.id
		WHERE r.user_id=$1
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_run_trace", err)
		return
	}
	defer rows.Close()
	type runItem struct {
		ID          uuid.UUID `json:"id"`
		AgentID     uuid.UUID `json:"agent_id"`
		AgentName   string    `json:"agent_name"`
		Status      string    `json:"status"`
		TokensIn    *int32    `json:"tokens_in"`
		TokensOut   *int32    `json:"tokens_out"`
		StartedAt   any       `json:"started_at"`
		CompletedAt any       `json:"completed_at"`
		CreatedAt   any       `json:"created_at"`
		ErrorClass  string    `json:"error_class"`
		DoomLoop    bool      `json:"doom_loop"`
	}
	items := make([]runItem, 0, limit)
	for rows.Next() {
		var item runItem
		if err := rows.Scan(&item.ID, &item.AgentID, &item.AgentName, &item.Status, &item.TokensIn, &item.TokensOut, &item.StartedAt, &item.CompletedAt, &item.CreatedAt, &item.ErrorClass, &item.DoomLoop); err != nil {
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
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "total": total, "limit": limit, "offset": offset})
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
