package hitlgate

import (
	"context"
	"testing"

	"gratia/internal/db"
	"gratia/internal/runstep"

	"github.com/google/uuid"
)

type fakeStore struct {
	knowledge map[uuid.UUID]db.GratiaKnowledge
}

func (f fakeStore) InsertHITLRequest(context.Context, db.InsertHITLRequestParams) (db.GratiaHitlRequest, error) {
	return db.GratiaHitlRequest{}, nil
}
func (f fakeStore) GetHITLRequest(context.Context, uuid.UUID) (db.GratiaHitlRequest, error) {
	return db.GratiaHitlRequest{}, nil
}
func (f fakeStore) GetKnowledgeByID(_ context.Context, id uuid.UUID) (db.GratiaKnowledge, error) {
	return f.knowledge[id], nil
}

func TestCheckPIIDeny(t *testing.T) {
	id := uuid.New()
	store := fakeStore{knowledge: map[uuid.UUID]db.GratiaKnowledge{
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

type approvingStore struct{ fakeStore }

func (approvingStore) GetHITLRequest(context.Context, uuid.UUID) (db.GratiaHitlRequest, error) {
	return db.GratiaHitlRequest{Status: "approved"}, nil
}

func TestEnforceEmitsApprovalSteps(t *testing.T) {
	var got []runstep.Step
	ctx := runstep.Bind(context.Background(), "en", func(s runstep.Step) {
		got = append(got, s)
	})
	agent := db.GratiaAgent{ToolHitl: []byte(`{"dangerous":true}`)}
	if err := Enforce(ctx, approvingStore{}, agent, uuid.Nil, "gm_delete_agent", "dangerous", "{}"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Kind != "hitl_pending" || got[1].Kind != "hitl_approved" {
		t.Fatalf("steps=%+v", got)
	}
	if got[0].Label == "" || got[0].ID != got[1].ID {
		t.Fatalf("steps=%+v", got)
	}
}

func TestEnforceSkipsWhenOptOut(t *testing.T) {
	err := Enforce(context.Background(), fakeStore{}, db.GratiaAgent{}, uuid.Nil, "gm_delete_agent", "dangerous", "{}")
	if err != nil {
		t.Fatal(err)
	}
}
