package extraction

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	defaultPDFRasterDPI      = 150
	defaultPDFRasterMaxPages = 16
	sparsePDFCharsPerPage    = 40
)

// PDFNeedsPageRasterOCR reports whether digital text is too sparse for a
// scanned/image-only PDF (caller should rasterize pages when OCR is on).
func PDFNeedsPageRasterOCR(digitalText string, pageCount int) bool {
	text := strings.TrimSpace(digitalText)
	if text == "" {
		return true
	}
	if pageCount <= 0 {
		pageCount = 1
	}
	return utf8.RuneCountInString(text)/pageCount < sparsePDFCharsPerPage
}

// RasterizePDFPages renders PDF pages to PNG via poppler `pdftoppm` when
// available. Soft-fails with a descriptive error if the binary is missing
// (dev without poppler, distroless api). License: poppler is an external
// process — not linked — so MuPDF/AGPL is avoided.
func RasterizePDFPages(ctx context.Context, pdf []byte, maxPages, dpi int) ([]ImageBuffer, error) {
	if maxPages <= 0 {
		maxPages = defaultPDFRasterMaxPages
	}
	if dpi <= 0 {
		dpi = defaultPDFRasterDPI
	}
	if len(pdf) == 0 {
		return nil, fmt.Errorf("empty pdf")
	}
	bin, err := exec.LookPath("pdftoppm")
	if err != nil {
		return nil, fmt.Errorf("pdftoppm not found (install poppler-utils for scanned PDF OCR): %w", err)
	}

	dir, err := os.MkdirTemp("", "gratia-pdf-raster-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	inPath := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(inPath, pdf, 0o600); err != nil {
		return nil, err
	}
	outPrefix := filepath.Join(dir, "page")

	cmd := exec.CommandContext(ctx, bin,
		"-png",
		"-r", strconv.Itoa(dpi),
		"-f", "1",
		"-l", strconv.Itoa(maxPages),
		inPath,
		outPrefix,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("pdftoppm: %s", msg)
	}

	matches, err := filepath.Glob(outPrefix + "-*.png")
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	var out []ImageBuffer
	for _, path := range matches {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if len(raw) == 0 || len(raw) > maxOCRImageBytes {
			continue
		}
		// Validate PNG
		if _, err := png.DecodeConfig(bytes.NewReader(raw)); err != nil {
			continue
		}
		base := filepath.Base(path)
		page := parsePdftoppmPage(base)
		out = append(out, ImageBuffer{
			Page: page,
			MIME: "image/png",
			Data: raw,
			Name: base,
		})
		if len(out) >= maxPages {
			break
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("pdftoppm produced no page images")
	}
	return out, nil
}

func parsePdftoppmPage(name string) int {
	// page-1.png / page-01.png
	name = strings.TrimSuffix(name, filepath.Ext(name))
	i := strings.LastIndex(name, "-")
	if i < 0 {
		return 1
	}
	n, err := strconv.Atoi(name[i+1:])
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// rasterizePDFSinglePage renders one PDF page to grayscale PGM ("gray") or PNG ("png")
// using poppler pdftoppm. Caller removes the returned file after use.
func rasterizePDFSinglePage(ctx context.Context, inPath, dir string, pageNum, dpi int, format string) (string, error) {
	if dpi <= 0 {
		dpi = defaultPDFRasterDPI
	}
	bin, err := exec.LookPath("pdftoppm")
	if err != nil {
		return "", fmt.Errorf("pdftoppm not found (install poppler-utils for scanned PDF OCR): %w", err)
	}
	flag := "-gray"
	fileExt := ".pgm"
	if format == "png" {
		flag = "-png"
		fileExt = ".png"
	}
	outPrefix := filepath.Join(dir, fmt.Sprintf("single-%s-%d", format, pageNum))
	pageStr := strconv.Itoa(pageNum)
	cmd := exec.CommandContext(ctx, bin,
		flag,
		"-singlefile",
		"-r", strconv.Itoa(dpi),
		"-f", pageStr,
		"-l", pageStr,
		inPath,
		outPrefix,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("pdftoppm: %s", msg)
	}
	outPath := outPrefix + fileExt
	st, err := os.Stat(outPath)
	if err != nil || st.Size() == 0 {
		return "", fmt.Errorf("pdftoppm produced no output for page %d", pageNum)
	}
	return outPath, nil
}
