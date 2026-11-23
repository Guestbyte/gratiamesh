package extraction

import (
	"context"
	"strings"
	"testing"

	"gratia/internal/db"
)

func TestNewDefaultRegistry_RoutesByMode(t *testing.T) {
	reg := NewDefaultRegistry(NewTikaClient())

	if e, ok := reg.ForContentType("text/plain", ModeTika); !ok || e.Name() != "tika-text" {
		t.Fatalf("tika mode text/plain should hit short-circuit: ok=%v name=%v", ok, nameOrEmpty(e))
	}
	if e, ok := reg.ForContentType("application/pdf", ModeTika); !ok || e.Name() != "tika" {
		t.Fatalf("tika mode application/pdf should hit TikaExtractor: ok=%v name=%v", ok, nameOrEmpty(e))
	}

	if e, ok := reg.ForContentType("application/json", ModeInternal); !ok || e.Name() != "internal-text" {
		t.Fatalf("internal mode application/json should hit short-circuit: ok=%v name=%v", ok, nameOrEmpty(e))
	}
	if e, ok := reg.ForContentType("application/pdf", ModeInternal); !ok || e.Name() != "pdfcpu" {
		t.Fatalf("internal mode application/pdf should hit pdfcpu: ok=%v name=%v", ok, nameOrEmpty(e))
	}
	if e, ok := reg.ForContentType("image/png", ModeInternal); !ok || e.Name() != "image-vision" {
		t.Fatalf("internal mode image/png should hit image-vision: ok=%v name=%v", ok, nameOrEmpty(e))
	}
	if e, ok := reg.ForContentType("application/vnd.openxmlformats-officedocument.wordprocessingml.document", ModeInternal); !ok || e.Name() != "docx" {
		t.Fatalf("internal mode docx should resolve: ok=%v name=%v", ok, nameOrEmpty(e))
	}
	if _, ok := reg.ForContentType("application/msword", ModeInternal); ok {
		t.Fatalf("legacy .doc must NOT resolve on internal (no silent bridge)")
	}
}

func TestTextExtractor_RoundTrip(t *testing.T) {
	ex := &TextExtractor{name: "test"}
	res, err := ex.Extract(context.Background(), strings.NewReader("hello\nworld"), ExtractOptions{MaxBytes: 1024})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if res.Text != "hello\nworld" {
		t.Fatalf("text round-trip: got %q", res.Text)
	}
	if res.ExtractorName != "test" {
		t.Fatalf("extractor name: got %q", res.ExtractorName)
	}
}

func TestTextExtractor_RejectsOversize(t *testing.T) {
	ex := &TextExtractor{name: "test"}
	if _, err := ex.Extract(context.Background(), strings.NewReader("aaaa"), ExtractOptions{MaxBytes: 2}); err == nil {
		t.Fatalf("expected oversize error")
	}
}

func TestResolveMaxBytes_DefaultsTo50MiB(t *testing.T) {
	if got := ResolveMaxBytes(db.GratiaAppSetting{}); got != DefaultMaxBytes {
		t.Fatalf("zero-value row should yield default, got %d", got)
	}
}

func TestResolveMaxBytes_ClampsHigh(t *testing.T) {
	row := db.GratiaAppSetting{ExtractionMaxBytes: MaxMaxBytes + 1}
	if got := ResolveMaxBytes(row); got != MaxMaxBytes {
		t.Fatalf("over-max should clamp, got %d", got)
	}
}

func TestResolveMaxBytes_ClampsLow(t *testing.T) {
	row := db.GratiaAppSetting{ExtractionMaxBytes: 100}
	if got := ResolveMaxBytes(row); got != MinMaxBytes {
		t.Fatalf("under-min should clamp, got %d", got)
	}
}

func nameOrEmpty(e Extractor) string {
	if e == nil {
		return ""
	}
	return e.Name()
}
