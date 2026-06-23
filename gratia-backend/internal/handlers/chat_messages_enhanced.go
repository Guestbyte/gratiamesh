package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"gratia/internal/chatmedia"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Estructuras enriquecidas para el nuevo chat

type TokenInfo struct {
	Input  int32 `json:"input"`
	Output int32 `json:"output"`
	Total  int32 `json:"total"`
}

type ToolCallInfo struct {
	Name   string          `json:"name"`
	Args   json.RawMessage `json:"args,omitempty"`
	Result string          `json:"result,omitempty"`
}

type KnowledgeRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type MessageSource struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

type EnhancedMessage struct {
	ID               uuid.UUID           `json:"id"`
	SessionID        uuid.UUID           `json:"session_id"`
	Role             string              `json:"role"`
	Content          string              `json:"content"`
	Ord              int32               `json:"ord"`
	HumanTime        string              `json:"humanTime"`
	ExactTime        string              `json:"exactTime"`
	CreatedAt        time.Time           `json:"createdAt"`
	Tokens           *TokenInfo          `json:"tokens,omitempty"`
	Tools            []ToolCallInfo      `json:"tools,omitempty"`
	Knowledges       []KnowledgeRef      `json:"knowledges,omitempty"`
	ReasoningContent string              `json:"reasoningContent,omitempty"`
	Source           *MessageSource      `json:"source,omitempty"`
	Attachments      []map[string]string `json:"attachments,omitempty"`
}

type EnhancedListResponse struct {
	SessionID string            `json:"sessionId"`
	Messages  []EnhancedMessage `json:"messages"`
}

func formatHumanTime(now time.Time, t time.Time) string {
	diff := now.Sub(t)
	switch {
	case diff < time.Minute:
		return "ahora"
	case diff < time.Hour:
		mins := int(diff.Minutes())
		if mins == 1 {
			return "hace 1 min"
		}
		return fmt.Sprintf("hace %d min", mins)
	case diff < 24*time.Hour:
		hours := int(diff.Hours())
		if hours == 1 {
			return "hace 1 hora"
		}
		return fmt.Sprintf("hace %d horas", hours)
	case diff < 7*24*time.Hour:
		days := int(diff.Hours() / 24)
		if days == 1 {
			return "ayer"
		}
		return fmt.Sprintf("hace %d días", days)
	default:
		return t.Format("02/01/2006")
	}
}

func parseMetadataExtra(metadata []byte) (reasoning string, knowledges []KnowledgeRef, modelUsed, agentUsed string) {
	if len(metadata) == 0 {
		return
	}
	var meta map[string]interface{}
	if err := json.Unmarshal(metadata, &meta); err != nil {
		return
	}
	if r, ok := meta["reasoning_content"].(string); ok {
		reasoning = r
	}
	if m, ok := meta["model_used"].(string); ok {
		modelUsed = m
	}
	if a, ok := meta["agent_used"].(string); ok {
		agentUsed = a
	}
	if k, ok := meta["knowledges"].([]interface{}); ok {
		for _, item := range k {
			if km, ok := item.(map[string]interface{}); ok {
				ref := KnowledgeRef{}
				if id, ok := km["id"].(string); ok {
					ref.ID = id
				}
				if name, ok := km["name"].(string); ok {
					ref.Name = name
				}
				if ref.ID != "" {
					knowledges = append(knowledges, ref)
				}
			}
		}
	}
	return
}

// ListChatMessagesEnhanced devuelve mensajes con metadata enriquecida
func ListChatMessagesEnhanced(w http.ResponseWriter, r *http.Request) {
	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	session, err := queries.GetChatSessionByID(ctx, sessionID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "session not found")
		return
	}

	var agentName, agentID, llmName, llmID string
	if session.AgentID.Valid {
		if agent, err := queries.GetAgentByID(ctx, session.AgentID.UUID); err == nil {
			agentName = agent.Name
			agentID = agent.ID.String()
		}
	} else if session.LLMID.Valid {
		if llm, err := queries.GetLLMByID(ctx, session.LLMID.UUID); err == nil {
			llmName = llm.Name
			llmID = llm.ID.String()
		}
	}

	messages, err := queries.ListChatMessages(ctx, db.ListChatMessagesParams{
		SessionID: sessionID,
		Limit:     1000,
		Offset:    0,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_messages_enhanced", err)
		return
	}

	now := time.Now()
	response := EnhancedListResponse{
		SessionID: sessionID.String(),
		Messages:  make([]EnhancedMessage, 0, len(messages)),
	}

	for _, m := range messages {
		msg := EnhancedMessage{
			ID:          m.ID,
			SessionID:   m.SessionID,
			Role:        m.Role,
			Content:     m.Content,
			Ord:         m.Ord,
			CreatedAt:   m.CreatedAt.Time,
			HumanTime:   formatHumanTime(now, m.CreatedAt.Time),
			ExactTime:   m.CreatedAt.Time.Format("2006-01-02 15:04:05 MST"),
			Attachments: chatmedia.AttachmentSummaryForMessage(ctx, queries, m.ID),
		}

		if m.TokensIn.Valid || m.TokensOut.Valid {
			msg.Tokens = &TokenInfo{
				Input:  m.TokensIn.Int32,
				Output: m.TokensOut.Int32,
				Total:  m.TokensIn.Int32 + m.TokensOut.Int32,
			}
		}

		reasoning, knowledges, modelUsed, agentUsed := parseMetadataExtra(m.Metadata)
		msg.ReasoningContent = reasoning
		msg.Knowledges = knowledges

		if m.Role == "assistant" {
			if modelUsed != "" {
				msg.Source = &MessageSource{Type: "llm", Name: modelUsed}
			} else if agentUsed != "" {
				msg.Source = &MessageSource{Type: "agent", Name: agentUsed}
			} else if agentName != "" {
				msg.Source = &MessageSource{Type: "agent", ID: agentID, Name: agentName}
			} else if llmName != "" {
				msg.Source = &MessageSource{Type: "llm", ID: llmID, Name: llmName}
			}
		}

		if len(m.ToolCalls) > 0 {
			var tools []ToolCallInfo
			json.Unmarshal(m.ToolCalls, &tools)
			msg.Tools = tools
		}

		response.Messages = append(response.Messages, msg)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
