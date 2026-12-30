package extraction

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"gratia/internal/llmgateway"
	"gratia/internal/metrics"
)

const (
	defaultTesseractLang          = "spa"
	defaultTesseractMinConfidence = 65.0
	defaultTesseractPageTimeout   = 30 * time.Second
	minOCRUsefulRunes             = 20
	maxOCRGarbageRatio            = 0.25
)

// Global semaphore: run at most ONE local Tesseract OCR page at a time per worker.
var tesseractPageSem = make(chan struct{}, 1)

// TesseractResult holds parsed text and mean word confidence from Tesseract TSV output.
type TesseractResult struct {
	Text           string
	MeanConfidence float64
	WordCount      int
}

// RunTesseractFile executes tesseract on a single image file with OMP_THREAD_LIMIT=1
// under the global single-page semaphore.
func RunTesseractFile(ctx context.Context, imagePath string, cfg OCRConfig) (TesseractResult, error) {
	bin, err := exec.LookPath("tesseract")
	if err != nil {
		return TesseractResult{}, fmt.Errorf("tesseract not found: %w", err)
	}
	cfg = DefaultOCRConfig(cfg)

	select {
	case tesseractPageSem <- struct{}{}:
		defer func() { <-tesseractPageSem }()
	case <-ctx.Done():
		return TesseractResult{}, ctx.Err()
	}

	timeout := defaultTesseractPageTimeout
	if cfg.TimeoutSeconds > 0 && time.Duration(cfg.TimeoutSeconds)*time.Second < timeout {
		timeout = time.Duration(cfg.TimeoutSeconds) * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.CommandContext(runCtx, bin,
		imagePath, "stdout",
		"-l", cfg.TesseractLang,
		"--oem", "1",
		"--psm", "3",
		"tsv",
	)
	cmd.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return TesseractResult{}, fmt.Errorf("tesseract: %s", msg)
	}
	return parseTesseractTSV(stdout.Bytes()), nil
}

// RunTesseractBytes writes image bytes to a temporary file, runs Tesseract, and cleans up.
func RunTesseractBytes(ctx context.Context, raw []byte, ext string, cfg OCRConfig) (TesseractResult, error) {
	if len(raw) == 0 {
		return TesseractResult{}, fmt.Errorf("empty image")
	}
	if ext == "" {
		ext = ".png"
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	f, err := os.CreateTemp("", "gratia-ocr-*"+ext)
	if err != nil {
		return TesseractResult{}, err
	}
	path := f.Name()
	defer os.Remove(path)
	if _, err := f.Write(raw); err != nil {
		f.Close()
		return TesseractResult{}, err
	}
	if err := f.Close(); err != nil {
		return TesseractResult{}, err
	}
	return RunTesseractFile(ctx, path, cfg)
}

func parseTesseractTSV(raw []byte) TesseractResult {
	lines := strings.Split(string(raw), "\n")
	var out strings.Builder
	var confSum float64
	var wordCount int
	lastKey := ""
	lastPar := ""

	for i, line := range lines {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) < 12 {
			continue
		}
		text := strings.TrimSpace(cols[11])
		if text == "" {
			continue
		}
		conf, err := strconv.ParseFloat(strings.TrimSpace(cols[10]), 64)
		if err != nil || conf < 0 {
			continue
		}
		confSum += conf
		wordCount++

		parKey := cols[2] + ":" + cols[3]
		lineKey := parKey + ":" + cols[4]
		if out.Len() > 0 {
			if parKey != lastPar {
				out.WriteString("\n\n")
			} else if lineKey != lastKey {
				out.WriteByte('\n')
			} else {
				out.WriteByte(' ')
			}
		}
		out.WriteString(text)
		lastPar = parKey
		lastKey = lineKey
	}

	mean := 0.0
	if wordCount > 0 {
		mean = confSum / float64(wordCount)
	}
	return TesseractResult{
		Text:           strings.TrimSpace(out.String()),
		MeanConfidence: mean,
		WordCount:      wordCount,
	}
}

