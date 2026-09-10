package extraction

import (
	"context"
	"fmt"
	"io"
	"sync"
)

// Registry resolves an Extractor for a given (mode, content_type) pair.
// Implementations MUST be safe for concurrent reads after construction.
type Registry interface {
	ForContentType(contentType string, mode Mode) (Extractor, bool)
	SupportedContentTypes(mode Mode) []string
}

// TextShortCircuitContentTypes lists the MIME types that the in-process
// "internal" mode handles in Fase 1 without consulting Tika. Anything not
// in this list returns an explicit "unsupported" error so admins can tell
// that Fase 2/3 parsers haven't shipped yet.
var TextShortCircuitContentTypes = []string{
	"text/plain",
	"text/markdown",
	"text/html",
	"text/csv",
	"text/xml",
	"application/json",
	"application/x-ndjson",
}

// memoryRegistry is the production in-process registry. Constructed once
// at startup via NewDefaultRegistry.
type memoryRegistry struct {
	mu        sync.RWMutex
	byMode    map[Mode]map[string]Extractor
	catchAll  map[Mode]Extractor
	modeOrder []Mode
}

// NewDefaultRegistry wires extractors for both modes.
//
//   - ModeTika: text short-circuit + TikaExtractor catch-all.
//   - ModeInternal: text short-circuit + Office/PDF in-process parsers
//     (no catch-all — unsupported MIME stays an explicit error).
func NewDefaultRegistry(tika *TikaClient) Registry {
	r := &memoryRegistry{
		byMode:   map[Mode]map[string]Extractor{},
		catchAll: map[Mode]Extractor{},
	}
	tikaExtractor := NewTikaExtractor(tika)
	r.register(ModeTika, TextShortCircuitContentTypes, &TextExtractor{name: "tika-text"})
	r.catchAll[ModeTika] = tikaExtractor

	internalShort := &TextExtractor{name: "internal-text"}
	r.register(ModeInternal, TextShortCircuitContentTypes, internalShort)
	r.register(ModeInternal, []string{mimeDOCX}, NewDOCXExtractor())
	r.register(ModeInternal, []string{mimePPTX}, NewPPTXExtractor())
	r.register(ModeInternal, []string{mimeXLSX}, NewXLSXExtractor())
	r.register(ModeInternal, []string{mimePDF}, NewPDFCPUExtractor())
	r.register(ModeInternal, ImageContentTypes, NewImageExtractor())

	r.modeOrder = []Mode{ModeTika, ModeInternal}
	return r
}

func (r *memoryRegistry) register(mode Mode, contentTypes []string, e Extractor) {
	m, ok := r.byMode[mode]
	if !ok {
		m = map[string]Extractor{}
		r.byMode[mode] = m
	}
	for _, ct := range contentTypes {
		m[normalizeContentType(ct)] = e
	}
}

func (r *memoryRegistry) ForContentType(ct string, mode Mode) (Extractor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.byMode[mode]
	if !ok {
		return nil, false
	}
	if e, ok := m[normalizeContentType(ct)]; ok {
		return e, true
	}
	if e, ok := r.catchAll[mode]; ok {
		return e, true
	}
	return nil, false
}

func (r *memoryRegistry) SupportedContentTypes(mode Mode) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.byMode[mode]
	if !ok {
		return nil
	}
	out := make([]string, 0, len(m))
	for ct, e := range m {
		// Skip the text short-circuit when reporting tika capabilities —
		// admins don't want to see "text/plain" listed under tika, it's
		// implicit. We expose both modes uniformly to keep the contract
		// simple; filtering happens in the handler.
		_ = e
		out = append(out, ct)
	}
	return out
}

func normalizeContentType(ct string) string {
	out := make([]byte, 0, len(ct))
	for i := 0; i < len(ct); i++ {
		c := ct[i]
		switch {
		case c >= 'A' && c <= 'Z':
			c = c - 'A' + 'a'
		}
		out = append(out, c)
	}
	return string(out)
}

// TextExtractor is the no-op extractor for plain-text MIME types. It
// decodes the reader as UTF-8 (replacing invalid sequences with the
// replacement character) and returns it verbatim. Used by both modes so
// plain Markdown / JSON / HTML bypass Tika even when tika is the active
// mode (the Tika sidecar is heavy for already-structured text).
type TextExtractor struct {
	name string
}

func (t *TextExtractor) Name() string         { return t.name }
func (t *TextExtractor) ContentTypes() []string { return append([]string(nil), TextShortCircuitContentTypes...) }

func (t *TextExtractor) Extract(ctx context.Context, r io.Reader, opts ExtractOptions) (*ExtractionResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(r, opts.MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read text: %w", err)
	}
	if int64(len(b)) > opts.MaxBytes {
		return nil, fmt.Errorf("text exceeds extraction max bytes (%d)", opts.MaxBytes)
	}
	return &ExtractionResult{
		Text:          toValidUTF8(string(b)),
		ExtractorName: t.name,
	}, nil
}

// toValidUTF8 replaces invalid UTF-8 bytes with the replacement character.
// We do NOT use strings.ToValidUTF8 here to keep behaviour deterministic
// across Go versions (the strings helper silently truncates after the
// first invalid byte in some releases).
func toValidUTF8(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '\uFFFD' || r >= 0 {
			out = append(out, r)
		}
	}
	return string(out)
}