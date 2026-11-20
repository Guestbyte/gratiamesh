package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gratia/internal/agentrun"
	"gratia/internal/agents/memory"
	"gratia/internal/chatprotocol"
	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/responses"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

func runAgentResponses(w http.ResponseWriter, ctx context.Context, r *http.Request, start time.Time, userID uuid.UUID, target chatTarget, reqBody responses.RequestBody, rawBody []byte, publicModel string) {
	queries := db.New(db.Pool)
	agent := target.agent

	if !agent.Enabled {
		writeResponsesError(w, http.StatusBadRequest, "model disabled")
		return
	}
	if message, allowed := agentExecutionGateMessage(ctx); !allowed {
		writeResponsesError(w, http.StatusServiceUnavailable, message)
		return
	}

	history, convID, err := loadResponsesHistory(ctx, queries, userID, reqBody, agent)
	if err != nil {
		if errors.Is(err, responses.ErrResponseNotFound) {
			writeResponsesError(w, http.StatusNotFound, err.Error())
			return
		}
		if errors.Is(err, errResponsesModelMismatch) {
			writeResponsesError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeResponsesError(w, http.StatusBadRequest, err.Error())
		return
	}

	messages, err := responses.BuildMessagesFromResponseInput(reqBody.Input, reqBody.Instructions, history)
	if err != nil {
		writeResponsesError(w, http.StatusBadRequest, err.Error())
		return
	}
	messages = chatprotocol.SanitizeOpenAIAgentMessages(messages)

	publicID := responses.NewPublicResponseID()
	preview := responses.InputPreview(reqBody.Input)

	if reqBody.Stream {
		streamAgentResponsesNative(w, ctx, start, userID, agent, messages, publicID, publicModel, preview, reqBody, rawBody, convID)
		return
	}

	usageAcc := llmgateway.UsageAccumulatorFromContext(ctx)
	result, runErr := agentrun.Run(ctx, queries, agent, agentrun.Options{
		SessionID: uuid.New(),
		RunID:     uuid.New(),
		Store:     memory.NewSliceMessageStore(messages),
	})
	if runErr != nil {
		if message, blocked := agentExecutionErrorMessage(runErr); !blocked {
			writeResponsesError(w, http.StatusServiceUnavailable, message)
			return
		}
		status := http.StatusBadGateway
		if errors.Is(runErr, agentrun.ErrExternalAgent) {
			status = http.StatusNotImplemented
		}
		if agentrun.IsEmptyCompletionError(runErr) {
			result = agentrun.Result{
				Message: agentrun.BuildEmptyFallbackMessage(agent, runErr),
			}
			runErr = nil
		}
		if runErr != nil {
			writeResponsesError(w, status, runErr.Error())
			return
		}
	}

	body, err := responses.MarshalAgentResponse(publicID, publicModel, result, usageAcc)
	if err != nil {
		writeResponsesError(w, http.StatusInternalServerError, "marshal response failed")
		return
	}

	latency := int(time.Since(start).Milliseconds())
	tokensIn, tokensOut := responses.ParseUsageFromResponseBody(body)
	if usageAcc != nil && (tokensIn == 0 && tokensOut == 0) {
		tokensIn, tokensOut = usageAcc.PromptTokens, usageAcc.CompletionTokens
	}

	if err := persistAgentResponse(ctx, queries, userID, agent, publicID, publicModel, reqBody, rawBody, body, messages, result, convID); err != nil {
		writeResponsesError(w, http.StatusInternalServerError, "persist response failed")
		return
	}

	logResponsesAgentUsage(ctx, userID, agent, publicModel, http.StatusOK, tokensIn, tokensOut, latency, false, activityMetadata{
		UserPromptPreview: preview,
		ResponsePreview:   responses.OutputPreview(body),
	})

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func streamAgentResponsesNative(w http.ResponseWriter, ctx context.Context, start time.Time, userID uuid.UUID, agent db.GratiaAgent, messages []*schema.Message, publicID, publicModel, preview string, reqBody responses.RequestBody, rawBody []byte, convID uuid.NullUUID) {
	if message, allowed := agentExecutionGateMessage(ctx); !allowed {
		writeResponsesError(w, http.StatusServiceUnavailable, message)
		return
	}
	queries := db.New(db.Pool)
	usageAcc := llmgateway.UsageAccumulatorFromContext(ctx)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	responses.WriteStreamEvent(w, flusher, "response.created", map[string]any{
		"type":     "response.created",
		"response": map[string]any{"id": publicID, "object": "response", "status": "in_progress", "model": publicModel},
	})

	var streamed strings.Builder
	var toolCalls []schema.ToolCall
	liveDeltas := false
	result, runErr := agentrun.Run(ctx, queries, agent, agentrun.Options{
		SessionID: uuid.New(),
		RunID:     uuid.New(),
		Store:     memory.NewSliceMessageStore(messages),
		Stream:    agent.StreamResponses,
		Emit: func(m *schema.Message) {
			if !agent.StreamResponses || m == nil || m.Content == "" {
				return
			}
			streamed.WriteString(m.Content)
			liveDeltas = true
			responses.WriteStreamEvent(w, flusher, "response.output_text.delta", map[string]any{
				"type": "response.output_text.delta", "delta": m.Content,
			})
		},
	})

	content := streamed.String()
	if result.Message != nil {
		if strings.TrimSpace(content) == "" {
			content = result.Message.Content
		}
		if len(result.Message.ToolCalls) > 0 {
			toolCalls = result.Message.ToolCalls
		}
	}
	if len(result.ToolCalls) > 0 {
		toolCalls = result.ToolCalls
	}

	if runErr != nil {
		if agentrun.IsEmptyCompletionError(runErr) {
			content = agentrun.BuildEmptyFallbackMessage(agent, runErr).Content
			runErr = nil
		}
	}
	if runErr != nil {
		responses.FormatStreamError(w, http.StatusBadGateway, runErr.Error())
		return
	}

	respObj := responses.BuildCompletedFromAccumulator(publicID, publicModel, content, toolCalls, usageAcc)
	if ext := agentrun.BuildGratiaExtension(result); ext != nil {
		respObj.Gratia = ext
	}
	body, _ := responses.ResponseObjectToJSON(respObj)

	if !liveDeltas && strings.TrimSpace(content) != "" {
		responses.WriteStreamEvent(w, flusher, "response.output_text.delta", map[string]any{
			"type": "response.output_text.delta", "delta": content,
		})
	}
	responses.WriteStreamEvent(w, flusher, "response.completed", map[string]any{
		"type":     "response.completed",
		"response": jsonRaw(respObj),
	})

	latency := int(time.Since(start).Milliseconds())
	tokensIn, tokensOut := respObj.Usage.InputTokens, respObj.Usage.OutputTokens
	_ = persistAgentResponse(ctx, queries, userID, agent, publicID, publicModel, reqBody, rawBody, body, messages, result, convID)
	logResponsesAgentUsage(ctx, userID, agent, publicModel, http.StatusOK, tokensIn, tokensOut, latency, true, activityMetadata{
		UserPromptPreview: preview,
		ResponsePreview:   content,
	})
}

func jsonRaw(v any) any {
	b, _ := json.Marshal(v)
	var out any
	_ = json.Unmarshal(b, &out)
	return out
}

var errResponsesModelMismatch = errors.New("previous_response_id model mismatch")

func loadResponsesHistory(ctx context.Context, q *db.Queries, userID uuid.UUID, body responses.RequestBody, agent db.GratiaAgent) ([]*schema.Message, uuid.NullUUID, error) {
	var convID uuid.NullUUID
	var history []*schema.Message

	if prev := strings.TrimSpace(body.PreviousResponseID); prev != "" {
		raw, agentID, cid, err := responses.LoadHistoryForUser(ctx, q, prev, userID)
		if err != nil {
			return nil, convID, err
		}
		if agentID.Valid && agentID.UUID != agent.ID {
			return nil, convID, errResponsesModelMismatch
		}
		convID = cid
		msgs, err := responses.MessagesFromJSON(raw)
		if err != nil {
			return nil, convID, fmt.Errorf("history: %w", err)
		}
		history = msgs
	}

	if convPublic := strings.TrimSpace(body.Conversation); convPublic != "" {
		conv, err := responses.GetConversationForUser(ctx, q, convPublic, userID)
		if err != nil {
			return nil, convID, err
		}
		convID = uuid.NullUUID{UUID: conv.ID, Valid: true}
		if conv.AgentID.Valid && conv.AgentID.UUID != agent.ID {
			return nil, convID, errResponsesModelMismatch
		}
		items, err := q.ListConversationItems(ctx, conv.ID)
		if err != nil {
			return nil, convID, err
		}
		for _, it := range items {
			var wrap struct {
				Input json.RawMessage `json:"input"`
			}
			if json.Unmarshal(it.ItemJSON, &wrap) != nil || len(wrap.Input) == 0 {
				continue
			}
			msgs, mErr := responses.BuildMessagesFromResponseInput(wrap.Input, "", history)
			if mErr == nil && len(msgs) > 0 {
				history = append(history, msgs...)
			}
		}
	}

	return history, convID, nil
}

func persistAgentResponse(ctx context.Context, q *db.Queries, userID uuid.UUID, agent db.GratiaAgent, publicID, publicModel string, reqBody responses.RequestBody, rawBody, respBody []byte, inputMessages []*schema.Message, result agentrun.Result, convID uuid.NullUUID) error {
	var outputJSON []byte
	var obj map[string]any
	if json.Unmarshal(respBody, &obj) == nil {
		if out, ok := obj["output"]; ok {
			outputJSON, _ = json.Marshal(out)
		}
		if usage, ok := obj["usage"]; ok {
			_ = usage
		}
	}
	if len(outputJSON) == 0 {
		outputJSON = []byte("[]")
	}

	inputJSON := rawBody
	if len(reqBody.Input) > 0 {
		inputJSON, _ = json.Marshal(map[string]any{"input": reqBody.Input, "instructions": reqBody.Instructions})
	}

	tIn, tOut := responses.ParseUsageFromResponseBody(respBody)
	if acc := llmgateway.UsageAccumulatorFromContext(ctx); acc != nil && tIn == 0 && tOut == 0 {
		tIn, tOut = acc.PromptTokens, acc.CompletionTokens
	}
	usageBlock := responses.UsageBlock{InputTokens: tIn, OutputTokens: tOut, TotalTokens: tIn + tOut}
	usageJSON, _ := json.Marshal(usageBlock)

	allMsgs := append([]*schema.Message{}, inputMessages...)
	if result.Message != nil {
		allMsgs = append(allMsgs, result.Message)
	}
	messagesAfter, _ := responses.MessagesToJSON(allMsgs)

	now := time.Now()
	rec, err := responses.InsertRecord(ctx, q, responses.RecordParams{
		PublicID:       publicID,
		UserID:         userID,
		AgentID:        uuid.NullUUID{UUID: agent.ID, Valid: true},
		LLMID:          agent.LLMID,
		ConversationID: convID,
		ModelPublic:    publicModel,
		Status:         "completed",
		InputJSON:      inputJSON,
		OutputJSON:     outputJSON,
		UsageJSON:      usageJSON,
		MessagesAfter:  messagesAfter,
		ExpiresAt:      responses.DefaultExpiresAt(now),
	})
	if err != nil {
		return err
	}

	if convID.Valid {
		itemJSON, _ := json.Marshal(map[string]any{"input": reqBody.Input})
		_ = responses.AppendConversationItem(ctx, q, convID.UUID, itemJSON, uuid.NullUUID{UUID: rec.ID, Valid: true})
	}
	return nil
}

// silence unused import
var _ = io.Discard
