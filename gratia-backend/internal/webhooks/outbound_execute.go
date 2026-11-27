package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// ErrPermanentDelivery marks a delivery that must not be retried by the job runner.
var ErrPermanentDelivery = errors.New("permanent webhook delivery error")

// ExecuteDelivery performs one signed HTTP POST for an outbound delivery row.
func ExecuteDelivery(ctx context.Context, q *db.Queries, deliveryID uuid.UUID) error {
	d, err := q.GetWebhookOutboundDeliveryByID(ctx, deliveryID)
	if err != nil {
		return fmt.Errorf("%w: get delivery: %v", ErrPermanentDelivery, err)
	}
	switch d.Status {
	case "succeeded", "dead":
		return nil
	case "delivering":
		return fmt.Errorf("webhooks: delivery %s already delivering", deliveryID)
	}

	sub, err := q.GetWebhookSubscriptionByID(ctx, d.SubscriptionID)
	if err != nil {
		return fmt.Errorf("%w: subscription not found: %v", ErrPermanentDelivery, err)
	}
	if !sub.Enabled {
		return fmt.Errorf("%w: subscription disabled", ErrPermanentDelivery)
	}

	d, err = q.MarkWebhookOutboundDeliveryDelivering(ctx, deliveryID)
	if err != nil {
		return fmt.Errorf("webhooks: mark delivering: %w", err)
	}
	if d.AttemptCount > sub.MaxAttempts {
		_, _ = q.MarkWebhookOutboundDeliveryFailed(ctx, db.MarkWebhookOutboundDeliveryFailedParams{
			ID:             deliveryID,
			Status:         "dead",
			LastHTTPStatus: pgtype.Int4{},
			LastError:      pgtype.Text{String: "max attempts exceeded", Valid: true},
		})
		EmitWebhookOutboundExhausted(ctx, deliveryID, d.SubscriptionID, d.EventType, "max attempts exceeded", d.AttemptCount, 0)
		return fmt.Errorf("%w: max attempts exceeded", ErrPermanentDelivery)
	}

	plain, err := openSubscriptionSecret(ctx, sub)
	if err != nil {
		return fmt.Errorf("%w: decrypt secret: %v", ErrPermanentDelivery, err)
	}

	var data map[string]any
	if len(d.Payload) > 0 {
		if err := json.Unmarshal(d.Payload, &data); err != nil {
			return fmt.Errorf("%w: decode payload: %v", ErrPermanentDelivery, err)
		}
	}
	if data == nil {
		data = map[string]any{}
	}

	env := BuildOutboundEnvelope(deliveryID, d.EventType, data)
	body, err := MarshalOutboundBody(env)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrPermanentDelivery, err)
	}

	res := DeliverOutboundPOST(ctx, sub.TargetURL, d.EventType, deliveryID, body, plain)
	if res.Err == nil {
		_, err = q.MarkWebhookOutboundDeliverySucceeded(ctx, db.MarkWebhookOutboundDeliverySucceededParams{
			ID:             deliveryID,
			LastHTTPStatus: pgtype.Int4{Int32: int32(res.HTTPStatus), Valid: res.HTTPStatus > 0},
		})
		return err
	}

	retry, permanent := ClassifyDeliveryError(res.HTTPStatus, res.Err)
	errMsg := res.Err.Error()
	status := "failed"
	if permanent || d.AttemptCount >= sub.MaxAttempts {
		status = "dead"
		permanent = true
	}
	_, _ = q.MarkWebhookOutboundDeliveryFailed(ctx, db.MarkWebhookOutboundDeliveryFailedParams{
		ID:             deliveryID,
		Status:         status,
		LastHTTPStatus: pgtype.Int4{Int32: int32(res.HTTPStatus), Valid: res.HTTPStatus > 0},
		LastError:      pgtype.Text{String: errMsg, Valid: true},
		NextAttemptAt:  pgtype.Timestamptz{},
	})
	if permanent {
		EmitWebhookOutboundExhausted(ctx, deliveryID, d.SubscriptionID, d.EventType, errMsg, d.AttemptCount, res.HTTPStatus)
		return fmt.Errorf("%w: %s", ErrPermanentDelivery, errMsg)
	}
	if !retry {
		EmitWebhookOutboundExhausted(ctx, deliveryID, d.SubscriptionID, d.EventType, errMsg, d.AttemptCount, res.HTTPStatus)
		return fmt.Errorf("%w: %s", ErrPermanentDelivery, errMsg)
	}
	return res.Err
}
