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
	"gratia/internal/agents/memory"
	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

const agentModelPrefix = "agent:"

// AgentModelID converts an agent indicator into the OpenAI-compatible model
// id exposed by /v1/models and accepted by /v1/chat/completions.
func AgentModelID(indicator string) string {
	indicator = strings.TrimSpace(indicator)
	if indicator == "" {
		return ""
	}
	return agentModelPrefix + indicator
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
	model = strings.TrimSpace(model)
	if model == "" {
		return chatTarget{}, errors.New("model is required")
	}

	if strings.HasPrefix(model, agentModelPrefix) {
		indicator := strings.TrimSpace(strings.TrimPrefix(model, agentModelPrefix))
		if indicator == "" {
			return chatTarget{}, errors.New("agent model id is invalid")
		}
		agent, err := queries.GetAgentByIndicator(ctx, indicator)
		if err != nil {
			return chatTarget{}, fmt.Errorf("agent %q not found", indicator)
		}
		if !agent.Enabled {
			return chatTarget{}, fmt.Errorf("agent %q disabled", indicator)
		}
		return chatTarget{kind: chatTargetAgent, agent: agent}, nil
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
		if !agent.Enabled {
			return chatTarget{}, fmt.Errorf("agent %q disabled", model)
		}
		return chatTarget{kind: chatTargetAgent, agent: agent}, nil
	}

	return chatTarget{}, fmt.Errorf("model %q not found", model)
}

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
		// tool loops the client closed locally (RooCode, etc.). Without this,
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

func runAgentChatCompletions(ctx context.Context, rawBody []byte) ([]byte, int, error) {
	agent, messages, requestTools, lastUser, statusCode, err := prepareAgentChatRun(ctx, rawBody)
	if err != nil {
		return nil, statusCode, err
	}
	if len(requestTools) > 0 && len(messages) == 0 {
		body, mErr := marshalAgentChatCompletion(agent, agentrun.Result{}, requestTools, lastUser, llmgateway.UsageAccumulatorFromContext(ctx))
		if mErr != nil {
			return nil, http.StatusInternalServerError, mErr
		}
		return body, http.StatusOK, nil
	}

	usageAcc := llmgateway.UsageAccumulatorFromContext(ctx)
	// Observability: surface whether multimodal input survived sanitization so
	// we can verify vision attachments reach the LLM in the agent path.
	if last := lastUserMessage(messages); last != nil {
		if n := len(last.UserInputMultiContent); n > 0 {
			log.Printf("[chat] agent_multimodal req_id=%s agent=%q parts=%d (image_parts=%d)",
				chatRequestID(ctx), agent.Indicator, n, countImageParts(last.UserInputMultiContent))
		}
	}
	store := memory.NewSliceMessageStore(messages)
	result, err := agentrun.Run(ctx, db.New(db.Pool), agent, agentrun.Options{
		SessionID: uuid.New(),
		Store:     store,
	})
	if err != nil {
		if errors.Is(err, agentrun.ErrExternalAgent) {
			return nil, http.StatusNotImplemented, err
		}
		if errors.Is(err, agentrun.ErrEmptyCompletion) || errors.Is(err, agentrun.ErrLLMUpstream) || strings.Contains(err.Error(), "no choices") {
			log.Printf("[chat] agent_empty_completion req_id=%s agent=%q llm_id=%s err=%q prompt_msgs=%d",
				chatRequestID(ctx), agent.Indicator, agent.LLMID.UUID.String(), err.Error(), len(messages))
			fallbackContent := buildAgentEmptyFallback(agent, err)
			body, mErr := json.Marshal(map[string]interface{}{
				"id":      fmt.Sprintf("gen-%d-%s", time.Now().Unix(), uuid.NewString()[:8]),
				"object":  "chat.completion",
				"created": time.Now().Unix(),
				"model":   AgentModelID(agent.Indicator),
				"choices": []map[string]interface{}{{
					"index":         0,
					"finish_reason": "stop",
					"message": map[string]interface{}{
						"role":    "assistant",
						"content": fallbackContent,
					},
				}},
				"usage": map[string]interface{}{
					"prompt_tokens":             usageAcc.PromptTokens,
					"completion_tokens":         usageAcc.CompletionTokens,
					"total_tokens":              usageAcc.PromptTokens + usageAcc.CompletionTokens,
					"prompt_tokens_details":     map[string]interface{}{},
					"completion_tokens_details": map[string]interface{}{},
				},
			})
			if mErr != nil {
				return nil, http.StatusInternalServerError, mErr
			}
			return body, http.StatusOK, nil
		}
		return nil, http.StatusBadGateway, err
	}

	body, err := marshalAgentChatCompletion(agent, result, requestTools, lastUser, usageAcc)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	return body, http.StatusOK, nil
}

