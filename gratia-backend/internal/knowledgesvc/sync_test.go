package knowledgesvc

import "testing"

func TestIsSyncableKey(t *testing.T) {
	tests := []struct {
		key  string
		want bool
	}{
		{"docs/guide.pdf", true},
		{"readme.md", true},
		{"data/archive.zip", false},
		{"image.png", true},
		{"photos/scan.JPEG", true},
		{"notes.TXT", true},
		{"notebook.ipynb", false},
		{"data/archive.zip", false},
	}
	for _, tc := range tests {
		if got := isSyncableKey(tc.key); got != tc.want {
			t.Fatalf("isSyncableKey(%q) = %v, want %v", tc.key, got, tc.want)
		}
	}
}

func TestGuessContentType(t *testing.T) {
	if guessContentType("x.pdf") != "application/pdf" {
		t.Fatal("pdf")
	}
	if guessContentType("x.md") != "text/markdown" {
		t.Fatal("md")
	}
	if guessContentType("x.png") != "image/png" {
		t.Fatal("png")
	}
	if guessContentType("x.webp") != "image/webp" {
		t.Fatal("webp")
	}
}
