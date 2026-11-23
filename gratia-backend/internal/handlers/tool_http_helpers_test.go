package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/db"
	"gratia/internal/tools"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestParseToolInvokeActionConfig(t *testing.T) {
	id := uuid.MustParse("aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee")
	cfg, _ := json.Marshal(map[string]any{
		"tool_id":    id.String(),
		"fixed_args": map[string]any{"a": 1},
	})
	got, fixed, err := parseToolInvokeActionConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got != id {
		t.Fatalf("tool_id=%v", got)
	}
	if !strings.Contains(string(fixed), `"a"`) {
		t.Fatalf("fixed=%s", fixed)
	}

	_, _, err = parseToolInvokeActionConfig(nil)
	if err == nil {
		t.Fatal("expected error for empty config")
	}
	_, _, err = parseToolInvokeActionConfig([]byte(`{"tool_id":"not-a-uuid"}`))
	if err == nil {
		t.Fatal("expected error for bad uuid")
	}
	// args alias
	cfg2, _ := json.Marshal(map[string]any{"tool_id": id.String(), "args": map[string]any{"b": 2}})
	_, fixed2, err := parseToolInvokeActionConfig(cfg2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(fixed2), `"b"`) {
		t.Fatalf("args alias=%s", fixed2)
	}
}

func TestMergeInvokeArgs(t *testing.T) {
	out, err := mergeInvokeArgs([]byte(`{"a":1}`), []byte(`{"b":2,"a":9}`))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m["a"].(float64) != 9 || m["b"].(float64) != 2 {
		t.Fatalf("merged=%v", m)
	}
	out, err = mergeInvokeArgs(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "{}" && string(out) != "null" {
		// empty object
		var empty map[string]any
		_ = json.Unmarshal(out, &empty)
		if len(empty) != 0 {
			t.Fatalf("empty merge=%s", out)
		}
	}
	_, err = mergeInvokeArgs([]byte(`[]`), nil)
	if err == nil {
		t.Fatal("expected array body error")
	}
}

func TestValidateInboundActionType(t *testing.T) {
	if err := validateInboundActionType("agent_prompt"); err != nil {
		t.Fatal(err)
	}
	if err := validateInboundActionType("tool_invoke"); err != nil {
		t.Fatal(err)
	}
	if err := validateInboundActionType("agent_command"); err == nil {
		t.Fatal("agent_command should error")
	}
	if err := validateInboundActionType("workflow"); err == nil {
		t.Fatal("unknown should error")
	}
}

func TestWriteToolHTTPInvokeError(t *testing.T) {
	cases := []struct {
		err  error
		code int
	}{
		{tools.ErrToolNotFound, http.StatusNotFound},
		{tools.ErrToolDisabled, http.StatusNotFound},
		{tools.ErrToolTypeUnsupported, http.StatusForbidden},
		{context.DeadlineExceeded, http.StatusGatewayTimeout},
		{errors.New("mcp timeout"), http.StatusGatewayTimeout},
		{errors.New("boom"), http.StatusBadGateway},
	}
	for _, tc := range cases {
		rr := httptest.NewRecorder()
		writeToolHTTPInvokeError(rr, tc.err)
		if rr.Code != tc.code {
			t.Fatalf("%v → %d want %d body=%s", tc.err, rr.Code, tc.code, rr.Body.String())
		}
	}
}

func TestToolHTTPPublic(t *testing.T) {
	tool := db.GratiaTool{ID: uuid.New(), Name: "t1", ToolType: "mcp"}
	m := toolHTTPPublic(nil, tool)
	if m["enabled"] != false || m["endpoint_path"] != "" {
		t.Fatalf("%v", m)
	}
	ep := &db.GratiaToolHTTPEndpoint{
		ID:                 uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		Enabled:            true,
		RateLimitPerMinute: 10,
		MaxBodyBytes:       1000,
		TimeoutMs:          5000,
	}
	m = toolHTTPPublic(ep, tool)
	if m["enabled"] != true {
		t.Fatal(m)
	}
	if m["endpoint_path"] != "/api/v1/t/11111111-1111-1111-1111-111111111111" {
		t.Fatalf("path=%v", m["endpoint_path"])
	}
}

func TestRespondWebhookIdempotentToolInvoke(t *testing.T) {
	d := db.GratiaWebhookDelivery{
		ID:         uuid.New(),
		Status:     "succeeded",
		ResultText: pgtype.Text{String: `{"ok":true}`, Valid: true},
	}
	rr := httptest.NewRecorder()
	respondWebhookIdempotent(rr, d, "tool_invoke")
	if rr.Code != http.StatusOK {
		t.Fatalf("code=%d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), `"ok":true`) {
		t.Fatalf("body=%s", rr.Body.String())
	}

	dFail := db.GratiaWebhookDelivery{
		ID:           uuid.New(),
		Status:       "failed",
		HTTPStatus:   pgtype.Int4{Int32: http.StatusGatewayTimeout, Valid: true},
		ErrorMessage: pgtype.Text{String: "timeout", Valid: true},
	}
	rr2 := httptest.NewRecorder()
	respondWebhookIdempotent(rr2, dFail, "tool_invoke")
	if rr2.Code != http.StatusGatewayTimeout {
		t.Fatalf("code=%d", rr2.Code)
	}
}

func TestClientIPAllowed(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.RemoteAddr = "203.0.113.10:1234"
	if !clientIPAllowed(req, nil) {
		t.Fatal("empty allowlist should allow")
	}
	if !clientIPAllowed(req, []string{"203.0.113.0/24"}) {
		t.Fatal("cidr should allow")
	}
	if clientIPAllowed(req, []string{"10.0.0.0/8"}) {
		t.Fatal("cidr should deny")
	}
	req.Header.Set("X-Forwarded-For", "198.51.100.1, 10.0.0.1")
	if !clientIPAllowed(req, []string{"198.51.100.1"}) {
		t.Fatal("xff exact should allow")
	}
}

func TestRedactHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("Authorization", "Bearer secret")
	h.Set("X-Gratia-Signature", "sha256=abc")
	h.Set("Content-Type", "application/json")
	out := redactHeaders(h)
	if out["Authorization"] != "[redacted]" || out["X-Gratia-Signature"] != "[redacted]" {
		t.Fatalf("%v", out)
	}
	if out["Content-Type"] != "application/json" {
		t.Fatalf("%v", out)
	}
}
