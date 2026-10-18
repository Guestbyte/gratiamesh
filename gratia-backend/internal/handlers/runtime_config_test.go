package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
)

func TestAgentProxyReturns503BeforeStreamingWhenExecutionDisabled(t *testing.T) {
	initResponsesDB(t)
	ctx := context.Background()
	queries := db.New(db.Pool)
	user, err := queries.GetUserByEmail(ctx, "root")
	if err != nil {
		t.Skipf("root test user unavailable: %v", err)
	}
	llm := createTestLLM(t, queries, uuid.NewString()[:8])
	agent := createTestAgent(t, queries, llm.ID, "gate-test-"+uuid.NewString()[:8])
	setRuntimeConfigForTest(t, []byte(`{"enabled":false}`))

	for _, tc := range []struct {
		name string
		call func(*httptest.ResponseRecorder, bool)
	}{
		{
			name: "responses",
			call: func(rec *httptest.ResponseRecorder, stream bool) {
				payload, _ := json.Marshal(map[string]any{"model": agent.Indicator, "input": "hello", "stream": stream})
				CreateResponse(rec, responsesRequest(http.MethodPost, "/v1/responses", bytes.NewReader(payload), user.ID))
			},
		},
		{
			name: "chat completions",
			call: func(rec *httptest.ResponseRecorder, stream bool) {
				payload, _ := json.Marshal(map[string]any{
					"model": agent.Indicator, "stream": stream,
					"messages": []map[string]string{{"role": "user", "content": "hello"}},
				})
				req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(payload))
				req = req.WithContext(auth.ContextWithUserID(req.Context(), user.ID))
				ChatCompletions(rec, req)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, stream := range []bool{false, true} {
				rec := httptest.NewRecorder()
				tc.call(rec, stream)
				if rec.Code != http.StatusServiceUnavailable {
					t.Fatalf("stream=%v status=%d, want 503; body=%s", stream, rec.Code, rec.Body.String())
				}
				if strings.Contains(rec.Header().Get("Content-Type"), "text/event-stream") {
					t.Fatalf("stream=%v committed SSE headers before pause response: %v", stream, rec.Header())
				}
				if !strings.Contains(rec.Body.String(), "agent execution is disabled") {
					t.Fatalf("stream=%v missing consistent disabled response: %s", stream, rec.Body.String())
				}
			}
		})
	}
}

func TestPatchRuntimeConfigWritesActorAndChangeAuditEvent(t *testing.T) {
	initResponsesDB(t)
	ctx := context.Background()
	q := db.New(db.Pool)
	user, err := q.GetUserByEmail(ctx, "root")
	if err != nil {
		t.Skipf("root test user unavailable: %v", err)
	}
	setRuntimeConfigForTest(t, []byte(`{"enabled":true}`))

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/settings/runtime", strings.NewReader(`{"enabled":false}`))
	req = req.WithContext(auth.ContextWithUserID(req.Context(), user.ID))
	rec := httptest.NewRecorder()
	PatchRuntimeConfig(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var detail map[string]any
	readLatestRuntimeAudit(t, user.ID, "runtime_config.update", "runtime_config", "global", &detail)
	if detail["enabled"] != false {
		t.Fatalf("audit detail=%v, want enabled=false", detail)
	}
}

func TestPatchBifrostBreakerConfigWritesActorAndChangeAuditEvent(t *testing.T) {
	initResponsesDB(t)
	ctx := context.Background()
	q := db.New(db.Pool)
	user, err := q.GetUserByEmail(ctx, "root")
	if err != nil {
		t.Skipf("root test user unavailable: %v", err)
	}
	setBreakerConfigForTest(t)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/settings/bifrost-breaker", strings.NewReader(`{"enabled":true,"failure_threshold":3,"open_timeout_seconds":9}`))
	req = req.WithContext(auth.ContextWithUserID(req.Context(), user.ID))
	rec := httptest.NewRecorder()
	PatchBifrostBreakerConfig(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var detail map[string]any
	readLatestRuntimeAudit(t, user.ID, "llmgateway.breaker.update", "bifrost_breaker_config", "global", &detail)
	if detail["enabled"] != true || detail["failure_threshold"] != float64(3) || detail["open_timeout_seconds"] != float64(9) {
		t.Fatalf("audit detail=%v, want enabled=true, failure_threshold=3, open_timeout_seconds=9", detail)
	}
}

func setRuntimeConfigForTest(t *testing.T, next []byte) {
	t.Helper()
	ctx := context.Background()
	var previous []byte
	if err := db.Pool.QueryRow(ctx, `SELECT runtime_config FROM gratia.app_settings LIMIT 1`).Scan(&previous); err != nil {
		t.Fatalf("read runtime config: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `UPDATE gratia.app_settings SET runtime_config=$1::jsonb`, previous)
	})
	if _, err := db.Pool.Exec(ctx, `UPDATE gratia.app_settings SET runtime_config=$1::jsonb`, next); err != nil {
		t.Fatalf("set runtime config: %v", err)
	}
}

func setBreakerConfigForTest(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	var previous []byte
	if err := db.Pool.QueryRow(ctx, `SELECT bifrost_breaker_config FROM gratia.app_settings LIMIT 1`).Scan(&previous); err != nil {
		t.Fatalf("read breaker config: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `UPDATE gratia.app_settings SET bifrost_breaker_config=$1::jsonb`, previous)
		if cfg, err := llmgateway.ParseCircuitBreakerConfig(previous); err == nil {
			llmgateway.ConfigureBifrostCircuitBreaker(cfg)
		}
	})
}

func readLatestRuntimeAudit(t *testing.T, actor uuid.UUID, action, resourceType, resourceID string, detail *map[string]any) {
	t.Helper()
	var gotActor, summary string
	var raw []byte
	err := db.Pool.QueryRow(context.Background(), `
		SELECT COALESCE(actor_user_id::text, ''), COALESCE(summary, ''), detail
		FROM gratia.audit_events
		WHERE action=$1 AND resource_type=$2 AND resource_id=$3
		ORDER BY created_at DESC LIMIT 1`, action, resourceType, resourceID).Scan(&gotActor, &summary, &raw)
	if err != nil {
		t.Fatalf("read audit event: %v", err)
	}
	if gotActor != actor.String() {
		t.Fatalf("audit actor=%q, want %q", gotActor, actor.String())
	}
	if strings.TrimSpace(summary) == "" {
		t.Fatal("audit summary is empty")
	}
	if err := json.Unmarshal(raw, detail); err != nil {
		t.Fatalf("decode audit detail: %v", err)
	}
}
