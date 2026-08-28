package webhooks

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
)

const (
	HeaderEvent       = "X-Gratia-Event"
	HeaderDeliveryID  = "X-Gratia-Delivery-Id"
	OutboundUserAgent = "GratiaMesh-Webhook/1.0"
)

// OutboundEnvelope is the JSON body sent to subscriber URLs.
type OutboundEnvelope struct {
	ID        string         `json:"id"`
	Event     string         `json:"event"`
	CreatedAt string         `json:"created_at"`
	Data      map[string]any `json:"data"`
}

// BuildOutboundEnvelope wraps platform event data for delivery.
func BuildOutboundEnvelope(deliveryID uuid.UUID, eventType string, data map[string]any) OutboundEnvelope {
	if data == nil {
		data = map[string]any{}
	}
	return OutboundEnvelope{
		ID:        deliveryID.String(),
		Event:     eventType,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
		Data:      data,
	}
}

// MarshalOutboundBody returns the canonical JSON bytes for signing.
func MarshalOutboundBody(env OutboundEnvelope) ([]byte, error) {
	b, err := json.Marshal(env)
	if err != nil {
		return nil, fmt.Errorf("webhooks: marshal outbound envelope: %w", err)
	}
	return b, nil
}

// OutboundRequestHeaders builds signed headers for an outbound POST.
func OutboundRequestHeaders(eventType string, deliveryID uuid.UUID, body []byte, secret string, now time.Time) http.Header {
	ts := now.UTC().Unix()
	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	h.Set("User-Agent", OutboundUserAgent)
	h.Set(HeaderEvent, eventType)
	h.Set(HeaderDeliveryID, deliveryID.String())
	h.Set(HeaderTimestamp, fmt.Sprintf("%d", ts))
	h.Set(HeaderSignature, SignBody(body, secret))
	return h
}
