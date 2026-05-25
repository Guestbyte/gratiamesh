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
	"gratia/internal/embedding"
	"gratia/internal/httpx"
	"gratia/internal/llmgateway"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/retrieval"
	"gratia/internal/tools"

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

func RunAgent(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	agentID, err := uuid.Parse(idStr)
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

	var sessionID uuid.UUID
	if req.SessionID != "" {
		sessionID, err = uuid.Parse(req.SessionID)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid session_id")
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
			UserID:   userID,
			AgentID:  uuid.NullUUID{UUID: agentID, Valid: true},
			Metadata: []byte("{}"),
		})
	}

	store := memory.NewPostgresMessageStore(queries)

	_ = store.Append(ctx, sessionID, &schema.Message{
		Role:    schema.User,
		Content: req.Message,
	})
	if ids := parseAttachmentIDs(req.AttachmentIDs); len(ids) > 0 {
		if mid := lastMessageIDForSession(ctx, queries, sessionID, "user"); mid != uuid.Nil {
			linkAttachmentsToMessage(ctx, queries, sessionID, mid, ids)
		}
	}

	chatModel := agentChatModel(ctx, queries, agent)

	var retriever *retrieval.EinoHybridRetriever
	if len(agent.KnowledgeIds) > 0 {
		vecRepo := vectorrepo.NewVectorRepo(db.Pool)
		spec, specErr := embedding.ResolveForAgentKnowledge(ctx, queries, agent.KnowledgeIds)
		if specErr != nil {
			httpx.WriteErrorFromErr(w, http.StatusBadRequest, specErr)
			return
		}
		emb := embedding.NewEmbedderFromGateway(spec.BifrostModel)
		embeddingModel := spec.StorageKey
		if emb == nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "embedding service unavailable; check Bifrost/LiteLLM for RAG")
			return
		}
		retriever, err = retrieval.NewEinoHybridRetriever(vecRepo, emb, embeddingModel, agent.KnowledgeIds)
		if err != nil {
			httpx.WriteInternalError(w, "handlers/agent_run", err)
			return
		}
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
		oa := otherAgent
		subAgents[indicator] = &agents.SubAgent{
			Indicator: indicator,
			Prompt:    oa.SystemPrompt.String,
			Run: func(ctx context.Context, msgs []*schema.Message) (*schema.Message, error) {
				m := agentChatModel(ctx, queries, oa)
				if m == nil {
					return &schema.Message{Role: schema.Assistant, Content: fmt.Sprintf("[Sub-agent %s: no llm configured]", indicator)}, nil
				}
				resp, err := m.Generate(ctx, msgs)
				if err != nil {
					return nil, err
				}
				return resp, nil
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
		UserQuery: "",
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/agent_run", err)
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
		httpx.WriteError(w, http.StatusInternalServerError, "streaming not supported")
		return
	}

	output, err := supervisor.Invoke(ctx, agents.SupervisorInput{
		SessionID: sessionID,
		UserQuery: "",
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

func agentChatModel(ctx context.Context, queries *db.Queries, agent db.GratiaAgent) *llmgateway.BifrostChatModel {
	if !agent.LLMID.Valid {
		return nil
	}
	llm, err := queries.GetLLMByID(ctx, agent.LLMID.UUID)
	if err != nil || !llm.Enabled {
		return nil
	}
	gateway := llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase())
	mid := llmgateway.BifrostModelID(llm.Provider, llmgateway.EffectiveModelName(llm.ModelName, llm.Name))
	if mid == "" {
		return nil
	}
	return llmgateway.NewBifrostChatModel(gateway, mid).
		WithTemperature(llmgateway.EffectiveTemperature(agent.Temperature, llm.Temperature))
}
