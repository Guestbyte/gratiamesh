package resourceacl

import (
	"context"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
)

func TestOpenWhenNoCaller(t *testing.T) {
	ok, err := Visible(context.Background(), nil, TypeAgent, uuid.New(), uuid.New())
	if err != nil || !ok {
		t.Fatalf("nil queries should stay open: %v %v", ok, err)
	}
	agents := []db.GratiaAgent{{ID: uuid.New(), Name: "a"}}
	got, err := FilterAgents(context.Background(), nil, agents)
	if err != nil || len(got) != 1 {
		t.Fatalf("filter without db: %v %v", got, err)
	}
	ids := []uuid.UUID{uuid.New()}
	filtered, err := FilterKnowledgeIDs(context.Background(), nil, ids)
	if err != nil || len(filtered) != 1 {
		t.Fatalf("ids without db: %v %v", filtered, err)
	}
}
