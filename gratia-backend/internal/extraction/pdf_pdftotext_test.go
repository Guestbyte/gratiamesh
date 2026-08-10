package extraction

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
)

func TestExtractPDFTextViaPdftotext_CheatSheet(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	raw, err := os.ReadFile("/tmp/cheat-langchain.pdf")
	if err != nil {
		t.Skip("fixture missing: /tmp/cheat-langchain.pdf")
	}
	text, err := extractPDFTextViaPdftotext(context.Background(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains([]byte(text), []byte("LangChain")) && !containsFold(text, "langchain") {
		t.Fatalf("expected LangChain in text, got len=%d head=%q", len(text), truncStr(text, 120))
	}
}

func TestPDFCPUExtractor_FallsBackToPdftotext(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	raw, err := os.ReadFile("/tmp/cheat-langchain.pdf")
	if err != nil {
		t.Skip("fixture missing")
	}
	ex := NewPDFCPUExtractor()
	res, err := ex.Extract(context.Background(), bytes.NewReader(raw), ExtractOptions{MaxBytes: 50 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Text) < 100 {
		t.Fatalf("expected substantial text via pdftotext fallback, got len=%d warnings=%v", len(res.Text), res.Warnings)
	}
}

func containsFold(s, sub string) bool {
	return bytes.Contains(bytes.ToLower([]byte(s)), bytes.ToLower([]byte(sub)))
}

func truncStr(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
