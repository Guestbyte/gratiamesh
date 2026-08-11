package extraction

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

const mimePDF = "application/pdf"

// PDFCPUExtractor extracts text from digital PDFs via pdfcpu content streams
// (Tj/TJ operators). Embedded images may be OCR'd when opts.OCREnabled.
type PDFCPUExtractor struct{}

func NewPDFCPUExtractor() *PDFCPUExtractor { return &PDFCPUExtractor{} }

func (p *PDFCPUExtractor) Name() string { return "pdfcpu" }
func (p *PDFCPUExtractor) ContentTypes() []string {
	return []string{mimePDF}
}

func (p *PDFCPUExtractor) Extract(ctx context.Context, r io.Reader, opts ExtractOptions) (*ExtractionResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(r, opts.MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read pdf: %w", err)
	}
	if int64(len(raw)) > opts.MaxBytes {
		return nil, fmt.Errorf("pdf exceeds extraction max bytes (%d)", opts.MaxBytes)
	}

	timeout := 5 * time.Minute
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	type outcome struct {
		text string
		warn []string
		err  error
	}
	ch := make(chan outcome, 1)
	go func() {
		text, warn, err := extractPDF(ctx, raw, opts)
		ch <- outcome{text, warn, err}
	}()
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("pdf extraction timed out: %w", ctx.Err())
	case o := <-ch:
		if o.err != nil {
			return nil, o.err
		}
		return &ExtractionResult{
			Text:          o.text,
			Warnings:      o.warn,
			ExtractorName: p.Name(),
		}, nil
	}
}

func extractPDF(ctx context.Context, raw []byte, opts ExtractOptions) (string, []string, error) {
	var warnings []string
	pageCount := 0

	// Prefer poppler first: correct ToUnicode for Chrome/Skia Type3 + CID fonts,
	// and avoids a full pdfcpu content scrape on large exam dumps (100s of pages).
	if popplerText, popErr := extractPDFTextViaPdftotext(ctx, raw); popErr != nil {
		warnings = append(warnings, fmt.Sprintf("pdftotext unavailable: %v", popErr))
	} else if t := strings.TrimSpace(popplerText); t != "" {
		text := t
		if opts.OCREnabled {
			text, warnings = appendPDFOCR(ctx, raw, text, pageCount, opts, warnings)
		}
		return text, warnings, nil
	}

	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed

	var pages []string
	err := api.ExtractContent(bytes.NewReader(raw), nil, func(rd io.Reader, pageNr int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if pageNr > pageCount {
			pageCount = pageNr
		}
		b, err := io.ReadAll(io.LimitReader(rd, MaxZipSingleEntry))
		if err != nil {
			return err
		}
		pageText := scrapePDFContentStream(b)
		pageText = strings.TrimSpace(pageText)
		if pageText != "" {
			pages = append(pages, fmt.Sprintf("## Page %d\n%s", pageNr, pageText))
		}
		return nil
	}, conf)
	if err != nil {
		return "", warnings, fmt.Errorf("pdfcpu extract content: %w", err)
	}

	text := strings.TrimSpace(strings.Join(pages, "\n\n"))
	if PDFTextLooksGarbled(text) {
		warnings = append(warnings, "discarded garbled pdfcpu scrape")
		text = ""
	}

	if opts.OCREnabled {
		text, warnings = appendPDFOCR(ctx, raw, text, pageCount, opts, warnings)
	}

	if text == "" {
		warnings = append(warnings, "no digital text extracted (CID/scanned PDF? install poppler-utils, enable OCR, or use mode tika)")
	}
	return text, warnings, nil
}

func appendPDFOCR(ctx context.Context, raw []byte, text string, pageCount int, opts ExtractOptions, warnings []string) (string, []string) {
	ocrText, ocrWarn, ocrErr := describePDFImages(ctx, raw, opts.OCRConfig)
	warnings = append(warnings, ocrWarn...)
	if ocrErr != nil {
		warnings = append(warnings, fmt.Sprintf("ocr: %v", ocrErr))
	}
	if strings.TrimSpace(ocrText) != "" {
		if text != "" {
			text += "\n\n"
		}
		text += ocrText
	}

	// Scanned PDFs: rasterize pages with poppler and run vision OCR.
	if PDFNeedsPageRasterOCR(text, pageCount) {
		cfg := DefaultOCRConfig(opts.OCRConfig)
		maxPages := cfg.MaxImages
		if maxPages <= 0 {
			maxPages = defaultPDFRasterMaxPages
		}
		rasterImgs, rastErr := RasterizePDFPages(ctx, raw, maxPages, defaultPDFRasterDPI)
		if rastErr != nil {
			warnings = append(warnings, fmt.Sprintf("pdf page raster OCR skipped: %v", rastErr))
		} else {
			pageOCR, pageWarn, pageErr := describeRasterPDFPages(ctx, cfg, rasterImgs)
			warnings = append(warnings, pageWarn...)
			if pageErr != nil {
				warnings = append(warnings, fmt.Sprintf("pdf page raster OCR: %v", pageErr))
			}
			if strings.TrimSpace(pageOCR) != "" {
				if text != "" {
					text += "\n\n"
				}
				text += pageOCR
			}
		}
	}
	return text, warnings
}

