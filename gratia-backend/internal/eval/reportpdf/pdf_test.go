package reportpdf

import (
	"strings"
	"testing"
)

func TestRenderContainsTitleAndEOF(t *testing.T) {
	pdf := Render(Doc{
		Title: "Eval run report",
		Lines: []string{
			"Run: abc",
			"Status: completed",
			"Pass rate: 0.850",
			"Failed case: hello (world)",
		},
	})
	s := string(pdf)
	if !strings.HasPrefix(s, "%PDF-1.4") {
		t.Fatalf("missing PDF header")
	}
	if !strings.Contains(s, "%%EOF") {
		t.Fatalf("missing EOF")
	}
	if !strings.Contains(s, "Eval run report") {
		t.Fatalf("missing title in content")
	}
	if !strings.Contains(s, "Pass rate") {
		t.Fatalf("missing body line")
	}
}

func TestWrapLine(t *testing.T) {
	got := wrapLine(strings.Repeat("abcd ", 30), 40)
	if len(got) < 2 {
		t.Fatalf("expected wrap, got %v", got)
	}
}
