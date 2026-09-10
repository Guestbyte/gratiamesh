package extraction

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestDOCXExtractor_ExtractsParagraph(t *testing.T) {
	raw := minimalDOCX("Hello GratiaMesh DOCX")
	ex := NewDOCXExtractor()
	res, err := ex.Extract(context.Background(), bytes.NewReader(raw), ExtractOptions{MaxBytes: DefaultMaxBytes})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if !strings.Contains(res.Text, "Hello GratiaMesh DOCX") {
		t.Fatalf("missing text, got %q", res.Text)
	}
}

func TestXLSXExtractor_ExtractsSheet(t *testing.T) {
	raw := minimalXLSX(t)
	ex := NewXLSXExtractor()
	res, err := ex.Extract(context.Background(), bytes.NewReader(raw), ExtractOptions{MaxBytes: DefaultMaxBytes})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if !strings.Contains(res.Text, "Alpha") || !strings.Contains(res.Text, "Beta") {
		t.Fatalf("missing cells, got %q", res.Text)
	}
}

func TestOpenZipLimited_RejectsTooManyEntries(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for i := 0; i < MaxZipEntries+5; i++ {
		w, err := zw.Create(fmt.Sprintf("e%d.txt", i))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte("x"))
	}
	_ = zw.Close()
	if _, err := openZipLimited(buf.Bytes()); err == nil {
		t.Fatal("expected too-many-entries error")
	}
}

func TestStripXMLDoctype(t *testing.T) {
	in := []byte(`<?xml version="1.0"?><!DOCTYPE foo [<!ENTITY xxe SYSTEM "file:///etc/passwd">]><root>ok</root>`)
	out := string(stripXMLDoctype(in))
	if strings.Contains(strings.ToLower(out), "<!doctype") || strings.Contains(strings.ToLower(out), "<!entity") {
		t.Fatalf("DOCTYPE/ENTITY not stripped: %s", out)
	}
	if !strings.Contains(out, "<root>ok</root>") {
		t.Fatalf("body lost: %s", out)
	}
}

func minimalDOCX(text string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	_ = writeZipString(zw, "[Content_Types].xml", `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"></Types>`)
	_ = writeZipString(zw, "word/document.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body><w:p><w:r><w:t>`+text+`</w:t></w:r></w:p></w:body>
</w:document>`)
	_ = zw.Close()
	return buf.Bytes()
}

func writeZipString(zw *zip.Writer, name, body string) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write([]byte(body))
	return err
}

func minimalXLSX(t *testing.T) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	_ = f.SetCellValue("Sheet1", "A1", "Alpha")
	_ = f.SetCellValue("Sheet1", "B1", "Beta")
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
