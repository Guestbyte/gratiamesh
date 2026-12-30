package chatmedia

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// MaxInlineImageBytes limits base64 vision payloads per image (Gemini/OpenAI caps vary).
const MaxInlineImageBytes = 10 << 20

// maxInlinePDFChars caps extracted text from a chat PDF attachment to protect context budget.
const maxInlinePDFChars = 16000

// AttachmentLister loads files linked to a chat message.
type AttachmentLister interface {
	ListChatAttachmentsByMessage(ctx context.Context, messageID uuid.NullUUID) ([]db.GratiaChatAttachment, error)
}

// IsImageContentType reports whether the MIME type can be sent as vision input.
func IsImageContentType(contentType string) bool {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	return strings.HasPrefix(ct, "image/")
}

func isPDFContentType(contentType, fileName string) bool {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if ct == "application/pdf" {
		return true
	}
	return strings.EqualFold(filepath.Ext(strings.TrimSpace(fileName)), ".pdf")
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

// EnrichEinoMessage attaches UserInputMultiContent for user messages with image/file attachments.
func EnrichEinoMessage(ctx context.Context, lister AttachmentLister, msg db.GratiaChatMessage) *schema.Message {
	out := &schema.Message{
		Role:    schema.RoleType(msg.Role),
		Content: msg.Content,
	}
	if msg.Role != "user" {
		return out
	}
	parts, err := buildEinoParts(ctx, lister, msg.ID, msg.Content)
	if err != nil {
		// Silent drop would make vision-capable models claim they "cannot see"
		// the image while the UI still shows the attachment thumbnail.
		log.Printf("[chatmedia] enrich vision failed message_id=%s: %v", msg.ID, err)
		return out
	}
	if len(parts) == 0 {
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
			img, err := attachmentInputImage(ctx, att)
			if err != nil {
				return nil, fmt.Errorf("attachment %s: %w", att.FileName, err)
			}
			// Expose attachment id and name so the agent can reference and archive it.
			parts = append(parts, schema.MessageInputPart{
				Type: schema.ChatMessagePartTypeText,
				Text: fmt.Sprintf("[Attached image: %s (attachment_id=%s, type=%s)%s]", att.FileName, att.ID.String(), att.ContentType, archivedNote(ctx, att)),
			})
			parts = append(parts, schema.MessageInputPart{
				Type:  schema.ChatMessagePartTypeImageURL,
				Image: img,
			})
			continue
		}
		if isPDFContentType(att.ContentType, att.FileName) {
			pdfText := extractAttachmentPDFText(ctx, att)
			header := fmt.Sprintf("[Attached file: %s (attachment_id=%s, type=%s)%s]", att.FileName, att.ID.String(), att.ContentType, archivedNote(ctx, att))
			if pdfText != "" {
				header += "\n" + pdfText
			} else {
				header += scannedPDFNote(ctx, att)
			}
			parts = append(parts, schema.MessageInputPart{
				Type: schema.ChatMessagePartTypeText,
				Text: header,
			})
			continue
		}
		note := fmt.Sprintf("[Attached file: %s (attachment_id=%s, type=%s)%s]", att.FileName, att.ID.String(), att.ContentType, archivedNote(ctx, att))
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

// extractAttachmentPDFText reads digital text from a chat PDF attachment via poppler pdftotext.
// shortcut: scanned PDFs without embedded text return empty here and get OCR when archived via knowledge ingest.
func extractAttachmentPDFText(ctx context.Context, att db.GratiaChatAttachment) string {
	if att.StorageKey == "" || !storage.Default().Enabled() {
		return ""
	}
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		return ""
	}
	data, _, err := storage.Default().GetLimited(ctx, att.StorageKey, MaxInlineImageBytes)
	if err != nil || len(data) == 0 {
		return ""
	}
	tctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(tctx, bin, "-enc", "UTF-8", "-layout", "-", "-")
	cmd.Stdin = bytes.NewReader(data)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return ""
	}
	text := strings.TrimSpace(out.String())
	if len(text) > maxInlinePDFChars {
		text = text[:maxInlinePDFChars] + "\n...[truncated]"
	}
	return text
}

func attachmentDataURL(ctx context.Context, att db.GratiaChatAttachment) (string, error) {
	img, err := attachmentInputImage(ctx, att)
	if err != nil {
		return "", err
	}
	return imagePartURL(img), nil
}

// attachmentInputImage loads attachment bytes and builds an eino image part.
// Prefer Base64Data+MIMEType over a data: URL in the URL field (eino schema
// guidance); Bifrost/OpenRouter vision is more reliable that way.
func attachmentInputImage(ctx context.Context, att db.GratiaChatAttachment) (*schema.MessageInputImage, error) {
	if att.StorageKey == "" || !storage.Default().Enabled() {
		return nil, fmt.Errorf("object storage unavailable")
	}
	data, ct, err := storage.Default().Get(ctx, att.StorageKey)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxInlineImageBytes {
		return nil, fmt.Errorf("image too large for vision (max %d bytes)", MaxInlineImageBytes)
	}
	if ct == "" {
		ct = att.ContentType
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	encoded := base64.StdEncoding.EncodeToString(data)
	return &schema.MessageInputImage{
		MessagePartCommon: schema.MessagePartCommon{
			Base64Data: &encoded,
			MIMEType:   ct,
		},
	}, nil
}

// archivedChatDocument returns the My Documents copy of a chat attachment, if archived.
func archivedChatDocument(ctx context.Context, att db.GratiaChatAttachment) (docID uuid.UUID, text, status string, ok bool) {
	if db.Pool == nil {
		return uuid.Nil, "", "", false
	}
	err := db.Pool.QueryRow(ctx, `
		SELECT k.id, COALESCE(d.extracted_text, ''), d.status
		FROM gratia.knowledge k
		JOIN gratia.knowledge_documents d ON d.knowledge_id = k.id
		WHERE k.owner_user_id = $1 AND d.source_uri = $2
		LIMIT 1`, att.UserID, "chat-attachment://"+att.ID.String()).Scan(&docID, &text, &status)
	if err != nil {
		return uuid.Nil, "", "", false
	}
	return docID, strings.TrimSpace(text), status, true
}

// archivedNote tells the model the attachment is already stored in My Documents.
func archivedNote(ctx context.Context, att db.GratiaChatAttachment) string {
	if id, _, _, ok := archivedChatDocument(ctx, att); ok {
		return ", already saved in My Documents document_id=" + id.String()
	}
	return ""
}

// scannedPDFNote handles PDFs without digital text: reuse the OCR text from the
// My Documents ingest when ready, otherwise say the OCR is still pending.
func scannedPDFNote(ctx context.Context, att db.GratiaChatAttachment) string {
	_, text, status, ok := archivedChatDocument(ctx, att)
	if ok && text != "" {
		if len(text) > maxInlinePDFChars {
			text = text[:maxInlinePDFChars] + "\n...[truncated]"
		}
		return " (text from OCR)\n" + text
	}
	if ok && status != "ready" && status != "error" {
		return " (no extractable digital text; OCR is in progress in My Documents, the text will be available in a few minutes)"
	}
	return " (no extractable digital text; scanned PDFs are OCR'd when archived to a knowledge collection)"
}
