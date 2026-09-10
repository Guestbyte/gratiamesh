// Package httpx provides small helpers for writing JSON HTTP responses
// consistently across handlers, avoiding manual string concatenation and
// information leakage from internal errors.
package httpx

import (
	"encoding/json"
	"log"
	"net/http"

	"gratia/internal/logging"
)

const contentTypeJSON = "application/json; charset=utf-8"

// ErrorResponse is the canonical JSON shape for error responses.
// {"error": "human readable message"}
type ErrorResponse struct {
	Error string `json:"error"`
}

// WriteJSON writes payload as JSON with the given status code.
// Sets Content-Type and X-Content-Type-Options. If encoding fails, logs the
// error (the response is already partially written and cannot be recovered).
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", contentTypeJSON)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("[httpx] encode response failed: %v", err)
	}
}

// WriteError writes a JSON error response with the given status and message.
// The message is sent verbatim to the client, so never pass raw internal
// errors (use WriteInternalError instead, which logs and returns a generic
// message).
func WriteError(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, ErrorResponse{Error: msg})
}

// WriteInternalError logs err with the given context and writes a generic
// 500 response to the client. Use this whenever the underlying error should
// NOT leak (DB errors, file paths, panics caught, etc).
func WriteInternalError(w http.ResponseWriter, ctx string, err error) {
	logging.Errorf("[%s] %v", ctx, err)
	WriteError(w, http.StatusInternalServerError, "internal error")
}

// WriteErrorFromErr writes a JSON error using err.Error() as the message.
// Use only for client-facing errors (validation, 400/404/401/403/409) where
// exposing the message is intentional. For 5xx use WriteInternalError to
// avoid leaking internal details.
func WriteErrorFromErr(w http.ResponseWriter, status int, err error) {
	msg := "error"
	if err != nil {
		msg = err.Error()
	}
	WriteError(w, status, msg)
}

// WriteBadRequest is a shortcut for 400 with a custom message.
func WriteBadRequest(w http.ResponseWriter, msg string) {
	WriteError(w, http.StatusBadRequest, msg)
}

// WriteNotFound is a shortcut for 404 with a custom message.
func WriteNotFound(w http.ResponseWriter, msg string) {
	WriteError(w, http.StatusNotFound, msg)
}

// WriteUnauthorized is a shortcut for 401 with a custom message.
func WriteUnauthorized(w http.ResponseWriter, msg string) {
	WriteError(w, http.StatusUnauthorized, msg)
}

// WriteForbidden is a shortcut for 403 with a custom message.
func WriteForbidden(w http.ResponseWriter, msg string) {
	WriteError(w, http.StatusForbidden, msg)
}

// WriteConflict is a shortcut for 409 with a custom message.
func WriteConflict(w http.ResponseWriter, msg string) {
	WriteError(w, http.StatusConflict, msg)
}
