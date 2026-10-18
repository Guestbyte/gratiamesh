package chatmedia

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/ssrf"
	"gratia/internal/storage"

	"github.com/google/uuid"
)

const generatedImageFetchTimeout = 45 * time.Second

// SaveGeneratedImages stores model-generated images (data URLs or https) as chat
// attachments linked to the assistant message.
func SaveGeneratedImages(
	ctx context.Context,
	queries *db.Queries,
	sessionID, userID, messageID uuid.UUID,
	imageURLs []string,
) []map[string]string {
	if !storage.Default().Enabled() || len(imageURLs) == 0 {
		return nil
	}

	out := make([]map[string]string, 0, len(imageURLs))
	for i, rawURL := range imageURLs {
		rawURL = strings.TrimSpace(rawURL)
		if rawURL == "" {
			continue
		}
		data, contentType, ext, err := loadImageBytes(ctx, rawURL)
		if err != nil || len(data) == 0 {
			continue
		}
		if len(data) > MaxInlineImageBytes {
			continue
		}
		if contentType == "" {
			contentType = "image/png"
		}
		if ext == "" {
			ext = ".png"
		}

		attID := uuid.New()
		fileName := fmt.Sprintf("generated-%d%s", i+1, ext)
		objectKey := storage.Key(storage.PrefixChat, sessionID.String()+"/"+attID.String(), fileName)
		if err := storage.Default().Put(ctx, objectKey, contentType, data); err != nil {
			continue
		}

		row, err := queries.CreateChatAttachment(ctx, db.CreateChatAttachmentParams{
			ID:          attID,
			SessionID:   sessionID,
			UserID:      userID,
			FileName:    fileName,
			ContentType: contentType,
			FileSize:    int64(len(data)),
			StorageKey:  objectKey,
		})
		if err != nil {
			_ = storage.Default().Delete(ctx, objectKey)
			continue
		}
		_ = queries.LinkChatAttachmentToMessage(ctx, db.LinkChatAttachmentToMessageParams{
			ID:        row.ID,
			MessageID: uuid.NullUUID{UUID: messageID, Valid: true},
		})
		out = append(out, map[string]string{
			"id":           row.ID.String(),
			"file_name":    row.FileName,
			"content_type": row.ContentType,
			"download_url": DownloadURLPrefix + row.ID.String(),
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func loadImageBytes(ctx context.Context, rawURL string) ([]byte, string, string, error) {
	if strings.HasPrefix(strings.ToLower(rawURL), "data:") {
		return decodeDataURL(rawURL)
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return nil, "", "", fmt.Errorf("unsupported image url")
	}
	if err := ssrf.AssertSafeHTTPURL(rawURL); err != nil {
		return nil, "", "", err
	}
	ctx, cancel := context.WithTimeout(ctx, generatedImageFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", "", err
	}
	resp, err := ssrf.SafeHTTPClient(generatedImageFetchTimeout).Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("fetch image: status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxInlineImageBytes+1))
	if err != nil {
		return nil, "", "", err
	}
	if len(data) > MaxInlineImageBytes {
		return nil, "", "", fmt.Errorf("image too large")
	}
	ct := resp.Header.Get("Content-Type")
	ext := filepath.Ext(u.Path)
	return data, ct, ext, nil
}

func decodeDataURL(dataURL string) ([]byte, string, string, error) {
	comma := strings.Index(dataURL, ",")
	if comma < 0 {
		return nil, "", "", fmt.Errorf("invalid data url")
	}
	meta := dataURL[5:comma]
	payload := dataURL[comma+1:]
	var contentType string
	if semi := strings.Index(meta, ";"); semi >= 0 {
		contentType = meta[:semi]
	} else {
		contentType = meta
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, "", "", err
	}
	ext := ".png"
	switch strings.ToLower(contentType) {
	case "image/jpeg", "image/jpg":
		ext = ".jpg"
	case "image/webp":
		ext = ".webp"
	case "image/gif":
		ext = ".gif"
	}
	return raw, contentType, ext, nil
}
