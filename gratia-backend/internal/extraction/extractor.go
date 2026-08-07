// Package extraction hosts the runtime abstraction that turns raw document
// bytes into plaintext. Fase 1 introduces the Extractor interface and a
// Registry; only TikaExtractor and the text short-circuit are wired up.
// Parsers for Office/PDF and the Bifrost OCR pipeline land in Fase 2/3.
//
// See docs/PLAN_EXTRACTION_INTERNAL.md.
package extraction

import (
	"context"
	"io"

	"github.com/google/uuid"
)

// Mode selects the runtime extraction backend for a knowledge collection.
//
//   - ModeTika: Apache Tika sidecar (HTTP). Default and only fully wired
//     backend in Fase 1.
//   - ModeInternal: in-process Go stack. Fase 1 accepts text short-circuit
//     inputs only; other content types return an explicit error. Office
//     and PDF parsers arrive in Fase 2/3.
type Mode string

const (
	ModeTika     Mode = "tika"
	ModeInternal Mode = "internal"
)

// ModeInherit is used only on knowledge.extraction_mode and resolves to
// app_settings.extraction_mode. It is never returned by ResolveMode.
const ModeInherit Mode = "inherit"

// ExtractOptions carries per-call knobs. MaxBytes is enforced before the
// stream is passed to any extractor. OCR fields are reserved for Fase 3.
type ExtractOptions struct {
	FileName   string
	MaxBytes   int64
	OCREnabled bool
	OCRConfig  OCRConfig
}

// OCRConfig describes a Bifrost multimodal call for image description.
// Fase 1 leaves the wiring empty; Fase 3 fills it in.
type OCRConfig struct {
	// BifrostBaseURL is kept for symmetry (future per-tenant routing) but
	// ignored in Fase 3: the URL comes from the global BIFROST_BASE_URL to
	// honour the "single LLM gateway" principle.
	BifrostBaseURL string
	Model          string
	LLMID          uuid.UUID
	Prompt         string
	TimeoutSeconds int
	MaxImages      int
	Concurrency    int
}

// ExtractionResult is the outcome of a single extract call. Warnings are
// non-fatal (e.g. OCR failure on one image); Text is always set when err
// is nil.
type ExtractionResult struct {
	Text          string
	Warnings      []string
	ExtractorName string
	Metadata      map[string]any
}

// Extractor is implemented by TikaExtractor (HTTP) and by future in-process
// parsers. Implementations MUST treat the reader as single-use and bounded
// by opts.MaxBytes (the registry enforces this before calling).
type Extractor interface {
	// Name returns the stable identifier used in metrics and logs.
	Name() string
	// ContentTypes lists the MIME types the extractor is willing to handle.
	// An empty slice means "catch-all for non-text types" (Tika today).
	ContentTypes() []string
	// Extract reads from r and returns plaintext. The caller wraps r in a
	// LimitedReader sized to opts.MaxBytes before invoking Extract.
	Extract(ctx context.Context, r io.Reader, opts ExtractOptions) (*ExtractionResult, error)
}