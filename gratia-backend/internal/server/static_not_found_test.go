package server

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestStaticAssetExists(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":              &fstest.MapFile{Data: []byte("home")},
		"admin/index.html":              &fstest.MapFile{Data: []byte("console")},
		"admin/build/agents/index.html": &fstest.MapFile{Data: []byte("agents")},
		"404.html":                &fstest.MapFile{Data: []byte("missing")},
		"favicon.ico":             &fstest.MapFile{Data: []byte("ico")},
	}
	cases := []struct {
		path string
		want bool
	}{
		{"/", true},
		{"/admin/", true},
		{"/admin/build/agents/", true},
		{"/favicon.ico", true},
		{"/404.html", true},
		{"/nope", false},
		{"/admin/missing", false},
		{"/app/c/00000000-0000-4000-8000-000000000000", false},
	}
	for _, tc := range cases {
		if got := staticAssetExists(fsys, tc.path); got != tc.want {
			t.Errorf("staticAssetExists(%q)=%v want %v", tc.path, got, tc.want)
		}
	}
}

func TestSpaIndexFallback(t *testing.T) {
	cases := map[string]string{
		"/app/c/4cfcf015-7713-4d15-b372-17d9a780217c": "app/index.html",
		"/app/":                                       "",
		"/admin/build/playground/":                    "",
	}
	for path, want := range cases {
		if got := spaIndexFallback(path); got != want {
			t.Errorf("spaIndexFallback(%q)=%q want %q", path, got, want)
		}
	}
}

func TestSpaFallbackServesAppChat(t *testing.T) {
	fsys := fstest.MapFS{
		"app/index.html": &fstest.MapFile{Data: []byte("<html id=app-chat></html>")},
	}
	reqPath := "/app/c/4cfcf015-7713-4d15-b372-17d9a780217c"
	if staticAssetExists(fsys, reqPath) {
		t.Fatal("deep link should not exist as static file")
	}
	fb := spaIndexFallback(reqPath)
	if fb == "" {
		t.Fatal("expected spa fallback")
	}
	b, err := fs.ReadFile(fsys, fb)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "app-chat") {
		t.Fatalf("body=%q", b)
	}
}

func TestServeNotFoundPage(t *testing.T) {
	fsys := fstest.MapFS{
		"404.html": &fstest.MapFile{Data: []byte("<html>404</html>")},
	}
	rec := httptest.NewRecorder()
	serveNotFoundPage(rec, fsys)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("content-type=%q", ct)
	}
	if body := rec.Body.String(); body != "<html>404</html>" {
		t.Fatalf("body=%q", body)
	}
}

func TestServeNotFoundPageFallback(t *testing.T) {
	var fsys fs.FS = fstest.MapFS{}
	rec := httptest.NewRecorder()
	serveNotFoundPage(rec, fsys)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d", rec.Code)
	}
}
