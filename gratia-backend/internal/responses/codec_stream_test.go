package responses_test

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/responses"
)

func TestForwardBifrostResponsesStream_ForwardsSSE(t *testing.T) {
	upstream := strings.NewReader(
		"event: response.created\n" +
			"data: {\"type\":\"response.created\"}\n\n" +
			"event: response.completed\n" +
			"data: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":1,\"output_tokens\":2,\"total_tokens\":3}}}\n\n",
	)
	rec := httptest.NewRecorder()
	in, out, err := responses.ForwardBifrostResponsesStream(rec, upstream)
	if err != nil {
		t.Fatal(err)
	}
	if in != 1 || out != 2 {
		t.Fatalf("usage in=%d out=%d", in, out)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "response.completed") {
		t.Fatalf("body=%q", body)
	}
}

func TestWriteStreamEvent(t *testing.T) {
	rec := httptest.NewRecorder()
	responses.WriteStreamEvent(rec, nil, "response.output_text.delta", map[string]any{
		"type": "response.output_text.delta", "delta": "hi",
	})
	if !bytes.Contains(rec.Body.Bytes(), []byte("response.output_text.delta")) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}
