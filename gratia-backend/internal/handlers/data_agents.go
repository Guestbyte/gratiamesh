package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"gratia/internal/dataagent"
	"gratia/internal/db"
	"gratia/internal/httpx"
)

// DataAgentRegistry is set once at server boot (see server.Server.Run)
// to the worker-side *dataagent.Registry. The CRUD handlers do not need
// it; only the /ask handler does. Tests that don't need the registry
// can leave it nil and the ask handler returns 503 'registry not
// available' instead of crashing.
var DataAgentRegistry *dataagent.Registry

// DataAgentRequest is the body of POST /api/v1/data-agents and PUT
// /api/v1/data-agents/{id}. The indicator is optional on POST (we
// auto-derive it from the name when missing) and immutable on PUT.
type DataAgentRequest struct {
	Name               string          `json:"name"`
	Indicator          string          `json:"indicator,omitempty"`
	Description        string          `json:"description,omitempty"`
	SourceType         string          `json:"sourceType"`
	SourceConfig       json.RawMessage `json:"sourceConfig,omitempty"`
	LLMID              uuid.UUID       `json:"llmId"`
	SQLValidatorConfig json.RawMessage `json:"sqlValidatorConfig,omitempty"`
	Enabled            *bool           `json:"enabled,omitempty"`
}

// ListDataAgents handles GET /api/v1/data-agents?limit=N&offset=N.
func ListDataAgents(w http.ResponseWriter, r *http.Request) {
	limit := parseIntDefault(r.URL.Query().Get("limit"), 50, 1, 500)
	offset := parseIntDefault(r.URL.Query().Get("offset"), 0, 0, 1<<30)
	ctx := r.Context()
	queries := db.New(db.Pool)
	rows, err := queries.ListDataAgents(ctx, db.ListDataAgentsParams{Limit: int32(limit), Offset: int32(offset)})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/data_agents", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(rows)
}