func prepareAgentChatRun(ctx context.Context, rawBody []byte) (db.GratiaAgent, []*schema.Message, []map[string]interface{}, string, int, error) {
	queries := db.New(db.Pool)
	var payload struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return db.GratiaAgent{}, nil, nil, "", http.StatusBadRequest, fmt.Errorf("invalid JSON body: %w", err)
	}

	target, err := resolveChatTarget(ctx, queries, payload.Model)
	if err != nil {
		return db.GratiaAgent{}, nil, nil, "", http.StatusBadRequest, err
	}
	if target.kind != chatTargetAgent {
		return db.GratiaAgent{}, nil, nil, "", http.StatusBadRequest, errors.New("not an agent target")
	}

	messages, _, err := parseOpenAIChatMessages(rawBody)
	if err != nil {
		return db.GratiaAgent{}, nil, nil, "", http.StatusBadRequest, err
	}
	messages = sanitizeOpenAIAgentMessages(messages)

	requestTools := parseOpenAITools(rawBody)
	if len(requestTools) > 0 {
		if compact := compactMessagesForToolDrivenClient(messages); len(compact) > 0 {
			messages = compact
		} else {
			messages = nil
		}
		// Prepend so the agent LLM sees which client-side tools RooCode /
		// ChatBox may execute on its behalf (read_file, list_files, …).
		if hint := schemaUserToolsHint(requestTools); hint != nil {
			messages = append([]*schema.Message{hint}, messages...)
		}
	}

	lastUser := extractLastUserText(messages)

	return target.agent, messages, requestTools, lastUser, 0, nil
}

func resolveAgentCompletionToolCalls(content string, result agentrun.Result, requestTools []map[string]interface{}, lastUser string) ([]schema.ToolCall, string) {
	toolCalls := result.ToolCalls
	if len(toolCalls) == 0 {
		toolCalls = extractToolCallsFromMessage(result.Message)
	}

	hasRealToolCalls := len(toolCalls) > 0
	hasTextContent := strings.TrimSpace(content) != ""
	callerDeclaredTools := len(requestTools) > 0

	finishReason := "stop"
	switch {
	case hasRealToolCalls:
		finishReason = "tool_calls"
	case !hasTextContent && callerDeclaredTools:
		// Empty completion with declared tools: provide a synthetic fallback
		// so tool-driven clients (which refuse free text) get something they
		// can render instead of looping on an empty assistant turn.
		toolCalls = buildFallbackToolCall(requestTools, lastUser)
		if len(toolCalls) > 0 {
			finishReason = "tool_calls"
		}
	}
	// Note: we deliberately do NOT wrap free-text content in a synthetic
	// `attempt_completion` tool call. Earlier revisions did so when the
	// caller declared `attempt_completion`, but that path turned benign
	// assistant prose ("please paste the file contents") into a tool call,
	// which made the response unreadable in clients like RooCode that
	// surface the result. The agent emits `attempt_completion` itself when
	// it intends to; otherwise the text is the answer.
	return toolCalls, finishReason
}

// requestToolsInclude reports whether the caller declared a tool with the
// given function name. Used to decide whether the backend may emit synthetic
// tool calls the caller is known to accept.
func requestToolsInclude(requestTools []map[string]interface{}, name string) bool {
	for _, t := range requestTools {
		fn, _ := t["function"].(map[string]interface{})
		if fn == nil {
			continue
		}
		if n, _ := fn["name"].(string); n == name {
			return true
		}
	}
	return false
}

