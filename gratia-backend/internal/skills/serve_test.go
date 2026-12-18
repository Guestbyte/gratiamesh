package skills

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServeSkillMarkdown(t *testing.T) {
	rec := httptest.NewRecorder()
	Serve(rec, httptest.NewRequest(http.MethodGet, "/skills/gratia-operate/SKILL.md", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(body), "name: gratia-operate") {
		t.Fatalf("missing skill frontmatter: %s", body[:min(200, len(body))])
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/markdown") {
		t.Fatalf("content-type %q", ct)
	}
}

func TestServeIndexAndTraversal(t *testing.T) {
	rec := httptest.NewRecorder()
	Serve(rec, httptest.NewRequest(http.MethodGet, "/skills", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("index status %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "/skills/gratia-operate/SKILL.md") {
		t.Fatalf("index missing skill: %s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	Serve(rec, httptest.NewRequest(http.MethodGet, "/skills/../embed.go", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal status %d", rec.Code)
	}
}

func TestEmbeddedReferences(t *testing.T) {
	for _, p := range []string{
		"/skills/gratia-operate/references/connect.md",
		"/skills/gratia-operate/references/cli.md",
		"/skills/gratia-operate/references/rest.md",
		"/skills/gratia-operate/references/operate.md",
	} {
		rec := httptest.NewRecorder()
		Serve(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status %d", p, rec.Code)
		}
	}
}
