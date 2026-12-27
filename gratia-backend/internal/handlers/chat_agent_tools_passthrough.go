package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/cloudwego/eino/schema"

	"gratia/internal/chatprotocol"
	"gratia/internal/db"
	"gratia/internal/llmgateway"
)

// toolClientClosingUserMessage is injected as a single user turn when a
// tool-driven client sends a transcript that compacts to nothing
// (typically an automated retry scaffold after the previous assistant
// turn already called attempt_completion). It explicitly asks the
// upstream LLM to end the conversation via the declared completion tool.
const toolClientClosingUserMessage = "[The previous turn already ended the task. No new user input is pending. Respond with the declared completion tool (e.g. attempt_completion) using a short, neutral result such as \"Task already completed.\" Do not call any other tools.]"

// runAgentToolsPassthrough forwards tool-declaring chat completions to the
// agent's backing LLM with transcript compaction and agent system prompt.
// The upstream model emits native tool_calls; this path does not synthesize tools.
func runAgentToolsPassthrough(ctx context.Context, agent db.GratiaAgent, rawBody []byte, publicModelID string) ([]byte, int, error) {
	upstream, llm, requestTools, writeCompleted, err := prepareAgentToolsPassthroughUpstream(ctx, agent, rawBody)
	if err != nil {
		return nil, http.StatusBadRequest, err
	}
	var body []byte
	var statusCode int
	if llmgateway.IsPoolLLM(llm) {
		var perr error
		body, statusCode, _, _, perr = executePoolChatCompletion(ctx, db.New(db.Pool), llm, upstream, publicModelID, []string{"tools"})
		if perr != nil {
			return nil, statusCode, perr
		}
	} else {
		if err := llmHasAPIKey(ctx, llm); err != nil {
			return nil, http.StatusBadRequest, err
		}
		body, statusCode, err = invokeLLMChat(ctx, llm, upstream)
		if err != nil {
			return nil, http.StatusBadGateway, err
		}
	}
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	if statusCode >= 200 && statusCode < 300 {
		body = chatprotocol.NormalizeToolDeclaringCompletion(body, requestTools, writeCompleted)
		if publicModelID != "" {
			body = rewriteCompletionModelID(body, publicModelID)
		}
	}
	return body, statusCode, nil
}

// streamAgentToolsPassthrough pipes Bifrost SSE to the client with the same
// upstream preparation as the non-streaming path. The stream is real
// (io.Copy + explicit Flush) so the client sees tokens as they are produced
// and a client disconnect propagates back to cancel the upstream call.
func streamAgentToolsPassthrough(w http.ResponseWriter, ctx context.Context, agent db.GratiaAgent, rawBody []byte, publicModelID string) error {
	upstream, llm, _, _, err := prepareAgentToolsPassthroughUpstream(ctx, agent, rawBody)
	if err != nil {
		return &agentStreamHTTPError{Code: http.StatusBadRequest, Err: err}
	}
	var resp *http.Response
	if llmgateway.IsPoolLLM(llm) {
		var perr error
		resp, _, _, perr = openPoolChatStream(ctx, db.New(db.Pool), llm, upstream, []string{"tools"})
		if perr != nil {
			code := http.StatusBadGateway
			if errors.Is(perr, llmgateway.ErrPoolNoHealthyMembers) {
				code = http.StatusServiceUnavailable
			}
			return &agentStreamHTTPError{Code: code, Err: perr}
		}
	} else {
		if err := llmHasAPIKey(ctx, llm); err != nil {
			return &agentStreamHTTPError{Code: http.StatusBadRequest, Err: err}
		}
		resp, err = forwardChatToBifrost(upstream)
		if err != nil {
			return err
		}
	}
	defer resp.Body.Close()

	for k, v := range resp.Header {
		for _, vv := range v {
			w.Header().Add(k, vv)
		}
	}
	// Streaming proxies (nginx) need an explicit no-buffer hint even when
	// Bifrost does not set it; without it, tokens may be coalesced into
	// the first TCP segment flush.
	w.Header().Set("X-Accel-Buffering", "no")

	flusher, _ := w.(http.Flusher)
	w.WriteHeader(resp.StatusCode)
	if flusher != nil {
		flusher.Flush()
	}
	if resp.StatusCode >= 400 {
		_, _ = io.Copy(w, resp.Body)
		return nil
	}

	// Replace the public model id (e.g. `code-assistant`) in every SSE
	// chunk so the client sees the agent it requested, not the underlying
	// Bifrost model.
	streamBody, err := newUpstreamModelRewriter(resp.Body, publicModelID)
	if err != nil {
		return err
	}

	// io.Copy with a manual flush loop + ctx check so the client gets
	// tokens as soon as the upstream produces them, and a disconnect
	// cancels the read instead of draining the rest of the response.
	buf := make([]byte, 4096)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, readErr := streamBody.Read(buf)
		if n > 0 {
			if _, writeErr := w.Write(buf[:n]); writeErr != nil {
				return writeErr
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				return nil
			}
			return readErr
		}
	}
}

