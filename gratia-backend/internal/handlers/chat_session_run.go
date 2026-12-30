package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/chatmedia"
	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/httpx"
	"gratia/internal/llmgateway"
	"gratia/internal/observability"
	"gratia/internal/tools"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"go.opentelemetry.io/otel/attribute"
)

type ChatSessionRunRequest struct {
	Message       string   `json:"message"`
	AttachmentIDs []string `json:"attachment_ids,omitempty"`
}

type ChatSessionRunResponse struct {
	Response    string              `json:"response"`
	Attachments []map[string]string `json:"attachments,omitempty"`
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
	userIDStr, _ := auth.CurrentUserID(ctx)
	ctx = observability.BindConversation(ctx, observability.Conversation{
		ThreadID:  sessionID.String(),
		SessionID: sessionID.String(),
		UserID:    userIDStr,
	})

	ctx, span := observability.StartSpan(ctx, "chat.session.run",
		attribute.String("langfuse.trace.name", "chat.session.run"),
		attribute.String("langsmith.trace.name", "chat.session.run"),
		attribute.String("langfuse.observation.type", "generation"),
		attribute.String("langsmith.span.kind", "llm"),
		attribute.String("gen_ai.system", "bifrost"),
		attribute.String("session.id", sessionID.String()),
	)
	defer span.End()
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		observability.ForceFlush(flushCtx)
	}()

	queries := db.New(db.Pool)
	session, ok := requireSessionOwner(w, r, queries, sessionID)
	if !ok {
		return
	}
	userID := session.UserID
	if !session.LLMID.Valid {
		httpx.WriteError(w, http.StatusBadRequest, "session is not an LLM chat; use agent run")
		return
	}

	llm, err := queries.GetLLMByID(ctx, session.LLMID.UUID)
	if err != nil || !llm.Enabled {
		httpx.WriteError(w, http.StatusBadRequest, "llm not available")
		return
	}
	ctx = observability.BindResource(ctx, observability.Resource{
		Kind: "llm",
		ID:   llm.ID.String(),
		Name: llm.Name,
	})
	if !enforceTokenQuotas(w, ctx, queries, guardrails.Subjects{
		UserID: userID,
		LLMID:  uuid.NullUUID{UUID: llm.ID, Valid: true},
	}, guardrails.EstimateInputTokens(req.Message)) {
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
	tools.ArchiveSessionChatAttachments(ctx, queries, sessionID, chatmedia.ParseAttachmentIDs(req.AttachmentIDs))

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
	if strings.TrimSpace(req.Message) != "" {
		observability.AnnotateObservationIO(span, req.Message, "")
	}
	span.SetAttributes(attribute.String("langfuse.session.id", sessionID.String()))

	llmResolved, upstreamBody, err := prepareChatBifrost(ctx, rawBody)
	if err != nil {
		logChatFailure(ctx, "prepare", parseChatRequestMeta(rawBody), err)
		writeChatError(w, http.StatusBadRequest, err.Error())
		return
	}
	span.SetAttributes(attribute.String("gen_ai.request.model", llmResolved.Name))

	body, statusCode, err := invokeLLMChat(ctx, llmResolved, upstreamBody)
	if err != nil {
		logChatFailure(ctx, "upstream", parseChatRequestMeta(rawBody), err)
		writeChatError(w, http.StatusBadGateway, err.Error())
		return
	}

	parsed := chatmedia.ParseAssistantCompletion(body)
	if parsed.NeedsDirectUpstreamImages(llm.Provider) {
		if directBody, directStatus, directErr := llmgateway.DirectChatCompletions(ctx, llm, upstreamBody); directErr == nil && directStatus < 400 {
			body = directBody
			statusCode = directStatus
			parsed = chatmedia.ParseAssistantCompletion(body)
		}
	}

	latency := int(time.Since(start).Milliseconds())
	tokensIn, tokensOut := parseChatUsage(body)
	assistantText := parsed.Text
	if assistantText == "" {
		assistantText = extractAssistantContent(body)
	}
	annotateChatCompletionTrace(span, upstreamBody, body, llmResolved.Name, tokensIn, tokensOut)

	assistantMsg, err := queries.InsertChatMessage(ctx, db.InsertChatMessageParams{
		SessionID: sessionID,
		Ord:       nextOrd + 1,
		Role:      "assistant",
		Content:   assistantText,
		TokensIn:  pgtype.Int4{Int32: tokensIn, Valid: tokensIn > 0},
		TokensOut: pgtype.Int4{Int32: tokensOut, Valid: tokensOut > 0},
	})
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to save assistant message")
		return
	}
	runMeta := assistantRunMetaForLLM(llm)
	metaMap := map[string]interface{}{"latency_ms": latency}
	if runMeta.ModelUsed != "" {
		metaMap["model_used"] = runMeta.ModelUsed
	}
	if runMeta.ReasoningEffort != "" {
		metaMap["reasoning_effort"] = runMeta.ReasoningEffort
	}
	meta, _ := json.Marshal(metaMap)
	_ = queries.UpdateChatMessageTelemetry(ctx, db.UpdateChatMessageTelemetryParams{
		ID:        assistantMsg.ID,
		TokensIn:  pgtype.Int4{Int32: tokensIn, Valid: tokensIn > 0},
		TokensOut: pgtype.Int4{Int32: tokensOut, Valid: tokensOut > 0},
		Metadata:  meta,
	})
	attachments := chatmedia.SaveGeneratedImages(ctx, queries, sessionID, userID, assistantMsg.ID, parsed.ImageURLs)
	_ = queries.UpdateChatSessionActivity(ctx, db.UpdateChatSessionActivityParams{
		ID:           sessionID,
		MessageCount: session.MessageCount + 2,
	})

	sessionExtra := activityMetadata{
		UserPromptPreview: req.Message,
		UserAgent:         r.Header.Get("User-Agent"),
		ClientIP:          clientIPFromRequest(r),
		BifrostModel:      llm.Name,
	}
	if finish, preview, _, ok := parseOpenAICompletionSummary(body); ok {
		if finish != "" {
			sessionExtra.FinishReason = finish
		}
		if preview != "" {
			sessionExtra.ResponsePreview = preview
		}
	}
	if tcs := toolCallRefsFromBody(body); len(tcs) > 0 {
		sessionExtra.ResponseToolCalls = tcs
	}
	if statusCode >= 400 {
		if detail := summarizeUpstreamError(body); detail != "" {
			sessionExtra.ErrorMessage = detail
		}
	}
	logChatCompletionUsage(ctx, userID, llmResolved, llm.Name, statusCode, tokensIn, tokensOut, latency, false, "session", sessionExtra)

	if statusCode >= 400 {
		logChatUpstreamIssue(ctx, parseChatRequestMeta(rawBody), llmResolved, bifrostModelFromBody(upstreamBody), statusCode, latency, body)
		writeChatError(w, statusCode, summarizeUpstreamError(body))
		return
	}

	audit.RecordChatAnswer(ctx, queries, audit.ChatAnswer{
		SessionID:  sessionID,
		LLMID:      llm.ID,
		Model:      llm.Name,
		AnswerText: assistantText,
		Channel:    "app_llm",
	})
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Gratia-AI-Generated", "true")
	_ = json.NewEncoder(w).Encode(ChatSessionRunResponse{
		Response:    assistantText,
		Attachments: attachments,
	})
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
