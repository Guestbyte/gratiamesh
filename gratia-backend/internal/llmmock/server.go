// Package llmmock provides a minimal OpenAI-compatible HTTP server for
// tests and local dev. It implements the small subset of the Bifrost /
// OpenAI /v1/chat/completions contract that GratiaMesh exercises, so a
// test (or a developer without internet keys) can point a ChatModel at
// it via BIFROST_BASE_URL and get deterministic JSON responses back.
//
// Scope: chat/completions (non-streaming + SSE streaming), /v1/models,
//
//	/api/usage, /api/providers (CRUD). NOT a general OpenAI mock.
//
// Usage in a test:
//
//	mock := llmmock.NewServer(llmmock.WithResponse("hi back"))
//	defer mock.Close()
//	gw := llmmock.NewBifrostClient(mock.URL) // pass-through to NewBifrostClient
//
// Usage in dev (replaces Bifrost without needing an LLM key):
//
//	go run ./cmd/llmmock -listen :8080
//	# then point the app: BIFROST_BASE_URL=http://localhost:8080
package llmmock

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Scripted is a list of responses served in order; the n-th call returns
// responses[n] (or the last one if n exceeds len). Empty Responses means
// "echo back the user message" (useful default).
type Scripted struct {
	Responses []string
	idx       int
}

func (s *Scripted) Next() string {
	if len(s.Responses) == 0 {
		return ""
	}
	if s.idx >= len(s.Responses) {
		return s.Responses[len(s.Responses)-1]
	}
	r := s.Responses[s.idx]
	s.idx++
	return r
}

// Server wraps an httptest.Server with chat-completions / models / usage
// stubs. It also exposes the in-flight request log for assertions.
type Server struct {
	*httptest.Server
	scripted *Scripted
	fixed    string
	usage    atomic.Int64
	usageTok atomic.Int64
	mu       sync.Mutex
	requests []RecordedRequest
}

// RecordedRequest captures the high-level fields tests usually assert on.
type RecordedRequest struct {
	API          string           `json:"api,omitempty"`
	Model        string           `json:"model"`
	UserMessage  string           `json:"user_message,omitempty"`
	Input        string           `json:"input,omitempty"`
	Stream       bool             `json:"stream"`
	At           time.Time        `json:"at"`
	Raw          ChatRequest      `json:"raw,omitempty"`
	ResponsesRaw ResponsesRequest `json:"responses_raw,omitempty"`
}

// ResponsesRequest mirrors POST /v1/responses fields used in tests.
type ResponsesRequest struct {
	Model  string          `json:"model"`
	Input  json.RawMessage `json:"input"`
	Stream bool            `json:"stream"`
}

// ChatRequest mirrors the fields we read in the handler. It is a local
// copy (not internal/llmgateway.ChatRequest) so llmmock stays free of
// any internal coupling.
type ChatRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Option configures the server.
type Option func(*Server)

// WithResponse returns a fixed string for every chat completion. Default
// if no other option is supplied is the user message echoed back.
func WithResponse(content string) Option {
	return func(s *Server) { s.fixed = content }
}

// WithScripted serves a different response per call.
func WithScripted(s *Scripted) Option {
	return func(srv *Server) { srv.scripted = s }
}

