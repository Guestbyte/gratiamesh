package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type CreateSessionResponse struct {
	SessionID uuid.UUID `json:"session_id"`
}

// AdminAssistantSource marks chat sessions created by the admin assistant
// widget (v2) so the Playground list can exclude them unless requested.
const AdminAssistantSource = "admin-assistant-widget"

// sessionMetadataSource reads the "source" key from a session's jsonb metadata.
func sessionMetadataSource(metadata []byte) string {
	if len(metadata) == 0 {
		return ""
	}
	var m map[string]interface{}
	if err := json.Unmarshal(metadata, &m); err != nil {
		return ""
	}
	if src, ok := m["source"].(string); ok {
		return src
	}
	return ""
}

type CreateSessionRequest struct {
	AgentID  string                 `json:"agent_id"`
	LLMID    string                 `json:"llm_id"`
	Title    string                 `json:"title,omitempty"`
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

func CreateChatSession(w http.ResponseWriter, r *http.Request) {
	var req CreateSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	hasAgent := req.AgentID != ""
	hasLLM := req.LLMID != ""
	if hasAgent == hasLLM {
		httpx.WriteError(w, http.StatusBadRequest, "provide exactly one of agent_id or llm_id")
		return
	}

	ctx := r.Context()
	userIDStr, err := auth.CurrentUserID(ctx)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid user")
		return
	}

	queries := db.New(db.Pool)
	metadata := []byte("{}")
	if len(req.Metadata) > 0 {
		metadata, _ = json.Marshal(req.Metadata)
	}

	params := db.CreateChatSessionParams{
		UserID:   userID,
		Title:    pgtype.Text{String: req.Title, Valid: req.Title != ""},
		Metadata: metadata,
	}

	if hasAgent {
		agentID, err := uuid.Parse(req.AgentID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid agent_id")
			return
		}
		if forced, ok := auth.EmbedAgentID(ctx); ok {
			agentID = forced
		}
		if !enforceChannelAgent(w, ctx, agentID) {
			return
		}
		agent, err := queries.GetAgentByID(ctx, agentID)
		if err != nil {
			httpx.WriteError(w, http.StatusNotFound, "agent not found")
			return
		}
		if !writeIfRestricted(w, r, queries, "agent", agent.ID, agent.SponsorID) {
			return
		}
		params.AgentID = uuid.NullUUID{UUID: agentID, Valid: true}
		if req.Title == "" {
			params.Title = pgtype.Text{String: agent.Name, Valid: true}
		}
	} else {
		if _, ok := auth.EmbedAgentID(ctx); ok {
			httpx.WriteError(w, http.StatusForbidden, "embed channel requires agent_id")
			return
		}
		llmID, err := uuid.Parse(req.LLMID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid llm_id")
			return
		}
		llm, err := queries.GetLLMByID(ctx, llmID)
		if err != nil {
			httpx.WriteError(w, http.StatusNotFound, "llm not found")
			return
		}
		if !llm.Enabled {
			httpx.WriteError(w, http.StatusBadRequest, "llm disabled")
			return
		}
		params.LLMID = uuid.NullUUID{UUID: llmID, Valid: true}
		if req.Title == "" {
			params.Title = pgtype.Text{String: llm.Name, Valid: true}
		}
	}

	session, err := queries.CreateChatSession(ctx, params)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat", err)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(CreateSessionResponse{SessionID: session.ID})
}

func GetChatSession(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	queries := db.New(db.Pool)
	session, ok := requireSessionOwner(w, r, queries, sessionID)
	if !ok {
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(session)
}
