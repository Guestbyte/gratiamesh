package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"gratia/internal/agents"
	"gratia/internal/agents/memory"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/retrieval"
	"gratia/internal/tools"

	"github.com/cloudwego/eino/schema"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type AgentRunRequest struct {
	SessionID string `json:"session_id,omitempty"`
	Message   string `json:"message"`
	Stream    bool   `json:"stream,omitempty"`
}

type AgentRunResponse struct {
	AgentIndicator string            `json:"agent_indicator"`
	Response       string            `json:"response"`
	ToolCalls      []schema.ToolCall `json:"tool_calls,omitempty"`
	CalledAgent    string            `json:"called_agent,omitempty"`
}

func RunAgent(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	agentID, err := uuid.Parse(idStr)
	if err != nil {
		http.Error(w, `{"error":"invalid id"}`, http.StatusBadRequest)
		return
	}

	var req AgentRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid body"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)

	agent, err := queries.GetAgentByID(ctx, agentID)
	if err != nil {
		http.Error(w, `{"error":"agent not found"}`, http.StatusNotFound)
		return
	}

	if !agent.Enabled {
		http.Error(w, `{"error":"agent disabled"}`, http.StatusForbidden)
		return
	}

	var sessionID uuid.UUID
	if req.SessionID != "" {
		sessionID, err = uuid.Parse(req.SessionID)
		if err != nil {
			http.Error(w, `{"error":"invalid session_id"}`, http.StatusBadRequest)
			return
		}
	} else {
		sessionID = uuid.New()
	}

	userIDStr, _ := auth.CurrentUserID(ctx)
	var userID uuid.UUID
	if userIDStr != "" {
		userID, _ = uuid.Parse(userIDStr)
	}

	_, err = queries.GetChatSessionByID(ctx, sessionID)
	if err != nil {
		_, _ = queries.CreateChatSession(ctx, db.CreateChatSessionParams{
			UserID:  userID,
			AgentID: agentID,
		})
	}

	store := memory.NewPostgresMessageStore(queries)

	_ = store.Append(ctx, sessionID, &schema.Message{
		Role:    schema.User,
		Content: req.Message,
	})

	var chatModel *llmgateway.BifrostChatModel
	if agent.LlmID.Valid {
		llm, err := queries.GetLLMByID(ctx, agent.LlmID.UUID)
		if err == nil && llm.Enabled {
			gateway := llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase())
			chatModel = llmgateway.NewBifrostChatModel(gateway, llm.ModelName)
		}
	}

	var retriever *retrieval.EinoHybridRetriever
	if len(agent.KnowledgeIds) > 0 {
		vecRepo := vectorrepo.NewVectorRepo(db.Pool)
		settings, _ := queries.GetAppSettings(ctx)
		embeddingModel := "openai/text-embedding-3-small/1536"
		if settings.CurrentEmbeddingModel.Valid && settings.CurrentEmbeddingModel.String != "" {
			embeddingModel = settings.CurrentEmbeddingModel.String
		}
		retriever = retrieval.NewEinoHybridRetriever(vecRepo, nil, embeddingModel)
		_ = retriever
	}

	toolList := []agents.Tool{}
	if retriever != nil {
		toolList = append(toolList, tools.DefaultSearchTool(queries, retriever))
	}

	subAgents := make(map[string]*agents.SubAgent)
	agentList, _ := queries.ListAgents(ctx, db.ListAgentsParams{Limit: 100, Offset: 0})
	for _, otherAgent := range agentList {
		if otherAgent.ID == agentID || !otherAgent.Enabled {
			continue
		}
		indicator := otherAgent.Indicator
		subAgents[indicator] = &agents.SubAgent{
			Indicator: indicator,
			Prompt:    otherAgent.SystemPrompt.String,
			Run: func(ctx context.Context, msgs []*schema.Message) (*schema.Message, error) {
				return &schema.Message{
					Role:    schema.Assistant,
					Content: fmt.Sprintf("[Sub-agent %s response placeholder]", indicator),
				}, nil
			},
		}
		toolList = append(toolList, tools.DefaultCallAgentTool(indicator, subAgents[indicator].Run))
	}

	var modelWithTools *llmgateway.BifrostChatModel
	if chatModel != nil && len(toolList) > 0 {
		toolInfos := make([]*schema.ToolInfo, 0, len(toolList))
		for _, t := range toolList {
			toolInfos = append(toolInfos, &schema.ToolInfo{
				Name: t.Name,
				Desc: t.Description,
			})
		}
		m, err := chatModel.WithTools(toolInfos)
		if err == nil {
			modelWithTools = m.(*llmgateway.BifrostChatModel)
		}
	}
	if modelWithTools == nil {
		modelWithTools = chatModel
	}

	supervisor := agents.NewSupervisorGraph(agents.SupervisorConfig{
		AgentID:      agentID,
		SystemPrompt: agent.SystemPrompt.String,
		Tools:        toolList,
		SubAgents:    subAgents,
		MessageStore: store,
		Retriever:    retriever,
		ChatModel:    modelWithTools,
	})

	if req.Stream && modelWithTools != nil {
		handleAgentStream(ctx, w, supervisor, sessionID, req.Message, store)
		return
	}

	output, err := supervisor.Invoke(ctx, agents.SupervisorInput{
		SessionID: sessionID,
		UserQuery: req.Message,
	})
	if err != nil {
		http.Error(w, `{"error":"`+err.Error()+`"}`, http.StatusInternalServerError)
		return
	}

	if output.Message != nil {
		_ = store.Append(ctx, sessionID, output.Message)
	}

	resp := AgentRunResponse{
		AgentIndicator: agent.Indicator,
		Response:       output.Message.Content,
		ToolCalls:      output.ToolCalls,
		CalledAgent:    output.CalledAgent,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func handleAgentStream(ctx context.Context, w http.ResponseWriter, supervisor *agents.SupervisorGraph, sessionID uuid.UUID, query string, store *memory.PostgresMessageStore) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, `{"error":"streaming not supported"}`, http.StatusInternalServerError)
		return
	}

	output, err := supervisor.Invoke(ctx, agents.SupervisorInput{
		SessionID: sessionID,
		UserQuery: query,
	})
	if err != nil {
		_, _ = w.Write([]byte("data: " + err.Error() + "\n\n"))
		flusher.Flush()
		return
	}

	if output.Message != nil {
		_ = store.Append(ctx, sessionID, output.Message)
		_, _ = w.Write([]byte("data: " + jsonEscape(output.Message.Content) + "\n\n"))
		flusher.Flush()
	}

	_, _ = w.Write([]byte("data: [DONE]\n\n"))
	flusher.Flush()
}

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
