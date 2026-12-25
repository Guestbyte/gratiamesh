package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gratia/internal/chatmedia"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/llmgateway"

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
	Name       string `json:"name"`
	Args       string `json:"args,omitempty"`
	Result     string `json:"result,omitempty"`
	Backend    string `json:"backend,omitempty"`
	ToolType   string `json:"tool_type,omitempty"`
	MCPServer  string `json:"mcp_server,omitempty"`
	MCPCommand string `json:"mcp_command,omitempty"`
	LatencyMS  int64  `json:"latency_ms,omitempty"`
}

type KnowledgeRef struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Chunks    int     `json:"chunks,omitempty"`
	BestScore float64 `json:"best_score,omitempty"`
	Via       string  `json:"via,omitempty"`
}

// CitationRef is one retrieved passage shown as a verifiable source.
type CitationRef struct {
	ChunkID     string  `json:"chunk_id"`
	KnowledgeID string  `json:"knowledge_id,omitempty"`
	Name        string  `json:"name,omitempty"`
	Snippet     string  `json:"snippet,omitempty"`
	Score       float64 `json:"score,omitempty"`
	DocumentID  string  `json:"document_id,omitempty"`
	FileName    string  `json:"file_name,omitempty"`
	SourceURI   string  `json:"source_uri,omitempty"`
	Via         string  `json:"via,omitempty"`
}

// QuoteClaimRef is one G7 literal-quote verification result.
type QuoteClaimRef struct {
	Quote       string `json:"quote"`
	Verified    bool   `json:"verified"`
	ChunkID     string `json:"chunk_id,omitempty"`
	KnowledgeID string `json:"knowledge_id,omitempty"`
	DocumentID  string `json:"document_id,omitempty"`
	CharStart   *int   `json:"char_start,omitempty"`
	CharEnd     *int   `json:"char_end,omitempty"`
}

type MessageSource struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

type SubagentRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ExecutionStep is one persisted orchestration event (localized label).
type ExecutionStep struct {
	Seq    int    `json:"seq"`
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	Tool   string `json:"tool,omitempty"`
	Agent  string `json:"agent,omitempty"`
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	Style  string `json:"style,omitempty"`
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
	LatencyMs        int32               `json:"latency_ms,omitempty"`
	Tools            []ToolCallInfo      `json:"tools,omitempty"`
	Knowledges       []KnowledgeRef      `json:"knowledges,omitempty"`
	Citations        []CitationRef       `json:"citations,omitempty"`
	QuoteClaims      []QuoteClaimRef     `json:"quote_claims,omitempty"`
	Subagents        []SubagentRef       `json:"subagents,omitempty"`
	ReasoningContent string              `json:"reasoningContent,omitempty"`
	ExecutionSteps   []ExecutionStep     `json:"executionSteps,omitempty"`
	ModelUsed        string              `json:"modelUsed,omitempty"`
	ReasoningEffort  string              `json:"reasoningEffort,omitempty"`
	Source           *MessageSource      `json:"source,omitempty"`
	Attachments      []map[string]string `json:"attachments,omitempty"`
	Feedback         *int32              `json:"feedback,omitempty"`
}