var (
	rePDFLiteral = regexp.MustCompile(`\((?:\\.|[^\\)])*\)`)
	rePDFHex     = regexp.MustCompile(`<([0-9A-Fa-f\s]+)>`)
)

// scrapePDFContentStream pulls printable strings from Tj / TJ operands.
// This is best-effort for digital PDFs; complex encodings may yield gaps.
func scrapePDFContentStream(stream []byte) string {
	s := string(stream)
	var parts []string

	// Capture (... ) Tj and [...] TJ string operands via literals.
	for _, m := range rePDFLiteral.FindAllString(s, -1) {
		inner := m[1 : len(m)-1]
		decoded := decodePDFString(inner)
		decoded = strings.TrimSpace(decoded)
		if decoded == "" || !isMostlyPrintable(decoded) {
			continue
		}
		parts = append(parts, decoded)
	}
	for _, m := range rePDFHex.FindAllStringSubmatch(s, -1) {
		if len(m) < 2 {
			continue
		}
		decoded := decodePDFHex(m[1])
		decoded = strings.TrimSpace(decoded)
		if decoded == "" || !isMostlyPrintable(decoded) {
			continue
		}
		parts = append(parts, decoded)
	}
	return strings.Join(parts, " ")
}

func decodePDFString(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'b', 'f':
				// ignore
			case '(', ')', '\\':
				b.WriteByte(s[i])
			case '\n', '\r':
				// line continuation
			default:
				// octal \ddd
				if s[i] >= '0' && s[i] <= '7' {
					val := int(s[i] - '0')
					for n := 0; n < 2 && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '7'; n++ {
						i++
						val = val*8 + int(s[i]-'0')
					}
					b.WriteByte(byte(val))
				} else {
					b.WriteByte(s[i])
				}
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func decodePDFHex(hex string) string {
	hex = strings.ReplaceAll(hex, " ", "")
	if len(hex)%2 == 1 {
		hex += "0"
	}
	out := make([]byte, 0, len(hex)/2)
	for i := 0; i+1 < len(hex); i += 2 {
		var v byte
		for _, c := range []byte{hex[i], hex[i+1]} {
			v <<= 4
			switch {
			case c >= '0' && c <= '9':
				v |= c - '0'
			case c >= 'a' && c <= 'f':
				v |= c - 'a' + 10
			case c >= 'A' && c <= 'F':
				v |= c - 'A' + 10
			}
		}
		out = append(out, v)
	}
	if utf8.Valid(out) {
		return string(out)
	}
	// Latin-1 fallback
	runes := make([]rune, len(out))
	for i, c := range out {
		runes[i] = rune(c)
	}
	return string(runes)
}

func isMostlyPrintable(s string) bool {
	if s == "" {
		return false
	}
	printable := 0
	total := 0
	for _, r := range s {
		total++
		if r == '\n' || r == '\r' || r == '\t' || (r >= 32 && r != 127) {
			printable++
		}
	}
	return total > 0 && float64(printable)/float64(total) >= 0.8
}

// PDFTextLooksGarbled detects pdfcpu scrape artifacts from CID/Type3 fonts:
// many single-character tokens ("T O P I C") that are not real words.
func PDFTextLooksGarbled(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	// Strip our "## Page N" markers before scoring.
	lines := strings.Split(s, "\n")
	var b strings.Builder
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "## Page ") {
			continue
		}
		b.WriteString(line)
		b.WriteByte(' ')
	}
	body := strings.TrimSpace(b.String())
	if body == "" {
		return false
	}
	tokens := strings.Fields(body)
	if len(tokens) < 20 {
		return false
	}
	single := 0
	for _, tok := range tokens {
		if utf8.RuneCountInString(tok) == 1 {
			single++
		}
	}
	return float64(single)/float64(len(tokens)) >= 0.45
}
