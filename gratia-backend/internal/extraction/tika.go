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
	defaultTikaTimeout       = 5 * time.Minute
	minTikaTimeout           = 30 * time.Second
	maxTikaTimeout           = 15 * time.Minute
	defaultTikaResponseLimit = 64 << 20
)

type TikaClient struct {
	baseURL          string
	client           *http.Client
	timeout          time.Duration
	maxResponseBytes int64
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
		baseURL:          base,
		timeout:          timeout,
		client:           &http.Client{Timeout: timeout},
		maxResponseBytes: defaultTikaResponseLimit,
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

	limit := t.maxResponseBytes
	if limit <= 0 {
		limit = defaultTikaResponseLimit
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		span.RecordError(err)
		return "", err
	}
	if int64(len(b)) > limit {
		err := fmt.Errorf("tika: response exceeds limit of %d bytes", limit)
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

// Chunk splits cleaned text using recursive paragraph/sentence boundaries.
// Standalone image descriptions (Fase 5b) prefer a single whole chunk when
// they fit within ~3× chunkSize so RAG keeps OCR + objects + description together.
func Chunk(text string, size, overlap int) []string {
	if PreferWholeImageDesc(text, size) {
		cleaned := CleanText(text)
		if cleaned == "" {
			return nil
		}
		return []string{cleaned}
	}
	return RecursiveChunk(text, size, overlap)
}

// PreferWholeImageDesc reports whether text is an image_desc document that
// should stay as one chunk for retrieval quality.
func PreferWholeImageDesc(text string, chunkSize int) bool {
	if !strings.Contains(text, ContentKindImageDesc) {
		return false
	}
	if chunkSize <= 0 {
		chunkSize = 800
	}
	max := chunkSize * 3
	if max < 2400 {
		max = 2400
	}
	return len(CleanText(text)) <= max
}
