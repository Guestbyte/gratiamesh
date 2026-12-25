package platform

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"gratia/internal/dataproducts"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type fakePlatformGlossaryStore struct {
	rows   map[uuid.UUID]db.GratiaGlossary
	agents map[uuid.UUID][]db.ListAgentsByGlossaryRow
	dps    map[uuid.UUID]db.GratiaDataProduct
}

func (f *fakePlatformGlossaryStore) ListGlossaryFiltered(_ context.Context, arg db.ListGlossaryFilteredParams) ([]db.GratiaGlossary, error) {
	out := []db.GratiaGlossary{}
	for _, r := range f.rows {
		if arg.Status.Valid && r.Status != arg.Status.String {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}
func (f *fakePlatformGlossaryStore) GetGlossaryByID(_ context.Context, id uuid.UUID) (db.GratiaGlossary, error) {
	r, ok := f.rows[id]
	if !ok {
		return db.GratiaGlossary{}, pgx.ErrNoRows
	}
	return r, nil
}
func (f *fakePlatformGlossaryStore) InsertGlossaryTerm(_ context.Context, arg db.InsertGlossaryTermParams) (db.GratiaGlossary, error) {
	r := db.GratiaGlossary{ID: uuid.New(), Term: arg.Term, Definition: arg.Definition, Synonyms: arg.Synonyms, Status: arg.Status}
	f.rows[r.ID] = r
	return r, nil
}
func (f *fakePlatformGlossaryStore) UpdateGlossaryTerm(_ context.Context, arg db.UpdateGlossaryTermParams) (db.GratiaGlossary, error) {
	r, ok := f.rows[arg.ID]
	if !ok {
		return db.GratiaGlossary{}, pgx.ErrNoRows
	}
	if arg.Definition.Valid {
		r.Definition = arg.Definition.String
	}
	if arg.Status.Valid {
		r.Status = arg.Status.String
	}
	f.rows[arg.ID] = r
	return r, nil
}
func (f *fakePlatformGlossaryStore) DeleteGlossaryTerm(_ context.Context, id uuid.UUID) (int64, error) {
	if _, ok := f.rows[id]; !ok {
		return 0, nil
	}
	delete(f.rows, id)
	return 1, nil
}
func (f *fakePlatformGlossaryStore) ListAgentsByGlossary(_ context.Context, id uuid.UUID) ([]db.ListAgentsByGlossaryRow, error) {
	return f.agents[id], nil
}
func (f *fakePlatformGlossaryStore) GetDataProductByID(_ context.Context, id uuid.UUID) (db.GratiaDataProduct, error) {
	dp, ok := f.dps[id]
	if !ok {
		return db.GratiaDataProduct{}, pgx.ErrNoRows
	}
	return dp, nil
}
func (f *fakePlatformGlossaryStore) CountProductionGlossaryByDataProduct(_ context.Context, _ uuid.NullUUID) (int64, error) {
	return 0, nil
}

func TestPlatformGlossaryTools(t *testing.T) {
	ctx := context.Background()
	st := &fakePlatformGlossaryStore{
		rows:   map[uuid.UUID]db.GratiaGlossary{},
		agents: map[uuid.UUID][]db.ListAgentsByGlossaryRow{},
		dps:    map[uuid.UUID]db.GratiaDataProduct{},
	}

	// confirm=false rejected
	if _, err := runCreateGlossary(ctx, st, nil, json.RawMessage(`{"term":"Net Revenue","definition":"Gross minus returns"}`)); err == nil {
		t.Fatal("expected confirm error")
	}

	// create -> list -> get -> publish -> update -> delete blocked by agent -> delete ok
	raw, err := runCreateGlossary(ctx, st, nil, json.RawMessage(`{"term":"Net Revenue","definition":"Gross minus returns","confirm":true}`))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	var created map[string]any
	_ = json.Unmarshal([]byte(raw), &created)
	id := created["id"].(string)

	listRaw, err := runListGlossary(ctx, st, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var listed struct{ Count int }
	_ = json.Unmarshal([]byte(listRaw), &listed)
	if listed.Count != 1 {
		t.Fatalf("want 1 got %d", listed.Count)
	}

	if _, err := runGetGlossary(ctx, st, json.RawMessage(`{"id":"` + id + `"}`)); err != nil {
		t.Fatalf("get: %v", err)
	}
	if _, err := runPublishGlossary(ctx, st, nil, json.RawMessage(`{"id":"` + id + `","confirm":true}`)); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err := runUpdateGlossary(ctx, st, nil, json.RawMessage(`{"id":"` + id + `","definition":"Updated","confirm":true}`)); err != nil {
		t.Fatalf("update: %v", err)
	}

	st.agents[uuid.MustParse(id)] = []db.ListAgentsByGlossaryRow{{ID: uuid.New(), Name: "Support Hub", Enabled: true}}
	if _, err := runDeleteGlossary(ctx, st, nil, json.RawMessage(`{"id":"` + id + `","confirm":true}`)); !errors.Is(err, dataproducts.ErrGlossaryConflict) {
		t.Fatalf("expected conflict when bound to agent, got %v", err)
	}
	delete(st.agents, uuid.MustParse(id))
	if _, err := runDeleteGlossary(ctx, st, nil, json.RawMessage(`{"id":"` + id + `","confirm":true}`)); err != nil {
		t.Fatalf("delete: %v", err)
	}
}
