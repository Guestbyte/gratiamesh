package agents

import (
	"testing"

	"github.com/google/uuid"
)

func TestNormalizeAgentType(t *testing.T) {
	cases := map[string]string{
		"":            TypeLeaf,
		"simple_chat": TypeLeaf,
		"rag":         TypeLeaf,
		"agent":       TypeLeaf,
		"leaf":        TypeLeaf,
		"supervisor":  TypeSupervisor,
		"chain":       TypeChain,
		"external":    TypeExternal,
	}
	for in, want := range cases {
		if got := NormalizeAgentType(in); got != want {
			t.Errorf("NormalizeAgentType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDelegateAgentIDs(t *testing.T) {
	id := uuid.New()
	cfg := OrchestrationConfig{Children: []uuid.UUID{id}}
	got := DelegateAgentIDs(TypeSupervisor, cfg)
	if len(got) != 1 || got[0] != id {
		t.Fatalf("supervisor children: %+v", got)
	}
	if len(DelegateAgentIDs(TypeLeaf, cfg)) != 0 {
		t.Fatal("leaf should not delegate")
	}
}
