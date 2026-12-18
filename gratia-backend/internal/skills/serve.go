package skills

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const filesRoot = "files"

// Serve writes an embedded skill file. Paths are /skills, /skills/, or /skills/<file>.
func Serve(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/skills")
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" {
		writeIndex(w)
		return
	}
	clean := path.Clean(rel)
	if clean == "." || strings.HasPrefix(clean, "..") || strings.Contains(clean, "\\") {
		http.NotFound(w, r)
		return
	}
	name := path.Join(filesRoot, clean)
	data, err := fs.ReadFile(FS, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType(clean))
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

func writeIndex(w http.ResponseWriter) {
	var b strings.Builder
	b.WriteString("# GratiaMesh skills\n\n")
	_ = fs.WalkDir(FS, filesRoot, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(p, filesRoot+"/")
		b.WriteString("- /skills/")
		b.WriteString(rel)
		b.WriteByte('\n')
		return nil
	})
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(b.String()))
}

func contentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".md"):
		return "text/markdown; charset=utf-8"
	case strings.HasSuffix(name, ".json"):
		return "application/json; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
