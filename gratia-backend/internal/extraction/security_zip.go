package extraction

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"strings"
)

// Zip bomb / archive limits for Office Open XML containers (DOCX/PPTX/XLSX).
const (
	MaxZipEntries          = 10_000
	MaxZipUncompressed     = 200 << 20 // 200 MiB total uncompressed
	MaxZipSingleEntry      = 50 << 20  // 50 MiB per entry
	MaxZipCompressionRatio = 100       // uncompressed/compressed per entry
)

// openZipLimited validates a ZIP payload against bomb limits and returns a reader.
func openZipLimited(raw []byte) (*zip.Reader, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}
	if len(zr.File) > MaxZipEntries {
		return nil, fmt.Errorf("zip has too many entries (%d > %d)", len(zr.File), MaxZipEntries)
	}
	var totalUncompressed uint64
	for _, f := range zr.File {
		if f.UncompressedSize64 > MaxZipSingleEntry {
			return nil, fmt.Errorf("zip entry %q too large (%d bytes)", f.Name, f.UncompressedSize64)
		}
		totalUncompressed += f.UncompressedSize64
		if totalUncompressed > MaxZipUncompressed {
			return nil, fmt.Errorf("zip uncompressed size exceeds limit (%d)", MaxZipUncompressed)
		}
		if f.CompressedSize64 > 0 {
			ratio := float64(f.UncompressedSize64) / float64(f.CompressedSize64)
			if ratio > MaxZipCompressionRatio && f.UncompressedSize64 > 1<<20 {
				return nil, fmt.Errorf("zip entry %q suspicious compression ratio %.0f", f.Name, ratio)
			}
		}
	}
	return zr, nil
}

// readZipFile reads one entry with a hard size cap (defense in depth beyond
// the UncompressedSize64 header, which can lie).
func readZipFile(f *zip.File, maxBytes int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	limited := io.LimitReader(rc, maxBytes+1)
	b, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > maxBytes {
		return nil, fmt.Errorf("zip entry %q exceeds read limit", f.Name)
	}
	return b, nil
}

// newSafeXMLDecoder returns an xml.Decoder that refuses external entities.
// Go's encoding/xml never expands external entities by default; we still
// strip DOCTYPE declarations defensively before decode where applicable.
func stripXMLDoctype(b []byte) []byte {
	s := string(b)
	lower := strings.ToLower(s)
	if !strings.Contains(lower, "<!doctype") && !strings.Contains(lower, "<!entity") {
		return b
	}
	// Drop DOCTYPE / ENTITY declarations; keep the rest of the document.
	var out strings.Builder
	out.Grow(len(s))
	i := 0
	for i < len(s) {
		if i+9 <= len(s) && strings.EqualFold(s[i:i+9], "<!doctype") {
			if end := strings.Index(s[i:], ">"); end >= 0 {
				i += end + 1
				continue
			}
		}
		if i+8 <= len(s) && strings.EqualFold(s[i:i+8], "<!entity") {
			if end := strings.Index(s[i:], ">"); end >= 0 {
				i += end + 1
				continue
			}
		}
		out.WriteByte(s[i])
		i++
	}
	return []byte(out.String())
}