// NewServer starts an httptest server bound to 127.0.0.1 with the given
// options applied. Caller must Close() it.
func NewServer(opts ...Option) *Server {
	s := &Server{fixed: ""}
	for _, o := range opts {
		o(s)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", s.handleChat)
	mux.HandleFunc("/v1/responses", s.handleResponses)
	mux.HandleFunc("/v1/responses/", s.handleResponsesLifecycle)
	mux.HandleFunc("/v1/models", s.handleModels)
	mux.HandleFunc("/api/usage", s.handleUsage)
	mux.HandleFunc("/api/providers", s.handleProviders)
	s.Server = httptest.NewServer(mux)
	return s
}

// Requests returns a snapshot of the recorded chat-completion requests.
func (s *Server) Requests() []RecordedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]RecordedRequest, len(s.requests))
	copy(out, s.requests)
	return out
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, _ := io.ReadAll(r.Body)
	var req ChatRequest
	_ = json.Unmarshal(body, &req)
	rec := RecordedRequest{Model: req.Model, Stream: req.Stream, At: time.Now(), Raw: req}
	for _, m := range req.Messages {
		if m.Role == "user" {
			rec.UserMessage = m.Content
		}
	}
	s.mu.Lock()
	s.requests = append(s.requests, rec)
	s.mu.Unlock()
	s.usage.Add(1)

	content := s.nextContent(req)

	if req.Stream {
		s.streamResponse(w, req.Model, content)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":      fmt.Sprintf("chatcmpl-mock-%d", s.usage.Load()),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   req.Model,
		"choices": []map[string]any{{
			"index": 0,
			"message": map[string]any{
				"role":    "assistant",
				"content": content,
			},
			"finish_reason": "stop",
		}},
		"usage": map[string]any{
			"prompt_tokens":     len(rec.UserMessage) / 4,
			"completion_tokens": len(content) / 4,
			"total_tokens":      len(rec.UserMessage)/4 + len(content)/4,
		},
	})
}

func (s *Server) nextContent(req ChatRequest) string {
	if s.fixed != "" {
		return s.fixed
	}
	if s.scripted != nil {
		return s.scripted.Next()
	}
	// Default: echo the last user message. Keeps the mock self-explanatory
	// in dev without any setup.
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == "user" {
			return req.Messages[i].Content
		}
	}
	return ""
}

func (s *Server) streamResponse(w http.ResponseWriter, model, content string) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)

	// OpenAI-compatible SSE: each chunk is a data: line with a delta;
	// the final chunk is data: [DONE].
	chunks := chunkWords(content, 4)
	id := fmt.Sprintf("chatcmpl-mock-%d", s.usage.Load())
	created := time.Now().Unix()
	for i, ch := range chunks {
		evt := map[string]any{
			"id":      id,
			"object":  "chat.completion.chunk",
			"created": created,
			"model":   model,
			"choices": []map[string]any{{
				"index": 0,
				"delta": map[string]any{
					"role":    roleIfFirst(i, ch, chunks),
					"content": ch,
				},
				"finish_reason": nilIfNotLast(i, chunks),
			}},
		}
		b, _ := json.Marshal(evt)
		_, _ = w.Write([]byte("data: "))
		_, _ = w.Write(b)
		_, _ = w.Write([]byte("\n\n"))
		if flusher != nil {
			flusher.Flush()
		}
	}
	_, _ = w.Write([]byte("data: [DONE]\n\n"))
	if flusher != nil {
		flusher.Flush()
	}
}

func chunkWords(s string, n int) []string {
	parts := strings.Fields(s)
	if len(parts) == 0 {
		return []string{""}
	}
	out := make([]string, 0, (len(parts)+n-1)/n)
	for i := 0; i < len(parts); i += n {
		end := i + n
		if end > len(parts) {
			end = len(parts)
		}
		out = append(out, strings.Join(parts[i:end], " "))
	}
	return out
}

func roleIfFirst(i int, content string, chunks []string) string {
	if i == 0 {
		return "assistant"
	}
	return ""
}

func nilIfNotLast(i int, chunks []string) any {
	if i == len(chunks)-1 {
		return "stop"
	}
	return nil
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"object": "list",
		"data": []map[string]any{
			{"id": "minimax-m3", "object": "model", "created": time.Now().Unix(), "owned_by": "mock"},
			{"id": "gpt-4o", "object": "model", "created": time.Now().Unix(), "owned_by": "mock"},
		},
	})
}

func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"total_requests": s.usage.Load(),
		"total_tokens":   s.usageTok.Load(),
		"period":         time.Now().Add(-24 * time.Hour).Format(time.RFC3339),
	})
}

