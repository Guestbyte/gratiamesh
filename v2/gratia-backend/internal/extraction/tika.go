package extraction

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"gratia/internal/observability"
)

const (
	defaultTikaTimeout = 5 * time.Minute
	minTikaTimeout     = 30 * time.Second
	maxTikaTimeout     = 15 * time.Minute
)

type TikaClient struct {
	baseURL string
	client  *http.Client
	timeout time.Duration
}

// TikaHTTPTimeout returns the configured HTTP timeout for Tika extraction.
func TikaHTTPTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv("TIKA_TIMEOUT_SECONDS"))
	if raw == "" {
		if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv("TIKA_TIMEOUT"))); err == nil && d > 0 {
			return clampDuration(d, minTikaTimeout, maxTikaTimeout)
		}
		return defaultTikaTimeout
	}
	sec, err := strconv.Atoi(raw)
	if err != nil || sec <= 0 {
		return defaultTikaTimeout
	}
	return clampDuration(time.Duration(sec)*time.Second, minTikaTimeout, maxTikaTimeout)
}

func clampDuration(d, min, max time.Duration) time.Duration {
	if d < min {
		return min
	}
	if d > max {
		return max
	}
	return d
}

func NewTikaClient() *TikaClient {
	base := os.Getenv("TIKA_BASE_URL")
	if base == "" {
		base = "http://localhost:9998"
	}
	timeout := TikaHTTPTimeout()
	return &TikaClient{
		baseURL: base,
		timeout: timeout,
		client:  &http.Client{Timeout: timeout},
	}
}

func (t *TikaClient) Extract(ctx context.Context, contentType, fileName string, body io.Reader) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()

	ctx, span := observability.StartSpan(ctx, "tika.extract",
		attribute.String("tika.content_type", contentType),
		attribute.String("tika.file_name", fileName),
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
	if fn := strings.TrimSpace(fileName); fn != "" {
		req.Header.Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(fn, `"`, "")+`"`)
	}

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

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		span.RecordError(err)
		return "", err
	}

	if resp.StatusCode != http.StatusOK {
		detail := strings.TrimSpace(string(b))
		if detail == "" {
			detail = resp.Status
		} else if len(detail) > 500 {
			detail = detail[:500] + "…"
		}
		err := fmt.Errorf("tika: %s (%s)", resp.Status, detail)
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
