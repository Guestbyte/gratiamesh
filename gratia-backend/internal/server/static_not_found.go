package server

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// staticAssetExists reports whether urlPath maps to a file (or dir/index.html)
// inside the embedded frontend dist.
func staticAssetExists(fsys fs.FS, urlPath string) bool {
	name := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if name == "" || name == "." {
		name = "index.html"
	}
	if openRegular(fsys, name) {
		return true
	}
	// Directory URL → index.html (Astro static).
	if !strings.Contains(path.Base(name), ".") {
		if openRegular(fsys, path.Join(name, "index.html")) {
			return true
		}
	}
	return false
}

// spaIndexFallback maps client-side routes with no static file to an index.html.
func spaIndexFallback(urlPath string) string {
	clean := path.Clean("/" + strings.TrimPrefix(urlPath, "/"))
	if strings.HasPrefix(clean, "/app/c/") {
		return "app/index.html"
	}
	// /embed/{uuid} → embed/index.html (channel id is client-side)
	if strings.HasPrefix(clean, "/embed/") {
		rest := strings.TrimPrefix(clean, "/embed/")
		if rest != "" && !strings.Contains(rest, "/") {
			return "embed/index.html"
		}
	}
	return ""
}

func openRegular(fsys fs.FS, name string) bool {
	f, err := fsys.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return false
	}
	return true
}

func serveEmbeddedFile(w http.ResponseWriter, fsys fs.FS, name string) bool {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return false
	}
	if strings.HasSuffix(name, ".html") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return true
}

func serveNotFoundPage(w http.ResponseWriter, fsys fs.FS) {
	b, err := fs.ReadFile(fsys, "404.html")
	if err != nil {
		http.Error(w, "404 page not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write(b)
}
