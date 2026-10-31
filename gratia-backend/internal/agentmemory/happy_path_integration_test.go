//go:build integration

package agentmemory

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"gratia/internal/agents"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestMemoryHappyPathTwoAgents validates the product path: sync + runtime tools (A writes, B reads).
func TestMemoryHappyPathTwoAgents(t *testing.T) {
	if os.Getenv("AI_MEMORY_ROOT_TOKEN") == "" || os.Getenv("GRATIA_AI_MEMORY_DOCKER_CONTAINER") == "" {
		t.Skip("AI_MEMORY_ROOT_TOKEN and GRATIA_AI_MEMORY_DOCKER_CONTAINER required")
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia,public"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("connect: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("ping: %v", err)
	}
	defer pool.Close()
	db.Pool = pool
	q := db.New(pool)

	runID := uuid.New().String()[:8]
	slug := "int-happy-" + runID
	project := "memory-" + slug

	if err := PatchMemoryConfig(ctx, q, RuntimeConfig{
		Enabled:         true,
		BackendURL:      strings.TrimSuffix(os.Getenv("GRATIA_AI_MEMORY_URL"), "/"),
		DockerContainer: os.Getenv("GRATIA_AI_MEMORY_DOCKER_CONTAINER"),
	}, os.Getenv("AI_MEMORY_ROOT_TOKEN")); err != nil {
		t.Fatalf("patch config: %v", err)
	}

	mem, err := q.CreateAgentMemory(ctx, db.CreateAgentMemoryParams{
		Slug:              slug,
		Name:              "Integration happy " + runID,
		Description:       "A writes ACME fact; B reads",
		WriteBudgetPerRun: 5,
		BackendProject:    pgtype.Text{String: project, Valid: true},
	})
	if err != nil {
		t.Fatalf("create memory: %v", err)
	}

	indA := "mem-w-" + runID
	indB := "mem-r-" + runID
	agentA, err := q.CreateAgent(ctx, db.CreateAgentParams{
		Indicator:       indA,
		Name:            "mem-write-" + runID,
		AgentType:       "leaf",
		Enabled:         true,
		ChatMemoryLimit: 20,
	})
	if err != nil {
		t.Fatalf("agent A: %v", err)
	}
	agentB, err := q.CreateAgent(ctx, db.CreateAgentParams{
		Indicator:       indB,
		Name:            "mem-read-" + runID,
		AgentType:       "leaf",
		Enabled:         true,
		ChatMemoryLimit: 20,
	})
	if err != nil {
		t.Fatalf("agent B: %v", err)
	}

	if err := q.UpsertAgentMemoryMember(ctx, db.UpsertAgentMemoryMemberParams{
		MemoryID: mem.ID, AgentID: agentA.ID, Access: "write",
	}); err != nil {
		t.Fatalf("member A: %v", err)
	}
	if err := q.UpsertAgentMemoryMember(ctx, db.UpsertAgentMemoryMemberParams{
		MemoryID: mem.ID, AgentID: agentB.ID, Access: "read",
	}); err != nil {
		t.Fatalf("member B: %v", err)
	}

	if err := SyncMemory(ctx, q, mem.ID); err != nil {
		t.Fatalf("sync: %v", err)
	}
	got, err := q.GetAgentMemoryByID(ctx, mem.ID)
	if err != nil {
		t.Fatalf("get memory: %v", err)
	}
	if got.Status != "ready" {
		t.Fatalf("memory status=%q last_error=%v", got.Status, got.LastError)
	}

	toolsA, err := ToolsForAgent(ctx, q, agentA.ID)
	if err != nil || len(toolsA) == 0 {
		t.Fatalf("tools A: err=%v len=%d", err, len(toolsA))
	}
	writeTool := toolByPrefix(toolsA, "memory_write_page__"+slug)
	if writeTool == nil {
		t.Fatalf("missing write tool for slug %s", slug)
	}
	writeArgs, _ := json.Marshal(map[string]string{
		"path": "notes/acme.md",
		"body": "ACME prefers quarterly billing (happy path).",
	})
	out, err := writeTool.Run(ctx, writeArgs)
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if out == "" {
		t.Fatal("empty write result")
	}

	toolsB, err := ToolsForAgent(ctx, q, agentB.ID)
	if err != nil || len(toolsB) == 0 {
		t.Fatalf("tools B: err=%v len=%d", err, len(toolsB))
	}
	for _, tb := range toolsB {
		n := tb.Name
		if strings.Contains(n, "memory_write_page") || strings.Contains(n, "memory_message_send") || strings.Contains(n, "memory_message_pop") {
			t.Fatalf("read agent must not get write tool %q", n)
		}
	}
	queryTool := toolByPrefix(toolsB, "memory_query__"+slug)
	if queryTool == nil {
		t.Fatalf("missing query tool for slug %s", slug)
	}
	queryArgs, _ := json.Marshal(map[string]string{"query": "ACME billing"})
	readOut, err := queryTool.Run(ctx, queryArgs)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	low := strings.ToLower(readOut)
	if !strings.Contains(low, "acme") && !strings.Contains(low, "quarterly") {
		t.Fatalf("B did not read shared fact: %q", readOut)
	}

	t.Cleanup(func() {
		_ = q.DeleteAgentMemory(ctx, mem.ID)
		_ = q.DeleteAgent(ctx, agentA.ID)
		_ = q.DeleteAgent(ctx, agentB.ID)
	})
}

func toolByPrefix(tools []agents.Tool, prefix string) *agents.Tool {
	for i := range tools {
		if strings.HasPrefix(tools[i].Name, prefix) {
			return &tools[i]
		}
	}
	return nil
}
