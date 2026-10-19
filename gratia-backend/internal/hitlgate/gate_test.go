package hitlgate

import (
	"context"
	"testing"

	"gratia/internal/db"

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

func TestEnforceSkipsWhenOptOut(t *testing.T) {
	err := Enforce(context.Background(), fakeStore{}, db.GratiaAgent{}, uuid.Nil, "gm_delete_agent", "dangerous", "{}")
	if err != nil {
		t.Fatal(err)
	}
}
