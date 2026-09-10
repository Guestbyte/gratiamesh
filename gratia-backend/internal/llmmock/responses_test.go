package llmmock_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"gratia/internal/llmmock"
)

func postResponses(t *testing.T, baseURL, body string) []byte {
	t.Helper()
	resp, err := http.Post(baseURL+"/v1/responses", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d body=%s", resp.StatusCode, out)
	}
	return out
}

func TestMock_ResponsesNonStream(t *testing.T) {
	s := llmmock.NewServer(llmmock.WithResponse("responses pong"))
	defer s.Close()

	got := postResponses(t, s.URL, `{"model":"x","input":"ping"}`)
	if !strings.Contains(string(got), "responses pong") {
		t.Fatalf("got=%s", got)
	}
	var obj struct {
		Object string `json:"object"`
		Usage  struct {
			InputTokens int `json:"input_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(got, &obj); err != nil {
		t.Fatal(err)
	}
	if obj.Object != "response" || obj.Usage.InputTokens <= 0 {
		t.Fatalf("obj=%+v", obj)
	}
}

func TestMock_ResponsesStream(t *testing.T) {
	s := llmmock.NewServer(llmmock.WithResponse("stream body"))
	defer s.Close()

	resp, err := http.Post(s.URL+"/v1/responses", "application/json", strings.NewReader(
		`{"model":"x","input":"q","stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("content-type=%q", ct)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "response.completed") {
		t.Fatalf("body=%s", body)
	}
}

func TestMock_ResponsesLifecycle(t *testing.T) {
	s := llmmock.NewServer()
	defer s.Close()

	get, err := http.Get(s.URL + "/v1/responses/resp_ext_1")
	if err != nil {
		t.Fatal(err)
	}
	defer get.Body.Close()
	if get.StatusCode != http.StatusOK {
		t.Fatalf("get status=%d", get.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodDelete, s.URL+"/v1/responses/resp_ext_1", nil)
	del, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer del.Body.Close()
	if del.StatusCode != http.StatusOK {
		t.Fatalf("delete status=%d", del.StatusCode)
	}
}

func TestMock_ResponsesRecordsAPI(t *testing.T) {
	s := llmmock.NewServer(llmmock.WithResponse("ok"))
	defer s.Close()

	_ = postResponses(t, s.URL, `{"model":"minimax","input":"record me"}`)
	reqs := s.Requests()
	if len(reqs) != 1 || reqs[0].API != "responses" {
		t.Fatalf("requests=%+v", reqs)
	}
	if reqs[0].ResponsesRaw.Model != "minimax" {
		t.Fatalf("model=%q", reqs[0].ResponsesRaw.Model)
	}
}