func marshalAgentChatCompletion(agent db.GratiaAgent, result agentrun.Result, requestTools []map[string]interface{}, lastUser string, usageAcc *llmgateway.UsageAccumulator) ([]byte, error) {
	content := ""
	if result.Message != nil {
		content = result.Message.Content
	}

	toolCalls, finishReason := resolveAgentCompletionToolCalls(content, result, requestTools, lastUser)

	resp := map[string]interface{}{
		"id":      fmt.Sprintf("gen-%d-%s", time.Now().Unix(), uuid.NewString()[:8]),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   AgentModelID(agent.Indicator),
		"choices": []map[string]interface{}{{
			"index":         0,
			"finish_reason": finishReason,
			"message": map[string]interface{}{
				"role":    "assistant",
				"content": content,
			},
		}},
		"usage": map[string]interface{}{
			"prompt_tokens":             usageAcc.PromptTokens,
			"completion_tokens":         usageAcc.CompletionTokens,
			"total_tokens":              usageAcc.PromptTokens + usageAcc.CompletionTokens,
			"prompt_tokens_details":     map[string]interface{}{},
			"completion_tokens_details": map[string]interface{}{},
		},
	}
	if len(toolCalls) > 0 {
		resp["choices"].([]map[string]interface{})[0]["message"].(map[string]interface{})["tool_calls"] = toolCalls
	}
	return json.Marshal(resp)
}

