package handlers

import (
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/sandbox/workspace"
)

func TestWriteSafeArtifactHeadersForcesAttachmentForHTML(t *testing.T) {
	rec := httptest.NewRecorder()
	workspace.WriteSafeArtifactHeaders(rec, "report.html", "text/html; charset=utf-8")
	if got := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment;") {
		t.Fatalf("expected attachment Content-Disposition, got %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected nosniff, got %q", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "sandbox") {
		t.Fatalf("expected sandbox CSP, got %q", got)
	}
}
