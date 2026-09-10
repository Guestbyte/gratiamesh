package responses

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
)

// WriteStreamEvent emits one OpenAI Responses SSE event.
func WriteStreamEvent(w http.ResponseWriter, flusher http.Flusher, eventType string, payload any) {
	b, _ := json.Marshal(payload)
	_, _ = io.WriteString(w, "event: "+eventType+"\n")
	_, _ = io.WriteString(w, "data: "+string(b)+"\n\n")
	if flusher != nil {
		flusher.Flush()
	}
}

// StreamAgentResponses translates agent run streaming into response.* events.
func StreamAgentResponses(
	w http.ResponseWriter,
	publicID, publicModel string,
	stream bool,
	run func(emit func(*schema.Message)) (ResponseObject, error),
) error {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)

	created := time.Now().Unix()
	WriteStreamEvent(w, flusher, "response.created", map[string]any{
		"type": "response.created",
		"response": map[string]any{
			"id": publicID, "object": "response", "status": "in_progress", "model": publicModel,
		},
	})

	var buf strings.Builder
	resp, err := run(func(msg *schema.Message) {
		if msg == nil || !stream {
			return
		}
		delta := strings.TrimSpace(msg.Content)
		if delta == "" {
			return
		}
		buf.WriteString(delta)
		WriteStreamEvent(w, flusher, "response.output_text.delta", map[string]any{
			"type":  "response.output_text.delta",
			"delta": delta,
		})
	})
	if err != nil {
		return err
	}

	WriteStreamEvent(w, flusher, "response.completed", map[string]any{
		"type": "response.completed",
		"response": map[string]any{
			"id":         resp.ID,
			"object":     resp.Object,
			"status":     resp.Status,
			"model":      resp.Model,
			"output":     resp.Output,
			"usage":      resp.Usage,
			"created_at": created,
		},
	})
	return nil
}

// ForwardBifrostResponsesStream copies upstream SSE to the client and returns usage if parsed.
func ForwardBifrostResponsesStream(w http.ResponseWriter, upstream io.Reader) (tokensIn, tokensOut int32, err error) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)

	scanner := newSSEScanner(upstream)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data: ") {
			data := strings.TrimPrefix(line, "data: ")
			if data != "[DONE]" {
				in, out := ParseUsageFromStreamEvent([]byte(data))
				if in > 0 || out > 0 {
					tokensIn, tokensOut = in, out
				}
			}
		}
		_, _ = io.WriteString(w, line+"\n")
		if flusher != nil {
			flusher.Flush()
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return tokensIn, tokensOut, err
	}
	return tokensIn, tokensOut, nil
}

type sseScanner struct {
	r   io.Reader
	buf []byte
	err error
}

func newSSEScanner(r io.Reader) *sseScanner { return &sseScanner{r: r} }

func (s *sseScanner) Scan() bool {
	if s.err != nil {
		return false
	}
	var line []byte
	for {
		b := make([]byte, 1)
		n, err := s.r.Read(b)
		if n > 0 {
			if b[0] == '\n' {
				break
			}
			line = append(line, b[0])
		}
		if err != nil {
			if err == io.EOF && len(line) > 0 {
				s.buf = line
				return true
			}
			s.err = err
			return len(line) > 0
		}
	}
	s.buf = line
	return true
}

func (s *sseScanner) Text() string { return string(s.buf) }
func (s *sseScanner) Err() error   { return s.err }

// BuildCompletedFromAccumulator builds a ResponseObject after a streamed agent run.
func BuildCompletedFromAccumulator(publicID, publicModel string, content string, toolCalls []schema.ToolCall, acc *llmgateway.UsageAccumulator) ResponseObject {
	if acc == nil {
		acc = &llmgateway.UsageAccumulator{}
	}
	output := make([]map[string]any, 0, 1+len(toolCalls))
	if strings.TrimSpace(content) != "" {
		output = append(output, map[string]any{
			"type": "message", "role": "assistant",
			"content": []map[string]any{{"type": "output_text", "text": content}},
		})
	}
	for _, tc := range toolCalls {
		output = append(output, map[string]any{
			"type": "function_call", "call_id": tc.ID,
			"name": tc.Function.Name, "arguments": tc.Function.Arguments,
		})
	}
	return ResponseObject{
		ID: publicID, Object: "response", Status: "completed", Model: publicModel, Output: output,
		Usage: UsageBlock{
			InputTokens: acc.PromptTokens, OutputTokens: acc.CompletionTokens,
			TotalTokens: acc.PromptTokens + acc.CompletionTokens,
		},
	}
}

// ResponseObjectToJSON marshals a ResponseObject.
func ResponseObjectToJSON(obj ResponseObject) ([]byte, error) {
	return json.Marshal(obj)
}

// FormatStreamError writes a JSON error for non-SSE failures mid-stream setup.
func FormatStreamError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"message": msg, "type": fmt.Sprintf("%d", code)},
	})
}