// CreateDataAgent handles POST /api/v1/data-agents.
func CreateDataAgent(w http.ResponseWriter, r *http.Request) {
	var req DataAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if req.Name == "" || req.SourceType == "" || req.LLMID == uuid.Nil {
		httpx.WriteError(w, http.StatusBadRequest, "name, sourceType, llmId are required")
		return
	}
	if req.Indicator == "" {
		req.Indicator = slugify(req.Name)
	}
	if !validSourceType(req.SourceType) {
		httpx.WriteError(w, http.StatusBadRequest, "sourceType must be one of: parquet, csv, knowledge")
		return
	}
	createdBy := userIDFromContext(r)
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	created, err := queries.CreateDataAgent(ctx, db.CreateDataAgentParams{
		Name:               req.Name,
		Indicator:          req.Indicator,
		Description:        pgtype.Text{String: req.Description, Valid: req.Description != ""},
		SourceType:         req.SourceType,
		SourceConfig:       emptyJSONToEmpty(req.SourceConfig),
		LLMID:              req.LLMID,
		SQLValidatorConfig: emptyJSONToEmpty(req.SQLValidatorConfig),
		Status:             "draft",
		LastError:          pgtype.Text{Valid: false},
		Enabled:            enabled,
		CreatedBy:          uuid.NullUUID{UUID: createdBy, Valid: createdBy != uuid.Nil},
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/data_agents", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(created)
}

// GetDataAgent handles GET /api/v1/data-agents/{id}.
func GetDataAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	row, err := queries.GetDataAgentByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "data agent not found")
		return
	}
	schema, _ := queries.GetDataAgentSchema(ctx, id)
	resp := struct {
		db.GratiaDataAgent
		Schema json.RawMessage `json:"schema,omitempty"`
	}{
		GratiaDataAgent: row,
		Schema:          schema.SchemaJSON,
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// UpdateDataAgent handles PUT /api/v1/data-agents/{id}.
func UpdateDataAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var req DataAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if !validSourceType(req.SourceType) {
		httpx.WriteError(w, http.StatusBadRequest, "sourceType must be one of: parquet, csv, knowledge")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	updated, err := queries.UpdateDataAgent(ctx, db.UpdateDataAgentParams{
		ID:                 id,
		Name:               req.Name,
		Description:        pgtype.Text{String: req.Description, Valid: req.Description != ""},
		SourceType:         req.SourceType,
		SourceConfig:       emptyJSONToEmpty(req.SourceConfig),
		LLMID:              req.LLMID,
		SQLValidatorConfig: emptyJSONToEmpty(req.SQLValidatorConfig),
		Enabled:            enabled,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/data_agents", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(updated)
}

// DeleteDataAgent handles DELETE /api/v1/data-agents/{id}.
func DeleteDataAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	if err := queries.DeleteDataAgent(ctx, id); err != nil {
		httpx.WriteInternalError(w, "handlers/data_agents", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AskDataAgentRequest is the body of POST /api/v1/data-agents/{id}/ask.
type AskDataAgentRequest struct {
	Question string `json:"question"`
}

// AskDataAgent handles POST /api/v1/data-agents/{id}/ask.
//
// The handler resolves the agent from the in-memory registry, runs
// the V1 SQL generator (stub) + the validator + the backend, and
// persists the invocation in data_agent_invocations.
//
// If the registry is nil (e.g. the API pod has not loaded it because
// the deployment is API-only) the endpoint returns 503.
func AskDataAgent(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	if DataAgentRegistry == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "data agent registry not available in this pod")
		return
	}
	var req AskDataAgentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	agent, err := DataAgentRegistry.Get(id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "data agent not loaded")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	res, _ := agent.Answer(ctx, req.Question)

	// Persist invocation for audit + metrics. We do this in the
	// background; an audit-write failure should not break the answer.
	go persistInvocation(id, userIDFromContext(r), req.Question, res)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// DataAgentInvocationResponse is the JSON shape returned by
// GET /api/v1/data-agents/{id}/invocations. The raw row is opaque;
// we expose the columns the UI actually consumes.
type DataAgentInvocationResponse struct {
	ID            string    `json:"id"`
	Question      string    `json:"question"`
	GeneratedSQL  string    `json:"generatedSql,omitempty"`
	SQLValid      bool      `json:"sqlValid"`
	SQLError      string    `json:"sqlError,omitempty"`
	ResultRows    int32     `json:"resultRows,omitempty"`
	ResultColumns []string  `json:"resultColumns,omitempty"`
	DurationMs    int32     `json:"durationMs"`
	Error         string    `json:"error,omitempty"`
	StartedAt     time.Time `json:"startedAt"`
	FinishedAt    time.Time `json:"finishedAt,omitempty"`
}

// ListDataAgentInvocations handles GET /api/v1/data-agents/{id}/invocations.
func ListDataAgentInvocations(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	limit := parseIntDefault(r.URL.Query().Get("limit"), 50, 1, 500)
	offset := parseIntDefault(r.URL.Query().Get("offset"), 0, 0, 1<<30)
	ctx := r.Context()
	queries := db.New(db.Pool)
	rows, err := queries.ListDataAgentInvocations(ctx, db.ListDataAgentInvocationsParams{
		DataAgentID: id,
		Limit:       int32(limit),
		Offset:      int32(offset),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/data_agents", err)
		return
	}
	out := make([]DataAgentInvocationResponse, 0, len(rows))
	for _, row := range rows {
		out = append(out, invocationToResponse(row))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// --- helpers ---

func parseUUIDParam(w http.ResponseWriter, r *http.Request, key string) (uuid.UUID, bool) {
	idStr := chi.URLParam(r, key)
	id, err := uuid.Parse(idStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid "+key)
		return uuid.Nil, false
	}
	return id, true
}

func parseIntDefault(s string, def, min, max int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	if n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}

func validSourceType(s string) bool {
	switch s {
	case "parquet", "csv", "knowledge":
		return true
	}
	return false
}

func emptyJSONToEmpty(raw json.RawMessage) []byte {
	if len(raw) == 0 {
		return []byte("{}")
	}
	return raw
}

func slugify(s string) string {
	out := make([]byte, 0, len(s))
	prevDash := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z':
			out = append(out, c)
			prevDash = false
		case c >= 'A' && c <= 'Z':
			out = append(out, c+32)
			prevDash = false
		case c >= '0' && c <= '9':
			out = append(out, c)
			prevDash = false
		case c == ' ' || c == '-' || c == '_':
			if !prevDash && len(out) > 0 {
				out = append(out, '-')
				prevDash = true
			}
		}
	}
	// Strip trailing dash.
	if len(out) > 0 && out[len(out)-1] == '-' {
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return "data-agent"
	}
	return string(out)
}

// userIDFromContext reads the user id attached by the auth middleware.
// In tests where no middleware ran we return uuid.Nil and the
// CreatedBy column is set to NULL.
func userIDFromContext(r *http.Request) uuid.UUID {
	return UserIDFromContext(r.Context())
}

// userIDContextKey is the typed key used by auth middleware. It
// satisfies context.Context's "use a typed key" recommendation while
// also accepting the string key "user_id" for older middleware.
type userIDContextKey struct{}

// WithUserID returns a new context carrying the given user id under
// both the typed key and the string "user_id" key. Handlers should
// use UserIDFromContext (the inverse) so callers have one entry
// point.
func WithUserID(parent context.Context, id uuid.UUID) context.Context {
	parent = context.WithValue(parent, userIDContextKey{}, id)
	parent = context.WithValue(parent, "user_id", id)
	return parent
}

// UserIDFromContext is the exported counterpart of userIDFromContext
// for use in middleware and tests.
func UserIDFromContext(ctx context.Context) uuid.UUID {
	if v := ctx.Value(userIDContextKey{}); v != nil {
		if id, ok := v.(uuid.UUID); ok {
			return id
		}
	}
	if v := ctx.Value("user_id"); v != nil {
		if id, ok := v.(uuid.UUID); ok {
			return id
		}
	}
	return uuid.Nil
}

func withTimeout(parent context.Context, d time.Duration) (context.Context, func()) {
	return context.WithTimeout(parent, d)
}

// persistInvocation writes one row into data_agent_invocations in a
// background goroutine. Errors are logged but never propagated to the
// caller — the answer has already been returned to the user.
func persistInvocation(agentID, userID uuid.UUID, question string, res dataagent.AnswerResult) {
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[data_agents] persistInvocation panic: %v\n%s", rec, debug.Stack())
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	q := db.New(db.Pool)
	cols := res.Columns
	var rowCount int32
	if res.Rows != nil {
		rowCount = int32(len(res.Rows))
	}
	started := time.Now()
	_, _ = q.CreateDataAgentInvocation(ctx, db.CreateDataAgentInvocationParams{
		DataAgentID:   agentID,
		UserID:        uuid.NullUUID{UUID: userID, Valid: userID != uuid.Nil},
		Question:      question,
		GeneratedSQL:  pgtype.Text{String: res.GeneratedSQL, Valid: res.GeneratedSQL != ""},
		SQLValid:      res.SQLValid,
		SQLError:      pgtype.Text{String: res.SQLError, Valid: res.SQLError != ""},
		ResultRows:    pgtype.Int4{Int32: rowCount, Valid: true},
		ResultColumns: cols,
		DurationMs:    int32(res.DurationMs),
		Error:         pgtype.Text{String: res.Error, Valid: res.Error != ""},
		StartedAt:     pgtype.Timestamptz{Time: started, Valid: true},
		FinishedAt:    pgtype.Timestamptz{Time: started.Add(time.Duration(res.DurationMs) * time.Millisecond), Valid: true},
	})
}

func invocationToResponse(row db.GratiaDataAgentInvocation) DataAgentInvocationResponse {
	out := DataAgentInvocationResponse{
		ID:            row.ID.String(),
		Question:      row.Question,
		SQLValid:      row.SQLValid,
		DurationMs:    row.DurationMs,
		StartedAt:     row.StartedAt.Time,
		ResultColumns: row.ResultColumns,
	}
	if row.GeneratedSQL.Valid {
		out.GeneratedSQL = row.GeneratedSQL.String
	}
	if row.SQLError.Valid {
		out.SQLError = row.SQLError.String
	}
	if row.ResultRows.Valid {
		out.ResultRows = row.ResultRows.Int32
	}
	if row.Error.Valid {
		out.Error = row.Error.String
	}
	if row.FinishedAt.Valid {
		out.FinishedAt = row.FinishedAt.Time
	}
	return out
}
