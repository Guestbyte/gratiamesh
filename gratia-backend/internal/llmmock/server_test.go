package llmmock

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"gratia/internal/llmgateway"
)

func TestMock_FixedResponse(t *testing.T) {
	s := NewServer(WithResponse("pong"))
	defer s.Close()

	got := post(t, s.URL, `{"model":"x","messages":[{"role":"user","content":"ping"}]}`)
	if !strings.Contains(string(got), "pong") {
		t.Fatalf("expected 'pong' in response, got: %s", got)
	}
}

func TestMock_DefaultEchoesUserMessage(t *testing.T) {
	s := NewServer()
	defer s.Close()

	got := post(t, s.URL, `{"model":"x","messages":[{"role":"user","content":"hello world"}]}`)
	if !strings.Contains(string(got), "hello world") {
		t.Fatalf("expected echoed 'hello world', got: %s", got)
	}
}

func TestMock_ScriptedSequencesResponses(t *testing.T) {
	s := NewServer(WithScripted(&Scripted{Responses: []string{"first", "second", "third"}}))
	defer s.Close()

	for _, want := range []string{"first", "second", "third", "third"} {
		got := post(t, s.URL, `{"model":"x","messages":[{"role":"user","content":"q"}]}`)
		if !strings.Contains(string(got), want) {
			t.Fatalf("expected %q in response, got: %s", want, got)
		}
	}
}

func TestMock_RecordsRequests(t *testing.T) {
	s := NewServer(WithResponse("ok"))
	defer s.Close()

	_ = post(t, s.URL, `{"model":"minimax-m3","messages":[{"role":"user","content":"hi"}]}`)
	_ = post(t, s.URL, `{"model":"minimax-m3","stream":true,"messages":[{"role":"user","content":"hi 2"}]}`)

	reqs := s.Requests()
	if len(reqs) != 2 {
		t.Fatalf("expected 2 recorded requests, got %d", len(reqs))
	}
	if reqs[0].Model != "minimax-m3" {
		t.Fatalf("first model: %s", reqs[0].Model)
	}
	if reqs[0].UserMessage != "hi" {
		t.Fatalf("first user: %q", reqs[0].UserMessage)
	}
	if !reqs[1].Stream {
		t.Fatal("second request should be streaming")
	}
}

func TestMock_StreamingEmitsDONE(t *testing.T) {
	s := NewServer(WithResponse("one two three four"))
	defer s.Close()

	resp, err := http.Post(s.URL+"/v1/chat/completions", "application/json", strings.NewReader(
		`{"model":"x","stream":true,"messages":[{"role":"user","content":"q"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("expected text/event-stream, got %q", resp.Header.Get("Content-Type"))
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var chunks int
	sawDone := false
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		payload := strings.TrimPrefix(line, "data: ")
		if payload == "[DONE]" {
			sawDone = true
			continue
		}
		var evt map[string]any
		if err := json.Unmarshal([]byte(payload), &evt); err != nil {
			t.Fatalf("chunk %d not JSON: %v", chunks, err)
		}
		chunks++
	}
	if !sawDone {
		t.Fatal("expected 'data: [DONE]' sentinel in stream")
	}
	if chunks < 1 {
		t.Fatal("expected at least one content chunk")
	}
}

func TestMock_ModelsAndUsage(t *testing.T) {
	s := NewServer(WithResponse("r"))
	defer s.Close()

	_ = post(t, s.URL, `{"model":"x","messages":[{"role":"user","content":"q"}]}`)

	resp, err := http.Get(s.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "minimax-m3") {
		t.Fatalf("expected minimax-m3 in /v1/models, got: %s", body)
	}

	resp2, err := http.Get(s.URL + "/api/usage")
	if err != nil {
		t.Fatal(err)
	}
	defer resp2.Body.Close()
	body2, _ := io.ReadAll(resp2.Body)
	if !strings.Contains(string(body2), "total_requests") {
		t.Fatalf("expected total_requests in /api/usage, got: %s", body2)
	}
}

func TestMock_WiredToBifrostClient(t *testing.T) {
	// Smoke: a real llmgateway.BifrostClient pointed at the mock should
	// produce a non-empty chat.completion reader.
	s := NewServer(WithResponse("hello from mock"))
	defer s.Close()

	gw := llmgateway.NewBifrostClient(s.URL)
	reader, err := gw.ChatCompletions(context.Background(), llmgateway.ChatRequest{
		Model: "minimax-m3",
		Messages: []llmgateway.ChatMessage{
			{Role: "user", Content: "hi"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	body, _ := io.ReadAll(reader)
	if !strings.Contains(string(body), "hello from mock") {
		t.Fatalf("BifrostClient did not roundtrip the mock response: %s", body)
	}
}

func post(t *testing.T, url, body string) []byte {
	t.Helper()
	resp, err := http.Post(url+"/v1/chat/completions", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return out
}
