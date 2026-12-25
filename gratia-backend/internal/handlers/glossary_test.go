package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/dataproducts"
	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type memGlossaryStore struct {
	rows   map[uuid.UUID]db.GratiaGlossary
	agents map[uuid.UUID][]db.ListAgentsByGlossaryRow
	dps    map[uuid.UUID]db.GratiaDataProduct
}

func (m *memGlossaryStore) ListGlossaryFiltered(_ context.Context, arg db.ListGlossaryFilteredParams) ([]db.GratiaGlossary, error) {
	out := []db.GratiaGlossary{}
	for _, r := range m.rows {
		if arg.Status.Valid && r.Status != arg.Status.String {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}
func (m *memGlossaryStore) GetGlossaryByID(_ context.Context, id uuid.UUID) (db.GratiaGlossary, error) {
	r, ok := m.rows[id]
	if !ok {
		return db.GratiaGlossary{}, pgx.ErrNoRows
	}
	return r, nil
}
func (m *memGlossaryStore) InsertGlossaryTerm(_ context.Context, arg db.InsertGlossaryTermParams) (db.GratiaGlossary, error) {
	for _, r := range m.rows {
		if r.Term == arg.Term {
			return db.GratiaGlossary{}, &pgconn.PgError{Code: "23505"}
		}
	}
	r := db.GratiaGlossary{
		ID: uuid.New(), Term: arg.Term, Definition: arg.Definition, Synonyms: arg.Synonyms,
		Context: arg.Context, KnowledgeID: arg.KnowledgeID, DataProductID: arg.DataProductID,
		OwnerFunction: arg.OwnerFunction, Status: arg.Status, ApprovedBy: arg.ApprovedBy, ApprovedAt: arg.ApprovedAt,
	}
	m.rows[r.ID] = r
	return r, nil
}
func (m *memGlossaryStore) UpdateGlossaryTerm(_ context.Context, arg db.UpdateGlossaryTermParams) (db.GratiaGlossary, error) {
	r, ok := m.rows[arg.ID]
	if !ok {
		return db.GratiaGlossary{}, pgx.ErrNoRows
	}
	if arg.Term.Valid {
		r.Term = arg.Term.String
	}
	if arg.Definition.Valid {
		r.Definition = arg.Definition.String
	}
	if arg.Synonyms != nil {
		r.Synonyms = arg.Synonyms
	}
	if arg.ClearDataProduct {
		r.DataProductID = uuid.NullUUID{}
	} else if arg.DataProductID.Valid {
		r.DataProductID = arg.DataProductID
	}
	if arg.Status.Valid {
		r.Status = arg.Status.String
	}
	m.rows[arg.ID] = r
	return r, nil
}
func (m *memGlossaryStore) DeleteGlossaryTerm(_ context.Context, id uuid.UUID) (int64, error) {
	if _, ok := m.rows[id]; !ok {
		return 0, nil
	}
	delete(m.rows, id)
	return 1, nil
}
func (m *memGlossaryStore) ListAgentsByGlossary(_ context.Context, id uuid.UUID) ([]db.ListAgentsByGlossaryRow, error) {
	return m.agents[id], nil
}
func (m *memGlossaryStore) GetDataProductByID(_ context.Context, id uuid.UUID) (db.GratiaDataProduct, error) {
	dp, ok := m.dps[id]
	if !ok {
		return db.GratiaDataProduct{}, pgx.ErrNoRows
	}
	return dp, nil
}
func (m *memGlossaryStore) CountProductionGlossaryByDataProduct(_ context.Context, dpid uuid.NullUUID) (int64, error) {
	var n int64
	for _, r := range m.rows {
		if r.Status == "production" && r.DataProductID.Valid && r.DataProductID.UUID == dpid.UUID {
			n++
		}
	}
	return n, nil
}

func newGlossaryTestRouter() *chi.Mux {
	r := chi.NewRouter()
	r.Get("/api/v1/knowledge/catalog/glossary", ListGlossary)
	r.Post("/api/v1/knowledge/catalog/glossary", CreateGlossary)
	r.Get("/api/v1/knowledge/catalog/glossary/{gid}", GetGlossary)
	r.Patch("/api/v1/knowledge/catalog/glossary/{gid}", UpdateGlossary)
	r.Delete("/api/v1/knowledge/catalog/glossary/{gid}", DeleteGlossary)
	r.Post("/api/v1/knowledge/catalog/glossary/{gid}/publish", PublishGlossary)
	return r
}

func TestGlossaryHandlersCRUD(t *testing.T) {
	st := &memGlossaryStore{
		rows:   map[uuid.UUID]db.GratiaGlossary{},
		agents: map[uuid.UUID][]db.ListAgentsByGlossaryRow{},
		dps:    map[uuid.UUID]db.GratiaDataProduct{},
	}
	orig := glossaryStoreFn
	glossaryStoreFn = func() (dataproducts.GlossaryStore, *db.Queries) { return st, nil }
	defer func() { glossaryStoreFn = orig }()

	r := newGlossaryTestRouter()

	// 1. POST invalid -> 400
	req := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/catalog/glossary", bytes.NewBufferString(`{"term":""}`))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid create: want 400 got %d", rec.Code)
	}

	// 2. POST valid -> 201
	req = httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/catalog/glossary", bytes.NewBufferString(`{"term":"Annual Premium","definition":"Total yearly policy premium","synonyms":["Written Premium"]}`))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: want 201 got %d body=%s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	gid := created["id"].(string)

	// 3. POST duplicate -> 409
	req = httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/catalog/glossary", bytes.NewBufferString(`{"term":"Annual Premium","definition":"dup"}`))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("dup create: want 409 got %d", rec.Code)
	}

	// 4. GET default (production only) -> 0 items; GET ?status=all -> 1 item
	req = httptest.NewRequest(http.MethodGet, "/api/v1/knowledge/catalog/glossary", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var listResp map[string][]any
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if rec.Code != http.StatusOK || len(listResp["items"]) != 0 {
		t.Fatalf("default list: code=%d items=%d", rec.Code, len(listResp["items"]))
	}
	req = httptest.NewRequest(http.MethodGet, "/api/v1/knowledge/catalog/glossary?status=all", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if rec.Code != http.StatusOK || len(listResp["items"]) != 1 {
		t.Fatalf("status=all list: code=%d items=%d", rec.Code, len(listResp["items"]))
	}

	// 5. GET/POST publish/DELETE missing -> 404 (not 500)
	missingID := uuid.New().String()
	for _, tc := range []struct{ method, url string }{
		{http.MethodGet, "/api/v1/knowledge/catalog/glossary/" + missingID},
		{http.MethodPost, "/api/v1/knowledge/catalog/glossary/" + missingID + "/publish"},
		{http.MethodDelete, "/api/v1/knowledge/catalog/glossary/" + missingID},
	} {
		req = httptest.NewRequest(tc.method, tc.url, nil)
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s: want 404 got %d", tc.method, tc.url, rec.Code)
		}
	}

	// 6. POST publish existing -> 200 production
	req = httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/catalog/glossary/"+gid+"/publish", nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("publish: want 200 got %d body=%s", rec.Code, rec.Body.String())
	}

	// 7. PATCH definition -> 200
	req = httptest.NewRequest(http.MethodPatch, "/api/v1/knowledge/catalog/glossary/"+gid, bytes.NewBufferString(`{"definition":"Updated definition"}`))
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: want 200 got %d body=%s", rec.Code, rec.Body.String())
	}

	// 8. DELETE while bound to agent -> 409
	parsedGID := uuid.MustParse(gid)
	st.agents[parsedGID] = []db.ListAgentsByGlossaryRow{{ID: uuid.New(), Name: "Support Hub", Enabled: true}}
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/knowledge/catalog/glossary/"+gid, nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("delete bound: want 409 got %d", rec.Code)
	}

	// 9. DELETE after unbinding -> 204
	delete(st.agents, parsedGID)
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/knowledge/catalog/glossary/"+gid, nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete unbound: want 204 got %d", rec.Code)
	}
}
