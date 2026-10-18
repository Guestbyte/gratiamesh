package storage

import "testing"

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.0 KiB"},
		{1536, "1.5 KiB"},
		{1048576, "1.0 MiB"},
	}
	for _, c := range cases {
		if got := FormatBytes(c.n); got != c.want {
			t.Fatalf("FormatBytes(%d)=%q want %q", c.n, got, c.want)
		}
	}
}

func TestInsertLargest(t *testing.T) {
	var cur []ObjectMeta
	cur = insertLargest(cur, ObjectMeta{Key: "a", Size: 10}, 3)
	cur = insertLargest(cur, ObjectMeta{Key: "b", Size: 30}, 3)
	cur = insertLargest(cur, ObjectMeta{Key: "c", Size: 20}, 3)
	cur = insertLargest(cur, ObjectMeta{Key: "d", Size: 5}, 3)
	if len(cur) != 3 {
		t.Fatalf("len=%d", len(cur))
	}
	if cur[0].Key != "b" || cur[1].Key != "c" || cur[2].Key != "a" {
		t.Fatalf("order=%v", cur)
	}
}

func TestFirstSegment(t *testing.T) {
	if got := firstSegment("", "knowledge/abc/doc.pdf"); got != "knowledge" {
		t.Fatalf("got %q", got)
	}
	if got := firstSegment("knowledge/", "knowledge/abc/doc.pdf"); got != "abc" {
		t.Fatalf("got %q", got)
	}
	if got := firstSegment("", "root.txt"); got != "(root)" {
		t.Fatalf("got %q", got)
	}
}
