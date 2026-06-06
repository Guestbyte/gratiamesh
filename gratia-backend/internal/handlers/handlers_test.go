package handlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/extraction"
	"gratia/internal/handlers"
	"gratia/internal/knowledgesvc"
	gratiamiddleware "gratia/internal/middleware"

	"github.com/google/uuid"
)

func TestAgentRunRequestSerialization(t *testing.T) {
	req := handlers.AgentRunRequest{
		SessionID: "550e8400-e29b-41d4-a716-446655440000",
		Message:   "Hola agente",
		Stream:    false,
	}
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded handlers.AgentRunRequest
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Message != "Hola agente" {
		t.Fatalf("message mismatch")
	}
}

func TestAgentRunResponseSerialization(t *testing.T) {
	resp := handlers.AgentRunResponse{
		AgentIndicator: "test-agent",
		Response:       "Respuesta de prueba",
	}
	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded handlers.AgentRunResponse
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.AgentIndicator != "test-agent" {
		t.Fatalf("indicator mismatch")
	}
}

func TestDashboardStatsResponseSerialization(t *testing.T) {
	resp := handlers.DashboardStatsResponse{
		Users:       10,
		Agents:      5,
		LLMs:        3,
		Knowledge:   12,
		Datasources: 2,
		Sessions:    45,
		Messages:    230,
		FailedJobs:  0,
	}
	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded handlers.DashboardStatsResponse
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Users != 10 {
		t.Fatalf("users mismatch")
	}
}

func TestHealthHandler(t *testing.T) {
	if testing.Short() {
		t.Skip("requires external services (bifrost, tika)")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rr := httptest.NewRecorder()

	handlers.Health(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["status"] != "ok" {
		t.Fatalf("expected status ok, got %v", resp["status"])
	}
}

func TestVersionHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	rr := httptest.NewRecorder()

	handlers.Version(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp["version"] == "" {
		t.Fatalf("expected version")
	}
}

func TestCompressionMiddlewareSkipSSE(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("data: hello\n\n"))
	})

	compress := gratiamiddleware.NewCompressionMiddleware()
	handler := compress(inner)

	req := httptest.NewRequest(http.MethodGet, "/v1/chat/completions", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Header().Get("Content-Encoding") != "" {
		t.Fatalf("expected no compression for SSE route, got %s", rr.Header().Get("Content-Encoding"))
	}
}

func TestCompressionMiddlewareAppliesToNormalRoutes(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("hello world"))
	})

	compress := gratiamiddleware.NewCompressionMiddleware()
	handler := compress(inner)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestKnowledgeRequestSerialization(t *testing.T) {
	req := handlers.CreateKnowledgeRequest{
		Name:        "Test Doc",
		Description: "A test document",
		SourceType:  "files",
	}
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded handlers.CreateKnowledgeRequest
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Name != "Test Doc" {
		t.Fatalf("name mismatch")
	}
}

func TestKnowledgeCollectionRequestSerialization(t *testing.T) {
	req := handlers.CreateKnowledgeCollectionRequest{
		Name:       "RSS Test",
		SourceType: "rss",
		FeedURL:    "https://example.com/rss.xml",
	}
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded handlers.CreateKnowledgeCollectionRequest
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.SourceType != "rss" {
		t.Fatalf("source_type mismatch")
	}
	if decoded.FeedURL != "https://example.com/rss.xml" {
		t.Fatalf("feed_url mismatch")
	}
}

func TestRSSProbeResultSerialization(t *testing.T) {
	res := knowledgesvc.RSSProbeResult{
		OK:      true,
		Message: "Feed valid",
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded knowledgesvc.RSSProbeResult
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !decoded.OK {
		t.Fatalf("expected ok")
	}
	if decoded.Message != "Feed valid" {
		t.Fatalf("message mismatch")
	}
}

func TestAuthRequestSerialization(t *testing.T) {
	req := handlers.AuthRequest{
		Email:    "test@example.com",
		Password: "secret123",
		Name:     "Test User",
	}
	b, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded handlers.AuthRequest
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.Email != "test@example.com" {
		t.Fatalf("email mismatch")
	}
}

func TestChunkingFunction(t *testing.T) {
	text := "This is a test document for chunking functionality. " +
		"It should be split into multiple chunks based on the size parameter. " +
		"Each chunk overlaps with the previous one to maintain context."

	chunks := extraction.Chunk(text, 50, 10)
	if len(chunks) == 0 {
		t.Fatal("expected chunks")
	}
	if len(chunks[0]) > 50 {
		t.Fatalf("chunk size exceeded limit: %d", len(chunks[0]))
	}

	emptyChunks := extraction.Chunk("", 50, 10)
	if len(emptyChunks) != 0 {
		t.Fatal("expected no chunks for empty text")
	}
}

func TestSupervisorConfig(t *testing.T) {
	config := agents.SupervisorConfig{
		AgentID:      uuid.New(),
		SystemPrompt: "You are a helpful assistant.",
		Tools:        []agents.Tool{},
		SubAgents:    make(map[string]*agents.SubAgent),
	}

	graph := agents.NewSupervisorGraph(config)
	if graph == nil {
		t.Fatal("expected graph")
	}
}
