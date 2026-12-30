package extraction

import (
	"context"
	"io"

	"gratia/internal/llmgateway"

	"github.com/google/uuid"
)

// Mode selects the runtime extraction backend for a knowledge collection.
//
//   - ModeTika: Apache Tika sidecar (HTTP).
//   - ModeInternal: in-process Go stack (text + Office + PDF; OCR optional).
type Mode string

const (
	ModeTika     Mode = "tika"
	ModeInternal Mode = "internal"
	ModeAuto     Mode = "auto"
)

// ModeInherit is used only on knowledge.extraction_mode and resolves to
// app_settings.extraction_mode. It is never returned by ResolveMode.
const ModeInherit Mode = "inherit"

// ExtractOptions carries per-call knobs. MaxBytes is enforced before the
// stream is passed to any extractor.
type ExtractOptions struct {
	FileName   string
	MaxBytes   int64
	OCREnabled bool
	OCRConfig  OCRConfig
}

// OCRMode selects the OCR engine pipeline for scanned PDFs and images.
const (
	OCRModeTesseractThenVision = "tesseract_then_vision"
	OCRModeTesseractOnly       = "tesseract_only"
	OCRModeVisionOnly          = "vision_only"
)

// OCRConfig describes OCR execution (local Tesseract and/or Bifrost vision).
type OCRConfig struct {
	// BifrostBaseURL is kept for symmetry (future per-tenant routing) but
	// ignored: the URL comes from the global BIFROST_BASE_URL to honour
	// the "single LLM gateway" principle.
	BifrostBaseURL string
	Model          string
	LLMID          uuid.UUID
	Prompt         string // PDF embedded-image prompt (and legacy fallback)
	PromptImage    string // standalone image prompt (Fase 5b)
	TimeoutSeconds int
	MaxImages      int
	Concurrency    int
	// Fase 5c cost caps (0 = unlimited for day/sync).
	MaxImagesPerSync int
	MaxImagesPerDay  int
	SkipGlobs              []string
	Mode                   string  // tesseract_then_vision (default) | tesseract_only | vision_only
	TesseractLang          string  // default "spa"
	TesseractMinConfidence float64 // default 65
	// CallChat overrides the default Bifrost transport (e.g. for Model Pools with vision filtering & FinOps logging).
	CallChat func(ctx context.Context, req llmgateway.ChatRequest) ([]byte, error)
}

// ExtractionResult is the outcome of a single extract call. Warnings are
// non-fatal (e.g. OCR failure on one image); Text is set when err is nil
// (may be empty for blank docs).
type ExtractionResult struct {
	Text          string
	Warnings      []string
	ExtractorName string
	Metadata      map[string]any
}

// Extractor is implemented by TikaExtractor and in-process parsers.
// Implementations MUST treat the reader as single-use and bounded by
// opts.MaxBytes (the caller enforces this before calling).
type Extractor interface {
	Name() string
	ContentTypes() []string
	Extract(ctx context.Context, r io.Reader, opts ExtractOptions) (*ExtractionResult, error)
}
