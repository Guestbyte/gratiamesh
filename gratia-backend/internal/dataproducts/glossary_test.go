package dataproducts

import (
	"context"
	"errors"
	"strings"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeGlossaryStore struct {
	rows       map[uuid.UUID]db.GratiaGlossary
	agents     map[uuid.UUID][]db.ListAgentsByGlossaryRow
	dps        map[uuid.UUID]db.GratiaDataProduct
	lastFilter db.ListGlossaryFilteredParams
	dupTerm    string
}

func newFakeGlossaryStore() *fakeGlossaryStore {
	return &fakeGlossaryStore{
		rows:   map[uuid.UUID]db.GratiaGlossary{},
		agents: map[uuid.UUID][]db.ListAgentsByGlossaryRow{},
		dps:    map[uuid.UUID]db.GratiaDataProduct{},
	}
}

func (f *fakeGlossaryStore) ListGlossaryFiltered(_ context.Context, arg db.ListGlossaryFilteredParams) ([]db.GratiaGlossary, error) {
	f.lastFilter = arg
	out := make([]db.GratiaGlossary, 0, len(f.rows))
	for _, r := range f.rows {
		if arg.Status.Valid && r.Status != arg.Status.String {
			continue
		}
		if arg.KnowledgeID.Valid && (!r.KnowledgeID.Valid || r.KnowledgeID.UUID != arg.KnowledgeID.UUID) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func (f *fakeGlossaryStore) GetGlossaryByID(_ context.Context, id uuid.UUID) (db.GratiaGlossary, error) {
	r, ok := f.rows[id]
	if !ok {
		return db.GratiaGlossary{}, pgx.ErrNoRows
	}
	return r, nil
}

func (f *fakeGlossaryStore) InsertGlossaryTerm(_ context.Context, arg db.InsertGlossaryTermParams) (db.GratiaGlossary, error) {
	if f.dupTerm != "" && arg.Term == f.dupTerm {
		return db.GratiaGlossary{}, &pgconn.PgError{Code: "23505"}
	}
	r := db.GratiaGlossary{
		ID:            uuid.New(),
		Term:          arg.Term,
		Definition:    arg.Definition,
		Synonyms:      arg.Synonyms,
		Context:       arg.Context,
		KnowledgeID:   arg.KnowledgeID,
		DataProductID: arg.DataProductID,
		OwnerFunction: arg.OwnerFunction,
		Status:        arg.Status,
		ApprovedBy:    arg.ApprovedBy,
		ApprovedAt:    arg.ApprovedAt,
	}
	f.rows[r.ID] = r
	return r, nil
}

func (f *fakeGlossaryStore) UpdateGlossaryTerm(_ context.Context, arg db.UpdateGlossaryTermParams) (db.GratiaGlossary, error) {
	r, ok := f.rows[arg.ID]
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
	if arg.ApprovedBy.Valid {
		r.ApprovedBy = arg.ApprovedBy
	}
	if arg.ApprovedAt.Valid {
		r.ApprovedAt = arg.ApprovedAt
	}
	f.rows[arg.ID] = r
	return r, nil
}

func (f *fakeGlossaryStore) DeleteGlossaryTerm(_ context.Context, id uuid.UUID) (int64, error) {
	if _, ok := f.rows[id]; !ok {
		return 0, nil
	}
	delete(f.rows, id)
	return 1, nil
}

func (f *fakeGlossaryStore) ListAgentsByGlossary(_ context.Context, id uuid.UUID) ([]db.ListAgentsByGlossaryRow, error) {
	return f.agents[id], nil
}

func (f *fakeGlossaryStore) GetDataProductByID(_ context.Context, id uuid.UUID) (db.GratiaDataProduct, error) {
	dp, ok := f.dps[id]
	if !ok {
		return db.GratiaDataProduct{}, pgx.ErrNoRows
	}
	return dp, nil
}

func (f *fakeGlossaryStore) CountProductionGlossaryByDataProduct(_ context.Context, dpid uuid.NullUUID) (int64, error) {
	var n int64
	for _, r := range f.rows {
		if r.Status == "production" && r.DataProductID.Valid && r.DataProductID.UUID == dpid.UUID {
			n++
		}
	}
	return n, nil
}

func TestGlossaryCRUDAndGuards(t *testing.T) {
	ctx := context.Background()
	st := newFakeGlossaryStore()

	// Create defaults to draft + cleans synonyms.
	created, err := CreateGlossary(ctx, st, GlossaryCreateInput{
		Term:       "  Loss Ratio  ",
		Definition: "Incurred losses divided by earned premium",
		Synonyms:   []string{"LR", " lr ", ""},
	}, uuid.NullUUID{})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.Term != "Loss Ratio" || created.Status != "draft" || len(created.Synonyms) != 1 {
		t.Fatalf("unexpected created: %+v", created)
	}

	// Duplicate term -> ErrGlossaryConflict.
	st.dupTerm = "Loss Ratio"
	if _, err := CreateGlossary(ctx, st, GlossaryCreateInput{Term: "Loss Ratio", Definition: "dup"}, uuid.NullUUID{}); !errors.Is(err, ErrGlossaryConflict) {
		t.Fatalf("expected conflict on duplicate, got %v", err)
	}

	// Default ListGlossary filters production only; status=all returns draft too.
	prodRows, err := ListGlossary(ctx, st, GlossaryListFilter{})
	if err != nil || len(prodRows) != 0 || !st.lastFilter.Status.Valid || st.lastFilter.Status.String != "production" {
		t.Fatalf("default list should filter production, got %d err=%v", len(prodRows), err)
	}
	allRows, err := ListGlossary(ctx, st, GlossaryListFilter{Status: "all"})
	if err != nil || len(allRows) != 1 {
		t.Fatalf("status=all should return 1, got %d err=%v", len(allRows), err)
	}

	// Missing ID -> ErrGlossaryNotFound.
	if _, err := GetGlossary(ctx, st, uuid.New()); !errors.Is(err, ErrGlossaryNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}

	// Bind to production metric DP and promote to production.
	dpID := uuid.New()
	dpIDStr := dpID.String()
	st.dps[dpID] = db.GratiaDataProduct{ID: dpID, Name: "loss_ratio_metric", Kind: "metric", Status: "production"}
	prodSt := "production"
	approver := uuid.NullUUID{UUID: uuid.New(), Valid: true}
	updated, err := UpdateGlossary(ctx, st, created.ID, GlossaryPatchInput{Status: &prodSt, DataProductID: &dpIDStr}, approver)
	if err != nil || updated.Status != "production" || !updated.ApprovedAt.Valid {
		t.Fatalf("promote: %+v err=%v", updated, err)
	}

	// Cannot delete or demote last production glossary of production metric DP -> 409.
	if _, err := DeleteGlossary(ctx, st, created.ID); !errors.Is(err, ErrGlossaryConflict) || !strings.Contains(err.Error(), "loss_ratio_metric") {
		t.Fatalf("expected metric guard conflict on delete, got %v", err)
	}
	dep := "deprecated"
	if _, err := UpdateGlossary(ctx, st, created.ID, GlossaryPatchInput{Status: &dep}, uuid.NullUUID{}); !errors.Is(err, ErrGlossaryConflict) {
		t.Fatalf("expected metric guard conflict on demote, got %v", err)
	}
	empty := ""
	if _, err := UpdateGlossary(ctx, st, created.ID, GlossaryPatchInput{DataProductID: &empty}, uuid.NullUUID{}); !errors.Is(err, ErrGlossaryConflict) {
		t.Fatalf("expected metric guard conflict on unlink, got %v", err)
	}

	// Add a second production glossary linked to the same metric DP -> metric guard now passes,
	// but agent binding guard blocks delete with 409.
	_, err = CreateGlossary(ctx, st, GlossaryCreateInput{
		Term: "Loss Ratio Alt", Definition: "Second term", Status: "production", DataProductID: &dpIDStr,
	}, approver)
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	st.agents[created.ID] = []db.ListAgentsByGlossaryRow{{ID: uuid.New(), Name: "Support Hub", Enabled: true}}
	if _, err := DeleteGlossary(ctx, st, created.ID); !errors.Is(err, ErrGlossaryConflict) || !strings.Contains(err.Error(), "Support Hub") {
		t.Fatalf("expected agent binding conflict, got %v", err)
	}

	// Unbind agent -> delete succeeds.
	delete(st.agents, created.ID)
	if _, err := DeleteGlossary(ctx, st, created.ID); err != nil {
		t.Fatalf("expected delete to succeed, got %v", err)
	}
}
