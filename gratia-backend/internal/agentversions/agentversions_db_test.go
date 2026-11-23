package agentversions

import (
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Integration tests (need PostgreSQL on :5432 via DATABASE_URL). They skip
// when the DB is unreachable, mirroring handlers/agents_test.go.

func setupPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := db.Pool
	if pool == nil {
		url := testDatabaseURL()
		if url == "" {
			t.Skip("postgres unavailable: DATABASE_URL not set")
		}
		var cerr error
		pool, cerr = pgxpool.New(testCtx(t), url)
		if cerr != nil {
			t.Skipf("postgres unavailable: %v", cerr)
		}
		if perr := pool.Ping(testCtx(t)); perr != nil {
			pool.Close()
			t.Skipf("postgres unavailable: %v", perr)
		}
		t.Cleanup(func() { pool.Close() })
	}
	return pool
}

func testDatabaseURL() string {
	url := osGetenv("DATABASE_URL")
	if url == "" {
		return "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
	}
	return url
}

func createTestAgent(t *testing.T, pool *pgxpool.Pool) db.GratiaAgent {
	t.Helper()
	q := db.New(pool)
	indicator := "vtest-" + uuid.NewString()[:8]
	agent, err := q.CreateAgent(testCtx(t), db.CreateAgentParams{
		Indicator:    indicator,
		Name:         "Versioning Test Agent",
		AgentType:    "leaf",
		Enabled:      true,
		SystemPrompt: pgtype.Text{String: "v1 prompt", Valid: true},
		KnowledgeIds: []uuid.UUID{},
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	t.Cleanup(func() {
		_ = q.DeleteAgent(testCtx(t), agent.ID)
	})
	if _, err := q.CreateAgentVersion(testCtx(t), db.CreateAgentVersionParams{
		AgentID:        agent.ID,
		VersionNumber:  1,
		ConfigSnapshot: Marshal(SnapshotFromAgent(agent)),
		Source:         SourceCreate,
	}); err != nil {
		t.Fatalf("create v1: %v", err)
	}
	return agent
}

func TestPublishDraftCreatesNextVersion(t *testing.T) {
	pool := setupPool(t)
	q := db.New(pool)
	agent := createTestAgent(t, pool)

	// Save a draft changing the prompt.
	draft := SnapshotFromAgent(agent)
	newPrompt := "draft prompt"
	draft.SystemPrompt = &newPrompt
	if _, err := SaveDraft(testCtx(t), q, agent.ID, draft, uuid.NullUUID{}); err != nil {
		t.Fatalf("save draft: %v", err)
	}

	res, err := Publish(testCtx(t), pool, agent.ID, PublishOpts{})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if res.Version.VersionNumber != 2 {
		t.Fatalf("expected v2, got v%d", res.Version.VersionNumber)
	}
	if res.Version.Source != SourcePublish {
		t.Fatalf("expected source publish, got %s", res.Version.Source)
	}
	if res.Agent.SystemPrompt.String != "draft prompt" {
		t.Fatalf("live prompt not applied: %q", res.Agent.SystemPrompt.String)
	}
	if res.Agent.LiveVersionNumber != 2 {
		t.Fatalf("live_version_number = %d", res.Agent.LiveVersionNumber)
	}
	// Draft must be cleared after publish.
	fresh, ferr := q.GetAgentByID(testCtx(t), agent.ID)
	if ferr != nil {
		t.Fatal(ferr)
	}
	if len(fresh.DraftConfig) != 0 {
		t.Fatal("draft should be cleared after publish")
	}
}

func TestPublishWithoutDraftConflicts(t *testing.T) {
	pool := setupPool(t)
	_ = pool
	agent := createTestAgent(t, pool)

	if _, err := Publish(testCtx(t), pool, agent.ID, PublishOpts{}); err != ErrNoPending {
		t.Fatalf("expected ErrNoPending, got %v", err)
	}
}

func TestRestoreCreatesNextVersion(t *testing.T) {
	pool := setupPool(t)
	q := db.New(pool)
	agent := createTestAgent(t, pool)

	// Publish v2 with a new prompt.
	draft := SnapshotFromAgent(agent)
	prompt2 := "v2 prompt"
	draft.SystemPrompt = &prompt2
	if _, err := SaveDraft(testCtx(t), q, agent.ID, draft, uuid.NullUUID{}); err != nil {
		t.Fatalf("save draft: %v", err)
	}
	if _, err := Publish(testCtx(t), pool, agent.ID, PublishOpts{}); err != nil {
		t.Fatalf("publish v2: %v", err)
	}

	// Restore v1 → creates v3 with v1's prompt.
	res, err := Restore(testCtx(t), pool, agent.ID, 1, PublishOpts{})
	if err != nil {
		t.Fatalf("restore v1: %v", err)
	}
	if res.Version.VersionNumber != 3 {
		t.Fatalf("expected v3 after restore, got v%d", res.Version.VersionNumber)
	}
	if res.Version.Source != SourceRestore {
		t.Fatalf("expected source restore, got %s", res.Version.Source)
	}
	if res.Agent.SystemPrompt.String != "v1 prompt" {
		t.Fatalf("restore did not apply v1 prompt: %q", res.Agent.SystemPrompt.String)
	}
	// v2 snapshot stays untouched in history.
	v2, verr := GetVersion(testCtx(t), q, agent.ID, 2)
	if verr != nil {
		t.Fatal(verr)
	}
	snap, _ := SnapshotFromDraft(v2.ConfigSnapshot)
	if snap.SystemPrompt == nil || *snap.SystemPrompt != "v2 prompt" {
		t.Fatalf("v2 snapshot mutated: %+v", snap.SystemPrompt)
	}
}

func TestRestoreSameVersionConflicts(t *testing.T) {
	pool := setupPool(t)
	_ = pool
	agent := createTestAgent(t, pool)

	if _, err := Restore(testCtx(t), pool, agent.ID, agent.LiveVersionNumber, PublishOpts{}); err != ErrAlreadyLive {
		t.Fatalf("expected ErrAlreadyLive, got %v", err)
	}
}

func TestRestoreMissingVersionNotFound(t *testing.T) {
	pool := setupPool(t)
	agent := createTestAgent(t, pool)

	if _, err := Restore(testCtx(t), pool, agent.ID, 99, PublishOpts{}); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestLegacyUpdateRewritesCurrentSnapshot(t *testing.T) {
	pool := setupPool(t)
	q := db.New(pool)
	agent := createTestAgent(t, pool)

	// Simulate a direct update path: mutate live row + rewrite snapshot.
	agent.SystemPrompt.Valid = true
	agent.SystemPrompt.String = "directly updated"
	LegacyUpdate(testCtx(t), q, agent)

	v, err := GetVersion(testCtx(t), q, agent.ID, agent.LiveVersionNumber)
	if err != nil {
		t.Fatal(err)
	}
	snap, ok := SnapshotFromDraft(v.ConfigSnapshot)
	if !ok {
		t.Fatal("snapshot unreadable")
	}
	if snap.SystemPrompt == nil || *snap.SystemPrompt != "directly updated" {
		t.Fatalf("legacy snapshot not rewritten: %+v", snap.SystemPrompt)
	}
}

func TestSnapshotFromAgentRoundTripDB(t *testing.T) {
	pool := setupPool(t)
	q := db.New(pool)
	agent := createTestAgent(t, pool)

	v1, err := GetVersion(testCtx(t), q, agent.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	snap, ok := SnapshotFromDraft(v1.ConfigSnapshot)
	if !ok {
		t.Fatal("v1 snapshot unreadable")
	}
	if snap.Name != agent.Name || snap.ChatMemoryLimit != int(agent.ChatMemoryLimit) {
		t.Fatalf("v1 snapshot mismatch: name=%q mem=%d", snap.Name, snap.ChatMemoryLimit)
	}
}
