package extraction

import (
	"strings"
	"testing"
)

func TestScrapePDFContentStream(t *testing.T) {
	stream := []byte(`BT /F1 12 Tf 100 700 Td (Hello World) Tj ET`)
	got := scrapePDFContentStream(stream)
	if !strings.Contains(got, "Hello World") {
		t.Fatalf("got %q", got)
	}
}

func TestDecodePDFString_Escapes(t *testing.T) {
	got := decodePDFString(`Hello\nWorld\051`)
	if !strings.Contains(got, "Hello") || !strings.Contains(got, "World") {
		t.Fatalf("got %q", got)
	}
}

func TestParseOCRConfigJSON_Defaults(t *testing.T) {
	cfg := ParseOCRConfigJSON([]byte(`{}`))
	if cfg.Prompt == "" || cfg.TimeoutSeconds <= 0 || cfg.MaxImages <= 0 {
		t.Fatalf("defaults missing: %+v", cfg)
	}
}
