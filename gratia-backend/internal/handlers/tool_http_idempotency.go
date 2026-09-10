package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	headerIdempotencyKeyStd = "Idempotency-Key"
	toolHTTPIdempotencyTTL  = 24 * time.Hour
	toolHTTPIdempotencyMax  = 256
)

// toolHTTPIdempotencyKey reads the optional client key. Prefers standard
// Idempotency-Key; falls back to X-Gratia-Idempotency-Key (webhook convention).
func toolHTTPIdempotencyKey(h http.Header) string {
	if k := strings.TrimSpace(h.Get(headerIdempotencyKeyStd)); k != "" {
		return k
	}
	return strings.TrimSpace(h.Get(webhooks.HeaderIdempotencyKey))
}

func toolHTTPRequestHash(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// tryReplayToolHTTPIdempotency returns true when a cached response was written.
// On key+body mismatch it writes 409 and returns true. On miss returns false.
func tryReplayToolHTTPIdempotency(
	w http.ResponseWriter,
	q *db.Queries,
	r *http.Request,
	endpointID uuid.UUID,
	key string,
	body []byte,
) bool {
	if key == "" {
		return false
	}
	if utf8.RuneCountInString(key) > toolHTTPIdempotencyMax {
		httpx.WriteError(w, http.StatusBadRequest, "idempotency key too long")
		return true
	}
	row, err := q.GetToolHTTPIdempotency(r.Context(), db.GetToolHTTPIdempotencyParams{
		EndpointID:     endpointID,
		IdempotencyKey: key,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false
		}
		httpx.WriteInternalError(w, "handlers/tool_http", err)
		return true
	}
	hash := toolHTTPRequestHash(body)
	if row.RequestHash != hash {
		httpx.WriteError(w, http.StatusConflict, "idempotency key reused with different body")
		return true
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Idempotent-Replayed", "true")
	w.WriteHeader(int(row.StatusCode))
	_, _ = w.Write(row.ResponseBody)
	return true
}

func saveToolHTTPIdempotency(
	q *db.Queries,
	r *http.Request,
	endpointID uuid.UUID,
	key string,
	body []byte,
	statusCode int,
	response map[string]any,
) {
	if key == "" || utf8.RuneCountInString(key) > toolHTTPIdempotencyMax {
		return
	}
	payload, err := json.Marshal(response)
	if err != nil {
		return
	}
	expires := time.Now().UTC().Add(toolHTTPIdempotencyTTL)
	_, err = q.UpsertToolHTTPIdempotency(r.Context(), db.UpsertToolHTTPIdempotencyParams{
		EndpointID:     endpointID,
		IdempotencyKey: key,
		RequestHash:    toolHTTPRequestHash(body),
		StatusCode:     int32(statusCode),
		ResponseBody:   payload,
		ExpiresAt:      pgtype.Timestamptz{Time: expires, Valid: true},
	})
	// Unique race / active key already held: ignore (caller already has its response).
	_ = err
}
