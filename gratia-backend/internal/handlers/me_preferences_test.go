package handlers

import "testing"

func TestNormalizeFavoriteUUIDList(t *testing.T) {
	raw := []interface{}{"not-uuid", "550e8400-e29b-41d4-a716-446655440000", "550e8400-e29b-41d4-a716-446655440000"}
	got := normalizeFavoriteUUIDList(raw, 20)
	if len(got) != 1 {
		t.Fatalf("expected 1 uuid, got %d: %v", len(got), got)
	}
}
