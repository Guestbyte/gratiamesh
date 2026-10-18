package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// LinkAgentEvalSuite PUT /api/v1/eval/suites/{id}/agents/{agentID}
func LinkAgentEvalSuite(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	suiteID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid suite id")
		return
	}
	agentID, err := uuid.Parse(chi.URLParam(r, "agentID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	if _, err := queries.GetEvalSuiteByID(r.Context(), suiteID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "suite not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get suite failed")
		return
	}
	if _, err := queries.GetAgentByID(r.Context(), agentID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "agent not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get agent failed")
		return
	}
	row, err := queries.UpdateAgentEvalSuiteID(r.Context(), db.UpdateAgentEvalSuiteIDParams{
		ID:          agentID,
		EvalSuiteID: uuid.NullUUID{UUID: suiteID, Valid: true},
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "link agent failed")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"agent_id":      row.ID.String(),
		"eval_suite_id": suiteID.String(),
	})
}

// UnlinkAgentEvalSuite DELETE /api/v1/eval/suites/{id}/agents/{agentID}
func UnlinkAgentEvalSuite(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	suiteID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid suite id")
		return
	}
	agentID, err := uuid.Parse(chi.URLParam(r, "agentID"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid agent id")
		return
	}
	agent, err := queries.GetAgentByID(r.Context(), agentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "agent not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "get agent failed")
		return
	}
	if !agent.EvalSuiteID.Valid || agent.EvalSuiteID.UUID != suiteID {
		httpx.WriteError(w, http.StatusConflict, "agent not linked to this suite")
		return
	}
	if _, err := queries.UpdateAgentEvalSuiteID(r.Context(), db.UpdateAgentEvalSuiteIDParams{
		ID:          agentID,
		EvalSuiteID: uuid.NullUUID{},
	}); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "unlink agent failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
