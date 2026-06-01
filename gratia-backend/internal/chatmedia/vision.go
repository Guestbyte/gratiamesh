package chatmedia

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// MaxInlineImageBytes limits base64 vision payloads per image (Gemini/OpenAI caps vary).
const MaxInlineImageBytes = 10 << 20

// AttachmentLister loads files linked to a chat message.
type AttachmentLister interface {
	ListChatAttachmentsByMessage(ctx context.Context, messageID uuid.NullUUID) ([]db.GratiaChatAttachment, error)
}

// IsImageContentType reports whether the MIME type can be sent as vision input.
func IsImageContentType(contentType string) bool {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	return strings.HasPrefix(ct, "image/")
}

// OpenAIMessageContent returns plain text or OpenAI-style multimodal content parts.
func OpenAIMessageContent(ctx context.Context, lister AttachmentLister, msg db.GratiaChatMessage) (interface{}, error) {
	if msg.Role != "user" {
		return msg.Content, nil
	}
	parts, err := buildParts(ctx, lister, msg.ID, msg.Content)
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		return msg.Content, nil
	}
	return parts, nil
}

// EnrichEinoMessage attaches UserInputMultiContent for user messages with image attachments.
func EnrichEinoMessage(ctx context.Context, lister AttachmentLister, msg db.GratiaChatMessage) *schema.Message {
	out := &schema.Message{
		Role:    schema.RoleType(msg.Role),
		Content: msg.Content,
	}
	if msg.Role != "user" {
		return out
	}
	parts, err := buildEinoParts(ctx, lister, msg.ID, msg.Content)
	if err != nil || len(parts) == 0 {
		return out
	}
	out.UserInputMultiContent = parts
	return out
}

// EinoPartsToOpenAI converts eino user input parts to OpenAI chat completion content array.
func EinoPartsToOpenAI(parts []schema.MessageInputPart) []map[string]interface{} {
	if len(parts) == 0 {
		return nil
	}
	out := make([]map[string]interface{}, 0, len(parts))
	for _, p := range parts {
		switch p.Type {
		case schema.ChatMessagePartTypeText:
			if strings.TrimSpace(p.Text) == "" {
				continue
			}
			out = append(out, map[string]interface{}{
				"type": "text",
				"text": p.Text,
			})
		case schema.ChatMessagePartTypeImageURL:
			url := imagePartURL(p.Image)
			if url == "" {
				continue
			}
			out = append(out, map[string]interface{}{
				"type": "image_url",
				"image_url": map[string]interface{}{
					"url": url,
				},
			})
		default:
			if strings.TrimSpace(p.Text) != "" {
				out = append(out, map[string]interface{}{
					"type": "text",
					"text": p.Text,
				})
			}
		}
	}
	return out
}

func imagePartURL(img *schema.MessageInputImage) string {
	if img == nil {
		return ""
	}
	if img.URL != nil && strings.TrimSpace(*img.URL) != "" {
		return strings.TrimSpace(*img.URL)
	}
	if img.Base64Data != nil && img.MIMEType != "" {
		return "data:" + img.MIMEType + ";base64," + strings.TrimSpace(*img.Base64Data)
	}
	return ""
}

func buildParts(ctx context.Context, lister AttachmentLister, messageID uuid.UUID, text string) ([]map[string]interface{}, error) {
	einoParts, err := buildEinoParts(ctx, lister, messageID, text)
	if err != nil || len(einoParts) == 0 {
		return nil, err
	}
	return EinoPartsToOpenAI(einoParts), nil
}

func buildEinoParts(ctx context.Context, lister AttachmentLister, messageID uuid.UUID, text string) ([]schema.MessageInputPart, error) {
	atts, err := lister.ListChatAttachmentsByMessage(ctx, uuid.NullUUID{UUID: messageID, Valid: true})
	if err != nil || len(atts) == 0 {
		return nil, err
	}

	var parts []schema.MessageInputPart
	if strings.TrimSpace(text) != "" {
		parts = append(parts, schema.MessageInputPart{
			Type: schema.ChatMessagePartTypeText,
			Text: text,
		})
	}

	for _, att := range atts {
		if IsImageContentType(att.ContentType) {
			dataURL, err := attachmentDataURL(ctx, att)
			if err != nil {
				return nil, fmt.Errorf("attachment %s: %w", att.FileName, err)
			}
			url := dataURL
			parts = append(parts, schema.MessageInputPart{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageInputImage{
					MessagePartCommon: schema.MessagePartCommon{
						URL: &url,
					},
				},
			})
			continue
		}
		note := fmt.Sprintf("[Attached file: %s (%s)]", att.FileName, att.ContentType)
		parts = append(parts, schema.MessageInputPart{
			Type: schema.ChatMessagePartTypeText,
			Text: note,
		})
	}

	if len(parts) == 0 {
		return nil, nil
	}
	return parts, nil
}

func attachmentDataURL(ctx context.Context, att db.GratiaChatAttachment) (string, error) {
	if att.StorageKey == "" || !storage.Default().Enabled() {
		return "", fmt.Errorf("object storage unavailable")
	}
	data, ct, err := storage.Default().Get(ctx, att.StorageKey)
	if err != nil {
		return "", err
	}
	if len(data) > MaxInlineImageBytes {
		return "", fmt.Errorf("image too large for vision (max %d bytes)", MaxInlineImageBytes)
	}
	if ct == "" {
		ct = att.ContentType
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	return "data:" + ct + ";base64," + encoded, nil
}
