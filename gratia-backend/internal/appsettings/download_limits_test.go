package appsettings

import (
	"testing"

	"gratia/internal/db"
)

func TestResolveKnowledgeDownloadMaxBytes(t *testing.T) {
	if got := ResolveKnowledgeDownloadMaxBytes(db.GratiaAppSetting{}); got != KnowledgeDownloadMaxBytesDefault {
		t.Fatalf("empty=%d want %d", got, KnowledgeDownloadMaxBytesDefault)
	}
	if got := ResolveKnowledgeDownloadMaxBytes(db.GratiaAppSetting{KnowledgeDownloadMaxBytes: 100}); got != KnowledgeDownloadMaxBytesMin {
		t.Fatalf("low clamp=%d", got)
	}
	big := KnowledgeDownloadMaxBytesMax + 1
	if got := ResolveKnowledgeDownloadMaxBytes(db.GratiaAppSetting{KnowledgeDownloadMaxBytes: big}); got != KnowledgeDownloadMaxBytesMax {
		t.Fatalf("high clamp=%d", got)
	}
	want := int64(32 << 20)
	if got := ResolveKnowledgeDownloadMaxBytes(db.GratiaAppSetting{KnowledgeDownloadMaxBytes: want}); got != want {
		t.Fatalf("got=%d", got)
	}
}
