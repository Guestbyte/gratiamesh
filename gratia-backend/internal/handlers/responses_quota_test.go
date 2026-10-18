package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/db"
	"gratia/internal/llmmock"
	"gratia/internal/responses"

	"github.com/google/uuid"
)

func TestRunTokenQuotaPreCheck_UsesEstimateInputTokens(t *testing.T) {
	userID := testUserID(t)
	queries := db.New(db.Pool)
	user, err := queries.GetUserByID(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	origQuota := append([]byte(nil), user.TokenQuota...)
	t.Cleanup(func() {
		_, _ = queries.UpdateUser(context.Background(), db.UpdateUserParams{
			ID: userID, Name: user.Name, Role: user.Role, Enabled: user.Enabled, TokenQuota: origQuota,
		})
	})

	lowQuota := []byte(`{"limit_tokens":50,"period":"day"}`)
	if _, err := queries.UpdateUser(context.Background(), db.UpdateUserParams{
		ID: userID, Name: user.Name, Role: user.Role, Enabled: user.Enabled, TokenQuota: lowQuota,
	}); err != nil {
		t.Fatal(err)
	}

	llm := createTestLLM(t, queries, "quota-est-"+uuid.New().String()[:6])
	if _, err := queries.InsertUsageLog(context.Background(), db.InsertUsageLogParams{
		UserID: userID, LLMID: uuid.NullUUID{UUID: llm.ID, Valid: true},
		Model: "test", Operation: "chat", TokensIn: 40, TokensOut: 20, Source: "session",
		Metadata: []byte("{}"),
	}); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	body := responses.RequestBody{
		Model: llm.Name,
		Input: json.RawMessage(`"this input should push reserved usage over the daily limit"`),
	}
	ok := runTokenQuotaPreCheck(rec, context.Background(), queries, userID, chatTarget{
		kind: chatTargetLLM,
		llm:  llm,
	}, body)
	if ok {
		t.Fatalf("expected quota block, status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["error"] != "token_quota_exceeded" {
		t.Fatalf("payload=%+v", payload)
	}
}

func TestCreateResponse_QuotaExceeded_403(t *testing.T) {
	userID := testUserID(t)
	queries := db.New(db.Pool)
	user, err := queries.GetUserByID(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	origQuota := append([]byte(nil), user.TokenQuota...)
	t.Cleanup(func() {
		_, _ = queries.UpdateUser(context.Background(), db.UpdateUserParams{
			ID: userID, Name: user.Name, Role: user.Role, Enabled: user.Enabled, TokenQuota: origQuota,
		})
	})

	lowQuota := []byte(`{"limit_tokens":100,"period":"day"}`)
	if _, err := queries.UpdateUser(context.Background(), db.UpdateUserParams{
		ID: userID, Name: user.Name, Role: user.Role, Enabled: user.Enabled, TokenQuota: lowQuota,
	}); err != nil {
		t.Fatal(err)
	}

	llm := createTestLLM(t, queries, "quota-block-"+uuid.New().String()[:6])
	if _, err := queries.InsertUsageLog(context.Background(), db.InsertUsageLogParams{
		UserID: userID, LLMID: uuid.NullUUID{UUID: llm.ID, Valid: true},
		Model: llm.Name, Operation: "chat", TokensIn: 60, TokensOut: 50, Source: "session",
		Metadata: []byte("{}"),
	}); err != nil {
		t.Fatal(err)
	}

	mock := withMockBifrost(t, llmmock.WithResponse("should not run"))
	rec := httptest.NewRecorder()
	payload := []byte(`{"model":"` + llm.Name + `","input":"quota block check","max_output_tokens":16}`)
	CreateResponse(rec, responsesRequest(http.MethodPost, "/v1/responses", bytes.NewReader(payload), userID))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != "token_quota_exceeded" {
		t.Fatalf("body=%+v", body)
	}
	if len(mock.Requests()) != 0 {
		t.Fatalf("expected no upstream call, got %d requests", len(mock.Requests()))
	}
}

func TestCreateResponse_AgentQuotaExceeded_403(t *testing.T) {
	userID := testUserID(t)
	queries := db.New(db.Pool)
	llm := createTestLLM(t, queries, "agent-q-"+uuid.New().String()[:6])
	indicator := "resp-q-" + uuid.New().String()[:8]
	agentQuota := []byte(`{"limit_tokens":10,"period":"day"}`)
	agent, err := queries.CreateAgent(context.Background(), db.CreateAgentParams{
		Indicator: indicator, Name: "Quota Agent", AgentType: "leaf",
		LLMID: uuid.NullUUID{UUID: llm.ID, Valid: true}, Enabled: true, ChatMemoryLimit: 10,
		TokenQuota: agentQuota,
	})
	if err != nil {
		t.Fatal(err)
	}
	cleanupAgent(t, queries, agent.ID)

	if _, err := queries.InsertUsageLog(context.Background(), db.InsertUsageLogParams{
		UserID: userID, AgentID: uuid.NullUUID{UUID: agent.ID, Valid: true},
		LLMID: uuid.NullUUID{UUID: llm.ID, Valid: true},
		Model: "agent:" + indicator, Operation: "chat", TokensIn: 8, TokensOut: 5, Source: "agent",
		Metadata: []byte("{}"),
	}); err != nil {
		t.Fatal(err)
	}

	withMockBifrost(t, llmmock.WithResponse("unused"))
	rec := httptest.NewRecorder()
	payload := []byte(`{"model":"agent:` + indicator + `","input":"block me","max_output_tokens":8}`)
	CreateResponse(rec, responsesRequest(http.MethodPost, "/v1/responses", bytes.NewReader(payload), userID))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
