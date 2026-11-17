package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestUpsertChatMessageFeedback(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	q := db.New(db.Pool)

	user, err := q.CreateUser(ctx, db.CreateUserParams{
		Email:        "fb-" + uuid.NewString()[:8] + "@test.invalid",
		Name:         "Feedback User",
		PasswordHash: "test",
		Role:         "user",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{
		Indicator:           "fb-" + uuid.NewString()[:8],
		Name:                "FB Agent",
		AgentType:           "leaf",
		SystemPrompt:        pgtype.Text{String: "test", Valid: true},
		Enabled:             true,
		ChatMemoryLimit:     5,
		OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.feedback WHERE user_id=$1", user.ID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.chat_messages WHERE session_id IN (SELECT id FROM gratia.chat_sessions WHERE user_id=$1)", user.ID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.chat_sessions WHERE user_id=$1", user.ID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.agents WHERE id=$1", agent.ID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id=$1", user.ID)
	})

	session, err := q.CreateChatSession(ctx, db.CreateChatSessionParams{
		UserID:   user.ID,
		AgentID:  uuid.NullUUID{UUID: agent.ID, Valid: true},
		Title:    pgtype.Text{String: "fb", Valid: true},
		Metadata: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}

	msg, err := q.InsertChatMessage(ctx, db.InsertChatMessageParams{
		SessionID: session.ID,
		Ord:       1,
		Role:      "assistant",
		Content:   "hello",
	})
	if err != nil {
		t.Fatalf("insert message: %v", err)
	}

	body, _ := json.Marshal(map[string]any{"rating": 1})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/messages/"+msg.ID.String()+"/feedback", bytes.NewReader(body))
	req = req.WithContext(auth.ContextWithUserID(ctx, user.ID))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("msgId", msg.ID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))

	rr := httptest.NewRecorder()
	UpsertChatMessageFeedback(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["rating"] != float64(1) {
		t.Fatalf("rating=%v want 1", resp["rating"])
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/chat/messages/"+msg.ID.String()+"/feedback", bytes.NewReader([]byte(`{}`)))
	req2 = req2.WithContext(auth.ContextWithUserID(ctx, user.ID))
	rctx2 := chi.NewRouteContext()
	rctx2.URLParams.Add("msgId", msg.ID.String())
	req2 = req2.WithContext(context.WithValue(req2.Context(), chi.RouteCtxKey, rctx2))
	rr2 := httptest.NewRecorder()
	UpsertChatMessageFeedback(rr2, req2)
	if rr2.Code != http.StatusOK {
		t.Fatalf("clear status=%d body=%s", rr2.Code, rr2.Body.String())
	}
}
