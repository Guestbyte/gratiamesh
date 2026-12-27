package llmgateway

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"runtime/debug"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// Stream implements model.BaseChatModel using Bifrost's SSE endpoint.
// Each "data: {…}" line becomes one *schema.Message containing the
// delta. The reader closes when:
//   - the upstream emits "data: [DONE]",
//   - the gateway closes the body, or
//   - schema.Pipe consumer hangs up (writer.Send returns true).
//
// We swallow malformed/empty chunks rather than failing the whole stream:
// Bifrost occasionally emits keep-alive lines that don't parse.
//
// Tool-call streaming: providers (openrouter via Bifrost) typically emit
// a tool_call as a sequence of chunks:
//
//   - first chunk carries {id, type, function.name, function.arguments=""}
//   - subsequent chunks carry only function.arguments with name:null
//
// To produce a single coherent message the stream consumer would have to
// aggregate. Instead we accumulate in-flight tool_calls here and emit
// one ToolCall per chunk index, filling fields across chunks.
const maxStreamToolArgumentsBytes = 1 << 20

func (m *BifrostChatModel) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if m == nil {
		return nil, ErrNoChatModel
	}
	if m.pool != nil {
		return m.pool.Stream(ctx, m, input, opts...)
	}
	req := m.toChatRequest(input, true)

	body, err := m.gateway.ChatCompletions(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("bifrost stream: %w", err)
	}

	reader, writer := schema.Pipe[*schema.Message](1)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[BifrostChatModel.Stream] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		defer body.Close()
		defer writer.Close()

		var lastPrompt, lastCompletion int32
		streamBody := &io.LimitedReader{R: body, N: maxChatCompletionBodyBytes + 1}
		scanner := bufio.NewScanner(streamBody)
		scanner.Buffer(make([]byte, 64*1024), maxChatCompletionBodyBytes+1)
		// Accumulators keyed by tool-call index so multi-chunk
		// tool_calls are assembled before being emitted.
		tcByIdx := make(map[int]*schema.ToolCall)
		for scanner.Scan() {
			if streamBody.N == 0 {
				writer.Send(nil, fmt.Errorf("stream response exceeds the 16 MiB limit"))
				return
			}
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				break
			}

			if p, c := parseUsageJSON([]byte(data)); p > 0 || c > 0 {
				lastPrompt, lastCompletion = p, c
			}

			msg, ok := decodeStreamChunk(data)
			if !ok {
				continue
			}

			// Merge tool_calls across chunks by index so the assembled
			// call carries the full id+name+arguments the ADK runner
			// needs to look the tool up.
			if len(msg.ToolCalls) > 0 {
				for _, newCall := range msg.ToolCalls {
					idx := newCallIndex(&newCall)
					if idx < 0 {
						idx = len(tcByIdx)
					}
					existing, has := tcByIdx[idx]
					if !has {
						existing = &schema.ToolCall{}
						tcByIdx[idx] = existing
					}
					if newCall.ID != "" {
						existing.ID = newCall.ID
					}
					if newCall.Function.Name != "" {
						existing.Function.Name = newCall.Function.Name
					}
					if newCall.Function.Arguments != "" {
						// Strip the index-prefix envelope before
						// accumulating the real arguments. Each
						// chunk carries its own _idx/args pair, so
						// we extract just the `args` field and
						// concatenate.
						argsPayload := extractArgsPayload(newCall.Function.Arguments)
						if len(existing.Function.Arguments)+len(argsPayload) > maxStreamToolArgumentsBytes {
							writer.Send(nil, fmt.Errorf("streamed tool arguments exceed the 1 MiB limit"))
							return
						}
						existing.Function.Arguments += argsPayload
					}
				}
				// Build the assembled message using the current snapshot.
				assembled := make([]schema.ToolCall, 0, len(tcByIdx))
				for i := 0; i < len(tcByIdx); i++ {
					if c, ok := tcByIdx[i]; ok {
						assembled = append(assembled, *c)
					}
				}
				msg.ToolCalls = assembled
			}

			if writer.Send(msg, nil) {
				return
			}
		}
		if err := scanner.Err(); err != nil {
			if streamBody.N == 0 {
				writer.Send(nil, fmt.Errorf("stream response exceeds the 16 MiB limit"))
			} else {
				writer.Send(nil, fmt.Errorf("read stream: %w", err))
			}
			return
		}
		RecordUsage(ctx, lastPrompt, lastCompletion)
	}()

	return reader, nil
}

