package knowledgesvc

import (
	"context"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestPreviewDocument_usesExtractedText(t *testing.T) {
	doc := db.GratiaKnowledgeDocument{
		ID:            uuid.New(),
		FileName:      "note.txt",
		ExtractedText: pgtype.Text{String: "hello world", Valid: true},
	}
	text, note, truncated, err := PreviewDocument(context.Background(), doc)
	if err != nil {
		t.Fatal(err)
	}
	if note != "" || truncated || text != "hello world" {
		t.Fatalf("got text=%q note=%q truncated=%v", text, note, truncated)
	}
}

func TestTruncateRunes(t *testing.T) {
	s := string(make([]rune, PreviewTextMaxRunes+10))
	out, truncated := truncateRunes(s, PreviewTextMaxRunes)
	if !truncated || len([]rune(out)) != PreviewTextMaxRunes {
		t.Fatalf("truncate failed: len=%d truncated=%v", len([]rune(out)), truncated)
	}
}
