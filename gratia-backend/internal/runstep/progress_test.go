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

func TestSanitizeProgressSentenceBoundary(t *testing.T) {
	first := "Ya tengo los datos de la póliza y voy a revisar las condiciones."
	rest := strings.Repeat(" Después continúo con más detalle sobre el siguiente paso", 8)
	got := SanitizeProgress(first+" "+rest, nil)
	if got != first {
		t.Fatalf("expected sentence cut %q, got %q", first, got)
	}
	if strings.Contains(got, "…") {
		t.Fatalf("sentence cut should not add ellipsis: %q", got)
	}
}

func TestSanitizeProgressWordBoundary(t *testing.T) {
	long := strings.Repeat("palabra ", 80)
	got := SanitizeProgress(long, nil)
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected ellipsis: %q", got)
	}
	body := strings.TrimSuffix(got, "…")
	if strings.HasSuffix(body, "palab") || strings.Contains(body, "palabr") && !strings.HasSuffix(strings.TrimSpace(body), "palabra") {
		t.Fatalf("cut mid-word: %q", got)
	}
	for _, w := range strings.Fields(body) {
		if w != "palabra" {
			t.Fatalf("cut mid-word token %q in %q", w, got)
		}
	}
	if len([]rune(got)) > maxProgressRunes+1 {
		t.Fatalf("too long: %d", len([]rune(got)))
	}
}

func TestMetaKeepsProgressStyle(t *testing.T) {
	meta := Meta([]Step{{
		Seq: 1, ID: "progress:1", Kind: KindProgress, Status: "done",
		Label: "Buscando en la base de conocimiento…", Style: "timeline",
	}})
	if len(meta) != 1 || meta[0]["style"] != "timeline" {
		t.Fatalf("style lost in Meta: %#v", meta)
	}
}

func TestFallbackProgressLabel_SQLModes(t *testing.T) {
	if got := FallbackProgressLabel("es", "query_data_products", ""); got != "Consultando los datos certificados…" {
		t.Fatalf("Mode A label = %q", got)
	}
	if got := FallbackProgressLabel("es", "query_sql_connection_meridian", ""); got != "Consultando la base de datos…" {
		t.Fatalf("Mode B query label = %q", got)
	}
	if got := FallbackProgressLabel("es", "inspect_sql_schema_meridian", ""); got != "Revisando la estructura de la base de datos…" {
		t.Fatalf("Mode B inspect label = %q", got)
	}
}
