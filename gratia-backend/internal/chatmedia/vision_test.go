package chatmedia

import (
	"context"
	"strings"
	"testing"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

type stubAttachmentLister struct {
	atts []db.GratiaChatAttachment
}

func (s stubAttachmentLister) ListChatAttachmentsByMessage(_ context.Context, _ uuid.NullUUID) ([]db.GratiaChatAttachment, error) {
	return s.atts, nil
}

func TestBuildEinoParts_IncludesImageIDAndName(t *testing.T) {
	prev := storage.Default()
	store := storage.NewMapStore()
	storage.SetDefault(store)
	t.Cleanup(func() { storage.SetDefault(prev) })

	attID := uuid.New()
	key := "chat/sess/" + attID.String() + "/ticket.jpg"
	if err := store.Put(context.Background(), key, "image/jpeg", []byte{0xff, 0xd8, 0xff}); err != nil {
		t.Fatal(err)
	}
	lister := stubAttachmentLister{atts: []db.GratiaChatAttachment{{
		ID:          attID,
		FileName:    "ticket.jpg",
		ContentType: "image/jpeg",
		StorageKey:  key,
	}}}
	parts, err := buildEinoParts(context.Background(), lister, uuid.New(), "Guarda esta factura")
	if err != nil {
		t.Fatalf("buildEinoParts: %v", err)
	}
	if len(parts) != 3 {
		t.Fatalf("expected 3 parts (user text + image meta + image), got %d", len(parts))
	}
	if parts[1].Type != schema.ChatMessagePartTypeText || !strings.Contains(parts[1].Text, attID.String()) || !strings.Contains(parts[1].Text, "ticket.jpg") {
		t.Fatalf("expected image metadata part with id and filename, got %+v", parts[1])
	}
	if parts[2].Type != schema.ChatMessagePartTypeImageURL || parts[2].Image == nil {
		t.Fatalf("expected image part, got %+v", parts[2])
	}
}
