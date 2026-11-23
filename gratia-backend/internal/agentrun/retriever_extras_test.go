package agentrun

import (
	"context"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
)

func u(str string) uuid.UUID { return uuid.MustParse(str) }

func TestUnionUUIDs(t *testing.T) {
	a := uuid.New()
	b := uuid.New()
	c := uuid.New()

	t.Run("empty a returns b", func(t *testing.T) {
		out := unionUUIDs(nil, []uuid.UUID{b})
		if len(out) != 1 || out[0] != b {
			t.Fatalf("got %v", out)
		}
	})
	t.Run("empty b returns a", func(t *testing.T) {
		out := unionUUIDs([]uuid.UUID{a}, nil)
		if len(out) != 1 || out[0] != a {
			t.Fatalf("got %v", out)
		}
	})
	t.Run("dedupes overlap preserving order", func(t *testing.T) {
		out := unionUUIDs([]uuid.UUID{a, b, c}, []uuid.UUID{b, c, a})
		if len(out) != 3 {
			t.Fatalf("len=%d got %v", len(out), out)
		}
		for i, want := range []uuid.UUID{a, b, c} {
			if out[i] != want {
				t.Fatalf("out[%d]=%s want %s", i, out[i], want)
			}
		}
	})
	t.Run("appends unique extras", func(t *testing.T) {
		d := uuid.New()
		out := unionUUIDs([]uuid.UUID{a}, []uuid.UUID{b, d, a})
		if len(out) != 3 {
			t.Fatalf("len=%d got %v", len(out), out)
		}
	})
}

func TestBuildRetrieverWithEmptyExtrasReturnsNil(t *testing.T) {
	// No agent knowledge and no extras => nil retriever (no DB required).
	agent := db.GratiaAgent{KnowledgeIds: nil}
	got, err := BuildRetriever(context.Background(), nil, agent, []uuid.UUID{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil retriever, got %v", got)
	}
}