type EnhancedListResponse struct {
	SessionID string            `json:"sessionId"`
	Messages  []EnhancedMessage `json:"messages"`
	HasMore   bool              `json:"hasMore"`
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

func parseExecutionSteps(metadata []byte) []ExecutionStep {
	if len(metadata) == 0 {
		return nil
	}
	var meta map[string]interface{}
	if err := json.Unmarshal(metadata, &meta); err != nil {
		return nil
	}
	raw, ok := meta["execution_steps"].([]interface{})
	if !ok || len(raw) == 0 {
		return nil
	}
	out := make([]ExecutionStep, 0, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		step := ExecutionStep{}
		if v, ok := m["id"].(string); ok {
			step.ID = v
		}
		if v, ok := m["kind"].(string); ok {
			step.Kind = v
		}
		if v, ok := m["status"].(string); ok {
			step.Status = v
		}
		if v, ok := m["tool"].(string); ok {
			step.Tool = v
		}
		if v, ok := m["agent"].(string); ok {
			step.Agent = v
		}
		if v, ok := m["label"].(string); ok {
			step.Label = v
		}
		if v, ok := m["detail"].(string); ok {
			step.Detail = v
		}
		if v, ok := m["style"].(string); ok {
			step.Style = v
		}
		switch v := m["seq"].(type) {
		case float64:
			step.Seq = int(v)
		case int:
			step.Seq = v
		}
		if step.Label == "" {
			continue
		}
		out = append(out, step)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseQuoteClaims(metadata []byte) []QuoteClaimRef {
	if len(metadata) == 0 {
		return nil
	}
	var meta map[string]interface{}
	if err := json.Unmarshal(metadata, &meta); err != nil {
		return nil
	}
	raw, ok := meta["quote_claims"].([]interface{})
	if !ok {
		return nil
	}
	out := make([]QuoteClaimRef, 0, len(raw))
	for _, item := range raw {
		cm, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		ref := QuoteClaimRef{
			Quote:       metaStr(cm, "quote"),
			ChunkID:     metaStr(cm, "chunk_id"),
			KnowledgeID: metaStr(cm, "knowledge_id"),
			DocumentID:  metaStr(cm, "document_id"),
		}
		switch v := cm["verified"].(type) {
		case bool:
			ref.Verified = v
		}
		switch v := cm["char_start"].(type) {
		case float64:
			i := int(v)
			ref.CharStart = &i
		}
		switch v := cm["char_end"].(type) {
		case float64:
			i := int(v)
			ref.CharEnd = &i
		}
		if ref.Quote != "" {
			out = append(out, ref)
		}
	}
	return out
}

func parseMetadataExtra(metadata []byte) (reasoning string, knowledges []KnowledgeRef, citations []CitationRef, subagents []SubagentRef, tools []ToolCallInfo, modelUsed, agentUsed, reasoningEffort string, latencyMs int32) {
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
	if e, ok := meta["reasoning_effort"].(string); ok {
		reasoningEffort = e
	}
	switch v := meta["latency_ms"].(type) {
	case float64:
		latencyMs = int32(v)
	case int:
		latencyMs = int32(v)
	case int32:
		latencyMs = v
	case int64:
		latencyMs = int32(v)
	case json.Number:
		if n, err := v.Int64(); err == nil {
			latencyMs = int32(n)
		}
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
				if via, ok := km["via"].(string); ok {
					ref.Via = via
				}
				switch v := km["chunks"].(type) {
				case string:
					if n, err := strconv.Atoi(v); err == nil {
						ref.Chunks = n
					}
				case float64:
					ref.Chunks = int(v)
				}
				switch v := km["best_score"].(type) {
				case string:
					if f, err := strconv.ParseFloat(v, 64); err == nil {
						ref.BestScore = f
					}
				case float64:
					ref.BestScore = v
				}
				if ref.ID != "" || ref.Name != "" {
					knowledges = append(knowledges, ref)
				}
			}
		}
	}
	if c, ok := meta["citations"].([]interface{}); ok {
		for _, item := range c {
			if cm, ok := item.(map[string]interface{}); ok {
				ref := CitationRef{}
				ref.ChunkID = metaStr(cm, "chunk_id")
				ref.KnowledgeID = metaStr(cm, "knowledge_id")
				ref.Name = metaStr(cm, "name")
				ref.Snippet = metaStr(cm, "snippet")
				ref.DocumentID = metaStr(cm, "document_id")
				ref.FileName = metaStr(cm, "file_name")
				ref.SourceURI = metaStr(cm, "source_uri")
				ref.Via = metaStr(cm, "via")
				switch v := cm["score"].(type) {
				case string:
					if f, err := strconv.ParseFloat(v, 64); err == nil {
						ref.Score = f
					}
				case float64:
					ref.Score = v
				}
				if ref.ChunkID != "" {
					citations = append(citations, ref)
				}
			}
		}
	}
	if s, ok := meta["subagents"].([]interface{}); ok {
		for _, item := range s {
			if sm, ok := item.(map[string]interface{}); ok {
				ref := SubagentRef{}
				if id, ok := sm["id"].(string); ok {
					ref.ID = id
				}
				if name, ok := sm["name"].(string); ok {
					ref.Name = name
				}
				if ref.ID != "" || ref.Name != "" {
					subagents = append(subagents, ref)
				}
			}
		}
	}
	if te, ok := meta["tools_executed"].([]interface{}); ok {
		for _, item := range te {
			if tm, ok := item.(map[string]interface{}); ok {
				ref := ToolCallInfo{}
				if name, ok := tm["name"].(string); ok {
					ref.Name = name
				}
				if args, ok := tm["args"].(string); ok && args != "" {
					ref.Args = args
				}
				if result, ok := tm["result"].(string); ok {
					ref.Result = result
				}
				if backend, ok := tm["backend"].(string); ok {
					ref.Backend = backend
				}
				if toolType, ok := tm["tool_type"].(string); ok {
					ref.ToolType = toolType
				}
				if mcpServer, ok := tm["mcp_server"].(string); ok {
					ref.MCPServer = mcpServer
				}
				if mcpCommand, ok := tm["mcp_command"].(string); ok {
					ref.MCPCommand = mcpCommand
				}
				switch v := tm["latency_ms"].(type) {
				case float64:
					ref.LatencyMS = int64(v)
				case int64:
					ref.LatencyMS = v
				case json.Number:
					if n, err := v.Int64(); err == nil {
						ref.LatencyMS = n
					}
				case string:
					if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
						ref.LatencyMS = n
					}
				}
				if ref.Name != "" {
					tools = append(tools, ref)
				}
			}
		}
	}
	return
}

