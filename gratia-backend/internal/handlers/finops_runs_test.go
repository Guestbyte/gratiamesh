package handlers

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/rbac"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type finopsFixture struct {
	t      *testing.T
	q      *db.Queries
	router *chi.Mux
}

func newFinopsFixture(t *testing.T) *finopsFixture {
	t.Helper()
	initDB(t)
	if err := db.RunMigrations(context.Background()); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	rbac.ResetShared()
	r := chi.NewRouter()
	r.Post("/api/v1/agents", CreateAgent)
	r.Get("/api/v1/agents/{id}", GetAgent)
	r.Put("/api/v1/agents/{id}", UpdateAgent)
	r.Get("/api/v1/metrics/costs", CostMetrics)
	r.Get("/api/v1/agent-runs", ListAgentRuns)
	r.Get("/api/v1/agent-runs/{id}", GetAgentRun)
	r.Get("/api/v1/agent-runs/{id}/trace", GetAgentRunTrace)
	return &finopsFixture{t: t, q: db.New(db.Pool), router: r}
}

func (f *finopsFixture) user(role string) uuid.UUID {
	f.t.Helper()
	ctx := context.Background()
	u, err := f.q.CreateUser(ctx, db.CreateUserParams{Email: "finops-" + uuid.NewString() + "@test.invalid", Name: "FinOps " + role, PasswordHash: "test", Role: "user"})
	if err != nil {
		f.t.Fatal(err)
	}
	f.t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.audit_events WHERE actor_user_id=$1", u.ID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id=$1", u.ID)
		rbac.Shared(db.New(db.Pool)).Invalidate(u.ID)
	})
	if _, err := db.Pool.Exec(ctx, `INSERT INTO gratia.user_roles (user_id, role_id) SELECT $1, id FROM gratia.roles WHERE name=$2 ON CONFLICT DO NOTHING`, u.ID, role); err != nil {
		f.t.Fatal(err)
	}
	rbac.Shared(f.q).Invalidate(u.ID)
	return u.ID
}

