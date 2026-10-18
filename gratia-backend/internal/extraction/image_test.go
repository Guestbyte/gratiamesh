package extraction

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestFormatImageKnowledgeMarkdown(t *testing.T) {
	got := FormatImageKnowledgeMarkdown("foto.png", "image/png", "### Visible text (OCR)\nHello")
	if !strings.Contains(got, ContentKindImageDesc) {
		t.Fatalf("missing content_kind marker: %q", got)
	}
	if !strings.Contains(got, "## Image: foto.png") {
		t.Fatalf("missing title: %q", got)
	}
	if !strings.Contains(got, "**source_mime:** image/png") {
		t.Fatalf("missing mime: %q", got)
	}
	if !strings.Contains(got, "<!-- IMAGE_DESC -->") || !strings.Contains(got, "<!-- END -->") {
		t.Fatalf("missing IMAGE_DESC fence: %q", got)
	}
	if !strings.Contains(got, "Hello") {
		t.Fatalf("missing body: %q", got)
	}
}

func TestImageExtractor_RequiresOCR(t *testing.T) {
	ex := NewImageExtractor()
	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0}
	_, err := ex.Extract(context.Background(), bytes.NewReader(png), ExtractOptions{
		FileName:   "x.png",
		MaxBytes:   DefaultMaxBytes,
		OCREnabled: false,
	})
	if err == nil || !strings.Contains(err.Error(), "vision LLM") {
		t.Fatalf("expected OCR required error, got %v", err)
	}
}

func TestPreferWholeImageDesc(t *testing.T) {
	body := FormatImageKnowledgeMarkdown("a.png", "image/png", strings.Repeat("word ", 50))
	if !PreferWholeImageDesc(body, 800) {
		t.Fatal("expected prefer whole for short image_desc")
	}
	chunks := Chunk(body, 800, 100)
	if len(chunks) != 1 {
		t.Fatalf("expected single chunk, got %d", len(chunks))
	}
	plain := "Just a normal paragraph about something else.\n\nAnd another."
	if PreferWholeImageDesc(plain, 800) {
		t.Fatal("plain text must not prefer whole")
	}
}

func TestResolveImageOCRPrompt(t *testing.T) {
	cfg := DefaultOCRConfig(OCRConfig{})
	if ResolveImageOCRPrompt(cfg) != defaultOCRPromptImage {
		t.Fatalf("default image prompt mismatch")
	}
	cfg.PromptImage = "custom image"
	if ResolveImageOCRPrompt(cfg) != "custom image" {
		t.Fatal("prompt_image should win")
	}
}

func TestSniffImageMIME(t *testing.T) {
	png := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	if sniffImageMIME(png, "") != mimePNG {
		t.Fatal("png")
	}
	jpg := []byte{0xFF, 0xD8, 0xFF, 0xE0}
	if sniffImageMIME(jpg, "") != mimeJPEG {
		t.Fatal("jpeg")
	}
}
