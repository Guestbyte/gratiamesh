package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"gratia/internal/agentrun"
	"gratia/internal/audit"
	"gratia/internal/agents/memory"
	"gratia/internal/chatprotocol"
	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/resourceacl"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

func parseOpenAIChatMessages(rawBody []byte) ([]*schema.Message, bool, error) {
	var req struct {
		Stream   bool `json:"stream"`
		Messages []struct {
			Role       string          `json:"role"`
			Content    json.RawMessage `json:"content"`
			Name       string          `json:"name,omitempty"`
			ToolCallID string          `json:"tool_call_id,omitempty"`
			ToolCalls  []struct {
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(rawBody, &req); err != nil {
		return nil, false, fmt.Errorf("invalid JSON body: %w", err)
	}

	msgs := make([]*schema.Message, 0, len(req.Messages))
	for _, m := range req.Messages {
		role := strings.TrimSpace(m.Role)
		if role == "" {
			continue
		}
		msg := &schema.Message{
			Role:    schema.RoleType(role),
			Content: openAIContentToString(m.Content),
		}
		if parts := openAIContentToMultiParts(m.Content); len(parts) > 0 {
			msg.UserInputMultiContent = parts
		}
		// Preserve tool_calls on assistant turns so the agent path can detect
		// tool loops the client closed locally. Without this,
		// the assistant role would lose its tool_calls when forwarded to the
		// LLM via the agent runtime, and a trailing tool result would appear
		// disconnected from its origin.
		if len(m.ToolCalls) > 0 {
			calls := make([]schema.ToolCall, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				calls = append(calls, schema.ToolCall{
					ID:   tc.ID,
					Type: tc.Type,
					Function: schema.FunctionCall{
						Name:      tc.Function.Name,
						Arguments: tc.Function.Arguments,
					},
				})
			}
			msg.ToolCalls = calls
		}
		// Preserve tool_call_id and name on tool/function role messages so
		// the agent runtime can pair the response with the originating
		// tool_call.id and Bifrost does not reject the request.
		if m.ToolCallID != "" {
			msg.ToolCallID = m.ToolCallID
		}
		if m.Name != "" {
			msg.Name = m.Name
		}
		msgs = append(msgs, msg)
	}
	return msgs, req.Stream, nil
}

// openAIContentToMultiParts parses an OpenAI-style content array (the shape
// used by vision-capable OpenAI-compatible clients) into eino
// MessageInputPart entries so the underlying BifrostChatModel can forward
// images to the LLM. Returns nil when content is not an array or carries no
// multimodal parts.
func openAIContentToMultiParts(raw json.RawMessage) []schema.MessageInputPart {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] != '[' {
		return nil
	}
	var arr []struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		ImageURL *struct {
			URL    string `json:"url"`
			Detail string `json:"detail"`
		} `json:"image_url"`
	}
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil
	}
	out := make([]schema.MessageInputPart, 0, len(arr))
	for _, p := range arr {
		switch p.Type {
		case "text":
			if strings.TrimSpace(p.Text) == "" {
				continue
			}
			txt := p.Text
			out = append(out, schema.MessageInputPart{
				Type: schema.ChatMessagePartTypeText,
				Text: txt,
			})
		case "image_url":
			if p.ImageURL == nil {
				continue
			}
			url := strings.TrimSpace(p.ImageURL.URL)
			if url == "" {
				continue
			}
			img := &schema.MessageInputImage{}
			if strings.HasPrefix(url, "data:") {
				// data:<mime>;base64,<payload>
				rest := strings.TrimPrefix(url, "data:")
				if semi := strings.Index(rest, ";"); semi > 0 {
					mime := rest[:semi]
					payload := rest[semi+1:]
					const base64Tag = "base64,"
					if strings.EqualFold(payload[:len(base64Tag)], base64Tag) {
						payload = payload[len(base64Tag):]
					}
					img.MIMEType = mime
					img.Base64Data = &payload
				} else {
					img.URL = &url
				}
			} else {
				img.URL = &url
			}
			out = append(out, schema.MessageInputPart{
				Type:  schema.ChatMessagePartTypeImageURL,
				Image: img,
			})
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func openAIContentToString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			return s
		}
	}
	return strings.TrimSpace(string(raw))
}

const legacyAgentModelPrefix = "agent:"

// publicChatModelID is the canonical OpenAI model id for an agent (no prefix).
func publicChatModelID(indicator string) string {
	return strings.TrimSpace(indicator)
}

// AgentModelID is deprecated; use publicChatModelID. Kept for callers during migration.
func AgentModelID(indicator string) string {
	return publicChatModelID(indicator)
}

