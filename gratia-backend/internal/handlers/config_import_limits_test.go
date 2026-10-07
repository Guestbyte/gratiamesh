package handlers

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestParseConfigImportMultipartParsesSmallMetadataWithZeroMemoryThreshold(t *testing.T) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("dry_run", "true"); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	if err := parseConfigImportMultipart(httptest.NewRecorder(), req, 1024, 0); err != nil {
		t.Fatal(err)
	}
	if req.FormValue("dry_run") != "true" {
		t.Fatalf("dry_run=%q", req.FormValue("dry_run"))
	}
}

func TestParseConfigImportMultipartRemovesTemporaryFilesOnLimitError(t *testing.T) {
	tempDir := t.TempDir()
	t.Setenv("TMPDIR", tempDir)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", "bundle.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(file, strings.NewReader(strings.Repeat("x", 1024))); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	if err := parseConfigImportMultipart(httptest.NewRecorder(), req, 128, 0); err == nil {
		t.Fatal("expected request limit error")
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("left multipart temporary files behind: %v", entries)
	}
}

func TestParseConfigImportMultipartRejectsOversizedBody(t *testing.T) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	field, err := form.CreateFormField("payload")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(field, strings.NewReader(strings.Repeat("x", 256))); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())

	err = parseConfigImportMultipart(httptest.NewRecorder(), req, 128, 32)
	var maxErr *http.MaxBytesError
	if !errors.As(err, &maxErr) {
		t.Fatalf("expected request body limit error, got %v", err)
	}
}