var (
	reFinancialHint = regexp.MustCompile("(?i)\\b(total|subtotal|importe|iva|base imponible|factura|invoice|amount|eur|usd)\\b|[€$£]")
	reMoneyAmount   = regexp.MustCompile("\\b\\d{1,3}(?:[.,]\\d{3})*[.,]\\d{2}\\b|\\b\\d+[.,]\\d{2}\\b")
	reIBANHint      = regexp.MustCompile("(?i)\\biban\\b")
	reIBANValue     = regexp.MustCompile("\\b[A-Z]{2}\\d{2}[A-Z0-9 ]{10,30}\\b")
	reTaxIDHint     = regexp.MustCompile("(?i)\\b(nif|cif|dni|nie)\\b")
	reTaxIDValue    = regexp.MustCompile("(?i)\\b[A-Z0-9][0-9]{7}[A-Z0-9]\\b|\\b[A-Z][0-9]{7,8}[A-Z0-9]?\\b")
)

// ValidateOCRText checks mean confidence plus deterministic content rules so
// high-confidence scans that silently drop table amounts or identifiers still
// trigger vision fallback.
func ValidateOCRText(text string, meanConf, minConf float64) (bool, string) {
	if minConf <= 0 {
		minConf = defaultTesseractMinConfidence
	}
	trimmed := strings.TrimSpace(text)
	nonSpace := 0
	garbage := 0
	for _, r := range trimmed {
		if unicode.IsSpace(r) {
			continue
		}
		nonSpace++
		if !isExpectedOCRRune(r) {
			garbage++
		}
	}
	if nonSpace < minOCRUsefulRunes {
		return false, fmt.Sprintf("too_few_chars (%d < %d)", nonSpace, minOCRUsefulRunes)
	}
	if meanConf < minConf {
		return false, fmt.Sprintf("low_confidence (%.1f < %.1f)", meanConf, minConf)
	}
	if float64(garbage)/float64(nonSpace) > maxOCRGarbageRatio || PDFTextLooksGarbled(trimmed) {
		return false, "high_garbage_ratio"
	}
	if reFinancialHint.MatchString(trimmed) && len(reMoneyAmount.FindAllString(trimmed, -1)) < 2 {
		return false, "missing_numeric_amounts"
	}
	if reIBANHint.MatchString(trimmed) && !reIBANValue.MatchString(strings.ToUpper(trimmed)) {
		return false, "missing_or_corrupt_iban"
	}
	if reTaxIDHint.MatchString(trimmed) && !reTaxIDValue.MatchString(trimmed) {
		return false, "missing_or_corrupt_tax_id"
	}
	return true, ""
}

func isExpectedOCRRune(r rune) bool {
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return true
	}
	return strings.ContainsRune(".,;:%€$£+-/()[]{}\"'¡!¿?@#&*_–—°ºª|\\=<>~", r)
}

