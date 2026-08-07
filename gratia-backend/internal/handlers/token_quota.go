package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/httpx"

	"github.com/google/uuid"
)

// enforceTokenQuotas runs the FinOps pre-check. Returns false if the
// response was already written (403 or 500).
func enforceTokenQuotas(w http.ResponseWriter, ctx context.Context, queries *db.Queries, subjects guardrails.Subjects) bool {
	if queries == nil || db.Pool == nil {
		return true
	}
	d, err := guardrails.EvaluateTokenQuotas(ctx, queries, subjects, time.Now().UTC())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/token_quota", err)
		return false
	}
	if d.Allow {
		return true
	}
	writeTokenQuotaExceeded(w, d)
	return false
}

func writeTokenQuotaExceeded(w http.ResponseWriter, d guardrails.Decision) {
	payload := map[string]any{
		"error":   "token_quota_exceeded",
		"subject": d.Subject,
		"message": d.Message,
		"used":    d.Used,
		"limit":   d.Limit,
		"period":  d.Period,
	}
	if d.ResetsAt != nil {
		payload["resets_at"] = d.ResetsAt.UTC().Format(time.RFC3339)
	}
	httpx.WriteJSON(w, http.StatusForbidden, payload)
}

// encodeTokenQuotaForStore validates UI/API quota JSON. nil/null → SQL NULL (inherit).
func encodeTokenQuotaForStore(raw json.RawMessage, defaultTZ string) ([]byte, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	spec, err := guardrails.ParseSpec(raw)
	if err != nil {
		return nil, err
	}
	if spec == nil {
		return nil, nil
	}
	norm, err := guardrails.NormalizeSpec(spec, defaultTZ)
	if err != nil {
		return nil, err
	}
	return guardrails.SpecToJSON(norm)
}

func tokenQuotaAPI(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

func nullUUID(id uuid.UUID) uuid.NullUUID {
	return uuid.NullUUID{UUID: id, Valid: true}
}
