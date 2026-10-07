package configbundle

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
)

func TestUnpackRejectsCompressedInputOverLimit(t *testing.T) {
	_, err := unpackWithLimits([]byte("not relevant"), 4, 100, 10, 100)
	if err == nil {
		t.Fatal("expected compressed input limit error")
	}
}

func TestUnpackRejectsTooManyEntries(t *testing.T) {
	archive, err := Pack(map[string][]byte{"a": []byte("a"), "b": []byte("b"), "c": []byte("c")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = unpackWithLimits(archive, 1000, 1000, 2, 100)
	if err == nil {
		t.Fatal("expected archive entry limit error")
	}
}

func TestUnpackRejectsTotalExpandedSizeOverLimit(t *testing.T) {
	archive, err := Pack(map[string][]byte{"a": []byte("12345"), "b": []byte("67890")})
	if err != nil {
		t.Fatal(err)
	}
	_, err = unpackWithLimits(archive, 1000, 8, 10, 100)
	if err == nil {
		t.Fatal("expected expanded archive size limit error")
	}
}

func TestUnpackCountsPAXMetadataTowardExpandedLimit(t *testing.T) {
	var compressed bytes.Buffer
	gz := gzip.NewWriter(&compressed)
	tarWriter := tar.NewWriter(gz)
	header := &tar.Header{
		Name: "a.txt", Mode: 0o644, Size: 1, Format: tar.FormatPAX,
		PAXRecords: map[string]string{"comment": strings.Repeat("x", 4096)},
	}
	if err := tarWriter.WriteHeader(header); err != nil {
		t.Fatal(err)
	}
	if _, err := tarWriter.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	_, err := unpackWithLimits(compressed.Bytes(), 1<<20, 1024, 10, 100)
	if err == nil {
		t.Fatal("expected PAX metadata to count toward expanded archive limit")
	}
}
