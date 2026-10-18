package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
)

// WebhookDeliveryWorker POSTs signed outbound webhook payloads.
type WebhookDeliveryWorker struct {
	Queries *db.Queries
}

func (w *WebhookDeliveryWorker) Work(ctx context.Context, job *Job) error {
	var args struct {
		DeliveryID uuid.UUID `json:"delivery_id"`
	}
	if err := json.Unmarshal(job.Args, &args); err != nil {
		return fmt.Errorf("%w: unmarshal args: %w", ErrPermanent, err)
	}
	if args.DeliveryID == uuid.Nil {
		return fmt.Errorf("%w: delivery_id required", ErrPermanent)
	}

	log.Printf("[WebhookDelivery] delivery_id=%s attempt=%d/%d", args.DeliveryID, job.Attempts, job.MaxAttempts)

	err := webhooks.ExecuteDelivery(ctx, w.Queries, args.DeliveryID)
	if err == nil {
		log.Printf("[WebhookDelivery] completed delivery_id=%s", args.DeliveryID)
		return nil
	}
	if errors.Is(err, webhooks.ErrPermanentDelivery) {
		// Fire a reliability alert for the exhausted delivery (Fase 6).
		if d, derr := w.Queries.GetWebhookOutboundDeliveryByID(ctx, args.DeliveryID); derr == nil {
			httpStatus := 0
			if d.LastHTTPStatus.Valid {
				httpStatus = int(d.LastHTTPStatus.Int32)
			}
			msg := "max attempts exceeded"
			if d.LastError.Valid && d.LastError.String != "" {
				msg = d.LastError.String
			}
			alerts.MaybeWebhookExhausted(ctx, w.Queries, args.DeliveryID, d.EventType, msg, d.AttemptCount, httpStatus)
		}
		return fmt.Errorf("%w: %v", ErrPermanent, err)
	}
	return err
}
