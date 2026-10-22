package handlers

import (
	"testing"

	"github.com/google/uuid"
)

func TestAdoptedSessionID(t *testing.T) {
	requested := uuid.MustParse("0866c992-19be-4b0a-a407-785af6255b0b")
	stored := uuid.MustParse("ee8118a6-c7f5-4fb8-96a3-0ddc5802c2d9")

	if got := adoptedSessionID(requested, stored, true); got != requested {
		t.Fatalf("existing session id = %s, want %s", got, requested)
	}
	if got := adoptedSessionID(requested, stored, false); got != stored {
		t.Fatalf("missing session id = %s, want stored %s", got, stored)
	}
	if got := adoptedSessionID(uuid.Nil, stored, false); got != stored {
		t.Fatalf("minted session id = %s, want stored %s", got, stored)
	}
}
