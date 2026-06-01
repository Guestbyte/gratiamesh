package chatmedia

import (
	"context"
	"encoding/base64"
	"testing"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsImageContentType(t *testing.T) {
	assert.True(t, IsImageContentType("image/png"))
	assert.True(t, IsImageContentType("IMAGE/JPEG"))
	assert.False(t, IsImageContentType("application/pdf"))
	assert.False(t, IsImageContentType(""))
}

func TestOpenAIMessageContent_IncludesImagePart(t *testing.T) {
	mem := storage.NewMapStore()
	storage.SetDefault(mem)
	t.Cleanup(func() { storage.SetDefault(storage.NoopStore()) })

	ctx := context.Background()
	msgID := uuid.New()
	key := storage.Key(storage.PrefixChat, uuid.New().String()+"/"+msgID.String(), "photo.png")
	png := []byte{0x89, 0x50, 0x4e, 0x47}
	require.NoError(t, mem.Put(ctx, key, "image/png", png))

	lister := &fakeAttachmentLister{attachments: map[uuid.UUID][]db.GratiaChatAttachment{
		msgID: {{
			FileName:    "photo.png",
			ContentType: "image/png",
			StorageKey:  key,
		}},
	}}

	content, err := OpenAIMessageContent(ctx, lister, db.GratiaChatMessage{
		ID:      msgID,
		Role:    "user",
		Content: "describe this",
	})
	require.NoError(t, err)

	parts, ok := content.([]map[string]interface{})
	require.True(t, ok)
	require.GreaterOrEqual(t, len(parts), 2)

	var imageURL string
	for _, part := range parts {
		if part["type"] == "image_url" {
			img := part["image_url"].(map[string]interface{})
			imageURL, _ = img["url"].(string)
		}
	}
	require.Contains(t, imageURL, "data:image/png;base64,")
	raw, err := base64.StdEncoding.DecodeString(imageURL[len("data:image/png;base64,"):])
	require.NoError(t, err)
	assert.Equal(t, png, raw)
}

type fakeAttachmentLister struct {
	attachments map[uuid.UUID][]db.GratiaChatAttachment
}

func (f *fakeAttachmentLister) ListChatAttachmentsByMessage(_ context.Context, messageID uuid.NullUUID) ([]db.GratiaChatAttachment, error) {
	if !messageID.Valid {
		return nil, nil
	}
	return f.attachments[messageID.UUID], nil
}