func metaStr(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func parseLegacyToolCalls(raw []byte) []ToolCallInfo {
	if len(raw) == 0 {
		return nil
	}
	var items []map[string]interface{}
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}
	out := make([]ToolCallInfo, 0, len(items))
	for _, item := range items {
		ref := ToolCallInfo{}
		if name, ok := item["name"].(string); ok {
			ref.Name = name
		}
		if args, ok := item["args"]; ok && args != nil {
			switch v := args.(type) {
			case string:
				ref.Args = v
			default:
				if b, err := json.Marshal(v); err == nil {
					ref.Args = string(b)
				}
			}
		}
		if result, ok := item["result"].(string); ok {
			ref.Result = result
		}
		switch v := item["latency_ms"].(type) {
		case float64:
			ref.LatencyMS = int64(v)
		case int64:
			ref.LatencyMS = v
		case json.Number:
			if n, err := v.Int64(); err == nil {
				ref.LatencyMS = n
			}
		case string:
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				ref.LatencyMS = n
			}
		}
		if ref.Name != "" {
			out = append(out, ref)
		}
	}
	return out
}

// ListChatMessagesEnhanced devuelve mensajes con metadata enriquecida
// Opciones de paginación: ?limit (default 200) y ?offset (default 0).
// El historial largo se carga de atrás hacia adelante (ver G7 en el plan de paridad).
func ListChatMessagesEnhanced(w http.ResponseWriter, r *http.Request) {
	limit, offset := 200, 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 2000 {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			offset = n
		}
	}

	sessionID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	ctx := r.Context()
	queries := db.New(db.Pool)
	session, ok := requireSessionOwner(w, r, queries, sessionID)
	if !ok {
		return
	}

	var agentName, agentID, llmName, llmID string
	var fallbackModel, fallbackEffort string
	if session.AgentID.Valid {
		if agent, err := queries.GetAgentByID(ctx, session.AgentID.UUID); err == nil {
			agentName = agent.Name
			agentID = agent.ID.String()
			if agent.LLMID.Valid {
				if llm, err := queries.GetLLMByID(ctx, agent.LLMID.UUID); err == nil {
					fallbackModel = llmgateway.ModelLabel(llm.Provider, llm.ModelName, llm.Name)
					if effort := llmgateway.EffectiveReasoningEffort(agent.ReasoningEffort, llm.ReasoningEffort); effort != nil {
						fallbackEffort = *effort
					}
				}
			}
		}
	} else if session.LLMID.Valid {
		if llm, err := queries.GetLLMByID(ctx, session.LLMID.UUID); err == nil {
			llmName = llm.Name
			llmID = llm.ID.String()
			fallbackModel = llmgateway.ModelLabel(llm.Provider, llm.ModelName, llm.Name)
			if llm.ReasoningEffort.Valid {
				if v := strings.TrimSpace(llm.ReasoningEffort.String); v != "" {
					fallbackEffort = v
				}
			}
		}
	}

	messages, err := queries.ListChatMessages(ctx, db.ListChatMessagesParams{
		SessionID: sessionID,
		Limit:     int32(limit + 1),
		Offset:    int32(offset),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/chat_messages_enhanced", err)
		return
	}

	hasMore := len(messages) > limit
	if hasMore {
		messages = messages[:limit]
	}

	feedbackByMsg := map[uuid.UUID]int32{}
	if len(messages) > 0 {
		ids := make([]uuid.UUID, len(messages))
		for i, m := range messages {
			ids[i] = m.ID
		}
		if rows, err := queries.ListFeedbackByUserAndMessageIDs(ctx, db.ListFeedbackByUserAndMessageIDsParams{
			UserID:     session.UserID,
			MessageIds: ids,
		}); err == nil {
			for _, row := range rows {
				if row.MessageID.Valid {
					feedbackByMsg[row.MessageID.UUID] = row.Rating
				}
			}
		}
	}

	now := time.Now()
	response := EnhancedListResponse{
		SessionID: sessionID.String(),
		Messages:  make([]EnhancedMessage, 0, len(messages)),
		HasMore:   hasMore,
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

		reasoning, knowledges, citations, subagents, toolsExecuted, modelUsed, agentUsed, reasoningEffort, latencyMs := parseMetadataExtra(m.Metadata)
		msg.ExecutionSteps = parseExecutionSteps(m.Metadata)
		msg.ReasoningContent = reasoning
		msg.Knowledges = knowledges
		msg.Citations = citations
		msg.QuoteClaims = parseQuoteClaims(m.Metadata)
		msg.Subagents = subagents
		if rating, ok := feedbackByMsg[m.ID]; ok {
			r := rating
			msg.Feedback = &r
		}
		if len(toolsExecuted) > 0 {
			msg.Tools = toolsExecuted
		}
		if latencyMs > 0 {
			msg.LatencyMs = latencyMs
		}
		if modelUsed == "" && m.ModelUsed.Valid {
			modelUsed = strings.TrimSpace(m.ModelUsed.String)
		}
		if m.Role == "assistant" {
			if modelUsed == "" {
				modelUsed = fallbackModel
			}
			if reasoningEffort == "" {
				reasoningEffort = fallbackEffort
			}
			msg.ModelUsed = modelUsed
			msg.ReasoningEffort = reasoningEffort
		}

		if m.Role == "assistant" {
			// Source is the session target (agent or LLM resource), not the upstream model id.
			if agentUsed != "" {
				msg.Source = &MessageSource{Type: "agent", Name: agentUsed}
			} else if agentName != "" {
				msg.Source = &MessageSource{Type: "agent", ID: agentID, Name: agentName}
			} else if llmName != "" {
				msg.Source = &MessageSource{Type: "llm", ID: llmID, Name: llmName}
			}
		}

		if len(msg.Tools) == 0 && len(m.ToolCalls) > 0 {
			msg.Tools = parseLegacyToolCalls(m.ToolCalls)
		}

		response.Messages = append(response.Messages, msg)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
