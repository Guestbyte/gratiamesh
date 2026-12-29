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
	"gratia/internal/rbac"

	"github.com/google/uuid"
)

func TestCreateAgentInvalidSandboxLeavesNoRow(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	q := db.New(db.Pool)
	admin, err := q.CreateUser(ctx, db.CreateUserParams{Email: "gm89-" + uuid.NewString()[:8] + "@test.invalid", Name: "GM89", PasswordHash: "x", Role: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, "INSERT INTO gratia.user_roles (user_id, role_id) SELECT $1, id FROM gratia.roles WHERE name='admin' ON CONFLICT DO NOTHING", admin.ID); err != nil {
		t.Fatal(err)
	}
	llm, err := q.CreateLLM(ctx, db.CreateLLMParams{Name: "gm89-llm-" + uuid.NewString()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	prevSettings, _ := q.GetAgentSandboxSettings(ctx)
	if _, err := q.UpdateAgentSandboxSettings(ctx, []byte(`{"enabled":true,"internet_enabled":true}`)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = q.UpdateAgentSandboxSettings(context.Background(), prevSettings)
		_ = q.DeleteLLM(context.Background(), llm.ID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id=$1", admin.ID)
	})

	kb, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{Name: "gm89-kb-" + uuid.NewString()[:8], Slug: "gm89-kb-" + uuid.NewString()[:8]})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = q.DeleteKnowledge(context.Background(), kb.ID) })

	cases := []struct {
		name string
		body map[string]any
	}{
		{"invalid network mode", map[string]any{"sandbox_config": map[string]any{"enabled": true, "network": map[string]any{"mode": "off"}}}},
		{"internet plus knowledge", map[string]any{"knowledge_ids": []string{kb.ID.String()}, "sandbox_config": map[string]any{"enabled": true, "network": map[string]any{"mode": "internet"}}}},
	}
	rbac.ResetShared()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name := "gm89-reject-" + uuid.NewString()[:8]
			tc.body["name"] = name
			tc.body["agent_type"] = "leaf"
			tc.body["llm_id"] = llm.ID.String()
			raw, _ := json.Marshal(tc.body)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/agents", bytes.NewReader(raw))
			req = req.WithContext(auth.ContextWithUserID(req.Context(), admin.ID))
			w := httptest.NewRecorder()
			newAgentRouter().ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
			}
			var n int
			if err := db.Pool.QueryRow(ctx, "SELECT count(*) FROM gratia.agents WHERE name=$1", name).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 0 {
				_, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.agents WHERE name=$1", name)
				t.Fatalf("rejected create left %d agent row(s)", n)
			}
		})
	}
}

func TestCreateGraphKnowledgeHonorsGraphWriteEnabled(t *testing.T) {
	initDB(t)
	if err := db.RunMigrations(context.Background()); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	for _, want := range []bool{true, false} {
		raw, _ := json.Marshal(map[string]any{"name": "gm89-graph-" + uuid.NewString()[:8], "source_type": "graph", "graph_write_enabled": want})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/", bytes.NewReader(raw))
		w := httptest.NewRecorder()
		graphRouter().ServeHTTP(w, req)
		if w.Code != http.StatusCreated {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		var k db.GratiaKnowledge
		if err := json.Unmarshal(w.Body.Bytes(), &k); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = db.New(db.Pool).DeleteKnowledge(context.Background(), k.ID) })
		stored, err := db.New(db.Pool).GetKnowledgeByID(context.Background(), k.ID)
		if err != nil {
			t.Fatal(err)
		}
		if k.GraphWriteEnabled != want || stored.GraphWriteEnabled != want {
			t.Fatalf("graph_write_enabled: want %v, response=%v stored=%v", want, k.GraphWriteEnabled, stored.GraphWriteEnabled)
		}
	}
}

func TestUpdateAgentInvalidSandboxLeavesRowUnchanged(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	q := db.New(db.Pool)
	admin, err := q.CreateUser(ctx, db.CreateUserParams{Email: "gm97-upd-" + uuid.NewString()[:8] + "@test.invalid", Name: "GM97", PasswordHash: "x", Role: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx, "INSERT INTO gratia.user_roles (user_id, role_id) SELECT $1, id FROM gratia.roles WHERE name='admin' ON CONFLICT DO NOTHING", admin.ID); err != nil {
		t.Fatal(err)
	}
	llm, err := q.CreateLLM(ctx, db.CreateLLMParams{Name: "gm97-llm-" + uuid.NewString()[:8], Provider: "openai", ModelName: "gpt-4o", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	prevSettings, _ := q.GetAgentSandboxSettings(ctx)
	if _, err := q.UpdateAgentSandboxSettings(ctx, []byte(`{"enabled":true,"internet_enabled":true}`)); err != nil {
		t.Fatal(err)
	}
	kb, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{Name: "gm97-kb-" + uuid.NewString()[:8], Slug: "gm97-kb-" + uuid.NewString()[:8]})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = q.UpdateAgentSandboxSettings(context.Background(), prevSettings)
		_, _ = q.DeleteKnowledge(context.Background(), kb.ID)
		_ = q.DeleteLLM(context.Background(), llm.ID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id=$1", admin.ID)
	})

	rbac.ResetShared()
	origName := "gm97-orig-" + uuid.NewString()[:8]
	createRaw, _ := json.Marshal(map[string]any{
		"name":       origName,
		"agent_type": "leaf",
		"llm_id":     llm.ID.String(),
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agents", bytes.NewReader(createRaw))
	req = req.WithContext(auth.ContextWithUserID(req.Context(), admin.ID))
	w := httptest.NewRecorder()
	newAgentRouter().ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	agentID, _ := uuid.Parse(created.ID)
	t.Cleanup(func() { _, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.agents WHERE id=$1", agentID) })

	// Attempt PUT with changed name + cost_center + invalid sandbox_config -> 400 and NO partial writes
	badPut, _ := json.Marshal(map[string]any{
		"name":          origName + "-mutated",
		"agent_type":    "leaf",
		"llm_id":        llm.ID.String(),
		"cost_center":   "should-not-persist",
		"knowledge_ids": []string{kb.ID.String()},
		"sandbox_config": map[string]any{
			"enabled": true,
			"network": map[string]any{"mode": "internet"},
		},
	})
	req = httptest.NewRequest(http.MethodPut, "/api/v1/agents/"+agentID.String(), bytes.NewReader(badPut))
	req = req.WithContext(auth.ContextWithUserID(req.Context(), admin.ID))
	w = httptest.NewRecorder()
	newAgentRouter().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", w.Code, w.Body.String())
	}

	got, err := q.GetAgentByID(ctx, agentID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != origName {
		t.Fatalf("partial write leaked: name changed to %q (want %q)", got.Name, origName)
	}
	if got.CostCenter != "" {
		t.Fatalf("partial write leaked: cost_center=%q (want empty)", got.CostCenter)
	}
	if len(got.KnowledgeIds) != 0 {
		t.Fatalf("partial write leaked: knowledge_ids=%v (want empty)", got.KnowledgeIds)
	}
}