// streamAgentChatCompletions runs the agent with SSE deltas in OpenAI chunk
// format for tool-declaring OpenAI-compatible clients. Headers are written before the run.
func streamAgentChatCompletions(w http.ResponseWriter, ctx context.Context, rawBody []byte, model string) error {
	agent, messages, requestTools, lastUser, statusCode, err := prepareAgentChatRun(ctx, rawBody)
	if err != nil {
		return &agentStreamHTTPError{Code: statusCode, Err: err}
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}

	genID := fmt.Sprintf("gen-%d-%s", time.Now().Unix(), uuid.NewString()[:8])
	writeOpenAIChatStreamChunk(w, flusher, genID, model, map[string]interface{}{"role": "assistant"}, "")

	callerDeclaredTools := len(requestTools) > 0
	if callerDeclaredTools && len(messages) == 0 {
		toolCalls := buildFallbackToolCall(requestTools, lastUser)
		// Empty transcript with declared tools: emit a synthetic fallback
		// tool call so tool-driven clients have something to render. We do
		// not wrap in attempt_completion here either; the agent emits that
		// tool itself when it intends to close the turn.
		if len(toolCalls) > 0 {
			writeOpenAIStreamToolCalls(w, flusher, genID, model, toolCalls, "tool_calls")
		} else {
			writeOpenAIChatStreamChunk(w, flusher, genID, model, map[string]interface{}{}, "stop")
		}
		writeAgentChatStreamDone(w, flusher, genID, model, llmgateway.UsageAccumulatorFromContext(ctx))
		return nil
	}

	usageAcc := llmgateway.UsageAccumulatorFromContext(ctx)
	// Text deltas are always emitted. Earlier revisions suppressed them
	// when `attempt_completion` was declared, anticipating the final text
	// would be wrapped in a synthetic tool call. That wrapping was removed
	// because it made the answer unreadable in clients that surface
	// `tool_call.result` as the only visible output.
	store := memory.NewSliceMessageStore(messages)
	var streamedContent strings.Builder

	result, runErr := agentrun.Run(ctx, db.New(db.Pool), agent, agentrun.Options{
		SessionID: uuid.New(),
		Store:     store,
		Stream:    true,
		Emit: func(m *schema.Message) {
			if m == nil || m.Content == "" {
				return
			}
			streamedContent.WriteString(m.Content)
			writeOpenAIChatStreamChunk(w, flusher, genID, model, map[string]interface{}{"content": m.Content}, "")
		},
	})

	if runErr != nil {
		if errors.Is(runErr, agentrun.ErrEmptyCompletion) || errors.Is(runErr, agentrun.ErrLLMUpstream) || strings.Contains(runErr.Error(), "no choices") {
			fallback := buildAgentEmptyFallback(agent, runErr)
			writeOpenAIChatStreamChunk(w, flusher, genID, model, map[string]interface{}{"content": fallback}, "stop")
			writeAgentChatStreamDone(w, flusher, genID, model, usageAcc)
			return nil
		}
		return runErr
	}

	content := streamedContent.String()
	if result.Message != nil && strings.TrimSpace(content) == "" {
		content = result.Message.Content
	}
	// Replay only when nothing was forwarded to the client during the run.
	// The Emit callback may have pushed deltas already; replaying on top of
	// that produces duplicated output (e.g. "Hola" emitted twice for a one-word
	// answer, or dozens of pieces for a longer response via splitStreamReplay).
	if !result.Streamed && strings.TrimSpace(content) != "" && !callerDeclaredTools && streamedContent.Len() == 0 {
		for _, piece := range splitStreamReplay(content) {
			writeOpenAIChatStreamChunk(w, flusher, genID, model, map[string]interface{}{"content": piece}, "")
		}
	}

	toolCalls, finishReason := resolveAgentCompletionToolCalls(content, result, requestTools, lastUser)
	if len(toolCalls) > 0 {
		writeOpenAIStreamToolCalls(w, flusher, genID, model, toolCalls, finishReason)
	} else {
		// Emit a final chunk carrying finish_reason so the client closes
		// the stream cleanly. Skip the content payload when the Emit
		// callback (or the splitStreamReplay fallback above) already
		// forwarded the text — re-emitting it duplicates the assistant
		// message on the wire.
		alreadyStreamed := result.Streamed || streamedContent.Len() > 0
		if !alreadyStreamed && strings.TrimSpace(content) != "" {
			writeOpenAIChatStreamChunk(w, flusher, genID, model, map[string]interface{}{"content": content}, finishReason)
		} else {
			writeOpenAIChatStreamChunk(w, flusher, genID, model, map[string]interface{}{}, finishReason)
		}
	}
	writeAgentChatStreamDone(w, flusher, genID, model, usageAcc)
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

// writeOpenAIStreamToolCalls emits tool_calls using OpenAI streaming deltas
// (index + id + name, then arguments, then finish_reason).
func writeOpenAIStreamToolCalls(w http.ResponseWriter, flusher http.Flusher, id, model string, toolCalls []schema.ToolCall, finishReason string) {
	for i, tc := range toolCalls {
		name := strings.TrimSpace(tc.Function.Name)
		if name == "" {
			continue
		}
		writeOpenAIChatStreamChunk(w, flusher, id, model, map[string]interface{}{
			"tool_calls": []map[string]interface{}{{
				"index": i,
				"id":    tc.ID,
				"type":  "function",
				"function": map[string]interface{}{
					"name":      name,
					"arguments": "",
				},
			}},
		}, "")
		args := tc.Function.Arguments
		if args != "" {
			writeOpenAIChatStreamChunk(w, flusher, id, model, map[string]interface{}{
				"tool_calls": []map[string]interface{}{{
					"index": i,
					"function": map[string]interface{}{
						"arguments": args,
					},
				}},
			}, "")
		}
	}
	writeOpenAIChatStreamChunk(w, flusher, id, model, map[string]interface{}{}, finishReason)
}

func writeAgentChatStreamDone(w http.ResponseWriter, flusher http.Flusher, genID, model string, usage *llmgateway.UsageAccumulator) {
	if usage != nil && (usage.PromptTokens > 0 || usage.CompletionTokens > 0) {
		usageChunk := map[string]interface{}{
			"id":      genID,
			"object":  "chat.completion.chunk",
			"created": time.Now().Unix(),
			"model":   model,
			"choices": []map[string]interface{}{},
			"usage": map[string]interface{}{
				"prompt_tokens":             usage.PromptTokens,
				"completion_tokens":         usage.CompletionTokens,
				"total_tokens":              usage.PromptTokens + usage.CompletionTokens,
				"prompt_tokens_details":     map[string]interface{}{},
				"completion_tokens_details": map[string]interface{}{},
			},
		}
		ub, _ := json.Marshal(usageChunk)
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

func extractToolCallsFromMessage(msg *schema.Message) []schema.ToolCall {
	if msg == nil {
		return nil
	}
	var out []schema.ToolCall
	for _, raw := range msg.ToolCalls {
		name := strings.TrimSpace(raw.Function.Name)
		if name == "" {
			continue
		}
		out = append(out, raw)
	}
	return out
}

func extractLastUserText(msgs []*schema.Message) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i] == nil {
			continue
		}
		if msgs[i].Role != schema.User {
			continue
		}
		s := strings.TrimSpace(msgs[i].Content)
		if s == "" {
			continue
		}
		return s
	}
	return ""
}

