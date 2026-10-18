package extraction

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

const (
	mimeDOCX = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
)

// DOCXExtractor extracts plaintext from Word Open XML packages.
type DOCXExtractor struct{}

func NewDOCXExtractor() *DOCXExtractor { return &DOCXExtractor{} }

func (d *DOCXExtractor) Name() string { return "docx" }
func (d *DOCXExtractor) ContentTypes() []string {
	return []string{mimeDOCX}
}

func (d *DOCXExtractor) Extract(ctx context.Context, r io.Reader, opts ExtractOptions) (*ExtractionResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(r, opts.MaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read docx: %w", err)
	}
	if int64(len(raw)) > opts.MaxBytes {
		return nil, fmt.Errorf("docx exceeds extraction max bytes (%d)", opts.MaxBytes)
	}
	text, err := extractDOCX(raw)
	if err != nil {
		return nil, err
	}
	return &ExtractionResult{Text: text, ExtractorName: d.Name()}, nil
}

func extractDOCX(raw []byte) (string, error) {
	zr, err := openZipLimited(raw)
	if err != nil {
		return "", err
	}
	var docXML []byte
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docXML, err = readZipFile(f, MaxZipSingleEntry)
			if err != nil {
				return "", err
			}
			break
		}
	}
	if len(docXML) == 0 {
		return "", fmt.Errorf("docx missing word/document.xml")
	}
	return extractOOXMLTextRuns(docXML, "http://schemas.openxmlformats.org/wordprocessingml/2006/main")
}

// extractOOXMLTextRuns walks Word/PowerPoint XML and concatenates w:t / a:t text.
func extractOOXMLTextRuns(raw []byte, preferNS string) (string, error) {
	dec := xml.NewDecoder(bytes.NewReader(stripXMLDoctype(raw)))
	dec.Strict = false
	var b strings.Builder
	var inText bool
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("xml decode: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			local := t.Name.Local
			ns := t.Name.Space
			switch local {
			case "t":
				if preferNS == "" || ns == preferNS || ns == "" ||
					strings.Contains(ns, "wordprocessingml") ||
					strings.Contains(ns, "drawingml") {
					inText = true
				}
			case "tab":
				b.WriteByte('\t')
			case "br", "cr":
				b.WriteByte('\n')
			case "p", "pPr":
				if local == "p" && b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
					b.WriteByte('\n')
				}
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inText = false
			}
			if t.Name.Local == "p" && b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
				b.WriteByte('\n')
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		}
	}
	return strings.TrimSpace(b.String()), nil
}
