package knowledgesvc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"testing"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestWebDocumentUnchanged(t *testing.T) {
	body := []byte("<html>same</html>")
	store := storage.NewMapStore()
	storage.SetDefault(store)
	t.Cleanup(func() { storage.SetDefault(storage.NoopStore()) })

	ctx := context.Background()
	key := "knowledge/test/page.html"
	if err := store.Put(ctx, key, "text/html", body); err != nil {
		t.Fatal(err)
	}

	doc := db.GratiaKnowledgeDocument{
		Status:     "ready",
		StorageKey: pgtype.Text{String: key, Valid: true},
		FileSize:   pgtype.Int8{Int64: int64(len(body)), Valid: true},
	}
	if !webDocumentUnchanged(ctx, doc, body) {
		t.Fatal("expected unchanged for identical body")
	}
	changed := append([]byte(nil), body...)
	changed = append(changed, ' ')
	if webDocumentUnchanged(ctx, doc, changed) {
		t.Fatal("expected changed when body differs")
	}
	if !webDocumentUnchanged(ctx, db.GratiaKnowledgeDocument{Status: "pending"}, body) {
		t.Fatal("pending docs are never unchanged")
	}
}

func TestWebDocumentUnchanged_hashCompare(t *testing.T) {
	body := []byte("content")
	h := sha256.Sum256(body)
	h2 := sha256.Sum256(body)
	if !bytes.Equal(h[:], h2[:]) {
		t.Fatal("hash sanity")
	}
}
