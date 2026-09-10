package server

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestStaticAssetExists(t *testing.T) {
	fsys := fstest.MapFS{
		"index.html":              &fstest.MapFile{Data: []byte("home")},
		"v2/index.html":           &fstest.MapFile{Data: []byte("console")},
		"v2/build/agents/index.html": &fstest.MapFile{Data: []byte("agents")},
		"404.html":                &fstest.MapFile{Data: []byte("missing")},
		"favicon.ico":             &fstest.MapFile{Data: []byte("ico")},
	}
	cases := []struct {
		path string
		want bool
	}{
		{"/", true},
		{"/v2/", true},
		{"/v2/build/agents/", true},
		{"/favicon.ico", true},
		{"/404.html", true},
		{"/nope", false},
		{"/v2/missing", false},
	}
	for _, tc := range cases {
		if got := staticAssetExists(fsys, tc.path); got != tc.want {
			t.Errorf("staticAssetExists(%q)=%v want %v", tc.path, got, tc.want)
		}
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
