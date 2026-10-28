package runstep

import (
	"context"
	"strings"
	"testing"
)

func TestDetectSpanishAndEnglish(t *testing.T) {
	if got := Detect("Quiero consultar el manual de vacaciones", "en"); got != "es" {
		t.Fatalf("es=%s", got)
	}
	if got := Detect("Please search the knowledge base for me", "es"); got != "en" {
		t.Fatalf("en=%s", got)
	}
	if got := Detect("ok", "es"); got != "es" {
		t.Fatalf("fallback=%s", got)
	}
}

func TestResolveLocalePreference(t *testing.T) {
	got := ResolveLocale("ok", "es-ES", "en-US,en;q=0.8")
	if got != "es" {
		t.Fatalf("got %s", got)
	}
	got = ResolveLocale("Voy a validar si el informe está listo", "en", "")
	if got != "es" {
		t.Fatalf("message override %s", got)
	}
}

func TestLabelAndCompact(t *testing.T) {
	ctx := Bind(context.Background(), "es", func(s Step) {})
	var got []Step
	ctx = Bind(ctx, "es", func(s Step) { got = append(got, s) })
	Emit(ctx, Step{ID: "tool:1", Kind: "tool_start", Status: "running", Tool: "search_knowledge", Display: "search knowledge"})
	Emit(ctx, Step{ID: "tool:1", Kind: "tool_end", Status: "done", Tool: "search_knowledge", Display: "search knowledge"})
	if len(got) != 2 {
		t.Fatalf("emitted %d", len(got))
	}
	if !strings.Contains(got[0].Label, "Ejecutando") {
		t.Fatalf("label %q", got[0].Label)
	}
	if got[1].Seq != 2 {
		t.Fatalf("seq %d", got[1].Seq)
	}
	compact := Compact(got)
	if len(compact) != 1 || compact[0].Status != "done" {
		t.Fatalf("compact %+v", compact)
	}
	meta := Meta(got)
	if len(meta) != 1 || meta[0]["label"] == "" {
		t.Fatalf("meta %+v", meta)
	}
}

func TestEmitNoopWithoutBinder(t *testing.T) {
	Emit(context.Background(), Step{Kind: "tool_start", Tool: "x"})
}
