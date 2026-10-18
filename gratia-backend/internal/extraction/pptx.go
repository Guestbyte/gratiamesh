package extraction

import (
	"context"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
)

const (
	mimePPTX = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
)

// PPTXExtractor extracts plaintext from PowerPoint Open XML packages.
type PPTXExtractor struct{}

func NewPPTXExtractor() *PPTXExtractor { return &PPTXExtractor{} }

func (p *PPTXExtractor) Name() string { return "pptx" }
func (p *PPTXExtractor) ContentTypes() []string {
	return []string{mimePPTX}
}

func (p *PPTXExtractor) Extract(ctx context.Context, r io.Reader, opts ExtractOptions) (*ExtractionResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(r, opts.MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read pptx: %w", err)
	}
	if int64(len(raw)) > opts.MaxBytes {
		return nil, fmt.Errorf("pptx exceeds extraction max bytes (%d)", opts.MaxBytes)
	}
	text, err := extractPPTX(raw)
	if err != nil {
		return nil, err
	}
	return &ExtractionResult{Text: text, ExtractorName: p.Name()}, nil
}

func extractPPTX(raw []byte) (string, error) {
	zr, err := openZipLimited(raw)
	if err != nil {
		return "", err
	}
	var slides []string
	for _, f := range zr.File {
		base := path.Base(f.Name)
		dir := path.Dir(f.Name)
		if dir != "ppt/slides" || !strings.HasPrefix(base, "slide") || !strings.HasSuffix(base, ".xml") {
			continue
		}
		slides = append(slides, f.Name)
	}
	sort.Strings(slides)
	if len(slides) == 0 {
		return "", fmt.Errorf("pptx has no slides")
	}
	var out strings.Builder
	for i, name := range slides {
		var data []byte
		for _, f := range zr.File {
			if f.Name != name {
				continue
			}
			data, err = readZipFile(f, MaxZipSingleEntry)
			if err != nil {
				return "", err
			}
			break
		}
		if len(data) == 0 {
			continue
		}
		text, err := extractOOXMLTextRuns(data, "")
		if err != nil {
			return "", fmt.Errorf("slide %s: %w", name, err)
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n\n")
		}
		fmt.Fprintf(&out, "## Slide %d\n%s", i+1, text)
	}
	return strings.TrimSpace(out.String()), nil
}
