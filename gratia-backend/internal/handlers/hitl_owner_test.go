package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/rbac"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestHITLOwnerCanListAndDecideOwnRunNotOthers(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	q := db.New(db.Pool)

	owner, err := q.CreateUser(ctx, db.CreateUserParams{
		Email: "hitl-owner-" + uuid.NewString()[:8] + "@test.invalid", Name: "Owner", PasswordHash: "x", Role: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	other, err := q.CreateUser(ctx, db.CreateUserParams{
		Email: "hitl-other-" + uuid.NewString()[:8] + "@test.invalid", Name: "Other", PasswordHash: "x", Role: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	llm, err := q.CreateLLM(ctx, db.CreateLLMParams{
		Name: "hitl-llm-" + uuid.NewString()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{
		Name:         "hitl-agent-" + uuid.NewString()[:8],
		Indicator:    "hitl-agent-" + uuid.NewString()[:8],
		AgentType:    "leaf",
		LLMID:        uuid.NullUUID{UUID: llm.ID, Valid: true},
		SystemPrompt: pgtype.Text{String: "test", Valid: true},
		Enabled:      true,
	})
	if err != nil {
		t.Fatal(err)
	}
	sessionID := uuid.New()
	run, err := q.CreateAgentRun(ctx, db.CreateAgentRunParams{
		AgentID: agent.ID,
		UserID:  owner.ID,
		Status:  "waiting_approval",
		Input:   []byte(`{"session_id":"` + sessionID.String() + `","message":"hola"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	cp, _ := json.Marshal(map[string]any{"session_id": sessionID.String(), "tool_name": "create_data_product"})
	exp := pgtype.Timestamptz{Time: time.Now().UTC().Add(time.Hour), Valid: true}

	req1, err := q.InsertHITLRequest(ctx, db.InsertHITLRequestParams{
		AgentID:     agent.ID,
		RunID:       uuid.NullUUID{UUID: run.ID, Valid: true},
		ToolName:    "create_data_product",
		RiskTier:    "mutating",
		ArgsPreview: `¿Quieres que cree el almacén "mantenimiento_coche"?`,
		ExpiresAt:   exp,
		Checkpoint:  cp,
	})
	if err != nil {
		t.Fatal(err)
	}
	req2, err := q.InsertHITLRequest(ctx, db.InsertHITLRequestParams{
		AgentID:     agent.ID,
		RunID:       uuid.NullUUID{UUID: run.ID, Valid: true},
		ToolName:    "delete_record",
		RiskTier:    "dangerous",
		ArgsPreview: "¿Eliminar el registro?",
		ExpiresAt:   exp,
		Checkpoint:  cp,
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		c := context.Background()
		_, _ = db.Pool.Exec(c, "DELETE FROM gratia.hitl_requests WHERE run_id = $1", run.ID)
		_, _ = db.Pool.Exec(c, "DELETE FROM gratia.jobs WHERE payload->>'run_id' = $1", run.ID.String())
		_, _ = db.Pool.Exec(c, "DELETE FROM gratia.agent_runs WHERE id = $1", run.ID)
		_ = q.DeleteAgent(c, agent.ID)
		_ = q.DeleteLLM(c, llm.ID)
		_, _ = db.Pool.Exec(c, "DELETE FROM gratia.users WHERE id IN ($1, $2)", owner.ID, other.ID)
	})

	rbac.ResetShared()

	// 1. Other user cannot see owner's pending HITL requests.
	listOther := httptest.NewRequest(http.MethodGet, "/api/v1/hitl-requests?session_id="+sessionID.String(), nil)
	listOther = listOther.WithContext(auth.ContextWithUserID(listOther.Context(), other.ID))
	rr := httptest.NewRecorder()
	ListPendingHITL(rr, listOther)
	if rr.Code != http.StatusOK {
		t.Fatalf("list other status=%d body=%s", rr.Code, rr.Body.String())
	}
	var listResp struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &listResp)
	if len(listResp.Items) != 0 {
		t.Fatalf("expected 0 items for other user, got %d", len(listResp.Items))
	}

	// 2. Owner sees own pending HITL requests filtered by session_id.
	listOwner := httptest.NewRequest(http.MethodGet, "/api/v1/hitl-requests?session_id="+sessionID.String(), nil)
	listOwner = listOwner.WithContext(auth.ContextWithUserID(listOwner.Context(), owner.ID))
	rr = httptest.NewRecorder()
	ListPendingHITL(rr, listOwner)
	if rr.Code != http.StatusOK {
		t.Fatalf("list owner status=%d body=%s", rr.Code, rr.Body.String())
	}
	listResp.Items = nil
	_ = json.Unmarshal(rr.Body.Bytes(), &listResp)
	if len(listResp.Items) != 2 {
		t.Fatalf("expected 2 items for owner, got %d", len(listResp.Items))
	}

	// 3. GetAgentRun returns pending_approvals for the owner.
	getRunReq := httptest.NewRequest(http.MethodGet, "/api/v1/agent-runs/"+run.ID.String(), nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", run.ID.String())
	getRunReq = getRunReq.WithContext(context.WithValue(auth.ContextWithUserID(getRunReq.Context(), owner.ID), chi.RouteCtxKey, rctx))
	rr = httptest.NewRecorder()
	GetAgentRun(rr, getRunReq)
	if rr.Code != http.StatusOK {
		t.Fatalf("get run status=%d body=%s", rr.Code, rr.Body.String())
	}
	var runResp struct {
		PendingApprovals []map[string]any `json:"pending_approvals"`
	}
	_ = json.Unmarshal(rr.Body.Bytes(), &runResp)
	if len(runResp.PendingApprovals) != 2 {
		t.Fatalf("expected 2 pending_approvals on GetAgentRun, got %d", len(runResp.PendingApprovals))
	}

	decide := func(uid, hitlID uuid.UUID, decision string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]string{"decision": decision})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/hitl-requests/"+hitlID.String(), bytes.NewReader(body))
		rc := chi.NewRouteContext()
		rc.URLParams.Add("id", hitlID.String())
		req = req.WithContext(context.WithValue(auth.ContextWithUserID(req.Context(), uid), chi.RouteCtxKey, rc))
		w := httptest.NewRecorder()
		DecideHITL(w, req)
		return w
	}

	// 4. Other user is forbidden from deciding owner's HITL request.
	if w := decide(other.ID, req1.ID, "approve"); w.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for other user, got %d: %s", w.Code, w.Body.String())
	}

	// 5. Owner can approve req1 and reject req2.
	if w := decide(owner.ID, req1.ID, "approve"); w.Code != http.StatusOK {
		t.Fatalf("expected 200 for owner approve, got %d: %s", w.Code, w.Body.String())
	}
	if w := decide(owner.ID, req2.ID, "reject"); w.Code != http.StatusOK {
		t.Fatalf("expected 200 for owner reject, got %d: %s", w.Code, w.Body.String())
	}
}
