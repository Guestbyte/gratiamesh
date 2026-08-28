package webhooks

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gratia/internal/ssrf"

	"github.com/google/uuid"
)

const defaultOutboundTimeout = 10 * time.Second

// outboundHTTPClient builds the HTTP client for deliveries (overridable in tests).
var outboundHTTPClient = ssrf.SafeHTTPClient

// DeliveryResult captures the outcome of a single HTTP delivery attempt.
type DeliveryResult struct {
	HTTPStatus int
	Err        error
}

// DeliverOutboundPOST sends a signed JSON POST to targetURL using the SSRF-safe client.
func DeliverOutboundPOST(
	ctx context.Context,
	targetURL string,
	eventType string,
	deliveryID uuid.UUID,
	body []byte,
	secret string,
) DeliveryResult {
	if err := ssrf.AssertSafeHTTPURL(targetURL); err != nil {
		return DeliveryResult{Err: fmt.Errorf("webhooks: unsafe target url: %w", err)}
	}
	return executeOutboundDelivery(ctx, targetURL, eventType, deliveryID, body, secret, outboundHTTPClient(defaultOutboundTimeout))
}

func executeOutboundDelivery(
	ctx context.Context,
	targetURL string,
	eventType string,
	deliveryID uuid.UUID,
	body []byte,
	secret string,
	client *http.Client,
) DeliveryResult {
	now := time.Now().UTC()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(targetURL), bytes.NewReader(body))
	if err != nil {
		return DeliveryResult{Err: fmt.Errorf("webhooks: build request: %w", err)}
	}
	for k, vals := range OutboundRequestHeaders(eventType, deliveryID, body, secret, now) {
		for _, v := range vals {
			req.Header.Add(k, v)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return DeliveryResult{Err: fmt.Errorf("webhooks: post delivery: %w", err)}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return DeliveryResult{HTTPStatus: resp.StatusCode}
	}
	return DeliveryResult{
		HTTPStatus: resp.StatusCode,
		Err:        fmt.Errorf("webhooks: subscriber returned HTTP %d", resp.StatusCode),
	}
}

// ClassifyDeliveryError maps HTTP status / errors to retry vs permanent failure.
func ClassifyDeliveryError(httpStatus int, err error) (retry bool, permanent bool) {
	if err == nil {
		return false, false
	}
	if httpStatus == http.StatusTooManyRequests {
		return true, false
	}
	if httpStatus >= 500 {
		return true, false
	}
	if httpStatus >= 400 && httpStatus < 500 {
		return false, true
	}
	// Network / timeout errors: retry.
	if httpStatus == 0 {
		return true, false
	}
	return true, false
}
