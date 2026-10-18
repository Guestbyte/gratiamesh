package extraction

import (
	"strings"
	"testing"
)

func TestCleanText_normalizesWhitespace(t *testing.T) {
	in := "  hello   world\r\n\r\n\n\nfoo  "
	got := CleanText(in)
	if got != "hello world\n\nfoo" {
		t.Fatalf("got %q", got)
	}
}

func TestRecursiveChunk_prefersParagraphBreaks(t *testing.T) {
	text := "Paragraph one.\n\nParagraph two has more words in it.\n\nParagraph three."
	chunks := RecursiveChunk(text, 40, 0)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d: %v", len(chunks), chunks)
	}
	for i, c := range chunks {
		if len(c) > 40 {
			t.Fatalf("chunk %d exceeds size: len=%d %q", i, len(c), c)
		}
	}
}

func TestRecursiveChunk_overlap(t *testing.T) {
	text := stringsRepeat("word ", 200)
	chunks := RecursiveChunk(text, 100, 20)
	if len(chunks) < 2 {
		t.Fatal("expected overlap chunks")
	}
}

func stringsRepeat(s string, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(s)
	}
	return b.String()
}
