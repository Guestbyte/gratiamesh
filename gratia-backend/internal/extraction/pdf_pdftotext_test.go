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

func TestPDFTextLooksGarbled(t *testing.T) {
	garbled := `## Page 1
8 S T M G 5 Y I W X M S R 7 I X 8 S T M G 5 Y I W X M S R = S Y E V I G S R I G S R ¬ K Y V M R K T V S N I G X W`
	if !PDFTextLooksGarbled(garbled) {
		t.Fatal("expected garbled scrape to be detected")
	}
	ok := "Topic 1 - Question Set 1 You are configuring project metrics for dashboards in Azure DevOps."
	if PDFTextLooksGarbled(ok) {
		t.Fatal("expected normal sentence not garbled")
	}
	if PDFTextLooksGarbled("") || PDFTextLooksGarbled("short") {
		t.Fatal("empty/short should not be garbled")
	}
}

func TestPDFCPUExtractor_PrefersPdftotextOverGarbledScrape(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext not installed")
	}
	raw, err := os.ReadFile("/tmp/az400.pdf")
	if err != nil {
		t.Skip("fixture missing: /tmp/az400.pdf")
	}
	ex := NewPDFCPUExtractor()
	// Cap read for speed; Extract still sees full buffer we pass — use first 3MB
	// is not valid PDF truncation. Always pass full file; pdftotext-first is fast enough.
	res, err := ex.Extract(context.Background(), bytes.NewReader(raw), ExtractOptions{MaxBytes: 50 << 20})
	if err != nil {
		t.Fatal(err)
	}
	if PDFTextLooksGarbled(res.Text) {
		t.Fatalf("result still looks garbled; len=%d head=%q", len(res.Text), truncStr(res.Text, 120))
	}
	if !containsFold(res.Text, "azure devops") && !containsFold(res.Text, "question") {
		t.Fatalf("expected real exam text, head=%q", truncStr(res.Text, 200))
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