// prepareAgentToolsPassthroughUpstream sanitizes the transcript, compacts it
// for the upstream LLM, prepends the agent system prompt, and rewrites model
// to the agent's backing Bifrost model. rawBody is parsed only once.
//
// When the transcript compacts to an empty user turn (e.g. a tool-driven
// client sent only an automated retry scaffold after a previous
// attempt_completion already closed the task), we synthesise a closing
// user turn rather than returning a 400. The downstream LLM is asked to
// emit the declared completion tool with a "no-op" result, which lets the
// client end its tool loop cleanly.
func prepareAgentToolsPassthroughUpstream(ctx context.Context, agent db.GratiaAgent, rawBody []byte) ([]byte, db.GratiaLLM, []map[string]interface{}, bool, error) {
	var payload map[string]interface{}
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return nil, db.GratiaLLM{}, nil, false, errors.New("invalid JSON body")
	}

	rawMessages, _, err := parseOpenAIChatMessages(rawBody)
	if err != nil {
		return nil, db.GratiaLLM{}, nil, false, err
	}
	sanitized := chatprotocol.SanitizeOpenAIAgentMessages(rawMessages)
	writeCompleted := chatprotocol.TrailingWriteFileLoopCompleted(sanitized)

	messages := chatprotocol.PrepareToolDeclaringClientMessages(sanitized)
	if messages == nil {
		// Tool-driven client sent an empty/retry-only transcript. Build
		// a closing user turn that tells the upstream LLM to end the
		// conversation via the declared completion tool. This avoids a
		// 400 that would restart the client's tool loop.
		messages = []*schema.Message{{
			Role:    schema.User,
			Content: toolClientClosingUserMessage,
		}}
	}
	messages = chatprotocol.PrependAgentSystemPrompt(agent, messages)

	requestTools := parseOpenAITools(rawBody)
	// For tool-declaring agent clients (RooCode, Cline, etc.) the client
	// expects a completion tool call in every turn where the task is
	// finished, even if the *current* request body omits the `tools` field
	// (e.g. a retry turn or a follow-up). Ensure attempt_completion is
	// always present in the upstream tool set so the LLM has a closure
	// path that satisfies the client's mandatory tool_use contract.
	requestTools = ensureAgentCompletionTool(requestTools)
	// Forward the (possibly augmented) tools to the upstream LLM so it
	// sees attempt_completion in every turn and can close cleanly.
	payload["tools"] = requestTools
	payload["messages"] = chatprotocol.OpenAISerializeMessages(messages)

	llm, err := agentLinkedLLM(ctx, agent)
	if err != nil {
		return nil, db.GratiaLLM{}, nil, false, err
	}
	if llmgateway.IsPoolLLM(llm) {
		payload["model"] = llm.Name
	} else {
		bifrostModel, err := bifrostChatModel(ctx, llm)
		if err != nil {
			return nil, db.GratiaLLM{}, nil, false, err
		}
		payload["model"] = bifrostModel
	}

	if _, ok := payload["temperature"]; !ok && agent.Temperature.Valid {
		payload["temperature"] = agent.Temperature.Float64
	}
	if effort := llmgateway.EffectiveReasoningEffort(agent.ReasoningEffort, llm.ReasoningEffort); effort != nil {
		llmgateway.InjectReasoningIfAbsent(payload, effort)
	}

	out, err := json.Marshal(payload)
	if err != nil {
		return nil, db.GratiaLLM{}, nil, false, err
	}
	return out, llm, requestTools, writeCompleted, nil
}

