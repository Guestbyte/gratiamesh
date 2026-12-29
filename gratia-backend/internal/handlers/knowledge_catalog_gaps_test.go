package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/db"
	"gratia/internal/repository/graphrepo"
	"gratia/internal/slugutil"
	"gratia/internal/tools"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestGraphTools_UncertifiedNoticeAndMutateSchema(t *testing.T) {
	list := tools.GraphTools(tools.GraphToolDeps{
		Repo:       &graphrepo.Repo{},
		GraphIDs:   []uuid.UUID{uuid.New()},
		WriteGraph: true,
	})
	if len(list) != 5 {
		t.Fatalf("expected 5 graph tools, got %d", len(list))
	}
	var mutateFound bool
	for _, tool := range list {
		if !strings.Contains(strings.ToLower(tool.Description), "lookup_definition") {
			t.Errorf("tool %s description missing lookup_definition uncertified notice", tool.Name)
		}
		if tool.Name == "mutate_graph" {
			mutateFound = true
			for _, op := range []string{"add_node", "add_edge", "update_node", "delete_node", "delete_edge"} {
				if !strings.Contains(tool.Description, op) {
					t.Errorf("mutate_graph description missing op %s", op)
				}
			}
			raw, _ := json.Marshal(tool.Parameters)
			for _, field := range []string{"source_name", "target_name", "rel_type", "expected_version", "delete_edge"} {
				if !strings.Contains(string(raw), field) {
					t.Errorf("mutate_graph schema missing %s", field)
				}
			}
		}
	}
	if !mutateFound {
		t.Fatal("mutate_graph tool not found")
	}
}

