package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestDeleteLLMWithPlaygroundSessions(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	q := db.New(db.Pool)
	suffix := uuid.NewString()[:8]

	user, err := q.CreateUser(ctx, db.CreateUserParams{Email: "llm-delete-" + suffix + "@test.invalid", Name: "LLM Delete", PasswordHash: "x", Role: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	llm, err := q.CreateLLM(ctx, db.CreateLLMParams{Name: "delete-llm-" + suffix, Provider: "openai", ModelName: "gpt-4o", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	other, err := q.CreateLLM(ctx, db.CreateLLMParams{Name: "other-llm-" + suffix, Provider: "openai", ModelName: "gpt-4o", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c := context.Background()
		for _, step := range []struct {
			sql string
			arg any
		}{
			{"DELETE FROM gratia.data_agents WHERE indicator = $1", "delete-data-" + suffix},
			{"DELETE FROM gratia.agents WHERE sponsor_id = $1", user.ID},
			{"DELETE FROM gratia.users WHERE id = $1", user.ID},
			{"DELETE FROM gratia.llms WHERE id = $1", llm.ID},
			{"DELETE FROM gratia.llms WHERE id = $1", other.ID},
		} {
			if _, err := db.Pool.Exec(c, step.sql, step.arg); err != nil {
				t.Logf("cleanup: %v", err)
			}
		}
	})

	insert := func(sql string, args ...any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := db.Pool.QueryRow(ctx, sql, args...).Scan(&id); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		return id
	}
	count := func(table string, id uuid.UUID) int {
		t.Helper()
		var n int
		if err := db.Pool.QueryRow(ctx, "SELECT count(*) FROM gratia."+table+" WHERE id = $1", id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	del := func() *httptest.ResponseRecorder {
		r := chi.NewRouter()
		r.Delete("/api/v1/llm/{id}", DeleteLLM)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/llm/"+llm.ID.String(), nil))
		return w
	}

	agent := insert("INSERT INTO gratia.agents (indicator, name, sponsor_id) VALUES ($1, $1, $2) RETURNING id", "delete-agent-"+suffix, user.ID)
	playground := insert("INSERT INTO gratia.chat_sessions (user_id, llm_id) VALUES ($1, $2) RETURNING id", user.ID, llm.ID)
	agentSession := insert("INSERT INTO gratia.chat_sessions (user_id, agent_id, llm_id) VALUES ($1, $2, $3) RETURNING id", user.ID, agent, llm.ID)
	otherSession := insert("INSERT INTO gratia.chat_sessions (user_id, llm_id) VALUES ($1, $2) RETURNING id", user.ID, other.ID)
	msg := "INSERT INTO gratia.chat_messages (session_id, ord, role, content) VALUES ($1, 0, 'user', 'hello') RETURNING id"
	playgroundMsg := insert(msg, playground)
	agentMsg := insert(msg, agentSession)
	otherMsg := insert(msg, otherSession)

	// A restricted reference must leave every session and message intact.
	blocker := insert("INSERT INTO gratia.data_agents (name, indicator, source_type, llm_id) VALUES ($1, $1, 'csv', $2) RETURNING id", "delete-data-"+suffix, llm.ID)
	if w := del(); w.Code == http.StatusNoContent {
		t.Fatal("expected deletion to fail while a data agent uses the LLM")
	}
	if count("llms", llm.ID) != 1 || count("chat_sessions", playground) != 1 || count("chat_messages", playgroundMsg) != 1 {
		t.Fatal("failed deletion removed the LLM or its playground session")
	}
	if _, err := db.Pool.Exec(ctx, "DELETE FROM gratia.data_agents WHERE id = $1", blocker); err != nil {
		t.Fatal(err)
	}

	if w := del(); w.Code != http.StatusNoContent {
		t.Fatalf("delete LLM: got %d, want 204: %s", w.Code, w.Body.String())
	}
	if count("llms", llm.ID) != 0 || count("chat_sessions", playground) != 0 || count("chat_messages", playgroundMsg) != 0 {
		t.Fatal("LLM or playground session/message still exists")
	}
	if count("chat_sessions", agentSession) != 1 || count("chat_messages", agentMsg) != 1 ||
		count("chat_sessions", otherSession) != 1 || count("chat_messages", otherMsg) != 1 || count("llms", other.ID) != 1 {
		t.Fatal("deletion removed an agent session or another LLM's data")
	}
	var llmNull bool
	if err := db.Pool.QueryRow(ctx, "SELECT llm_id IS NULL FROM gratia.chat_sessions WHERE id = $1", agentSession).Scan(&llmNull); err != nil {
		t.Fatal(err)
	}
	if !llmNull {
		t.Fatal("agent session still references deleted LLM")
	}
}
