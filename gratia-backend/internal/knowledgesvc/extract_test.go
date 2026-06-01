package knowledgesvc

import "testing"

func TestResolveContentType_pdfSniff(t *testing.T) {
	raw := []byte("%PDF-1.4\n%...")
	got := resolveContentType("text/plain", "doc.pdf", raw)
	if got != "application/pdf" {
		t.Fatalf("got %q want application/pdf", got)
	}
}

func TestResolveContentType_s3OctetStream(t *testing.T) {
	raw := []byte("%PDF-1.7")
	got := resolveContentType("application/octet-stream", "report.pdf", raw)
	if got != "application/pdf" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveContentType_plainTextPdfName(t *testing.T) {
	raw := []byte("%PDF-1.4")
	got := resolveContentType("text/plain; charset=utf-8", "x.pdf", raw)
	if got != "application/pdf" {
		t.Fatalf("got %q", got)
	}
}

func TestResolveContentType_emptyUsesExtension(t *testing.T) {
	got := resolveContentType("", "notes.md", []byte("# hi"))
	if got != "text/markdown" {
		t.Fatalf("got %q", got)
	}
}
