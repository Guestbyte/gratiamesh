package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/db"
	"gratia/internal/slugutil"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func graphRouter() *chi.Mux {
	r := chi.NewRouter()
	r.Route("/api/v1/knowledge", func(kr chi.Router) {
		kr.Post("/", CreateKnowledgeCollection)
		kr.Route("/{id}/graph", func(gr chi.Router) {
			gr.Get("/nodes", ListGraphNodes)
			gr.Post("/nodes", CreateGraphNode)
			gr.Post("/traverse", TraverseGraph)
			gr.Get("/mutations", ListGraphMutations)
		})
	})
	return r
}

func TestCreateGraphCollection_noEmbedding(t *testing.T) {
	initDB(t)
	router := graphRouter()

	body := map[string]string{
		"name":        "handler-graph-" + uuid.New().String()[:8],
		"source_type": "graph",
	}
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var k db.GratiaKnowledge
	if err := json.Unmarshal(w.Body.Bytes(), &k); err != nil {
		t.Fatal(err)
	}
	if k.SourceType != "graph" || k.Status != "ready" {
		t.Fatalf("unexpected knowledge: %+v", k)
	}
	t.Cleanup(func() {
		_, _ = db.New(db.Pool).DeleteKnowledge(context.Background(), k.ID)
	})
}

func TestGraphNodesCRUD(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)
	name := "crud-graph-" + uuid.New().String()[:8]
	k, err := queries.CreateGraphKnowledgeCollection(context.Background(), db.CreateGraphKnowledgeCollectionParams{
		Name: name,
		Slug: slugutil.FromName(name, "knowledge"), GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = queries.DeleteKnowledge(context.Background(), k.ID) })

	router := graphRouter()
	base := "/api/v1/knowledge/" + k.ID.String() + "/graph"

	createBody, _ := json.Marshal(map[string]string{"name": "NodeA", "label": "Entity"})
	req := httptest.NewRequest(http.MethodPost, base+"/nodes", bytes.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create node: %d %s", w.Code, w.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, base+"/nodes", nil)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("list nodes: %d", w.Code)
	}
	var nodes []map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &nodes); err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Fatalf("nodes=%v", nodes)
	}
}

func TestGraphTraverseProbe(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)
	ctx := context.Background()
	name := "trav-graph-" + uuid.New().String()[:8]
	k, err := queries.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name: name,
		Slug: slugutil.FromName(name, "knowledge"), GraphConfig: []byte(`{"max_traversal_depth":2}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = queries.DeleteKnowledge(ctx, k.ID) })

	n, err := queries.InsertGraphNode(ctx, db.InsertGraphNodeParams{
		KnowledgeID: k.ID, Label: "X", Name: "start", Properties: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}

	router := graphRouter()
	body, _ := json.Marshal(map[string]string{"start_node_id": n.ID.String()})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/"+k.ID.String()+"/graph/traverse", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("traverse: %d %s", w.Code, w.Body.String())
	}
}

func TestGraphMutations_listEmpty(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)
	name := "mut-graph-" + uuid.New().String()[:8]
	k, err := queries.CreateGraphKnowledgeCollection(context.Background(), db.CreateGraphKnowledgeCollectionParams{
		Name: name,
		Slug: slugutil.FromName(name, "knowledge"), GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = queries.DeleteKnowledge(context.Background(), k.ID) })

	router := graphRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/knowledge/"+k.ID.String()+"/graph/mutations", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("list mutations: %d", w.Code)
	}
}
