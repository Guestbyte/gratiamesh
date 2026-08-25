package platform

import (
	"testing"
)

func TestSlugifyIndicator(t *testing.T) {
	if got := slugifyIndicator("PoC Echo Node.js"); got == "" {
		t.Fatal("empty slug")
	}
	if got := slugifyIndicator("  Hello World  "); got != "hello-world" {
		t.Fatalf("got %q", got)
	}
}
