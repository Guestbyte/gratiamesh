package handlers

import (
	"bytes"
	"testing"
)

func TestDetectImageMIME(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	mime, err := detectImageMIME(png)
	if err != nil || mime != "image/png" {
		t.Fatalf("png: mime=%q err=%v", mime, err)
	}

	jpeg := []byte{0xff, 0xd8, 0xff, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	mime, err = detectImageMIME(jpeg)
	if err != nil || mime != "image/jpeg" {
		t.Fatalf("jpeg: mime=%q err=%v", mime, err)
	}

	_, err = detectImageMIME(bytes.Repeat([]byte{0}, 8))
	if err == nil {
		t.Fatal("expected error for invalid image")
	}
}
