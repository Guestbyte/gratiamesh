package extraction

import (
	"context"
	"fmt"
	"io"
)

// TikaExtractor adapts the legacy TikaClient (HTTP PUT to Apache Tika) to
// the Extractor interface. It accepts any non-text content type as a
// catch-all.
type TikaExtractor struct {
	client *TikaClient
}

// NewTikaExtractor wraps an existing TikaClient. May be nil to mean "no
// Tika available" — the registry will skip the catch-all for the tika
// mode in that case.
func NewTikaExtractor(client *TikaClient) *TikaExtractor {
	if client == nil {
		return nil
	}
	return &TikaExtractor{client: client}
}

// Name returns the stable identifier used in logs and metrics.
func (t *TikaExtractor) Name() string { return "tika" }

// ContentTypes returns nil to signal "catch-all": the registry routes any
// non-text MIME to this extractor when mode=tika.
func (t *TikaExtractor) ContentTypes() []string { return nil }

func (t *TikaExtractor) Extract(ctx context.Context, r io.Reader, opts ExtractOptions) (*ExtractionResult, error) {
	if t == nil || t.client == nil {
		return nil, fmt.Errorf("tika extractor not configured")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Wrap the reader with a hard cap to honour opts.MaxBytes without
	// loading the whole file into memory before Tika sees it.
	limited := io.LimitReader(r, opts.MaxBytes+1)
	text, err := t.client.Extract(ctx, "application/octet-stream", opts.FileName, limited)
	if err != nil {
		return nil, fmt.Errorf("tika: %w", err)
	}
	return &ExtractionResult{
		Text:          text,
		ExtractorName: t.Name(),
	}, nil
}
