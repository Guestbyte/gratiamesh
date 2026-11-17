package chatmedia

import (
	"context"
	"testing"
)

func TestResolveCitationsSkipsEmptyChunk(t *testing.T) {
	out := ResolveCitations(context.Background(), nil, []CitationInput{
		{ChunkID: "", Snippet: "x"},
		{ChunkID: "c1", KnowledgeID: "k1", Snippet: "hello", Score: 0.8, FileName: "a.md", SourceURI: "https://ex.com"},
	})
	if len(out) != 1 {
		t.Fatalf("len=%d want 1", len(out))
	}
	if out[0]["chunk_id"] != "c1" || out[0]["snippet"] != "hello" || out[0]["file_name"] != "a.md" {
		t.Fatalf("got %#v", out[0])
	}
}