func buildFallbackToolCall(requestTools []map[string]interface{}, lastUser string) []schema.ToolCall {
	if len(requestTools) == 0 {
		return nil
	}
	t := pickFallbackClientTool(requestTools)
	if t == nil {
		return nil
	}
	fn, _ := t["function"].(map[string]interface{})
	if fn == nil {
		return nil
	}
	name, _ := fn["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	args := buildFallbackToolCallArgs(name, lastUser)
	argsJSON, err := json.Marshal(args)
	if err != nil {
		return nil
	}
	return []schema.ToolCall{{
		ID:   "fallback_" + uuid.NewString()[:8],
		Type: "function",
		Function: schema.FunctionCall{
			Name:      name,
			Arguments: string(argsJSON),
		},
	}}
}

// clientMetaToolNames are IDE protocol tools, not actionable file/search ops.
var clientMetaToolNames = map[string]bool{
	"attempt_completion":    true,
	"ask_followup_question": true,
	"switch_mode":           true,
	"update_todo_list":      true,
}

func openAIToolFunctionName(t map[string]interface{}) string {
	fn, _ := t["function"].(map[string]interface{})
	if fn == nil {
		return ""
	}
	name, _ := fn["name"].(string)
	return strings.TrimSpace(name)
}

// pickFallbackClientTool chooses a client-declared tool for empty-completion
// fallbacks. Skips meta tools (attempt_completion) so RooCode gets read_file
// instead of a premature "done" when the user asked to read a file.
func pickFallbackClientTool(requestTools []map[string]interface{}) map[string]interface{} {
	preferred := []string{"read_file", "search_file_content", "list_files", "search_files"}
	for _, want := range preferred {
		for _, t := range requestTools {
			if openAIToolFunctionName(t) == want {
				return t
			}
		}
	}
	for _, t := range requestTools {
		name := openAIToolFunctionName(t)
		if name != "" && !clientMetaToolNames[name] {
			return t
		}
	}
	if len(requestTools) > 0 {
		return requestTools[0]
	}
	return nil
}

func buildFallbackToolCallArgs(toolName, lastUser string) map[string]interface{} {
	switch toolName {
	case "read_file":
		if path := extractFilePathFromUserText(lastUser); path != "" {
			return map[string]interface{}{"fileKey": path, "path": path}
		}
	case "list_files":
		return map[string]interface{}{}
	}
	q := strings.TrimSpace(lastUser)
	if q != "" {
		return map[string]interface{}{"query": q}
	}
	return map[string]interface{}{}
}

// extractFilePathFromUserText heuristically pulls a filename from a natural
// language ask ("leer el todo.md", "read Makefile", …).
func extractFilePathFromUserText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	// Quoted paths: "todo.md", 'Makefile'
	for _, q := range []string{`"`, `'`, "`"} {
		if i := strings.Index(text, q); i >= 0 {
			rest := text[i+len(q):]
			if j := strings.Index(rest, q); j > 0 {
				candidate := strings.TrimSpace(rest[:j])
				if looksLikeFilePath(candidate) {
					return candidate
				}
			}
		}
	}
	// Token scan: last path-like token often is the target file.
	for _, tok := range strings.FieldsFunc(text, func(r rune) bool {
		return r == ' ' || r == '\t' || r == ',' || r == ';'
	}) {
		tok = strings.Trim(tok, `"'`)
		if looksLikeFilePath(tok) {
			return tok
		}
	}
	return ""
}

