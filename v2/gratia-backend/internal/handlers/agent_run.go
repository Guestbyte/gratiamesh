package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"gratia/internal/agentrun"
	"gratia/internal/agents/memory"
	"gratia/internal/auth"
	"gratia/internal/chatmedia"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/cloudwego/eino/schema"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type AgentRunRequest struct {
	SessionID     string   `json:"session_id,omitempty"`
	Message       string   `json:"message"`
	Stream        bool     `json:"stream,omitempty"`
	AttachmentIDs []string `json:"attachment_ids,omitempty"`
}

type AgentRunResponse struct {
	AgentIndicator string            `json:"agent_indicator"`
	Response       string            `json:"response"`
	ToolCalls      []schema.ToolCall `json:"tool_calls,omitempty"`
	CalledAgent    string            `json:"called_agent,omitempty"`
}

// RunAgent handles POST /api/v1/agents/{id}/run. It is pure transport:
// parse the request, prepare the session and user message, then delegate
// to agentrun.Run. Streaming uses a single SSE frame because the underlying
// supervisor returns a complete message (not token-by-token).
func RunAgent(w http.ResponseWriter, r *http.Request) {
	agentID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	var req AgentRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	agent, err := queries.GetAgentByID(ctx, agentID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "agent not found")
		return
	}
	if !agent.Enabled {
		httpx.WriteError(w, http.StatusForbidden, "agent disabled")
		return
	}

	sessionID, err := resolveAgentSession(ctx, queries, req.SessionID, agentID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	store := memory.NewPostgresMessageStore(queries)
	_ = store.Append(ctx, sessionID, &schema.Message{
		Role:    schema.User,
		Content: req.Message,
	})
	if ids := chatmedia.ParseAttachmentIDs(req.AttachmentIDs); len(ids) > 0 {
		if mid := chatmedia.LastMessageIDForSession(ctx, queries, sessionID, "user"); mid != uuid.Nil {
			chatmedia.LinkAttachmentsToMessage(ctx, queries, sessionID, mid, ids)
		}
	}

	result, err := agentrun.Run(ctx, queries, agent, agentrun.Options{
		SessionID: sessionID,
		Store:     store,
	})
	if err != nil {
		writeRunnerError(w, err)
		return
	}

	if req.Stream && result.ChatModel != nil {
		writeAgentStream(w, store, sessionID, result)
		return
	}

	if result.Message != nil {
		_ = store.Append(ctx, sessionID, result.Message)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(AgentRunResponse{
		AgentIndicator: result.AgentIndicator,
		Response:       result.Message.Content,
		ToolCalls:      result.ToolCalls,
		CalledAgent:    result.CalledAgent,
	})
}

// resolveAgentSession parses an incoming session_id or mints a new one
// and creates the chat_sessions row if needed. Decoupled from RunAgent
// to keep the handler body linear.
func resolveAgentSession(ctx context.Context, queries *db.Queries, raw string, agentID uuid.UUID) (uuid.UUID, error) {
	var sessionID uuid.UUID
	if raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return uuid.Nil, errInvalidSessionID
		}
		sessionID = id
	} else {
		sessionID = uuid.New()
	}

	if _, err := queries.GetChatSessionByID(ctx, sessionID); err != nil {
		userIDStr, _ := auth.CurrentUserID(ctx)
		var userID uuid.UUID
		if userIDStr != "" {
			userID, _ = uuid.Parse(userIDStr)
		}
		_, _ = queries.CreateChatSession(ctx, db.CreateChatSessionParams{
			UserID:   userID,
			AgentID:  uuid.NullUUID{UUID: agentID, Valid: true},
			Metadata: []byte("{}"),
		})
	}
	return sessionID, nil
}

var errInvalidSessionID = errors.New("invalid session_id")

func writeRunnerError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, agentrun.ErrEmbedderUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, "embedding service unavailable; check Bifrost/LiteLLM for RAG")
	default:
		httpx.WriteInternalError(w, "handlers/agent_run", err)
	}
}

func writeAgentStream(w http.ResponseWriter, store *memory.PostgresMessageStore, sessionID uuid.UUID, result agentrun.Result) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher, ok := w.(http.Flusher)
	if !ok {
		httpx.WriteError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	if result.Message != nil {
		// Use a fresh context: the runner has completed and we don't
		// want a client disconnect to cancel the trailing DB Append.
		_ = store.Append(context.Background(), sessionID, result.Message)
		_, _ = w.Write([]byte("data: " + jsonEscape(result.Message.Content) + "\n\n"))
		flusher.Flush()
	}

	_, _ = w.Write([]byte("data: [DONE]\n\n"))
	flusher.Flush()
}

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
