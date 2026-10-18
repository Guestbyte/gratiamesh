package extraction

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

const (
	mimeXLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
)

// XLSXExtractor extracts plaintext from Excel Open XML workbooks via excelize.
type XLSXExtractor struct{}

func NewXLSXExtractor() *XLSXExtractor { return &XLSXExtractor{} }

func (x *XLSXExtractor) Name() string { return "xlsx" }
func (x *XLSXExtractor) ContentTypes() []string {
	return []string{mimeXLSX}
}

func (x *XLSXExtractor) Extract(ctx context.Context, r io.Reader, opts ExtractOptions) (*ExtractionResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(r, opts.MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read xlsx: %w", err)
	}
	if int64(len(raw)) > opts.MaxBytes {
		return nil, fmt.Errorf("xlsx exceeds extraction max bytes (%d)", opts.MaxBytes)
	}
	// Pre-validate zip bomb limits before handing to excelize.
	if _, err := openZipLimited(raw); err != nil {
		return nil, err
	}
	text, err := extractXLSX(raw)
	if err != nil {
		return nil, err
	}
	return &ExtractionResult{Text: text, ExtractorName: x.Name()}, nil
}

func extractXLSX(raw []byte) (string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(raw), excelize.Options{
		UnzipSizeLimit:      MaxZipUncompressed,
		UnzipXMLSizeLimit:   MaxZipSingleEntry,
		ShortDatePattern:    "yyyy-mm-dd",
	})
	if err != nil {
		return "", fmt.Errorf("open xlsx: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return "", fmt.Errorf("xlsx has no sheets")
	}
	var out strings.Builder
	for _, sheet := range sheets {
		rows, err := f.GetRows(sheet)
		if err != nil {
			return "", fmt.Errorf("sheet %q: %w", sheet, err)
		}
		if len(rows) == 0 {
			continue
		}
		if out.Len() > 0 {
			out.WriteString("\n\n")
		}
		fmt.Fprintf(&out, "## Sheet %s\n", sheet)
		for _, row := range rows {
			line := strings.Join(row, "\t")
			line = strings.TrimRight(line, "\t")
			if line == "" {
				continue
			}
			out.WriteString(line)
			out.WriteByte('\n')
		}
	}
	return strings.TrimSpace(out.String()), nil
}
