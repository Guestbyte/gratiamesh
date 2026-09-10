package slugutil

import "testing"

func TestFromName(t *testing.T) {
	cases := []struct {
		in, fb, want string
	}{
		{"FAQ Docs", "knowledge", "faq-docs"},
		{"  Hello_World  ", "item", "hello-world"},
		{"!!!", "knowledge", "knowledge"},
		{"", "datasource", "datasource"},
		{"pg-main", "item", "pg-main"},
	}
	for _, c := range cases {
		if got := FromName(c.in, c.fb); got != c.want {
			t.Errorf("FromName(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	if got := Normalize("FAQ_Docs", "k"); got != "faq-docs" {
		t.Fatalf("got %q", got)
	}
}
