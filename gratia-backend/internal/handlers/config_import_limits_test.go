package handlers

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"gratia/internal/storage"
)

func TestConfigImportS3ObjectUsesBoundedReadAndReturns413(t *testing.T) {
	store := &configImportLimitedReadTestStore{}
	w := httptest.NewRecorder()
	body, ok := loadConfigImportS3Object(w, httptest.NewRequest(http.MethodPost, "/", nil), store, "bundle")
	if ok || body != nil {
		t.Fatalf("oversized object accepted: ok=%v body=%d bytes", ok, len(body))
	}
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status=%d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
	if store.limit != maxConfigImportBytes {
		t.Fatalf("read limit=%d, want %d", store.limit, maxConfigImportBytes)
	}
}

type configImportLimitedReadTestStore struct {
	storage.Store
	limit int64
}

func (s *configImportLimitedReadTestStore) GetLimited(_ context.Context, _ string, maxBytes int64) ([]byte, string, error) {
	s.limit = maxBytes
	return nil, "", storage.ErrObjectTooLarge
}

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