func looksLikeFilePath(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || strings.Contains(s, " ") {
		return false
	}
	if strings.Contains(s, "/") || strings.Contains(s, ".") {
		return true
	}
	// Common repo filenames without extension.
	switch strings.ToLower(s) {
	case "makefile", "dockerfile", "readme", "license":
		return true
	}
	return false
}

// buildAttemptCompletionToolCall wraps the agent's free-text response in a
// synthetic attempt_completion function call so tool-driven OpenAI-compatible
// tool-declaring clients treat the agent as having "completed"
// the task instead of retrying with "you did not use a tool". The `result`
// argument carries the assistant text that should be shown to the user.
//
// attempt_completion is the canonical "done" tool across most coding-agent
// clients, so this works for any of them regardless of which specific tools
// were declared in the request. If the caller does not actually declare
// attempt_completion we still emit it: clients that don't recognise the name
// fall back to executing whatever they can and surfacing the result.
func buildAttemptCompletionToolCall(content string) []schema.ToolCall {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}
	args := map[string]interface{}{
		"result": content,
	}
	argsJSON, err := json.Marshal(args)
	if err != nil {
		return nil
	}
	return []schema.ToolCall{{
		ID:   "attempt_completion_" + uuid.NewString()[:8],
		Type: "function",
		Function: schema.FunctionCall{
			Name:      "attempt_completion",
			Arguments: string(argsJSON),
		},
	}}
}

func extractAgentCompletionContent(body []byte) string {
	var resp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || len(resp.Choices) == 0 {
		return strings.TrimSpace(string(body))
	}
	return resp.Choices[0].Message.Content
}