// normalizeChatModelID strips a legacy agent: prefix and whitespace.
func normalizeChatModelID(model string) string {
	model = strings.TrimSpace(model)
	if strings.HasPrefix(model, legacyAgentModelPrefix) {
		model = strings.TrimSpace(strings.TrimPrefix(model, legacyAgentModelPrefix))
	}
	return model
}

type chatTargetKind string

const (
	chatTargetLLM   chatTargetKind = "llm"
	chatTargetAgent chatTargetKind = "agent"
)

type chatTarget struct {
	kind  chatTargetKind
	llm   db.GratiaLLM
	agent db.GratiaAgent
}

func resolveChatTarget(ctx context.Context, queries *db.Queries, model string) (chatTarget, error) {
	model = normalizeChatModelID(model)
	if model == "" {
		return chatTarget{}, errors.New("model is required")
	}

	llm, err := queries.GetLLMByName(ctx, model)
	if err == nil {
		if llm.Enabled {
			return chatTarget{kind: chatTargetLLM, llm: llm}, nil
		}
		return chatTarget{}, fmt.Errorf("model %q disabled", model)
	}
	llm, err = queries.GetLLMByModelName(ctx, model)
	if err == nil {
		if llm.Enabled {
			return chatTarget{kind: chatTargetLLM, llm: llm}, nil
		}
		return chatTarget{}, fmt.Errorf("model %q disabled", model)
	}

	agent, err := queries.GetAgentByIndicator(ctx, model)
	if err == nil {
		allowed, verr := resourceacl.Visible(ctx, queries, resourceacl.TypeAgent, agent.ID, agent.SponsorID)
		if verr != nil {
			return chatTarget{}, verr
		}
		if !allowed {
			return chatTarget{}, errResourceRestricted
		}
		if !agent.Enabled {
			return chatTarget{}, fmt.Errorf("model %q disabled", model)
		}
		return chatTarget{kind: chatTargetAgent, agent: agent}, nil
	}

	return chatTarget{}, fmt.Errorf("model %q not found", model)
}

func runAgentChatCompletions(ctx context.Context, rawBody []byte) ([]byte, int, error) {
	if message, allowed := agentExecutionGateMessage(ctx); !allowed {
		return nil, http.StatusServiceUnavailable, errors.New(message)
	}
	agent, messages, publicModelID, reasoning, err := prepareAgentChatRun(ctx, rawBody)
	if err != nil {
		return nil, chatTargetHTTPStatus(err), err
	}

	usageAcc := llmgateway.UsageAccumulatorFromContext(ctx)
	if last := lastUserMessage(messages); last != nil {
		if n := len(last.UserInputMultiContent); n > 0 {
			log.Printf("[chat] agent_multimodal req_id=%s agent=%q parts=%d (image_parts=%d)",
				chatRequestID(ctx), agent.Indicator, n, countImageParts(last.UserInputMultiContent))
		}
	}

	result, err := agentrun.Run(ctx, db.New(db.Pool), agent, agentrun.Options{
		SessionID: uuid.New(),
		RunID:     uuid.New(),
		Store:     memory.NewSliceMessageStore(messages),
		Reasoning: reasoning,
	})
	if err != nil {
		if message, blocked := agentExecutionErrorMessage(err); !blocked {
			return nil, http.StatusServiceUnavailable, errors.New(message)
		}
		if errors.Is(err, agentrun.ErrExternalAgent) {
			return nil, http.StatusNotImplemented, err
		}
		if agentrun.IsEmptyCompletionError(err) {
			log.Printf("[chat] agent_empty_completion req_id=%s agent=%q llm_id=%s err=%q prompt_msgs=%d",
				chatRequestID(ctx), agent.Indicator, agent.LLMID.UUID.String(), err.Error(), len(messages))
			body, mErr := marshalAgentChatCompletion(agent, agentrun.Result{
				Message: agentrun.BuildEmptyFallbackMessage(agent, err),
			}, publicModelID, usageAcc)
			if mErr != nil {
				return nil, http.StatusInternalServerError, mErr
			}
			return body, http.StatusOK, nil
		}
		return nil, http.StatusBadGateway, err
	}

	{
		ans := ""
		if result.Message != nil {
			ans = result.Message.Content
		}
		var llmID uuid.UUID
		if agent.LLMID.Valid {
			llmID = agent.LLMID.UUID
		}
		audit.RecordChatAnswer(ctx, db.New(db.Pool), audit.ChatAnswer{
			AgentID:    agent.ID,
			LLMID:      llmID,
			Model:      publicModelID,
			AnswerText: ans,
			Citations:  result.Citations,
			Channel:    "api_chat",
		})
	}
	body, err := marshalAgentChatCompletion(agent, result, publicModelID, usageAcc)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	return body, http.StatusOK, nil
}