func TestGraphNodeHandler_EntityTypeAllowed(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	queries := db.New(db.Pool)
	name := "typed-graph-" + uuid.New().String()[:8]
	k, err := queries.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name:        name,
		Slug:        slugutil.FromName(name, "knowledge"),
		GraphConfig: []byte(`{"allowed_entity_types":["Customer","Product"]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = queries.DeleteKnowledge(ctx, k.ID) })

	router := chi.NewRouter()
	router.Route("/api/v1/knowledge/{id}/graph", func(gr chi.Router) {
		gr.Post("/nodes", CreateGraphNode)
		gr.Put("/nodes/{node_id}", UpdateGraphNode)
	})
	baseURL := "/api/v1/knowledge/" + k.ID.String() + "/graph/nodes"

	// Disallowed label -> 400
	badBody, _ := json.Marshal(map[string]string{"name": "Ghost", "label": "Forbidden"})
	req := httptest.NewRequest(http.MethodPost, baseURL, bytes.NewReader(badBody))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for disallowed entity type, got %d: %s", w.Code, w.Body.String())
	}

	// Allowed label -> 201
	okBody, _ := json.Marshal(map[string]string{"name": "Acme", "label": "Customer"})
	req = httptest.NewRequest(http.MethodPost, baseURL, bytes.NewReader(okBody))
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 for allowed entity type, got %d: %s", w.Code, w.Body.String())
	}
	var created db.GratiaKnowledgeGraphNode
	_ = json.Unmarshal(w.Body.Bytes(), &created)

	// Update to disallowed label -> 400
	updBad, _ := json.Marshal(map[string]string{"label": "Disallowed"})
	req = httptest.NewRequest(http.MethodPut, baseURL+"/"+created.ID.String(), bytes.NewReader(updBad))
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on update to disallowed entity type, got %d: %s", w.Code, w.Body.String())
	}
}

func TestCatalogGaps_UnmatchedTermsQueueAndNegativeFeedback(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	queries := db.New(db.Pool)

	// Create test knowledge, agent, glossary term, run, trace, user and feedback.
	kName := "gaps-kb-" + uuid.New().String()[:8]
	k, err := queries.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name: kName, Slug: slugutil.FromName(kName, "knowledge"), GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = queries.DeleteKnowledge(ctx, k.ID) })

	userID := uuid.New()
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO gratia.users (id, email, password_hash, role, name)
		VALUES ($1, $2, 'x', 'user', 'Gaps Tester')
	`, userID, "gaps-"+uuid.New().String()[:6]+"@example.test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.users WHERE id=$1", userID) })

	agentID := uuid.New()
	agentName := "gaps-agent-" + uuid.New().String()[:6]
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO gratia.agents (id, indicator, name, system_prompt)
		VALUES ($1, $2, $3, 'test')
	`, agentID, slugutil.FromName(agentName, "agent"), agentName); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.agents WHERE id=$1", agentID) })

	unboundTerm := "UnboundMetric_" + uuid.New().String()[:6]
	missingTerm := "MissingMetric_" + uuid.New().String()[:6]
	glossaryID := uuid.New()
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO gratia.glossary (id, term, definition, status)
		VALUES ($1, $2, 'Certified definition', 'production')
	`, glossaryID, unboundTerm); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.glossary WHERE id=$1", glossaryID) })

	runID := uuid.New()
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO gratia.agent_runs (id, agent_id, user_id, status)
		VALUES ($1, $2, $3, 'completed')
	`, runID, agentID, userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.agent_runs WHERE id=$1", runID) })

	tracePayload, _ := json.Marshal(map[string]any{
		"tools": []map[string]any{
			{
				"name":   "lookup_definition",
				"args":   `{"term":"` + missingTerm + `"}`,
				"result": `{"found":false,"reason":"not_modeled","term":"` + missingTerm + `"}`,
			},
			{
				"name":   "lookup_definition",
				"args":   `{"term":"` + strings.ToLower(missingTerm) + `"}`,
				"result": `{"found":false,"reason":"not_modeled","term":"` + strings.ToLower(missingTerm) + `"}`,
			},
			{
				"name":   "lookup_definition",
				"args":   `{"term":"` + unboundTerm + `"}`,
				"result": `{"found":false,"reason":"not_modeled","term":"` + unboundTerm + `"}`,
			},
		},
	})
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO gratia.agent_run_traces (run_id, trace) VALUES ($1, $2::jsonb)
	`, runID, string(tracePayload)); err != nil {
		t.Fatal(err)
	}

	// 1. GET unmatched-terms
	req := httptest.NewRequest(http.MethodGet, "/api/v1/knowledge/catalog/unmatched-terms?days=7", nil)
	w := httptest.NewRecorder()
	ListUnmatchedTerms(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("ListUnmatchedTerms: %d %s", w.Code, w.Body.String())
	}
	var utResp struct {
		Items []unmatchedTermItem `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &utResp); err != nil {
		t.Fatal(err)
	}
	var sawMissing, sawUnbound bool
	for _, it := range utResp.Items {
		if it.NormalizedTerm == strings.ToLower(missingTerm) {
			sawMissing = true
			if it.Status != "missing" || it.Count != 2 {
				t.Errorf("missingTerm got status=%s count=%d, want missing/2", it.Status, it.Count)
			}
		}
		if it.NormalizedTerm == strings.ToLower(unboundTerm) {
			sawUnbound = true
			if it.Status != "unbound" || it.Count != 1 {
				t.Errorf("unboundTerm got status=%s count=%d, want unbound/1", it.Status, it.Count)
			}
		}
	}
	if !sawMissing || !sawUnbound {
		t.Fatalf("expected both missing and unbound terms, got %+v", utResp.Items)
	}

	// 2. POST unmatched-terms/queue
	qBody, _ := json.Marshal(map[string]string{
		"term":         missingTerm,
		"knowledge_id": k.ID.String(),
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/catalog/unmatched-terms/queue", bytes.NewReader(qBody))
	w = httptest.NewRecorder()
	QueueUnmatchedTerm(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("QueueUnmatchedTerm: %d %s", w.Code, w.Body.String())
	}

	// 3. GET negative-feedback
	comment := "Wrong metric definition"
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO gratia.feedback (user_id, run_id, rating, comment)
		VALUES ($1, $2, -1, $3), ($1, $2, 1, 'Great')
	`, userID, runID, comment); err != nil {
		t.Fatal(err)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/knowledge/catalog/negative-feedback?days=7", nil)
	w = httptest.NewRecorder()
	ListNegativeFeedback(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("ListNegativeFeedback: %d %s", w.Code, w.Body.String())
	}
	var fbResp struct {
		Items []negativeFeedbackItem `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &fbResp); err != nil {
		t.Fatal(err)
	}
	foundNeg := false
	for _, it := range fbResp.Items {
		if it.Rating != -1 {
			t.Errorf("unexpected non-negative rating: %d", it.Rating)
		}
		if it.AgentID == agentID.String() && it.Comment == comment {
			foundNeg = true
		}
	}
	if !foundNeg {
		t.Fatalf("expected negative feedback item for agent %s, got %+v", agentID, fbResp.Items)
	}
}
