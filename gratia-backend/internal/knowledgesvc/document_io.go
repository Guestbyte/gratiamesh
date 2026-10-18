package knowledgesvc

import (
	"context"
	"strings"
	"unicode/utf8"

	"gratia/internal/db"
)

const PreviewTextMaxRunes = 12000

// LoadDocumentBytes loads raw file bytes and content type for a document row.
func LoadDocumentBytes(ctx context.Context, doc db.GratiaKnowledgeDocument) ([]byte, string, error) {
	return loadDocumentBytes(ctx, doc)
}

// PreviewDocument returns extracted/plain text for UI preview.
func PreviewDocument(ctx context.Context, doc db.GratiaKnowledgeDocument) (text, note string, truncated bool, err error) {
	stored := strings.TrimSpace(pgText(doc.ExtractedText))
	if stored != "" {
		text, truncated = truncateRunes(stored, PreviewTextMaxRunes)
		return text, "", truncated, nil
	}
	raw, contentType, err := loadDocumentBytes(ctx, doc)
	if err != nil {
		return "", "Could not load file: " + err.Error(), false, nil
	}
	ct := contentType
	if ct == "" {
		ct = pgText(doc.ContentType)
	}
	q := db.New(db.Pool)
	out, err := extractText(ctx, q, doc.KnowledgeID, ct, doc.FileName, pgText(doc.SourceURI), raw, false)
	if err != nil {
		return "", err.Error(), false, nil
	}
	if strings.TrimSpace(out) == "" {
		return "", "No text could be extracted from this file.", false, nil
	}
	text, truncated = truncateRunes(out, PreviewTextMaxRunes)
	return text, "", truncated, nil
}

func truncateRunes(s string, max int) (string, bool) {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s, false
	}
	runes := []rune(s)
	return string(runes[:max]), true
}
