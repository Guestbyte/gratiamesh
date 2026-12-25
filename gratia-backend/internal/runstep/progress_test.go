package runstep

import (
	"strings"
	"testing"
)

func TestSanitizeProgress(t *testing.T) {
	got := SanitizeProgress("  - ## Voy a usar `search_knowledge` para revisar la póliza.\nSegunda línea. ", []string{"search_knowledge", "gm_list_agents"})
	if strings.Contains(got, "search_knowledge") {
		t.Fatalf("leaked tool name: %q", got)
	}
	if strings.HasPrefix(got, "-") || strings.HasPrefix(got, "#") {
		t.Fatalf("markdown prefix not stripped: %q", got)
	}
	if !strings.Contains(got, "revisar la póliza") {
		t.Fatalf("lost content: %q", got)
	}

	long := strings.Repeat("palabra ", 60)
	capped := SanitizeProgress(long, nil)
	if len([]rune(capped)) > maxProgressRunes+2 {
		t.Fatalf("not capped: len=%d", len([]rune(capped)))
	}
	if !strings.HasSuffix(capped, "…") {
		t.Fatalf("expected ellipsis suffix: %q", capped)
	}
}

func TestFallbackProgressLabel(t *testing.T) {
	es := FallbackProgressLabel("es", "search_knowledge", "")
	if strings.Contains(strings.ToLower(es), "search_knowledge") || es == "" {
		t.Fatalf("bad es label: %q", es)
	}
	en := FallbackProgressLabel("en", "delegate_to_support", "Support Specialist")
	if strings.Contains(strings.ToLower(en), "delegate_to_support") || !strings.Contains(strings.ToLower(en), "specialist") {
		t.Fatalf("bad en delegate label: %q", en)
	}
}
