package storage

import "testing"

func TestOrphanKeysCapsAndSkipsReferenced(t *testing.T) {
	got := OrphanKeys(
		[]string{"exports/a", "chat/b", "exports/a", "knowledge/c"},
		[]string{"chat/b"},
		1,
	)
	if len(got) != 1 || got[0] != "exports/a" {
		t.Fatalf("got %#v", got)
	}
}

func TestMissingKeys(t *testing.T) {
	got := MissingKeys([]string{"chat/a", "chat/b"}, func(key string) bool {
		return key == "chat/a"
	}, 10)
	if len(got) != 1 || got[0] != "chat/b" {
		t.Fatalf("got %#v", got)
	}
}
