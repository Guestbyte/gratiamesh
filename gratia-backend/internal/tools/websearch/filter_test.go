package websearch

import "testing"

func TestFilterResultsAllowDeny(t *testing.T) {
	cfg := Config{
		AllowDomains: []string{"docs.example.com"},
		DenyDomains:  []string{"spam.example.com"},
	}
	in := []Result{
		{Title: "ok", URL: "https://docs.example.com/a", Snippet: "x"},
		{Title: "deny", URL: "https://spam.example.com/b", Snippet: "y"},
		{Title: "other", URL: "https://other.com/c", Snippet: "z"},
		{Title: "bad", URL: "ftp://docs.example.com/d", Snippet: "w"},
	}
	out := filterResults(cfg, in)
	if len(out) != 1 || out[0].Title != "ok" {
		t.Fatalf("got %#v", out)
	}
}

func TestFilterDenyWins(t *testing.T) {
	cfg := Config{
		AllowDomains: []string{"example.com"},
		DenyDomains:  []string{"bad.example.com"},
	}
	in := []Result{
		{URL: "https://bad.example.com/x", Snippet: "a"},
		{URL: "https://good.example.com/y", Snippet: "b"},
	}
	out := filterResults(cfg, in)
	if len(out) != 1 || out[0].URL != "https://good.example.com/y" {
		t.Fatalf("got %#v", out)
	}
}