// ocrScannedPDFPages runs page-by-page OCR on a scanned PDF using the configured
// mode (tesseract_then_vision, tesseract_only, or vision_only), capped at 16 pages.
func ocrScannedPDFPages(ctx context.Context, pdf []byte, pageCount int, cfg OCRConfig) (string, []string, error) {
	cfg = DefaultOCRConfig(cfg)
	maxPages := defaultPDFRasterMaxPages
	if cfg.MaxImages > 0 && cfg.MaxImages < maxPages {
		maxPages = cfg.MaxImages
	}
	var warnings []string
	if pageCount > maxPages {
		warnings = append(warnings, fmt.Sprintf("pdf has %d pages; OCR capped at first %d pages", pageCount, maxPages))
	}

	if cfg.Mode == OCRModeVisionOnly {
		rasterImgs, rastErr := RasterizePDFPages(ctx, pdf, maxPages, defaultPDFRasterDPI)
		if rastErr != nil {
			return "", append(warnings, fmt.Sprintf("pdf page raster OCR skipped: %v", rastErr)), nil
		}
		pageOCR, pageWarn, pageErr := describeRasterPDFPages(ctx, cfg, rasterImgs)
		warnings = append(warnings, pageWarn...)
		return pageOCR, warnings, pageErr
	}

	if len(pdf) == 0 {
		return "", warnings, fmt.Errorf("empty pdf")
	}
	dir, err := os.MkdirTemp("", "gratia-pdf-ocr-*")
	if err != nil {
		return "", warnings, err
	}
	defer os.RemoveAll(dir)

	inPath := filepath.Join(dir, "in.pdf")
	if err := os.WriteFile(inPath, pdf, 0o600); err != nil {
		return "", warnings, err
	}

	targetPages := maxPages
	if pageCount > 0 && pageCount < targetPages {
		targetPages = pageCount
	}

	var gw llmgateway.Gateway
	if cfg.Mode == OCRModeTesseractThenVision && strings.TrimSpace(cfg.Model) != "" {
		gw = llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase())
	}

	var out strings.Builder
	for page := 1; page <= targetPages; page++ {
		if err := ctx.Err(); err != nil {
			return strings.TrimSpace(out.String()), warnings, err
		}
		pgmPath, rastErr := rasterizePDFSinglePage(ctx, inPath, dir, page, defaultPDFRasterDPI, "gray")
		if rastErr != nil {
			// If pageCount was unknown (0), stop after last rendered page.
			if page > 1 && pageCount <= 0 {
				break
			}
			warnings = append(warnings, fmt.Sprintf("ocr page %d raster: %v", page, rastErr))
			continue
		}

		res, tessErr := RunTesseractFile(ctx, pgmPath, cfg)
		_ = os.Remove(pgmPath)

		valid := false
		reason := ""
		if tessErr != nil {
			reason = tessErr.Error()
		} else {
			valid, reason = ValidateOCRText(res.Text, res.MeanConfidence, cfg.TesseractMinConfidence)
		}

		pageText := ""
		if valid {
			pageText = res.Text
		} else if cfg.Mode == OCRModeTesseractThenVision && gw != nil {
			warnings = append(warnings, fmt.Sprintf("ocr page %d tesseract fallback to vision (%s)", page, reason))
			if !TryConsumeOCRDayBudget(1, cfg.MaxImagesPerDay) {
				w := fmt.Sprintf("ocr page %d: vision fallback skipped (%s, per worker process)", page, OCRSkipDayBudget)
				warnings = append(warnings, w)
				metrics.AddOCRImage("skipped")
				pageText = res.Text
			} else {
				pngPath, pngErr := rasterizePDFSinglePage(ctx, inPath, dir, page, defaultPDFRasterDPI, "png")
				if pngErr != nil {
					warnings = append(warnings, fmt.Sprintf("ocr page %d vision png raster: %v", page, pngErr))
					pageText = res.Text
				} else {
					rawPNG, readErr := os.ReadFile(pngPath)
					_ = os.Remove(pngPath)
					if readErr != nil || len(rawPNG) == 0 || len(rawPNG) > maxOCRImageBytes {
						warnings = append(warnings, fmt.Sprintf("ocr page %d vision png read failed", page))
						pageText = res.Text
					} else {
						callCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutSeconds)*time.Second)
						vText, vErr := describeImageBifrost(callCtx, gw, cfg, ImageBuffer{
							Page: page,
							MIME: "image/png",
							Data: rawPNG,
							Name: fmt.Sprintf("page-%d.png", page),
						})
						cancel()
						if vErr != nil {
							warnings = append(warnings, fmt.Sprintf("ocr page %d vision fallback: %v", page, vErr))
							log.Printf("[extraction/ocr] page %d vision fallback failed: %v", page, vErr)
							pageText = res.Text
						} else {
							pageText = vText
						}
					}
				}
			}
		} else {
			warnings = append(warnings, fmt.Sprintf("ocr page %d tesseract validation: %s", page, reason))
			pageText = res.Text
		}

		if strings.TrimSpace(pageText) != "" {
			fmt.Fprintf(&out, "<!-- IMAGE_DESC_PAGE_%d -->\n%s\n<!-- END -->\n\n", page, strings.TrimSpace(pageText))
		}
	}
	return strings.TrimSpace(out.String()), warnings, nil
}

// NormalizeOCRMode returns a valid OCRMode, defaulting to tesseract_then_vision.
func NormalizeOCRMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case OCRModeTesseractOnly:
		return OCRModeTesseractOnly
	case OCRModeVisionOnly:
		return OCRModeVisionOnly
	default:
		return OCRModeTesseractThenVision
	}
}
