package extraction

import (
	"context"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/quick"
	"time"
	"unicode/utf8"
)

func TestPropertyContentTypeRoutingIsASCIICaseInsensitive(t *testing.T) {
	registry := NewDefaultRegistry(nil)
	property := func(contentType string) bool {
		lower, lowerOK := registry.ForContentType(contentType, ModeInternal)
		upper, upperOK := registry.ForContentType(strings.ToUpper(contentType), ModeInternal)
		if lowerOK != upperOK {
			return false
		}
		return !lowerOK || lower.Name() == upper.Name()
	}
	if err := quick.Check(property, &quick.Config{MaxCount: 1000, Rand: rand.New(rand.NewSource(2))}); err != nil {
		t.Fatal(err)
	}
}

func FuzzTextExtractorValidUTF8(f *testing.F) {
	f.Add([]byte("plain text"))
	f.Add([]byte{0xff, 0xfe, 0x00, 'x'})
	f.Add([]byte("json: {\"ok\":true}"))
	f.Fuzz(func(t *testing.T, data []byte) {
		result, err := (&TextExtractor{name: "fuzz"}).Extract(context.Background(), strings.NewReader(string(data)), ExtractOptions{MaxBytes: int64(len(data)) + 1})
		if err != nil {
			t.Fatalf("Extract: %v", err)
		}
		if result == nil || result.ExtractorName != "fuzz" {
			t.Fatalf("unexpected result: %#v", result)
		}
		if !utf8.ValidString(result.Text) {
			t.Fatalf("extractor returned invalid UTF-8: %q", result.Text)
		}
	})
}

func FuzzTikaExtractResponse(f *testing.F) {
	f.Add([]byte("extracted text"), 200)
	f.Add([]byte{0xff, 0x00, 'x'}, 200)
	f.Add([]byte("upstream error"), 503)
	f.Fuzz(func(t *testing.T, response []byte, status int) {
		if len(response) > 64*1024 {
			response = response[:64*1024]
		}
		status = 200 + int(uint(status)%400)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPut || r.URL.Path != "/tika" {
				t.Errorf("unexpected Tika request: %s %s", r.Method, r.URL.Path)
			}
			w.WriteHeader(status)
			_, _ = w.Write(response)
		}))
		defer server.Close()

		client := &TikaClient{baseURL: server.URL, client: server.Client(), timeout: time.Second}
		text, err := client.Extract(context.Background(), "application/octet-stream", "fuzz.bin", strings.NewReader("input"))
		if status == http.StatusOK {
			if err != nil {
				t.Fatalf("Extract returned error for 200: %v", err)
			}
			if !utf8.ValidString(text) {
				t.Fatalf("Tika response is not valid UTF-8: %q", text)
			}
			return
		}
		if err == nil || text != "" {
			t.Fatalf("status %d: got text %q, error %v", status, text, err)
		}
	})
}

func TestTikaNonOKResponseReturnsErrorWithoutText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, "upstream unavailable")
	}))
	defer server.Close()
	client := &TikaClient{baseURL: server.URL, client: server.Client(), timeout: time.Second}
	text, err := client.Extract(context.Background(), "application/pdf", "sample.pdf", strings.NewReader("pdf"))
	if err == nil || text != "" {
		t.Fatalf("got text %q, error %v; want empty text and an error", text, err)
	}
}