// decodeStreamChunk parses one OpenAI-style SSE chunk into a schema.Message.
// Returns (nil, false) for unparseable or empty chunks; the stream loop
// skips them.
//
// We don't try to detect the OpenAI `index` field per tool_call delta;
// Bifrost always sends index=0 for a single tool call, which is what
// every model we use does today. The accumulator above handles the
// (rare) multi-call case by index keying on its position in the chunk.
func decodeStreamChunk(data string) (*schema.Message, bool) {
	var chunk struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Delta        struct {
				Role      string `json:"role"`
				Content   string `json:"content"`
				ToolCalls []struct {
					Index    int    `json:"index"`
					ID       string `json:"id"`
					Type     string `json:"type"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"delta"`
		} `json:"choices"`
	}
	if err := json.Unmarshal([]byte(data), &chunk); err != nil {
		return nil, false
	}
	if len(chunk.Choices) == 0 {
		return nil, false
	}
	delta := chunk.Choices[0].Delta
	hasContent := delta.Content != "" || len(delta.ToolCalls) > 0
	if !hasContent && chunk.Choices[0].FinishReason == "" {
		return nil, false
	}
	msg := &schema.Message{
		Role:    schema.Assistant,
		Content: delta.Content,
	}
	if delta.Role != "" {
		msg.Role = schema.RoleType(delta.Role)
	}
	if len(delta.ToolCalls) > 0 {
		calls := make([]schema.ToolCall, 0, len(delta.ToolCalls))
		for _, tc := range delta.ToolCalls {
			// Encode the OpenAI `index` field into the Arguments
			// prefix so the stream accumulator can rebuild a
			// complete call. The Arguments field is JSON, but
			// since schema.ToolCall has no dedicated Index field
			// we hijack the prefix. The accumulator parses and
			// strips it. This is intentional — we never pass this
			// ToolCall up the stack without first reassembling.
			calls = append(calls, schema.ToolCall{
				ID: tc.ID,
				Function: schema.FunctionCall{
					Name:      tc.Function.Name,
					Arguments: fmt.Sprintf(`{"_idx":%d,"args":%s}`, tc.Index, jsonString(tc.Function.Arguments)),
				},
			})
		}
		msg.ToolCalls = calls
	}
	return msg, true
}

// newCallIndex extracts the OpenAI tool_call index previously encoded
// by decodeStreamChunk into the Arguments prefix. Returns -1 when the
// prefix is missing (e.g. when the schema.ToolCall originated from
// code paths that don't use the encoding).
func newCallIndex(call *schema.ToolCall) int {
	if call == nil {
		return -1
	}
	args := call.Function.Arguments
	if len(args) < 10 || args[0] != '{' {
		return -1
	}
	var probe struct {
		Idx int `json:"_idx"`
	}
	if err := json.Unmarshal([]byte(args), &probe); err != nil {
		return -1
	}
	return probe.Idx
}

// jsonString escapes a string as a JSON string literal. The result is
// always a valid JSON string with surrounding double quotes; an empty
// input becomes `""`.
func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// extractArgsPayload unwraps the {idx, args} envelope decodeStreamChunk
// placed into the tool_call arguments field. When the input does not
// look like an envelope (no `{` start) it is returned verbatim so
// callers that produce raw JSON arguments are unaffected.
func extractArgsPayload(envelope string) string {
	if len(envelope) < 10 || envelope[0] != '{' {
		return envelope
	}
	var probe struct {
		Args json.RawMessage `json:"args"`
	}
	if err := json.Unmarshal([]byte(envelope), &probe); err != nil {
		return envelope
	}
	if len(probe.Args) == 0 {
		return ""
	}
	// decodeStreamChunk stores each fragment as a JSON string inside args.
	// Return the decoded fragment so chunks concatenate into one JSON value.
	var fragment string
	if err := json.Unmarshal(probe.Args, &fragment); err != nil {
		return string(probe.Args)
	}
	return fragment
}