func (s *Server) handleProviders(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.Method {
	case http.MethodGet, http.MethodPost:
		_ = json.NewEncoder(w).Encode(map[string]any{"providers": []any{}})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleResponses(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, _ := io.ReadAll(r.Body)
	var req ResponsesRequest
	_ = json.Unmarshal(body, &req)
	inputText := responsesInputString(req.Input)
	rec := RecordedRequest{
		API:          "responses",
		Model:        req.Model,
		Input:        inputText,
		Stream:       req.Stream,
		At:           time.Now(),
		ResponsesRaw: req,
	}
	s.mu.Lock()
	s.requests = append(s.requests, rec)
	s.mu.Unlock()
	s.usage.Add(1)

	content := s.nextResponsesContent(req, inputText)
	respID := fmt.Sprintf("resp_mock_%d", s.usage.Load())

	if req.Stream {
		s.streamResponses(w, req.Model, respID, content, inputText)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":     respID,
		"object": "response",
		"status": "completed",
		"model":  req.Model,
		"output": []map[string]any{{
			"type": "message", "role": "assistant",
			"content": []map[string]any{{"type": "output_text", "text": content}},
		}},
		"usage": map[string]any{
			"input_tokens":  len(inputText) / 4,
			"output_tokens": len(content) / 4,
			"total_tokens":  len(inputText)/4 + len(content)/4,
		},
	})
}

func (s *Server) handleResponsesLifecycle(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/v1/responses/")
	id = strings.TrimSuffix(id, "/")
	if id == "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": id, "object": "response", "status": "completed", "output": []any{},
		})
	case http.MethodDelete:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "deleted": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) nextResponsesContent(req ResponsesRequest, inputText string) string {
	if s.fixed != "" {
		return s.fixed
	}
	if s.scripted != nil {
		return s.scripted.Next()
	}
	if inputText != "" {
		return inputText
	}
	return "mock response"
}

func responsesInputString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	if raw[0] == '"' {
		var s string
		_ = json.Unmarshal(raw, &s)
		return s
	}
	return string(raw)
}

func (s *Server) streamResponses(w http.ResponseWriter, model, respID, content, inputText string) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)
	created := map[string]any{
		"type":     "response.created",
		"response": map[string]any{"id": respID, "object": "response", "status": "in_progress", "model": model},
	}
	b, _ := json.Marshal(created)
	_, _ = w.Write([]byte("event: response.created\ndata: " + string(b) + "\n\n"))
	if flusher != nil {
		flusher.Flush()
	}
	completed := map[string]any{
		"type": "response.completed",
		"response": map[string]any{
			"id": respID, "object": "response", "status": "completed", "model": model,
			"output": []map[string]any{{
				"type": "message", "role": "assistant",
				"content": []map[string]any{{"type": "output_text", "text": content}},
			}},
			"usage": map[string]any{
				"input_tokens": len(inputText) / 4, "output_tokens": len(content) / 4,
				"total_tokens": len(inputText)/4 + len(content)/4,
			},
		},
	}
	b, _ = json.Marshal(completed)
	_, _ = w.Write([]byte("event: response.completed\ndata: " + string(b) + "\n\n"))
	if flusher != nil {
		flusher.Flush()
	}
}

// MainServer is a helper for the dev "BIFROST_BASE_URL=http://localhost:N"
// mode. It returns a Server bound to the given listen address, blocking
// until the caller closes it. Used by cmd/llmmock.
func MainServer(listen string) (*Server, error) {
	s := NewServer(WithResponse("[mock] (default echo response — set WithResponse/WithScripted for a real answer)"))
	s.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", s.handleChat)
	mux.HandleFunc("/v1/responses", s.handleResponses)
	mux.HandleFunc("/v1/responses/", s.handleResponsesLifecycle)
	mux.HandleFunc("/v1/models", s.handleModels)
	mux.HandleFunc("/api/usage", s.handleUsage)
	mux.HandleFunc("/api/providers", s.handleProviders)
	srv := &http.Server{Addr: listen, Handler: mux}
	if err := srv.ListenAndServe(); err != nil {
		return nil, err
	}
	return s, nil
}

// Used by the dev binary to keep imports alive (bufio is used by
// downstream callers that wire this into a TUI / REPL).
var _ = bufio.NewScanner
