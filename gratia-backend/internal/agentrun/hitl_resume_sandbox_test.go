package agentrun

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/hitlgate"
	"gratia/internal/runstep"
	"gratia/internal/sandbox/operator"
	"gratia/internal/sandbox/workspace"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type resumeFakeRuntime struct {
	operator.WorkspaceRuntime
	writes []string
	scopes []agents.ToolInvocationScope
	users  []string
}

func (f *resumeFakeRuntime) Enabled() bool       { return true }
func (f *resumeFakeRuntime) RuntimeName() string { return "docker" }
func (f *resumeFakeRuntime) Create(context.Context, operator.WorkspaceCreateInput) (string, error) {
	return "fake-runtime", nil
}
func (f *resumeFakeRuntime) PutFiles(ctx context.Context, in operator.WorkspacePutFilesInput) error {
	scope, _ := agents.ToolInvocationScopeFromContext(ctx)
	user, _ := auth.CurrentUserID(ctx)
	for _, file := range in.Files {
		if file.Path == "fail.txt" {
			return errors.New("fake runtime write failed")
		}
		f.writes = append(f.writes, file.Path+"="+string(file.Content))
	}
	f.scopes = append(f.scopes, scope)
	f.users = append(f.users, user)
	return nil
}

func TestResumeAfterHITLRunsApprovedSandboxTool(t *testing.T) {
	pool := testDBPool(t)
	previousPool := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = previousPool })
	ctx := context.Background()
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatal(err)
	}
	q := db.New(pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	suffix := uuid.NewString()
	owner, err := q.CreateUser(ctx, db.CreateUserParams{Email: "hitl-sandbox-" + suffix + "@test.invalid", Name: "Owner", PasswordHash: "test", Role: "user"})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{
		Indicator: "hitl-sandbox-" + suffix, Name: "HITL Sandbox", AgentType: "leaf",
		SystemPrompt: pgtype.Text{String: "test", Valid: true}, Enabled: true, ChatMemoryLimit: 5, OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.agent_sandbox_sessions WHERE agent_id=$1", agent.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id=$1", owner.ID)
		_, _ = pool.Exec(context.Background(), "DELETE FROM gratia.agents WHERE id=$1", agent.ID)
	})
	exec("UPDATE gratia.agents SET sandbox_config=$2::jsonb, show_execution_steps=true WHERE id=$1", agent.ID, []byte(`{"enabled":true}`))
	sessionID := uuid.New()
	exec("INSERT INTO gratia.chat_sessions (id,user_id,agent_id) VALUES ($1,$2,$3)", sessionID, owner.ID, agent.ID)

	var previousSettings []byte
	if err := pool.QueryRow(ctx, "SELECT agent_sandbox_settings FROM gratia.app_settings LIMIT 1").Scan(&previousSettings); err != nil {
		t.Fatal(err)
	}
	exec("UPDATE gratia.app_settings SET agent_sandbox_settings=$1::jsonb", []byte(`{"enabled":true}`))
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "UPDATE gratia.app_settings SET agent_sandbox_settings=$1", previousSettings)
	})

	fake := &resumeFakeRuntime{}
	prevRuntime := operator.DefaultWorkspace()
	prevManager := workspace.DefaultManager(q)
	operator.SetDefaultWorkspace(fake)
	workspace.SetDefaultManager(workspace.NewManager(pool, q, fake))
	t.Cleanup(func() {
		operator.SetDefaultWorkspace(prevRuntime)
		workspace.SetDefaultManager(prevManager)
	})

	run, err := q.CreateAgentRun(ctx, db.CreateAgentRunParams{AgentID: agent.ID, UserID: owner.ID, Status: "running", Input: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	agent, err = q.GetAgentByID(ctx, agent.ID)
	if err != nil {
		t.Fatal(err)
	}

	park := func(calls []schema.ToolCall, decisions []string, steps []runstep.Step) {
		t.Helper()
		for i, tc := range calls {
			cp, _ := json.Marshal(hitlgate.Checkpoint{ToolCallID: tc.ID, ToolName: tc.Function.Name, Args: json.RawMessage(tc.Function.Arguments), RiskTier: "mutating", SessionID: sessionID.String()})
			exec("INSERT INTO gratia.hitl_requests (agent_id,run_id,tool_name,risk_tier,status,expires_at,checkpoint) VALUES ($1,$2,$3,'mutating',$4,now()+interval '1 hour',$5)", agent.ID, run.ID, tc.Function.Name, decisions[i], cp)
			steps = append(steps, runstep.Step{ID: "tool:" + tc.ID, Kind: "hitl_pending", Status: "running", Tool: tc.Function.Name, Label: "Waiting for approval to run sandbox write file…"})
		}
		steps = append(steps, runstep.Step{ID: "hitl:sandbox_write_file", Kind: "hitl_pending", Status: "running", Tool: "sandbox_write_file", Label: "Esperando confirmación para sandbox write file…"})
		parked := &agents.ToolParkedError{
			BaseHistory: []*schema.Message{{Role: schema.User, Content: "write"}},
			Assistant:   &schema.Message{Role: schema.Assistant, ToolCalls: calls},
		}
		if err := parkRun(ctx, q, run.ID, sessionID, parked, agent, Result{ExecutionSteps: steps}); err != nil {
			t.Fatal(err)
		}
		// The agent has no model, so the continuation after the approved tools fails.
		// The approved action and its trace must already have been persisted.
		if err := ResumeAfterHITL(context.Background(), q, run.ID); err != nil {
			t.Logf("continuation: %v", err)
		}
	}
	call := func(id, path string) schema.ToolCall {
		args, _ := json.Marshal(map[string]any{"path": path, "content": "despues", "overwrite": true})
		return schema.ToolCall{ID: id, Function: schema.FunctionCall{Name: "sandbox_write_file", Arguments: string(args)}}
	}
	park([]schema.ToolCall{call("c1", "a.txt"), call("c2", "rejected.txt"), call("c3", "fail.txt")},
		[]string{"approved", "rejected", "approved"}, nil)
	if len(fake.writes) != 1 || fake.writes[0] != "a.txt=despues" {
		t.Fatalf("writes = %v, want only the approved write", fake.writes)
	}
	got := fake.scopes[0]
	if got.SessionID != sessionID || got.RunID != run.ID || got.AgentID != agent.ID || fake.users[0] != owner.ID.String() {
		t.Fatalf("wrong scope: %+v, user=%s", got, fake.users[0])
	}

	// A second pause is rejected; earlier decisions must stay unchanged.
	park([]schema.ToolCall{call("c4", "a.txt")}, []string{"rejected"}, nil)
	if len(fake.writes) != 1 {
		t.Fatalf("rejected write executed: %v", fake.writes)
	}

	var raw []byte
	if err := pool.QueryRow(ctx, "SELECT trace FROM gratia.agent_run_traces WHERE run_id=$1", run.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var stored persistedRunTrace
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	closed := map[string]string{}
	var failed bool
	for _, st := range stored.ExecutionSteps {
		if st.Kind == "hitl_pending" || st.Status == "running" {
			t.Errorf("step still pending: %+v", st)
		}
		if st.Kind != "tool_error" {
			closed[st.ID] = st.Kind
		}
		if st.Kind == "tool_error" && st.Status == "error" && st.Detail == "fake runtime write failed" {
			failed = true
		}
	}
	for id, want := range map[string]string{"tool:c1": "hitl_approved", "tool:c2": "hitl_rejected", "tool:c3": "hitl_approved", "tool:c4": "hitl_rejected"} {
		if closed[id] != want {
			t.Errorf("%s = %q, want %q", id, closed[id], want)
		}
	}
	if !failed {
		t.Errorf("missing error step: %+v", stored.ExecutionSteps)
	}
}