func prepareAgentChatRun(ctx context.Context, rawBody []byte) (db.GratiaAgent, []*schema.Message, string, *llmgateway.ChatReasoning, error) {
	var payload struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return db.GratiaAgent{}, nil, "", nil, fmt.Errorf("invalid JSON body: %w", err)
	}
	reasoning, err := decodeAgentChatReasoning(rawBody)
	if err != nil {
		return db.GratiaAgent{}, nil, "", nil, err
	}

	queries := db.New(db.Pool)
	target, err := resolveChatTarget(ctx, queries, payload.Model)
	if err != nil {
		return db.GratiaAgent{}, nil, "", nil, err
	}
	if target.kind != chatTargetAgent {
		return db.GratiaAgent{}, nil, "", nil, errors.New("not an agent target")
	}

	rawMessages, _, err := parseOpenAIChatMessages(rawBody)
	if err != nil {
		return db.GratiaAgent{}, nil, "", nil, err
	}
	messages := chatprotocol.SanitizeOpenAIAgentMessages(rawMessages)
	return target.agent, messages, normalizeChatModelID(payload.Model), reasoning, nil
}

func decodeAgentChatReasoning(rawBody []byte) (*llmgateway.ChatReasoning, error) {
	var payload struct {
		Reasoning *llmgateway.ChatReasoning `json:"reasoning"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return nil, fmt.Errorf("invalid JSON body: %w", err)
	}
	return payload.Reasoning, nil
}

func marshalAgentChatCompletion(agent db.GratiaAgent, result agentrun.Result, publicModelID string, usageAcc *llmgateway.UsageAccumulator) ([]byte, error) {
	if usageAcc == nil {
		usageAcc = &llmgateway.UsageAccumulator{}
	}
	content := ""
	var toolCalls []schema.ToolCall
	if result.Message != nil {
		content = result.Message.Content
		toolCalls = result.Message.ToolCalls
	}
	if len(toolCalls) == 0 {
		toolCalls = result.ToolCalls
	}
	finishReason := "stop"
	if len(toolCalls) > 0 {
		finishReason = "tool_calls"
	}
	msg := map[string]interface{}{
		"role":    "assistant",
		"content": content,
	}
	if len(toolCalls) > 0 {
		msg["tool_calls"] = chatprotocol.ToolCallsToOpenAI(toolCalls)
	}
	if publicModelID == "" {
		publicModelID = publicChatModelID(agent.Indicator)
	}
	resp := map[string]interface{}{
		"id":      fmt.Sprintf("gen-%d-%s", time.Now().Unix(), uuid.NewString()[:8]),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   publicModelID,
		"choices": []map[string]interface{}{{
			"index":         0,
			"finish_reason": finishReason,
			"message":       msg,
		}},
		"usage": map[string]interface{}{
			"prompt_tokens":             usageAcc.PromptTokens,
			"completion_tokens":         usageAcc.CompletionTokens,
			"total_tokens":              usageAcc.PromptTokens + usageAcc.CompletionTokens,
			"prompt_tokens_details":     map[string]interface{}{},
			"completion_tokens_details": map[string]interface{}{},
		},
	}
	if ext := agentrun.BuildGratiaExtension(result); ext != nil {
		resp["gratia"] = ext
	}
	return json.Marshal(resp)
}

func streamAgentChatCompletions(w http.ResponseWriter, ctx context.Context, rawBody []byte, publicModelID string) error {
	if message, allowed := agentExecutionGateMessage(ctx); !allowed {
		return &agentStreamHTTPError{Code: http.StatusServiceUnavailable, Err: errors.New(message)}
	}
	agent, messages, _, reasoning, err := prepareAgentChatRun(ctx, rawBody)
	if err != nil {
		return &agentStreamHTTPError{Code: http.StatusBadRequest, Err: err}
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Gratia-AI-Generated", "true")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}

	genID := fmt.Sprintf("gen-%d-%s", time.Now().Unix(), uuid.NewString()[:8])
	writeOpenAIChatStreamChunk(w, flusher, genID, publicModelID, map[string]interface{}{"role": "assistant"}, "")

	usageAcc := llmgateway.UsageAccumulatorFromContext(ctx)
	var streamedContent strings.Builder
	result, runErr := agentrun.Run(ctx, db.New(db.Pool), agent, agentrun.Options{
		SessionID: uuid.New(),
		RunID:     uuid.New(),
		Store:     memory.NewSliceMessageStore(messages),
		Reasoning: reasoning,
		Stream:    agent.StreamResponses,
		Emit: func(m *schema.Message) {
			if !agent.StreamResponses {
				return
			}
			if m == nil || m.Content == "" {
				return
			}
			streamedContent.WriteString(m.Content)
			writeOpenAIChatStreamChunk(w, flusher, genID, publicModelID, map[string]interface{}{"content": m.Content}, "")
		},
	})

	if runErr != nil {
		if agentrun.IsEmptyCompletionError(runErr) {
			fallback := agentrun.BuildEmptyFallbackMessage(agent, runErr)
			writeOpenAIChatStreamChunk(w, flusher, genID, publicModelID, map[string]interface{}{"role": "assistant"}, "")
			writeOpenAIChatStreamChunk(w, flusher, genID, publicModelID, map[string]interface{}{"content": fallback.Content}, "stop")
			writeAgentChatStreamDone(w, flusher, genID, publicModelID, usageAcc, nil)
			return nil
		}
		return runErr
	}

	content := streamedContent.String()
	if result.Message != nil && strings.TrimSpace(content) == "" {
		content = result.Message.Content
	}
	if !result.Streamed && strings.TrimSpace(content) != "" && streamedContent.Len() == 0 {
		for _, piece := range splitStreamReplay(content) {
			writeOpenAIChatStreamChunk(w, flusher, genID, publicModelID, map[string]interface{}{"content": piece}, "")
		}
	}

	finishReason := "stop"
	if len(result.ToolCalls) > 0 || (result.Message != nil && len(result.Message.ToolCalls) > 0) {
		finishReason = "tool_calls"
	}
	{
		var llmID uuid.UUID
		if agent.LLMID.Valid {
			llmID = agent.LLMID.UUID
		}
		audit.RecordChatAnswer(ctx, db.New(db.Pool), audit.ChatAnswer{
			AgentID:    agent.ID,
			LLMID:      llmID,
			Model:      publicModelID,
			AnswerText: content,
			Citations:  result.Citations,
			Channel:    "api_chat_stream",
		})
	}
	writeOpenAIChatStreamChunk(w, flusher, genID, publicModelID, map[string]interface{}{}, finishReason)
	writeAgentChatStreamDone(w, flusher, genID, publicModelID, usageAcc, agentrun.BuildGratiaExtension(result))
	return nil
}

type agentStreamHTTPError struct {
	Code int
	Err  error
}

func (e *agentStreamHTTPError) Error() string { return e.Err.Error() }

func writeOpenAIChatStreamChunk(w http.ResponseWriter, flusher http.Flusher, id, model string, delta map[string]interface{}, finishReason string) {
	choice := map[string]interface{}{
		"index": 0,
		"delta": delta,
	}
	if finishReason != "" {
		choice["finish_reason"] = finishReason
	}
	chunk := map[string]interface{}{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []map[string]interface{}{choice},
	}
	b, _ := json.Marshal(chunk)
	_, _ = io.WriteString(w, "data: "+string(b)+"\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func writeAgentChatStreamDone(w http.ResponseWriter, flusher http.Flusher, genID, model string, usage *llmgateway.UsageAccumulator, gratia *agentrun.GratiaExtension) {
	chunk := map[string]interface{}{
		"id":      genID,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []map[string]interface{}{},
	}
	hasUsage := usage != nil && (usage.PromptTokens > 0 || usage.CompletionTokens > 0)
	if hasUsage {
		chunk["usage"] = map[string]interface{}{
			"prompt_tokens":             usage.PromptTokens,
			"completion_tokens":         usage.CompletionTokens,
			"total_tokens":              usage.PromptTokens + usage.CompletionTokens,
			"prompt_tokens_details":     map[string]interface{}{},
			"completion_tokens_details": map[string]interface{}{},
		}
	}
	if gratia != nil {
		chunk["gratia"] = gratia
	}
	if hasUsage || gratia != nil {
		ub, _ := json.Marshal(chunk)
		_, _ = io.WriteString(w, "data: "+string(ub)+"\n\n")
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func splitStreamReplay(content string) []string {
	const maxPiece = 32
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}
	var out []string
	runes := []rune(content)
	for i := 0; i < len(runes); {
		end := i + maxPiece
		if end > len(runes) {
			end = len(runes)
		}
		out = append(out, string(runes[i:end]))
		i = end
	}
	return out
}

func writeAgentChatCompletion(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Gratia-AI-Generated", "true")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func parseOpenAITools(rawBody []byte) []map[string]interface{} {
	var req struct {
		Tools []map[string]interface{} `json:"tools"`
	}
	_ = json.Unmarshal(rawBody, &req)
	out := make([]map[string]interface{}, 0, len(req.Tools))
	for _, t := range req.Tools {
		if t == nil {
			continue
		}
		out = append(out, t)
	}
	return out
}

func lastUserMessage(msgs []*schema.Message) *schema.Message {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i] != nil && msgs[i].Role == schema.User {
			return msgs[i]
		}
	}
	return nil
}

func countImageParts(parts []schema.MessageInputPart) int {
	n := 0
	for _, p := range parts {
		if p.Type == schema.ChatMessagePartTypeImageURL {
			n++
		}
	}
	return n
}
