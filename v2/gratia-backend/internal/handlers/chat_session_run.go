package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"gratia/internal/auth"
	"gratia/internal/chatmedia"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type ChatSessionRunRequest struct {
	Message       string   `json:"message"`
	AttachmentIDs []string `json:"attachment_ids,omitempty"`
}

type ChatSessionRunResponse struct {
	Response string `json:"response"`
}

// RunChatSession handles UI chat for LLM-only sessions (direct Bifrost completion).
func RunChatSession(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid session id")
		return
	}

	var req ChatSessionRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	if strings.TrimSpace(req.Message) == "" && len(req.AttachmentIDs) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "message or attachment required")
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
	session, err := queries.GetChatSessionByID(ctx, sessionID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "session not found")
		return
	}
	if session.UserID != userID {
		httpx.WriteError(w, http.StatusForbidden, "forbidden")
		return
	}
	if !session.LLMID.Valid {
		httpx.WriteError(w, http.StatusBadRequest, "session is not an LLM chat; use agent run")
		return
	}

	llm, err := queries.GetLLMByID(ctx, session.LLMID.UUID)
	if err != nil || !llm.Enabled {
		httpx.WriteError(w, http.StatusBadRequest, "llm not available")
		return
	}

	start := time.Now()
	lastOrd, _ := queries.GetLastOrdForSession(ctx, sessionID)
	nextOrd := ordNext(lastOrd)

	userMsg, err := queries.InsertChatMessage(ctx, db.InsertChatMessageParams{
		SessionID: sessionID,
		Ord:       nextOrd,
		Role:      "user",
		Content:   req.Message,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to save message")
		return
	}
	chatmedia.LinkAttachmentsToMessage(ctx, queries, sessionID, userMsg.ID, chatmedia.ParseAttachmentIDs(req.AttachmentIDs))

	messages, err := queries.ListChatMessages(ctx, db.ListChatMessagesParams{
		SessionID: sessionID,
		Limit:     1000,
		Offset:    0,
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load history")
		return
	}

	payload, err := buildChatPayload(ctx, queries, llm.Name, messages)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_session_run", err)
		return
	}
	rawBody, _ := json.Marshal(payload)
	llmResolved, upstreamBody, err := prepareChatBifrost(ctx, rawBody)
	if err != nil {
		logChatFailure(ctx, "prepare", parseChatRequestMeta(rawBody), err)
		writeChatError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := forwardChatToBifrost(upstreamBody)
	if err != nil {
		logChatFailure(ctx, "upstream", parseChatRequestMeta(rawBody), err)
		writeChatError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		writeChatError(w, http.StatusBadGateway, "failed to read upstream response")
		return
	}

	latency := int(time.Since(start).Milliseconds())
	tokensIn, tokensOut := parseChatUsage(body)
	assistantText := extractAssistantContent(body)

	_, _ = queries.InsertChatMessage(ctx, db.InsertChatMessageParams{
		SessionID: sessionID,
		Ord:       nextOrd + 1,
		Role:      "assistant",
		Content:   assistantText,
		TokensIn:  pgtype.Int4{Int32: tokensIn, Valid: tokensIn > 0},
		TokensOut: pgtype.Int4{Int32: tokensOut, Valid: tokensOut > 0},
	})
	_ = queries.UpdateChatSessionActivity(ctx, db.UpdateChatSessionActivityParams{
		ID:           sessionID,
		MessageCount: session.MessageCount + 2,
	})

	logChatCompletionUsage(ctx, userID, llmResolved, llm.Name, resp.StatusCode, tokensIn, tokensOut, latency, false, "session")

	if resp.StatusCode >= 400 {
		logChatUpstreamIssue(ctx, parseChatRequestMeta(rawBody), llmResolved, bifrostModelFromBody(upstreamBody), resp.StatusCode, latency, body)
		writeChatError(w, resp.StatusCode, summarizeUpstreamError(body))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ChatSessionRunResponse{Response: assistantText})
}

func ordNext(lastOrd interface{}) int32 {
	switch v := lastOrd.(type) {
	case int32:
		return v + 1
	case int64:
		return int32(v) + 1
	case int:
		return int32(v) + 1
	default:
		return 1
	}
}

func buildChatPayload(ctx context.Context, queries *db.Queries, modelName string, messages []db.GratiaChatMessage) (map[string]interface{}, error) {
	msgs := make([]map[string]interface{}, 0, len(messages))
	for _, m := range messages {
		if m.Role == "tool" {
			continue
		}
		content, err := chatmedia.OpenAIMessageContent(ctx, queries, m)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, map[string]interface{}{
			"role":    m.Role,
			"content": content,
		})
	}
	return map[string]interface{}{
		"model":    modelName,
		"messages": msgs,
	}, nil
}

func extractAssistantContent(body []byte) string {
	var resp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || len(resp.Choices) == 0 {
		return truncateForLog(string(body), 2000)
	}
	return resp.Choices[0].Message.Content
}