// parseAgentCompletionUsage extracts the prompt/completion token totals from
// the non-stream agent completion body so the SSE path can echo them in a
// final usage chunk (OpenAI streaming tool clients rely on that
// chunk to display token counts). Returns nil when no usage is present.
func parseAgentCompletionUsage(body []byte) *llmgateway.UsageAccumulator {
	if len(body) == 0 {
		return nil
	}
	var resp struct {
		Usage *struct {
			PromptTokens     int32 `json:"prompt_tokens"`
			CompletionTokens int32 `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || resp.Usage == nil {
		return nil
	}
	if resp.Usage.PromptTokens == 0 && resp.Usage.CompletionTokens == 0 {
		return nil
	}
	return &llmgateway.UsageAccumulator{
		PromptTokens:     resp.Usage.PromptTokens,
		CompletionTokens: resp.Usage.CompletionTokens,
	}
}

// extractAgentCompletionToolCalls decodes the OpenAI-compatible JSON body
// returned by runAgentChatCompletions and returns the assistant tool calls
// emitted under choices[0].message.tool_calls. Used by the streaming path so
// that the SSE delta carries tool_calls (and finish_reason=tool_calls) when
// the upstream caller declared tools in the request.
func extractAgentCompletionToolCalls(body []byte) []schema.ToolCall {
	if len(body) == 0 {
		return nil
	}
	var resp struct {
		Choices []struct {
			Message struct {
				ToolCalls []schema.ToolCall `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || len(resp.Choices) == 0 {
		return nil
	}
	out := make([]schema.ToolCall, 0, len(resp.Choices[0].Message.ToolCalls))
	for _, tc := range resp.Choices[0].Message.ToolCalls {
		name := strings.TrimSpace(tc.Function.Name)
		if name == "" {
			continue
		}
		out = append(out, tc)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func writeAgentChatStream(w http.ResponseWriter, content, model string, toolCalls []schema.ToolCall, usage *llmgateway.UsageAccumulator) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	now := time.Now()
	genID := fmt.Sprintf("gen-%d-%s", now.Unix(), uuid.NewString()[:8])
	chunk := map[string]interface{}{
		"id":      genID,
		"object":  "chat.completion.chunk",
		"created": now.Unix(),
		"model":   model,
		"choices": []map[string]interface{}{{
			"index": 0,
			"delta": map[string]interface{}{
				"role":    "assistant",
				"content": content,
			},
		}},
	}
	if len(toolCalls) > 0 {
		chunk["choices"].([]map[string]interface{})[0]["delta"].(map[string]interface{})["tool_calls"] = toolCalls
		chunk["choices"].([]map[string]interface{})[0]["finish_reason"] = "tool_calls"
	}
	b, _ := json.Marshal(chunk)
	_, _ = io.WriteString(w, "data: "+string(b)+"\n\n")

	// Emit a final usage-only chunk so OpenAI-compatible streaming clients
	// OpenAI-compatible clients display token totals for the
	// response. The chunk has empty choices and the aggregated prompt/
	// completion/total counters from the per-request usage accumulator.
	if usage != nil && (usage.PromptTokens > 0 || usage.CompletionTokens > 0) {
		usageChunk := map[string]interface{}{
			"id":      genID,
			"object":  "chat.completion.chunk",
			"created": now.Unix(),
			"model":   model,
			"choices": []map[string]interface{}{},
			"usage": map[string]interface{}{
				"prompt_tokens":             usage.PromptTokens,
				"completion_tokens":         usage.CompletionTokens,
				"total_tokens":              usage.PromptTokens + usage.CompletionTokens,
				"prompt_tokens_details":     map[string]interface{}{},
				"completion_tokens_details": map[string]interface{}{},
			},
		}
		ub, _ := json.Marshal(usageChunk)
		_, _ = io.WriteString(w, "data: "+string(ub)+"\n\n")
	}

	_, _ = io.WriteString(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

func writeAgentChatCompletion(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/json")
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

func schemaUserToolsHint(tools []map[string]interface{}) *schema.Message {
	names := make([]string, 0, len(tools))
	for _, t := range tools {
		fn, _ := t["function"].(map[string]interface{})
		if fn == nil {
			continue
		}
		name, _ := fn["name"].(string)
		name = strings.TrimSpace(name)
		if name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("Tools available to you (the caller may run them on your behalf — return a JSON object describing any tool call you want to invoke):\n")
	for _, n := range names {
		b.WriteString("- ")
		b.WriteString(n)
		b.WriteString("\n")
	}
	return &schema.Message{
		Role:    schema.System,
		Content: b.String(),
	}
}

// buildAgentEmptyFallback produces a short, user-facing assistant message
// for the rare case where the agent's LLM upstream returns an empty
// response (no choices, context-length exceeded, content-filter trip, etc.).
// The caller sees finish_reason=stop and
// finishes its turn instead of looping on a 502.
func buildAgentEmptyFallback(agent db.GratiaAgent, err error) string {
	name := strings.TrimSpace(agent.Name)
	if name == "" {
		name = strings.TrimSpace(agent.Indicator)
	}
	if name == "" {
		name = "this assistant"
	}
	cause := "the underlying language model returned an empty response"
	if err != nil {
		msg := strings.TrimSpace(err.Error())
		switch {
		case strings.Contains(msg, "no choices"):
			cause = "the underlying language model returned no completion (likely context too long or content filter)"
		case strings.Contains(msg, "context length"):
			cause = "the prompt exceeded the model's context length limit"
		case strings.Contains(msg, "rate limit"), strings.Contains(msg, "rate_limit"):
			cause = "the upstream provider rate-limited the request"
		case strings.Contains(msg, "timeout"), strings.Contains(msg, "deadline"):
			cause = "the upstream provider timed out"
		}
	}
	return fmt.Sprintf("[%s could not answer] %s. Try a shorter question, fewer attached documents, or a different model.", name, cause)
}

// lastUserMessage returns the last user-role message in the slice, or nil.
// Used for observability logs to confirm multimodal attachments survive the
// sanitize step before reaching the agent runtime.
func lastUserMessage(msgs []*schema.Message) *schema.Message {
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i] != nil && msgs[i].Role == schema.User {
			return msgs[i]
		}
	}
	return nil
}

// countImageParts returns how many of the provided input parts are images.
// Other parts (text, audio, etc.) are counted separately by the caller.
func countImageParts(parts []schema.MessageInputPart) int {
	n := 0
	for _, p := range parts {
		if p.Type == schema.ChatMessagePartTypeImageURL {
			n++
		}
	}
	return n
}
