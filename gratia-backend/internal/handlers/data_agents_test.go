package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"gratia/internal/dataagent"
)

func TestParseIntDefault(t *testing.T) {
	cases := []struct {
		in     string
		def    int
		min    int
		max    int
		want   int
	}{
		{"", 10, 1, 100, 10},
		{"5", 10, 1, 100, 5},
		{"0", 10, 1, 100, 1},
		{"999", 10, 1, 100, 100},
		{"abc", 10, 1, 100, 10},
	}
	for _, c := range cases {
		got := parseIntDefault(c.in, c.def, c.min, c.max)
		if got != c.want {
			t.Errorf("parseIntDefault(%q, %d, %d, %d) = %d, want %d", c.in, c.def, c.min, c.max, got, c.want)
		}
	}
}

func TestValidSourceType(t *testing.T) {
	for _, s := range []string{"parquet", "csv", "knowledge"} {
		if !validSourceType(s) {
			t.Errorf("expected %q to be valid", s)
		}
	}
	for _, s := range []string{"sql", "xlsx", ""} {
		if validSourceType(s) {
			t.Errorf("expected %q to be invalid", s)
		}
	}
}

func TestSlugify(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"Hello World", "hello-world"},
		{"  multiple   spaces  ", "multiple-spaces"},
		{"already-slugified", "already-slugified"},
		{"with_underscores", "with-underscores"},
		{"MixED CaSe 123", "mixed-case-123"},
		{"", "data-agent"},
	}
	for _, c := range cases {
		got := slugify(c.in)
		if got != c.want {
			t.Errorf("slugify(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestEmptyJSONToEmpty(t *testing.T) {
	if string(emptyJSONToEmpty(nil)) != "{}" {
		t.Errorf("nil should default to {}")
	}
	if string(emptyJSONToEmpty([]byte(`{"a":1}`))) != `{"a":1}` {
		t.Errorf("non-nil should pass through")
	}
}

func TestUserIDFromContext_NilWhenMissing(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	if got := userIDFromContext(r); got != uuid.Nil {
		t.Errorf("expected uuid.Nil, got %v", got)
	}
}

func TestUserIDFromContext_ReturnsWhenPresent(t *testing.T) {
	want := uuid.New()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r = r.WithContext(contextWithUserID(r.Context(), want))
	if got := userIDFromContext(r); got != want {
		t.Errorf("got %v want %v", got, want)
	}
}

// TestAskDataAgent_Returns503WhenRegistryNil exercises the path where
// the API pod has not loaded the data agent registry.
func TestAskDataAgent_Returns503WhenRegistryNil(t *testing.T) {
	old := DataAgentRegistry
	DataAgentRegistry = nil
	t.Cleanup(func() { DataAgentRegistry = old })

	r := chiRouterRequest(http.MethodPost, "/api/v1/data-agents/{id}/ask", strings.NewReader(`{"question":"how many?"}`))
	rr := httptest.NewRecorder()
	AskDataAgent(rr, r)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d (body: %s)", rr.Code, rr.Body.String())
	}
}

func TestAskDataAgent_Returns404ForUnknownID(t *testing.T) {
	old := DataAgentRegistry
	DataAgentRegistry = dataagent.NewRegistry(&noopLoader{})
	t.Cleanup(func() { DataAgentRegistry = old })

	r := chiRouterRequest(http.MethodPost, "/api/v1/data-agents/{id}/ask", strings.NewReader(`{"question":"how many?"}`))
	rr := httptest.NewRecorder()
	AskDataAgent(rr, r)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d (body: %s)", rr.Code, rr.Body.String())
	}
}

// TestDataAgentRequest_IndicatorAutoDerived covers the auto-derive
// behaviour for the POST body.
func TestDataAgentRequest_AutoIndicator(t *testing.T) {
	req := DataAgentRequest{Name: "Sales Q3"}
	if req.Indicator != "" {
		t.Fatal("expected empty indicator before handler")
	}
	// The handler fills it via slugify; we replicate the same call to
	// prove the round-trip is correct.
	req.Indicator = slugify(req.Name)
	if req.Indicator != "sales-q3" {
		t.Fatalf("indicator: %q", req.Indicator)
	}
}

func TestDataAgentInvocationResponse_Shape(t *testing.T) {
	resp := DataAgentInvocationResponse{
		ID:           uuid.New().String(),
		Question:     "how many?",
		GeneratedSQL: "SELECT COUNT(*)",
		SQLValid:     true,
		DurationMs:   12,
	}
	b, _ := json.Marshal(resp)
	s := string(b)
	if !strings.Contains(s, `"question":"how many?"`) {
		t.Fatalf("json shape: %s", s)
	}
}
