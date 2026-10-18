package cmd

import (
	"testing"
)

func TestAsString(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{nil, ""},
		{"abc", "abc"},
		{float64(42), "42"},
		{float64(3.5), "3.5"},
		{true, "true"},
		{map[string]any{"String": "hi", "Valid": true}, "hi"},
	}
	for _, tc := range cases {
		if got := asString(tc.in); got != tc.want {
			t.Errorf("asString(%v)=%q want %q", tc.in, got, tc.want)
		}
	}
}

func TestShortIDAndTruncate(t *testing.T) {
	if shortID("1234567890abcdef") != "12345678" {
		t.Fatal(shortID("1234567890abcdef"))
	}
	if shortID("abc") != "abc" {
		t.Fatal(shortID("abc"))
	}
	if truncate("hello", 10) != "hello" {
		t.Fatal(truncate("hello", 10))
	}
	if truncate("abcdefghijklmnop", 10) != "abcdefg..." {
		t.Fatal(truncate("abcdefghijklmnop", 10))
	}
}

func TestNormalizeList(t *testing.T) {
	arr := []any{map[string]any{"id": "1"}}
	if len(normalizeList(arr)) != 1 {
		t.Fatal("array")
	}
	wrapped := map[string]any{"items": arr}
	if len(normalizeList(wrapped, "items")) != 1 {
		t.Fatal("wrapped")
	}
	single := map[string]any{"id": "x"}
	got := normalizeList(single, "items")
	if len(got) != 1 {
		t.Fatalf("single object -> %d", len(got))
	}
}

func TestFindByNameOrID(t *testing.T) {
	items := []any{
		map[string]any{"id": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "name": "poc-python"},
		map[string]any{"id": "11111111-2222-3333-4444-555555555555", "name": "other"},
	}
	m, err := findByNameOrID(items, []string{"name"}, "poc-python")
	if err != nil || field(m, "name") != "poc-python" {
		t.Fatalf("by name: %v %v", m, err)
	}
	m, err = findByNameOrID(items, []string{"name"}, "aaaaaaaa")
	if err != nil || field(m, "name") != "poc-python" {
		t.Fatalf("by short id: %v %v", m, err)
	}
	_, err = findByNameOrID(items, []string{"name"}, "missing")
	if err == nil {
		t.Fatal("expected not found")
	}
}

func TestField(t *testing.T) {
	m := map[string]any{"runtime_language": "go", "runtimeLanguage": ""}
	if field(m, "runtimeLanguage", "runtime_language") != "go" {
		// empty string should fall through
		t.Fatalf("got %q", field(m, "runtimeLanguage", "runtime_language"))
	}
}
