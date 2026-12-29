package workspace

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gratia/internal/db"
	"gratia/internal/sandbox/operator"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// fsRuntime is an in-memory docker stand-in: each container has a /workspace blob.
type fsRuntime struct {
	stubRuntime
	n          int
	files      map[string][]byte
	failImport bool
}

func (f *fsRuntime) Create(context.Context, operator.WorkspaceCreateInput) (string, error) {
	f.n++
	id := fmt.Sprintf("rt-%d", f.n)
	f.files[id] = nil
	return id, nil
}
func (f *fsRuntime) Delete(_ context.Context, id string, _ int) error {
	delete(f.files, id)
	return nil
}
func (f *fsRuntime) ExportWorkspaceTar(_ context.Context, id string, _ int64) ([]byte, error) {
	return append([]byte("tar:"), f.files[id]...), nil
}
func (f *fsRuntime) ImportWorkspaceTar(_ context.Context, id string, data []byte) error {
	if f.failImport {
		return fmt.Errorf("import boom")
	}
	f.files[id] = append([]byte(nil), data[len("tar:"):]...)
	return nil
}

func (f *fsRuntime) content(id string) string { return string(f.files[id]) }

func TestPersistence_RestoreOnNewSessionAfterClose(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres unavailable")
	}
	t.Cleanup(pool.Close)
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	q := db.New(pool)

	prevStore := storage.Default()
	storage.SetDefault(storage.NewMapStore())
	t.Cleanup(func() { storage.SetDefault(prevStore) })

	prevSettings, _ := q.GetAgentSandboxSettings(ctx)
	if _, err := q.UpdateAgentSandboxSettings(ctx, []byte(`{"enabled":true,"max_concurrent":50,"max_per_user":50}`)); err != nil {
		t.Fatalf("settings: %v", err)
	}
	t.Cleanup(func() { _, _ = q.UpdateAgentSandboxSettings(context.Background(), prevSettings) })

	user, err := q.CreateUser(ctx, db.CreateUserParams{Email: "persist-" + uuid.NewString()[:8] + "@test.invalid", Name: "P", PasswordHash: "x", Role: "user"})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := q.CreateAgent(ctx, db.CreateAgentParams{Indicator: "persist-" + uuid.NewString()[:8], Name: "Persist", AgentType: "leaf", Enabled: true, ChatMemoryLimit: 5, OrchestrationConfig: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	agent, err = q.SetAgentSandboxConfig(ctx, db.SetAgentSandboxConfigParams{ID: agent.ID, SandboxConfig: []byte(`{"enabled":true,"lifecycle":"persistent","network":{"mode":"none"}}`)})
	if err != nil {
		t.Fatal(err)
	}
	newChat := func() uuid.UUID {
		s, err := q.CreateChatSession(ctx, db.CreateChatSessionParams{UserID: user.ID, AgentID: uuid.NullUUID{UUID: agent.ID, Valid: true}, Title: pgtype.Text{String: "p", Valid: true}, Metadata: []byte("{}")})
		if err != nil {
			t.Fatal(err)
		}
		return s.ID
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = pool.Exec(bg, "DELETE FROM gratia.agent_sandbox_snapshots WHERE agent_id=$1", agent.ID)
		_, _ = pool.Exec(bg, "DELETE FROM gratia.chat_sessions WHERE user_id=$1", user.ID)
		_, _ = pool.Exec(bg, "DELETE FROM gratia.agents WHERE id=$1", agent.ID)
		_, _ = pool.Exec(bg, "DELETE FROM gratia.users WHERE id=$1", user.ID)
	})

	rt := &fsRuntime{stubRuntime: stubRuntime{name: "docker"}, files: map[string][]byte{}}
	m := NewManager(pool, q, rt)

	// Session 1: write a file and close -> snapshot saved.
	chat1 := newChat()
	s1, _, _, err := m.EnsureSession(ctx, chat1, user.ID, agent, nil)
	if err != nil {
		t.Fatalf("session 1: %v", err)
	}
	rt.files[s1.RuntimeID.String] = []byte("marker-v1")
	if err := m.CloseSessionByID(ctx, s1.ID, "user_close"); err != nil {
		t.Fatalf("close 1: %v", err)
	}
	snap, err := m.GetSnapshot(ctx, agent.ID, user.ID)
	if err != nil || snap == nil {
		t.Fatalf("snapshot not saved: %v", err)
	}

	// New chat -> new session must restore the snapshot.
	chat2 := newChat()
	s2, _, _, err := m.EnsureSession(ctx, chat2, user.ID, agent, nil)
	if err != nil {
		t.Fatalf("session 2: %v", err)
	}
	if got := rt.content(s2.RuntimeID.String); got != "marker-v1" {
		t.Fatalf("new session did not restore snapshot, workspace=%q", got)
	}
	var restored int
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM gratia.audit_events WHERE action='agent_sandbox.snapshot_restored' AND resource_id=$1", s2.ID.String()).Scan(&restored)
	if restored != 1 {
		t.Fatalf("expected 1 snapshot_restored audit event, got %d", restored)
	}
	// Reusing the live session must not roll files back to the snapshot.
	rt.files[s2.RuntimeID.String] = []byte("marker-v2")
	s2b, _, _, err := m.EnsureSession(ctx, chat2, user.ID, agent, nil)
	if err != nil || s2b.ID != s2.ID {
		t.Fatalf("reuse: %v", err)
	}
	if got := rt.content(s2.RuntimeID.String); got != "marker-v2" {
		t.Fatalf("reuse overwrote live workspace, got %q", got)
	}
	if err := m.CloseSessionByID(ctx, s2.ID, "user_close"); err != nil {
		t.Fatal(err)
	}

	// Restore failure must not overwrite the good snapshot with an empty workspace.
	rt.failImport = true
	chat3 := newChat()
	if _, _, _, err := m.EnsureSession(ctx, chat3, user.ID, agent, nil); err == nil {
		t.Fatal("expected restore failure to fail session creation")
	}
	rt.failImport = false
	time.Sleep(10 * time.Millisecond)
	chat4 := newChat()
	s4, _, _, err := m.EnsureSession(ctx, chat4, user.ID, agent, nil)
	if err != nil {
		t.Fatalf("session 4: %v", err)
	}
	if got := rt.content(s4.RuntimeID.String); got != "marker-v2" {
		t.Fatalf("snapshot lost after failed restore, workspace=%q", got)
	}
	_ = m.CloseSessionByID(ctx, s4.ID, "user_close")
}