func (f *finopsFixture) call(user uuid.UUID, method, path string, body any, want int) map[string]any {
	f.t.Helper()
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
	if user != uuid.Nil {
		req = req.WithContext(auth.ContextWithUserID(req.Context(), user))
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	if rec.Code != want {
		f.t.Fatalf("%s %s: status=%d want=%d body=%s", method, path, rec.Code, want, rec.Body.String())
	}
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func (f *finopsFixture) setPrices(prices map[string]any) {
	f.t.Helper()
	b, _ := json.Marshal(prices)
	if _, err := db.Pool.Exec(context.Background(), `UPDATE gratia.app_settings SET model_prices=$1::jsonb`, string(b)); err != nil {
		f.t.Fatal(err)
	}
}

func TestFinopsUsageCostsAndCostCenterSnapshot(t *testing.T) {
	f := newFinopsFixture(t)
	ctx := context.Background()
	var previous []byte
	if err := db.Pool.QueryRow(ctx, `SELECT model_prices FROM gratia.app_settings LIMIT 1`).Scan(&previous); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `UPDATE gratia.app_settings SET model_prices=$1::jsonb`, string(previous))
	})

	admin := f.user("admin")
	llm := createTestLLM(t, f.q, "finops-"+uuid.NewString()[:8])
	model := "finops-model-" + uuid.NewString()[:8]
	if _, err := db.Pool.Exec(ctx, `UPDATE gratia.llms SET model_name=$2 WHERE id=$1`, llm.ID, model); err != nil {
		t.Fatal(err)
	}
	llm, _ = f.q.GetLLMByID(ctx, llm.ID)
	price := func(in, out float64) map[string]any {
		return map[string]any{"input_usd_per_million_tokens": in, "output_usd_per_million_tokens": out}
	}
	f.setPrices(map[string]any{model: price(2, 10)})

	first := "cc-a-" + uuid.NewString()[:8]
	second := "cc-b-" + uuid.NewString()[:8]
	created := f.call(admin, http.MethodPost, "/api/v1/agents", map[string]any{
		"name": "FinOps " + uuid.NewString()[:8], "agent_type": "leaf", "llm_id": llm.ID.String(),
		"enabled": true, "chat_memory_limit": 10, "cost_center": "  " + first + "  ",
	}, http.StatusCreated)
	agentID := uuid.MustParse(created["id"].(string))
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.agent_runs WHERE agent_id=$1", agentID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.agents WHERE id=$1", agentID)
	})
	if created["cost_center"] != first {
		t.Fatalf("created cost_center=%v", created["cost_center"])
	}
	agent, err := f.q.GetAgentByID(ctx, agentID)
	if err != nil {
		t.Fatal(err)
	}

	run, err := f.q.CreateAgentRun(ctx, db.CreateAgentRunParams{AgentID: agentID, UserID: admin, Status: "completed", Input: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	runCtx, _ := llmgateway.WithUsageAccumulator(ctx)
	llmgateway.CaptureRun(runCtx, run.ID, agent)

	update := func(extra map[string]any) map[string]any {
		body := map[string]any{"name": agent.Name, "agent_type": "leaf", "llm_id": llm.ID.String(), "enabled": true, "chat_memory_limit": 10}
		for k, v := range extra {
			body[k] = v
		}
		return f.call(admin, http.MethodPut, "/api/v1/agents/"+agentID.String(), body, http.StatusOK)
	}
	// Changing the agent during execution must not change the captured snapshot.
	if got := update(map[string]any{"cost_center": second}); got["cost_center"] != second {
		t.Fatalf("updated cost_center=%v", got["cost_center"])
	}
	if got := update(nil); got["cost_center"] != second {
		t.Fatalf("omitted cost_center should be preserved, got %v", got["cost_center"])
	}
	logAgentRunUsage(runCtx, admin, nil, agent, 200, 5, "", "", 1000, 500, activityMetadata{})

	var cost *float64
	var gotRun *uuid.UUID
	var gotCC *string
	if err := db.Pool.QueryRow(ctx, `SELECT cost_estimate::float8, run_id, cost_center FROM gratia.usage_log WHERE user_id=$1`, admin).Scan(&cost, &gotRun, &gotCC); err != nil {
		t.Fatal(err)
	}
	// 1000 * $2/M + 500 * $10/M = $0.007
	if cost == nil || math.Abs(*cost-0.007) > 1e-10 {
		t.Fatalf("cost=%v want 0.007", cost)
	}
	if gotRun == nil || *gotRun != run.ID || gotCC == nil || *gotCC != first {
		t.Fatalf("run=%v cost_center=%v", gotRun, gotCC)
	}

	// Provider-qualified price takes precedence; a new execution uses the new cost center.
	f.setPrices(map[string]any{model: price(2, 10), llm.Provider + "/" + model: price(4, 20)})
	agent, _ = f.q.GetAgentByID(ctx, agentID)
	logAgentRunUsage(ctx, admin, &llm, agent, 200, 5, "", "", 1000, 0, activityMetadata{})
	var secondCost *float64
	if err := db.Pool.QueryRow(ctx, `SELECT cost_estimate::float8 FROM gratia.usage_log WHERE user_id=$1 AND cost_center=$2`, admin, second).Scan(&secondCost); err != nil {
		t.Fatal(err)
	}
	if secondCost == nil || math.Abs(*secondCost-0.004) > 1e-10 {
		t.Fatalf("provider-specific cost=%v want 0.004", secondCost)
	}

	// Responses API usage is persisted; missing price stores NULL without failing.
	f.setPrices(map[string]any{})
	logResponsesUsage(ctx, admin, llm, llm.Name, 200, 10, 10, 1, false, activityMetadata{})
	var unpriced int
	if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM gratia.usage_log WHERE user_id=$1 AND source='responses' AND cost_estimate IS NULL AND cost_center IS NULL AND run_id IS NULL`, admin).Scan(&unpriced); err != nil {
		t.Fatal(err)
	}
	if unpriced != 1 {
		t.Fatalf("unpriced responses rows=%d want 1", unpriced)
	}
	all := f.call(admin, http.MethodGet, "/api/v1/metrics/costs", nil, http.StatusOK)
	if all["model_prices_configured"] != false {
		t.Fatalf("model_prices_configured=%v", all["model_prices_configured"])
	}

	f.setPrices(map[string]any{model: price(2, 10)})
	logAgentRunUsage(ctx, admin, &llm, agent, 200, 5, "", "", 0, 0, activityMetadata{})
	// Add an unpriced row to the first cost center to verify partial totals.
	if _, err := db.Pool.Exec(ctx, `INSERT INTO gratia.usage_log (user_id, model, operation, tokens_in, tokens_out, source, agent_id, cost_center, run_id)
		VALUES ($1,$2,'chat',1,1,'agent',$3,$4,$5)`, admin, model, agentID, first, run.ID); err != nil {
		t.Fatal(err)
	}

	m := f.call(admin, http.MethodGet, "/api/v1/metrics/costs?days=1&cost_center="+url.QueryEscape(first), nil, http.StatusOK)
	if m["model_prices_configured"] != true {
		t.Fatalf("expected configured prices: %v", m)
	}
	total := m["total"].(map[string]any)
	if math.Abs(total["cost_estimate"].(float64)-0.007) > 1e-10 || total["requests"].(float64) != 2 || total["unpriced_requests"].(float64) != 1 {
		t.Fatalf("total=%v", total)
	}
	for dim, want := range map[string]string{
		"by_agent": agentID.String(), "by_user": admin.String(), "by_model": model,
		"by_cost_center": first, "by_run": run.ID.String(),
	} {
		rows, _ := m[dim].([]any)
		if len(rows) != 1 {
			t.Fatalf("%s=%v", dim, m[dim])
		}
		row := rows[0].(map[string]any)
		if row["key"] != want || math.Abs(row["cost_estimate"].(float64)-0.007) > 1e-10 {
			t.Fatalf("%s row=%v want key %s", dim, row, want)
		}
	}
	f.call(admin, http.MethodGet, "/api/v1/metrics/costs?days=0", nil, http.StatusBadRequest)

	list := f.call(admin, http.MethodGet, "/api/v1/agent-runs?cost_center="+url.QueryEscape(first), nil, http.StatusOK)
	items := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("runs=%v", list)
	}
	item := items[0].(map[string]any)
	if item["cost_center"] != first || math.Abs(item["cost_estimate"].(float64)-0.007) > 1e-10 {
		t.Fatalf("run item=%v", item)
	}

	if got := update(map[string]any{"cost_center": ""}); got["cost_center"] != "" {
		t.Fatalf("cost_center not cleared: %v", got["cost_center"])
	}
	f.call(admin, http.MethodPut, "/api/v1/agents/"+agentID.String(), map[string]any{
		"name": agent.Name, "agent_type": "leaf", "cost_center": strings.Repeat("x", 101),
	}, http.StatusBadRequest)
}

func TestAgentRunsReadAllIsAuditedAndFailClosed(t *testing.T) {
	f := newFinopsFixture(t)
	ctx := context.Background()
	owner := f.user("operator")
	operator := f.user("operator")
	admin := f.user("admin")
	super := f.user("superadmin")

	var granted []string
	rows, err := db.Pool.Query(ctx, `SELECT r.name FROM gratia.roles r
		JOIN gratia.role_permissions rp ON rp.role_id=r.id
		JOIN gratia.permissions p ON p.id=rp.permission_id
		WHERE p.code='runs.read_all' AND r.is_system ORDER BY r.name`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		granted = append(granted, name)
	}
	rows.Close()
	if strings.Join(granted, ",") != "admin,superadmin" {
		t.Fatalf("runs.read_all granted to %v", granted)
	}

	agent, err := f.q.CreateAgent(ctx, db.CreateAgentParams{Indicator: "readall-" + uuid.NewString()[:8], Name: "Read all", AgentType: "leaf", Enabled: true, ChatMemoryLimit: 5})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.agent_runs WHERE agent_id=$1", agent.ID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.agents WHERE id=$1", agent.ID)
	})
	run, err := f.q.CreateAgentRun(ctx, db.CreateAgentRunParams{AgentID: agent.ID, UserID: owner, Status: "completed", Input: []byte(`{"message":"secret prompt"}`)})
	if err != nil {
		t.Fatal(err)
	}
	own, err := f.q.CreateAgentRun(ctx, db.CreateAgentRunParams{AgentID: agent.ID, UserID: operator, Status: "completed", Input: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}

	base := "/api/v1/agent-runs/" + run.ID.String()
	listPath := "/api/v1/agent-runs?agent_id=" + agent.ID.String()
	auditCount := func() int {
		var n int
		if err := db.Pool.QueryRow(ctx, `SELECT count(*) FROM gratia.audit_events WHERE resource_type='agent_run' AND resource_id=$1`, run.ID.String()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	for _, role := range []string{"operator", "developer", "analyst", "readonly"} {
		u := operator
		if role != "operator" {
			u = f.user(role)
		}
		list := f.call(u, http.MethodGet, listPath, nil, http.StatusOK)
		for _, it := range list["items"].([]any) {
			if it.(map[string]any)["user_id"] != u.String() {
				t.Fatalf("%s saw another user's run: %v", role, it)
			}
		}
		if list["can_read_all"] != false {
			t.Fatalf("%s can_read_all=%v", role, list["can_read_all"])
		}
		f.call(u, http.MethodGet, "/api/v1/agent-runs?user_id="+owner.String(), nil, http.StatusNotFound)
		f.call(u, http.MethodGet, base, nil, http.StatusNotFound)
		f.call(u, http.MethodGet, base+"/trace", nil, http.StatusNotFound)
	}
	f.call(operator, http.MethodGet, "/api/v1/agent-runs/"+own.ID.String(), nil, http.StatusOK)
	f.call(uuid.Nil, http.MethodGet, base, nil, http.StatusUnauthorized)
	f.call(uuid.Nil, http.MethodGet, base+"/trace", nil, http.StatusUnauthorized)
	f.call(uuid.Nil, http.MethodGet, "/api/v1/agent-runs", nil, http.StatusUnauthorized)
	f.call(owner, http.MethodGet, base, nil, http.StatusOK)
	f.call(owner, http.MethodGet, base+"/trace", nil, http.StatusOK)
	if n := auditCount(); n != 0 {
		t.Fatalf("unexpected audit events=%d", n)
	}

	for _, u := range []uuid.UUID{admin, super} {
		list := f.call(u, http.MethodGet, listPath, nil, http.StatusOK)
		if list["total"].(float64) != 2 || list["can_read_all"] != true {
			t.Fatalf("admin list=%v", list)
		}
		filtered := f.call(u, http.MethodGet, listPath+"&user_id="+owner.String(), nil, http.StatusOK)
		if filtered["total"].(float64) != 1 {
			t.Fatalf("filtered list=%v", filtered)
		}
		mine := f.call(u, http.MethodGet, listPath+"&mine=true", nil, http.StatusOK)
		if mine["total"].(float64) != 0 {
			t.Fatalf("mine list=%v", mine)
		}
	}
	f.call(admin, http.MethodGet, base, nil, http.StatusOK)
	f.call(admin, http.MethodGet, base+"/trace", nil, http.StatusOK)
	if n := auditCount(); n != 2 {
		t.Fatalf("audit events=%d want 2", n)
	}
	for _, action := range []string{"agent_run.read_other", "agent_run.trace.read_other"} {
		var detail string
		if err := db.Pool.QueryRow(ctx, `SELECT detail::text FROM gratia.audit_events WHERE actor_user_id=$1 AND action=$2 AND resource_id=$3`, admin, action, run.ID.String()).Scan(&detail); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		var d map[string]any
		_ = json.Unmarshal([]byte(detail), &d)
		if d["run_id"] != run.ID.String() || d["target_user_id"] != owner.String() || strings.Contains(detail, "secret prompt") {
			t.Fatalf("%s detail=%s", action, detail)
		}
	}

	req := httptest.NewRequest(http.MethodGet, base+"/trace", nil)
	scoped := auth.ContextWithScopes(auth.ContextWithUserID(req.Context(), admin), []string{"dp:read"})
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req.WithContext(scoped))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("scoped admin token status=%d want 404", rec.Code)
	}
}
