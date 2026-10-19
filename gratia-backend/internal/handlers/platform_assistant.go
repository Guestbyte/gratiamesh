package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/resourceacl"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

// GetAgentByIndicator returns a single agent resolved by its indicator
// (for example "gratia-assistant"), avoiding a fetch of the full list.
func GetAgentByIndicator(w http.ResponseWriter, r *http.Request) {
	indicator := chi.URLParam(r, "indicator")
	if indicator == "" {
		httpx.WriteError(w, http.StatusBadRequest, "missing indicator")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	agent, err := queries.GetAgentByIndicator(ctx, indicator)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "agent not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/platform_assistant", err)
		return
	}
	if !writeIfRestricted(w, r, queries, resourceacl.TypeAgent, agent.ID, agent.SponsorID) {
		return
	}

	writeAgentJSON(w, http.StatusOK, ctx, agent)
}

// PlatformAssistantStatus summarizes whether the platform assistant agent
// is ready to operate, for the v2 admin widget gate. Requires admin.
type PlatformAssistantStatus struct {
	Ready      bool   `json:"ready"`
	AgentID    string `json:"agentId,omitempty"`
	Indicator  string `json:"indicator"`
	LlmID      string `json:"llmId,omitempty"`
	Reason     string `json:"reason,omitempty"`
	AgentFound bool   `json:"agentFound"`
}

// GetPlatformAssistantStatus reports readiness of the gratia-assistant
// copilot: agent exists, enabled, and has a usable (enabled) LLM.
func GetPlatformAssistantStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)

	status := PlatformAssistantStatus{Indicator: "gratia-assistant"}

	agent, err := queries.GetAgentByIndicator(ctx, "gratia-assistant")
	if err != nil {
		status.Reason = "assistant agent not found"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
		return
	}

	status.AgentFound = true
	status.AgentID = agent.ID.String()

	if !agent.Enabled {
		status.Reason = "assistant agent disabled"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
		return
	}

	if !agent.LLMID.Valid {
		status.Reason = "assistant has no LLM assigned"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
		return
	}

	llm, err := queries.GetLLMByID(ctx, agent.LLMID.UUID)
	if err != nil {
		status.LlmID = agent.LLMID.UUID.String()
		status.Reason = "assistant LLM not found"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
		return
	}

	status.LlmID = llm.ID.String()
	if !llm.Enabled {
		status.Reason = "assistant LLM disabled"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
		return
	}

	status.Ready = true
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(status)
}
