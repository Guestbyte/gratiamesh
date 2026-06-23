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
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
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
		msgs = append(msgs, msg)
	}
	return msgs, req.Stream, nil
}

// openAIContentToMultiParts parses an OpenAI-style content array (the shape
// used by vision-capable clients such as Roo Code) into eino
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
	queries := db.New(db.Pool)
	var payload struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return nil, http.StatusBadRequest, fmt.Errorf("invalid JSON body: %w", err)
	}

	target, err := resolveChatTarget(ctx, queries, payload.Model)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	if target.kind != chatTargetAgent {
		return nil, http.StatusBadRequest, errors.New("not an agent target")
	}

	messages, _, err := parseOpenAIChatMessages(rawBody)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}

	requestTools := parseOpenAITools(rawBody)
	if len(requestTools) > 0 {
		messages = append(messages, schemaUserToolsHint(requestTools))
	}

	lastUser := extractLastUserText(messages)
	if len(requestTools) > 0 {
		messages = messages[:len(messages)-1]
	}

	// Usage accumulator is attached by the caller (ChatCompletions) so that
	// downstream code (BifrostChatModel) records tokens into the same
	// accumulator the handler reads back for usage_log.
	usageAcc := llmgateway.UsageAccumulatorFromContext(ctx)
	store := memory.NewSliceMessageStore(messages)
	result, err := agentrun.Run(ctx, queries, target.agent, agentrun.Options{
		SessionID: uuid.New(),
		Store:     store,
	})
	if err != nil {
		if errors.Is(err, agentrun.ErrExternalAgent) {
			return nil, http.StatusNotImplemented, err
		}
		// Empty / upstream-failed responses from the LLM used to surface as
		// HTTP 502 to OpenAI-compatible clients, which causes tool-driven
		// callers (Roo Code, Continue, aider) to retry endlessly. Instead we
		// return a 200 with a short assistant message explaining what
		// happened; the caller finishes its turn and shows the user a real
		// answer instead of a 502 loop.
		if errors.Is(err, agentrun.ErrEmptyCompletion) || errors.Is(err, agentrun.ErrLLMUpstream) || strings.Contains(err.Error(), "no choices") {
			log.Printf("[chat] agent_empty_completion req_id=%s agent=%q llm_id=%s err=%q prompt_msgs=%d",
				chatRequestID(ctx), target.agent.Indicator, target.agent.LLMID.UUID.String(), err.Error(), len(messages))
			fallbackContent := buildAgentEmptyFallback(target.agent, err)
			body, mErr := json.Marshal(map[string]interface{}{
				"id":      fmt.Sprintf("gen-%d-%s", time.Now().Unix(), uuid.NewString()[:8]),
				"object":  "chat.completion",
				"created": time.Now().Unix(),
				"model":   AgentModelID(target.agent.Indicator),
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

	content := ""
	if result.Message != nil {
		content = result.Message.Content
	}

	// Completion shape selection for OpenAI-compatible callers (Roo Code,
	// Continue, aider, etc.). Three rules:
	//
	//  1. The agent generated real tool calls → forward them as-is with
	//     finish_reason=tool_calls. The caller will execute them and re-send.
	//  2. The agent produced only text AND the caller declared tools → emit
	//     finish_reason=tool_calls wrapping a synthetic attempt_completion
	//     call whose `result` argument carries the agent's text. Tool-driven
	//     callers (e.g. Roo Code >= 3.x) require a tool invocation when the
	//     request declared tools; emitting finish_reason=stop here triggers
	//     their "did not use a tool" retry loop. attempt_completion is the
	//     canonical "I'm done, show this to the user" tool, so wrapping the
	//     text in it lets the caller finish its turn with the agent's
	//     response as the user-visible message.
	//  3. The agent produced nothing AND the caller declared tools → inject
	//     a fallback tool_call so the caller has *something* to act on
	//     (the original "Model Response Incomplete" case).
	//  4. No tools declared by the caller → finish_reason=stop, plain text.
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
	case hasTextContent && callerDeclaredTools:
		toolCalls = buildAttemptCompletionToolCall(content)
		finishReason = "tool_calls"
	case !hasTextContent && callerDeclaredTools:
		toolCalls = buildFallbackToolCall(requestTools, lastUser)
		if len(toolCalls) > 0 {
			finishReason = "tool_calls"
		}
	}

	resp := map[string]interface{}{
		"id":      fmt.Sprintf("gen-%d-%s", time.Now().Unix(), uuid.NewString()[:8]),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   AgentModelID(target.agent.Indicator),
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
	body, err := json.Marshal(resp)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	return body, http.StatusOK, nil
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
	t := requestTools[0]
	fn, _ := t["function"].(map[string]interface{})
	if fn == nil {
		return nil
	}
	name, _ := fn["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	args := map[string]interface{}{}
	q := strings.TrimSpace(lastUser)
	if q != "" {
		args["query"] = q
	}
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

// buildAttemptCompletionToolCall wraps the agent's free-text response in a
// synthetic attempt_completion function call so tool-driven OpenAI-compatible
// clients (Roo Code, Continue, aider) treat the agent as having "completed"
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
// final usage chunk (OpenAI streaming clients like Roo Code rely on that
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
// the upstream caller (e.g. Roo Code) declared tools in the request.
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
	// (Roo Code, Continue, aider, etc.) display token totals for the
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
// The caller (Roo Code / Continue / etc.) sees finish_reason=stop and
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
