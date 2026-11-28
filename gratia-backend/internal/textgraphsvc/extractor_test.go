package textgraphsvc

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// fakeLLMClient is a minimal stub that satisfies llmClient for tests.
// It records the last request it saw (helpful for assertions on
// temperature / model forwarding) and replays the configured response.
type fakeLLMClient struct {
	gotReq          CompletionRequest
	gotCallCount    int
	respContent     string
	respTokensIn    int
	respTokensOut   int
	respTruncated   bool
	respErr         error // if set, returns this and ignores respContent
	permanentOnFail bool  // marks a returned error as ErrPermanent-wrapped
}

func (f *fakeLLMClient) Complete(_ context.Context, req CompletionRequest) (CompletionResponse, error) {
	f.gotReq = req
	f.gotCallCount++
	if f.respErr != nil {
		err := f.respErr
		if f.permanentOnFail {
			err = fmt.Errorf("%w: %v", ErrPermanent, err)
		}
		return CompletionResponse{}, err
	}
	return CompletionResponse{
		Content:   f.respContent,
		TokensIn:  f.respTokensIn,
		TokensOut: f.respTokensOut,
		Truncated: f.respTruncated,
	}, nil
}

// TestExtract_ValidResponse_IsHappyPath feeds a clean JSON response and
// expects two entities and one relationship. It is the "everything works
// as advertised" smoke test.
func TestExtract_ValidResponse_IsHappyPath(t *testing.T) {
	f := &fakeLLMClient{
		respContent: `{"entities":[
			{"name":"Alice","label":"Person","properties":{"title":"CEO"}},
			{"name":"Acme Corp","label":"Organization"}
		],"relationships":[
			{"source":"Alice","target":"Acme Corp","rel_type":"CEO_OF","weight":1.0}
		]}`,
		respTokensIn:  42,
		respTokensOut: 17,
	}
	req := CompletionRequest{
		SystemPrompt: "you are an extractor",
		UserPrompt:   "extract from this chunk about Alice",
		JSONMode:     true,
		Temperature:  0.0,
	}
	result, resp, err := Extract(context.Background(), f, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.RawResponse != "" {
		t.Errorf("RawResponse should be empty on success, got %d bytes", len(result.RawResponse))
	}
	if len(result.Entities) != 2 {
		t.Fatalf("expected 2 entities, got %d", len(result.Entities))
	}
	if len(result.Relationships) != 1 {
		t.Fatalf("expected 1 relationship, got %d", len(result.Relationships))
	}
	if result.Entities[0].Name != "Alice" {
		t.Errorf("first entity name wrong: %q", result.Entities[0].Name)
	}
	if result.Entities[0].Label != "Person" {
		t.Errorf("first entity label wrong: %q", result.Entities[0].Label)
	}
	if result.Relationships[0].RelType != "CEO_OF" {
		t.Errorf("rel_type wrong: %q", result.Relationships[0].RelType)
	}
	if resp.TokensIn != 42 || resp.TokensOut != 17 {
		t.Errorf("token counts not propagated: in=%d out=%d", resp.TokensIn, resp.TokensOut)
	}
	if f.gotCallCount != 1 {
		t.Errorf("expected exactly one LLM call, got %d", f.gotCallCount)
	}
	if !f.gotReq.JSONMode {
		t.Error("LLM request should have JSONMode=true")
	}
	if f.gotReq.Temperature != 0.0 {
		t.Errorf("extractor must force temperature 0, got %v", f.gotReq.Temperature)
	}
}

// TestExtract_MarkdownFenceResponse_IsStripped simulates the very common
// case where the LLM wraps valid JSON in ```json ... ``` fences plus
// a one-line preamble.
func TestExtract_MarkdownFenceResponse_IsStripped(t *testing.T) {
	f := &fakeLLMClient{
		respContent: "Here you go:\n```json\n" +
			`{"entities":[{"name":"Lisa","label":"Person"}],"relationships":[]}` +
			"\n```\nDone.",
	}
	req := CompletionRequest{SystemPrompt: "s", UserPrompt: "u", JSONMode: true, Temperature: 0}
	result, _, err := Extract(context.Background(), f, req)
	if err != nil {
		t.Fatalf("markdown fence should be stripped, got %v", err)
	}
	if len(result.Entities) != 1 || result.Entities[0].Name != "Lisa" {
		t.Fatalf("expected Lisa entity, got %+v", result.Entities)
	}
}

// TestExtract_InvalidJSON_ReturnsPermanentError covers the model
// returning text instead of JSON. Must be ErrPermanent so the worker
// goes to DLQ rather than retrying into the same model misfire.
func TestExtract_InvalidJSON_ReturnsPermanentError(t *testing.T) {
	f := &fakeLLMClient{
		respContent: "Sorry, I cannot extract entities from this content because it is incomplete.",
	}
	_, _, err := Extract(context.Background(), f,
		CompletionRequest{SystemPrompt: "s", UserPrompt: "u", JSONMode: true, Temperature: 0})
	if err == nil {
		t.Fatal("invalid JSON must produce an error")
	}
	if !IsPermanent(err) {
		t.Fatalf("invalid JSON must be flagged permanent, got %v", err)
	}
	if !errors.Is(err, ErrLLMOutput) {
		t.Errorf("error chain should expose ErrLLMOutput, got %v", err)
	}
}

// TestExtract_PartialResponse_ReturnsValidEntities simulates a model that
// succeeded at entities but emitted no relationships. We accept the
// partial response — the worker drops relationships but keeps entities.
func TestExtract_PartialResponse_ReturnsValidEntities(t *testing.T) {
	f := &fakeLLMClient{
		respContent: `{"entities":[{"name":"Bob","label":"Engineer"}],"relationships":[]}`,
	}
	req := CompletionRequest{SystemPrompt: "s", UserPrompt: "u", JSONMode: true, Temperature: 0}
	result, _, err := Extract(context.Background(), f, req)
	if err != nil {
		t.Fatalf("partial response should be accepted, got %v", err)
	}
	if len(result.Entities) != 1 || result.Entities[0].Name != "Bob" {
		t.Errorf("expected one Bob entity, got %+v", result.Entities)
	}
	if len(result.Relationships) != 0 {
		t.Errorf("expected zero relationships, got %+v", result.Relationships)
	}
}

// TestExtract_HallucinatedRelType_AcceptedWithWarning covers the case
// where the model invents a rel_type that is not in the allowed list.
// We accept the relationship as-is; the graph write layer (T4.3)
// applies the allowlist filter and drops non-allowed rel_types with
// a warning metric. The extractor should not fail on this.
func TestExtract_HallucinatedRelType_AcceptedWithWarning(t *testing.T) {
	f := &fakeLLMClient{
		respContent: `{"entities":[
			{"name":"X","label":"Concept"},
			{"name":"Y","label":"Concept"}
		],"relationships":[
			{"source":"X","target":"Y","rel_type":"hallucinated_thing"}
		]}`,
	}
	req := CompletionRequest{SystemPrompt: "s", UserPrompt: "u", JSONMode: true, Temperature: 0}
	result, _, err := Extract(context.Background(), f, req)
	if err != nil {
		t.Fatalf("hallucinated rel_type must be accepted at extraction layer, got %v", err)
	}
	if len(result.Relationships) != 1 {
		t.Fatalf("expected 1 relationship, got %d", len(result.Relationships))
	}
	if result.Relationships[0].RelType != "hallucinated_thing" {
		t.Errorf("rel_type should be preserved verbatim, got %q", result.Relationships[0].RelType)
	}
}

// TestExtract_OversizedResponse_ReturnsPermanentError covers the
// "model lost the schema and spewed a giant blob" case. We cap and
// return ErrPermanent so the worker DLQs instead of retrying.
func TestExtract_OversizedResponse_ReturnsPermanentError(t *testing.T) {
	// Generate a valid-JSON payload that exceeds the cap. We construct it
	// by repeating entities until > maxExtractionBytes is reached.
	var b strings.Builder
	b.WriteString(`{"entities":[`)
	for i := 0; i < 50_000; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"name":"E` + fmt.Sprintf("%d", i) + `","label":"Person"}`)
	}
	b.WriteString(`],"relationships":[]}`)
	f := &fakeLLMClient{respContent: b.String()}

	_, _, err := Extract(context.Background(), f,
		CompletionRequest{SystemPrompt: "s", UserPrompt: "u", JSONMode: true, Temperature: 0})
	if err == nil {
		t.Fatal("oversized response must produce an error")
	}
	if !IsPermanent(err) {
		t.Fatalf("oversized must be permanent, got %v", err)
	}
	if !errors.Is(err, ErrLLMResponseTooLarge) {
		t.Errorf("error chain should expose ErrLLMResponseTooLarge, got %v", err)
	}
}

// TestExtract_NilClient_IsPermanent guards against the common bug of
// the worker passing a nil client (e.g. before Bifrost wiring is in
// place). Without this, the nil would surface as a confusing nil-pointer
// panic deep inside the call.
func TestExtract_NilClient_IsPermanent(t *testing.T) {
	_, _, err := Extract(context.Background(), nil,
		CompletionRequest{SystemPrompt: "s", UserPrompt: "u", JSONMode: true, Temperature: 0})
	if err == nil {
		t.Fatal("nil client must produce an error")
	}
	if !IsPermanent(err) {
		t.Fatalf("nil client must be permanent (caller bug), got %v", err)
	}
}

// TestExtract_EmptyUserPrompt_IsPermanent ensures we do not silently call
// the LLM with an empty request. Empty prompts are an integration bug
// (the worker is supposed to pass chunk text) and must surface loudly.
func TestExtract_EmptyUserPrompt_IsPermanent(t *testing.T) {
	f := &fakeLLMClient{
		respContent: `{"entities":[],"relationships":[]}`,
	}
	_, _, err := Extract(context.Background(), f,
		CompletionRequest{SystemPrompt: "s", UserPrompt: "", JSONMode: true, Temperature: 0})
	if err == nil {
		t.Fatal("empty user prompt must produce an error")
	}
	if !IsPermanent(err) {
		t.Fatalf("empty prompt must be permanent (caller bug), got %v", err)
	}
}

// TestExtract_TransientError_PassesThrough verifies that non-permanent
// errors (Bifrost 5xx, network reset) are returned verbatim so the
// worker's retry/backoff loop can decide. We do NOT wrap them as
func TestIsPermanent_clientUpstream400(t *testing.T) {
	err := perm(fmt.Errorf("textgraphsvc.httpLLMClient: client error 400: provider openai not found"), errClientUpstream)
	if !IsPermanent(err) {
		t.Fatalf("HTTP 400 upstream must be permanent for DI probe mapping, got %v", err)
	}
}

// permanent here — that is the client's responsibility.
func TestExtract_TransientError_PassesThrough(t *testing.T) {
	transient := errors.New("http: 502 bad gateway")
	f := &fakeLLMClient{respErr: transient} // permanentOnFail is false
	_, _, err := Extract(context.Background(), f,
		CompletionRequest{SystemPrompt: "s", UserPrompt: "u", JSONMode: true, Temperature: 0})
	if err == nil {
		t.Fatal("transient error must propagate")
	}
	if IsPermanent(err) {
		t.Fatalf("transient 5xx must not be flagged permanent, got %v", err)
	}
	if !strings.Contains(err.Error(), "502") {
		t.Errorf("error chain should retain original cause, got %v", err)
	}
}

// TestExtract_RejectsSelfLoop guards against the model emitting
// A -> A relationships (a common hallucination pattern). The check
// happens in validateRelationship and returns ErrPermanent because
// the caller (worker) cannot reasonably recover.
func TestExtract_RejectsSelfLoop(t *testing.T) {
	f := &fakeLLMClient{
		respContent: `{"entities":[
			{"name":"X","label":"Concept"}
		],"relationships":[
			{"source":"X","target":"X","rel_type":"SELF_LOOP"}
		]}`,
	}
	_, _, err := Extract(context.Background(), f,
		CompletionRequest{SystemPrompt: "s", UserPrompt: "u", JSONMode: true, Temperature: 0})
	if err == nil {
		t.Fatal("self-loop must be rejected")
	}
	if !IsPermanent(err) {
		t.Errorf("self-loop must be permanent, got %v", err)
	}
}

// TestExtract_AcceptsEmptyRelationshipsArray covers the edge case of
// "model returns valid JSON with only entities, no relationships key
// at all". Without explicit handling the unmarshal would set
// Relationships to nil which is fine, but missing-the-key returns
// zero-length slice which is what we want to assert here.
func TestExtract_AcceptsValidRelationships(t *testing.T) {
	f := &fakeLLMClient{
		respContent: `{"entities":[],"relationships":[
			{"source":"A","target":"B","rel_type":"LINKED_TO","weight":1.0},
			{"source":"B","target":"C","rel_type":"LINKED_TO","weight":0.7}
		]}`,
	}
	req := CompletionRequest{SystemPrompt: "s", UserPrompt: "u", JSONMode: true, Temperature: 0}
	result, _, err := Extract(context.Background(), f, req)
	if err != nil {
		t.Fatalf("valid relationships should pass, got %v", err)
	}
	if len(result.Relationships) != 2 {
		t.Errorf("expected 2 relationships, got %d", len(result.Relationships))
	}
}

// TestStripJSONFences is a unit test for the helper covering the
// variations we have seen in production LLM output.
func TestStripJSONFences(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "plain",
			input: `{"entities":[],"relationships":[]}`,
			want:  `{"entities":[],"relationships":[]}`,
		},
		{
			name:  "json_fence",
			input: "```json\n{\"entities\":[],\"relationships\":[]}\n```",
			want:  `{"entities":[],"relationships":[]}`,
		},
		{
			name:  "fence_with_preamble",
			input: "Here you go:\n```json\n{\"entities\":[],\"relationships\":[]}\n```",
			want:  `{"entities":[],"relationships":[]}`,
		},
		{
			name:  "wrapped_in_prose",
			input: "Sure! Here is the JSON:\n{\"entities\":[],\"relationships\":[]}\nLet me know if you need more.",
			want:  `{"entities":[],"relationships":[]}`,
		},
		{
			name:  "leading_trailing_whitespace",
			input: "   \n  {\"entities\":[],\"relationships\":[]}  \n  ",
			want:  `{"entities":[],"relationships":[]}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := stripJSONFences(tc.input)
			if got != tc.want {
				t.Fatalf("stripJSONFences(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
