package tools

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"gratia/internal/agents"
	"gratia/internal/db"
	"gratia/internal/graphsvc"
	"gratia/internal/repository/graphrepo"
	"gratia/internal/slugutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestGraphTools_writeDisabledOmitsMutate(t *testing.T) {
	pool := graphTestPool(t)
	repo := graphrepo.New(pool)
	tools := GraphTools(GraphToolDeps{
		WriteGraph: false,
		Repo:       repo,
		GraphIDs:   []uuid.UUID{uuid.New()},
	})
	if len(tools) != 4 {
		t.Fatalf("tools len=%d want 4 (search/get/traverse/describe)", len(tools))
	}
	for _, tool := range tools {
		if tool.Name == "mutate_graph" {
			t.Fatal("mutate_graph must be omitted when WriteGraph=false")
		}
	}
}

func findMutateGraphTool(t *testing.T, tools []agents.Tool) agents.Tool {
	t.Helper()
	for _, tool := range tools {
		if tool.Name == "mutate_graph" {
			return tool
		}
	}
	t.Fatal("mutate_graph tool missing")
	return agents.Tool{}
}

func TestMutateGraphTool_enqueuesJob(t *testing.T) {
	pool := graphTestPool(t)
	ctx := context.Background()
	q := db.New(pool)
	repo := graphrepo.New(pool)

	name := "mutate-tool-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name:        name,
		Slug:        slugutil.FromName(name, "knowledge"),
		Description: pgtype.Text{Valid: false},
		GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()

	_, err = q.UpdateGraphKnowledgeSettings(ctx, db.UpdateGraphKnowledgeSettingsParams{
		ID:                k.ID,
		Name:              k.Name,
		Description:       k.Description,
		GraphWriteEnabled: true,
		GraphConfig:       k.GraphConfig,
	})
	if err != nil {
		t.Fatal(err)
	}

	// uuid.Nil → nullable agent/run columns (no FK); still unique idempotency via ops.
	tools := GraphTools(GraphToolDeps{
		Queries:    q,
		Repo:       repo,
		WriteGraph: true,
		GraphIDs:   []uuid.UUID{k.ID},
		AgentID:    uuid.Nil,
		RunID:      uuid.Nil,
	})
	mutate := findMutateGraphTool(t, tools)

	args := fmt.Sprintf(
		`{"knowledge_id":%q,"ops":[{"op":"add_node","name":"ToolNode","label":"Entity"}]}`,
		k.ID.String(),
	)
	out, err := mutate.Run(ctx, json.RawMessage(args))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	var resp struct {
		Status     string `json:"status"`
		MutationID string `json:"mutation_id"`
	}
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		t.Fatalf("unmarshal response: %v body=%s", err, out)
	}
	if resp.Status != "queued" {
		t.Fatalf("status=%q want queued", resp.Status)
	}
	mutationID, err := uuid.Parse(resp.MutationID)
	if err != nil {
		t.Fatalf("mutation_id: %v", err)
	}

	rows, err := pool.Query(ctx, `
SELECT args FROM gratia.background_jobs
WHERE kind = $1
ORDER BY id DESC
LIMIT 20`, graphsvc.KindGraphMutation)
	if err != nil {
		t.Fatalf("list GraphMutationJob: %v", err)
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatal(err)
		}
		payload, err := decodeBackgroundJobArgs(raw)
		if err != nil {
			continue
		}
		var jobArgs graphsvc.GraphMutationJobArgs
		if err := json.Unmarshal(payload, &jobArgs); err != nil {
			continue
		}
		if jobArgs.MutationID == mutationID {
			found = true
			break
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatalf("no GraphMutationJob with mutation_id=%s", mutationID)
	}
}

// decodeBackgroundJobArgs unwraps jobqueue double-encoding ([]byte → base64 JSON string).
func decodeBackgroundJobArgs(raw []byte) ([]byte, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty args")
	}
	if raw[0] == '{' {
		return raw, nil
	}
	var asString string
	if err := json.Unmarshal(raw, &asString); err != nil {
		return nil, err
	}
	if decoded, err := base64.StdEncoding.DecodeString(asString); err == nil && json.Valid(decoded) {
		return decoded, nil
	}
	if json.Valid([]byte(asString)) {
		return []byte(asString), nil
	}
	return nil, fmt.Errorf("unrecognized job args encoding")
}

func TestMutateGraphTool_writeDisabledOnCollection(t *testing.T) {
	pool := graphTestPool(t)
	ctx := context.Background()
	q := db.New(pool)
	repo := graphrepo.New(pool)

	name := "mutate-nowrite-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name:        name,
		Slug:        slugutil.FromName(name, "knowledge"),
		Description: pgtype.Text{Valid: false},
		GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()

	tools := GraphTools(GraphToolDeps{
		Queries:    q,
		Repo:       repo,
		WriteGraph: true,
		GraphIDs:   []uuid.UUID{k.ID},
		AgentID:    uuid.New(),
		RunID:      uuid.New(),
	})
	mutate := findMutateGraphTool(t, tools)

	args := fmt.Sprintf(
		`{"knowledge_id":%q,"ops":[{"op":"add_node","name":"X","label":"Entity"}]}`,
		k.ID.String(),
	)
	_, err = mutate.Run(ctx, json.RawMessage(args))
	if err == nil {
		t.Fatal("expected error when graph writes disabled")
	}
	if !graphsvc.IsPermanent(err) && !strings.Contains(err.Error(), "graph writes disabled") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMutateGraphTool_agentNotLinked(t *testing.T) {
	pool := graphTestPool(t)
	ctx := context.Background()
	q := db.New(pool)
	repo := graphrepo.New(pool)

	name := "mutate-unlink-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name:        name,
		Slug:        slugutil.FromName(name, "knowledge"),
		Description: pgtype.Text{Valid: false},
		GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()

	_, err = q.UpdateGraphKnowledgeSettings(ctx, db.UpdateGraphKnowledgeSettingsParams{
		ID: k.ID, Name: k.Name, Description: k.Description,
		GraphWriteEnabled: true, GraphConfig: k.GraphConfig,
	})
	if err != nil {
		t.Fatal(err)
	}

	tools := GraphTools(GraphToolDeps{
		Queries:    q,
		Repo:       repo,
		WriteGraph: true,
		GraphIDs:   []uuid.UUID{uuid.New()},
		AgentID:    uuid.New(),
		RunID:      uuid.New(),
	})
	mutate := findMutateGraphTool(t, tools)

	args := fmt.Sprintf(
		`{"knowledge_id":%q,"ops":[{"op":"add_node","name":"Y","label":"Entity"}]}`,
		k.ID.String(),
	)
	_, err = mutate.Run(ctx, json.RawMessage(args))
	if err == nil {
		t.Fatal("expected graph not linked error")
	}
	if !strings.Contains(err.Error(), "graph not linked") {
		t.Fatalf("want 'graph not linked', got %v", err)
	}
}
