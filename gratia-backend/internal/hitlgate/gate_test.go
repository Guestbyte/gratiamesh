package hitlgate

import (
	"context"
	"errors"
	"testing"

	"gratia/internal/db"
	"gratia/internal/runstep"

	"github.com/google/uuid"
)

type fakeStore struct {
	knowledge map[uuid.UUID]db.GratiaKnowledge
	inserted  int
}

func (f *fakeStore) InsertHITLRequest(context.Context, db.InsertHITLRequestParams) (db.GratiaHitlRequest, error) {
	f.inserted++
	return db.GratiaHitlRequest{ID: uuid.New(), ToolName: "gm_delete_agent", Status: "pending"}, nil
}
func (f *fakeStore) GetKnowledgeByID(_ context.Context, id uuid.UUID) (db.GratiaKnowledge, error) {
	return f.knowledge[id], nil
}

func TestCheckPIIDeny(t *testing.T) {
	id := uuid.New()
	store := &fakeStore{knowledge: map[uuid.UUID]db.GratiaKnowledge{
		id: {Name: "contracts", ContainsPii: true},
	}}
	agent := db.GratiaAgent{PiiPolicy: "deny", KnowledgeIds: []uuid.UUID{id}}
	if err := CheckPII(context.Background(), store, agent); err == nil {
		t.Fatal("expected deny")
	}
	agent.PiiPolicy = "allow"
	if err := CheckPII(context.Background(), store, agent); err != nil {
		t.Fatal(err)
	}
}

func TestParkEmitsPendingAndReturnsErrParked(t *testing.T) {
	var got []runstep.Step
	ctx := runstep.Bind(context.Background(), "en", func(s runstep.Step) {
		got = append(got, s)
	})
	store := &fakeStore{}
	agent := db.GratiaAgent{ToolHitl: []byte(`{"dangerous":true}`)}
	runID := uuid.New()
	err := Park(ctx, store, agent, runID, "gm_delete_agent", "dangerous", `{}`, "call-1", "")
	if !errors.Is(err, ErrParked) {
		t.Fatalf("want ErrParked, got %v", err)
	}
	if store.inserted != 1 {
		t.Fatalf("inserted=%d", store.inserted)
	}
	if len(got) != 1 || got[0].Kind != "hitl_pending" {
		t.Fatalf("steps=%+v", got)
	}
}

func TestParkSkipsWhenOptOut(t *testing.T) {
	store := &fakeStore{}
	err := Park(context.Background(), store, db.GratiaAgent{}, uuid.New(), "gm_delete_agent", "dangerous", "{}", "c1", "")
	if err != nil {
		t.Fatal(err)
	}
	if store.inserted != 0 {
		t.Fatal("should not insert")
	}
}

func TestParkRequiresRunID(t *testing.T) {
	store := &fakeStore{}
	agent := db.GratiaAgent{ToolHitl: []byte(`{"mutating":true}`)}
	err := Park(context.Background(), store, agent, uuid.Nil, "post_invoice", "mutating", "{}", "c1", "")
	if !errors.Is(err, ErrParked) {
		t.Fatalf("want ErrParked for missing run, got %v", err)
	}
	if store.inserted != 0 {
		t.Fatal("must not insert without run id")
	}
}