func agentLinkedLLM(ctx context.Context, agent db.GratiaAgent) (db.GratiaLLM, error) {
	if !agent.LLMID.Valid {
		return db.GratiaLLM{}, errors.New("agent has no linked LLM")
	}
	queries := db.New(db.Pool)
	llm, err := queries.GetLLMByID(ctx, agent.LLMID.UUID)
	if err != nil {
		return db.GratiaLLM{}, fmt.Errorf("agent LLM: %w", err)
	}
	if !llm.Enabled {
		return db.GratiaLLM{}, errors.New("agent linked LLM is disabled")
	}
	return llm, nil
}

func rewriteCompletionModelID(body []byte, publicModelID string) []byte {
	publicModelID = strings.TrimSpace(publicModelID)
	if publicModelID == "" {
		return body
	}
	var resp map[string]interface{}
	if err := json.Unmarshal(body, &resp); err != nil {
		return body
	}
	resp["model"] = publicModelID
	out, err := json.Marshal(resp)
	if err != nil {
		return body
	}
	return out
}

// ensureAgentCompletionTool injects attempt_completion into the request
// tool set when missing. Tool-driven agent clients (RooCode, Cline, etc.)
// require the LLM to emit a completion tool on every turn where the task
// is finished; the client then closes its tool loop. The client does
// not always re-declare `tools` in retry turns, so the proxy must keep
// the completion tool present in the upstream request to give the LLM
// a path back to the client.
func ensureAgentCompletionTool(tools []map[string]interface{}) []map[string]interface{} {
	for _, t := range tools {
		if name, _ := t["function"].(map[string]interface{}); name != nil {
			if n, _ := name["name"].(string); strings.EqualFold(strings.TrimSpace(n), "attempt_completion") {
				return tools
			}
		}
	}
	tools = append(tools, map[string]interface{}{
		"type": "function",
		"function": map[string]interface{}{
			"name":        "attempt_completion",
			"description": "Signal that the task is finished. Provide a short summary in the result argument.",
			"parameters": map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"result": map[string]interface{}{"type": "string"},
				},
				"required": []string{"result"},
			},
		},
	})
	return tools
}

// upstreamModelRewriter rewrites the model field in every SSE data line.
// It buffers only up to the end of the current line.
type upstreamModelRewriter struct {
	inner       io.Reader
	publicModel string
	pending     []byte
	out         []byte
	err         error
}

func newUpstreamModelRewriter(inner io.Reader, publicModel string) (io.Reader, error) {
	if strings.TrimSpace(publicModel) == "" {
		return inner, nil
	}
	return &upstreamModelRewriter{inner: inner, publicModel: publicModel}, nil
}

func (r *upstreamModelRewriter) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if len(r.out) > 0 {
			n := copy(p, r.out)
			r.out = r.out[n:]
			return n, nil
		}
		end := bytes.LastIndexByte(r.pending, '\n') + 1
		if end == 0 && r.err != nil {
			end = len(r.pending)
		}
		if end > 0 {
			r.out = rewriteSSEChunkModel(r.pending[:end], r.publicModel)
			r.pending = r.pending[end:]
			continue
		}
		if r.err != nil {
			return 0, r.err
		}
		var buf [4096]byte
		n, err := r.inner.Read(buf[:])
		r.pending = append(r.pending, buf[:n]...)
		r.err = err
		// Guard against pathological upstream that never ends a line.
		if len(r.pending) >= 256*1024 && bytes.IndexByte(r.pending, '\n') < 0 {
			r.out = r.pending
			r.pending = nil
		}
	}
}

// rewriteSSEChunkModel rewrites the model field of every data line, preserving
// event/id/retry lines, comments, [DONE] and the original line endings.
func rewriteSSEChunkModel(chunk []byte, publicModel string) []byte {
	lines := strings.SplitAfter(string(chunk), "\n")
	changed := false
	for i, line := range lines {
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		start := len("data:")
		for start < len(line) && (line[start] == ' ' || line[start] == '\t') {
			start++
		}
		end := len(strings.TrimRight(line, "\r\n"))
		if end <= start {
			continue
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line[start:end]), &m); err != nil || m == nil {
			continue
		}
		m["model"], _ = json.Marshal(publicModel)
		out, err := json.Marshal(m)
		if err != nil {
			continue
		}
		lines[i] = line[:start] + string(out) + line[end:]
		changed = true
	}
	if !changed {
		return chunk
	}
	return []byte(strings.Join(lines, ""))
}
