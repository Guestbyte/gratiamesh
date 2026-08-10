package extraction

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// extractPDFTextViaPdftotext runs poppler `pdftotext` when available.
// Handles CID / Identity-H / ToUnicode fonts that scrapePDFContentStream
// cannot decode. Soft-fails if the binary is missing (same pattern as pdftoppm).
func extractPDFTextViaPdftotext(ctx context.Context, pdf []byte) (string, error) {
	if len(pdf) == 0 {
		return "", fmt.Errorf("empty pdf")
	}
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		return "", fmt.Errorf("pdftotext not found (install poppler-utils): %w", err)
	}

	dir, err := os.MkdirTemp("", "gratia-pdftotext-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	inPath := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(inPath, pdf, 0o600); err != nil {
		return "", err
	}
	outPath := filepath.Join(dir, "out.txt")

	cmd := exec.CommandContext(ctx, bin, "-layout", "-enc", "UTF-8", inPath, outPath)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("pdftotext: %s", msg)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(raw)), nil
}
