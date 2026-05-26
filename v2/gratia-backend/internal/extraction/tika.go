package extraction

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"gratia/internal/observability"
)

type TikaClient struct {
	baseURL string
	client  *http.Client
}

func NewTikaClient() *TikaClient {
	base := os.Getenv("TIKA_BASE_URL")
	if base == "" {
		base = "http://localhost:9998"
	}
	return &TikaClient{
		baseURL: base,
		client:  &http.Client{Timeout: 120 * time.Second},
	}
}

func (t *TikaClient) Extract(ctx context.Context, contentType string, body io.Reader) (string, error) {
	ctx, span := observability.StartSpan(ctx, "tika.extract",
		attribute.String("tika.content_type", contentType),
	)
	defer span.End()

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, t.baseURL+"/tika", body)
	if err != nil {
		span.RecordError(err)
		return "", err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "text/plain")

	resp, err := t.client.Do(req)
	if err != nil {
		span.RecordError(err)
		return "", err
	}
	defer resp.Body.Close()

	span.SetAttributes(
		attribute.Int("tika.status_code", resp.StatusCode),
		attribute.Int64("tika.duration_ms", time.Since(start).Milliseconds()),
	)

	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("tika: %s", resp.Status)
		span.RecordError(err)
		return "", err
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		span.RecordError(err)
		return "", err
	}
	span.SetAttributes(attribute.Int("tika.size_bytes", len(b)))
	return strings.ToValidUTF8(string(b), ""), nil
}

func Chunk(text string, size, overlap int) []string {
	if size <= 0 {
		size = 800
	}
	if overlap < 0 {
		overlap = 100
	}
	var chunks []string
	start := 0
	for start < len(text) {
		end := start + size
		if end > len(text) {
			end = len(text)
		}
		chunks = append(chunks, text[start:end])
		if end == len(text) {
			break
		}
		start = end - overlap
		if start < 0 {
			start = 0
		}
	}
	return chunks
}
