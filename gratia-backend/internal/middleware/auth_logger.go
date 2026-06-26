package middleware

import (
	"context"
	"log"
	"net/http"
	"strings"
	"time"
)

// Login outcome values emitted by the LoginAuditLogger middleware. They are
// kept short so the resulting log line stays compact and grep-friendly.
const (
	LoginOutcomeSuccess            = "success"
	LoginOutcomeInvalidBody        = "invalid_body"
	LoginOutcomeMissingCredentials = "missing_credentials"
	LoginOutcomeUserNotFound       = "user_not_found"
	LoginOutcomeInvalidPassword    = "invalid_password"
	LoginOutcomeHashError          = "hash_error"
	LoginOutcomeDBError            = "db_error"
	LoginOutcomeTokenError         = "token_error"
)

type loginAuditCtxKey struct{}

// LoginAudit is the per-request audit record populated by the login handler
// and read by LoginAuditLogger once the response is written.
type LoginAudit struct {
	Email    string
	UserID   string
	Outcome  string
	LoggedAt time.Time
}

// LoginAuditFromContext returns the audit record previously attached to ctx,
// or nil if none was set.
func LoginAuditFromContext(ctx context.Context) *LoginAudit {
	v, _ := ctx.Value(loginAuditCtxKey{}).(*LoginAudit)
	return v
}

// LoginAuditLogger wraps a login handler so the handler can deposit an
// outcome (success, invalid_credentials, db_error, …) on the context and the
// middleware emits a structured `login_audit=…` line once the response is
// flushed. The canonical chi access-log line is still produced by the
// globally-applied middleware.Logger.
//
// Example output:
//
//	"POST .../auth/login HTTP/1.1" from 172.17.0.1:50492 - 200 488B in 166ms
//	login_audit outcome=success status=200 user_id=… email=user@example.com latency_ms=166
func LoginAuditLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		audit := &LoginAudit{LoggedAt: time.Now()}
		ctx := context.WithValue(r.Context(), loginAuditCtxKey{}, audit)

		next.ServeHTTP(w, r.WithContext(ctx))

		// Defensive: if the handler returned without ever touching the
		// audit slot we still want a line, but with no outcome.
		if audit.Outcome == "" {
			audit.Outcome = LoginOutcomeInvalidBody
		}

		latencyMs := time.Since(audit.LoggedAt).Milliseconds()
		email := redactEmail(audit.Email)
		userID := redactUserID(audit.UserID)

		// `email` is emitted LAST so any '=' or ' ' injected via the email
		// cannot be mistaken by a downstream logfmt-style parser for the
		// start of a new field.
		log.Printf(
			"login_audit outcome=%s user_id=%s latency_ms=%d email=%s",
			audit.Outcome,
			userID,
			latencyMs,
			email,
		)
	})
}

// redactEmail clamps the email to 64 chars, strips control characters and
// escapes '=' so a malicious client cannot inject newlines or fake log
// fields. Because the audit line emits `email=` as the LAST field, any
// extra '=' inside the value cannot be confused with a new key.
func redactEmail(email string) string {
	email = strings.TrimSpace(email)
	if len(email) > 64 {
		email = email[:64]
	}
	var b strings.Builder
	b.Grow(len(email))
	for _, r := range email {
		switch {
		case r >= 0x20 && r < 0x7f && r != '=':
			b.WriteRune(r)
		case r == '@':
			b.WriteRune(r)
		default:
			b.WriteByte('?')
		}
	}
	if b.Len() == 0 {
		return "-"
	}
	return b.String()
}

// redactUserID clamps the user identifier to 64 chars and strips control
// characters. user_id is sourced from the database so it is not directly
// attacker-controlled, but defence-in-depth keeps log lines well-formed.
func redactUserID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) > 64 {
		id = id[:64]
	}
	cleaned := make([]rune, 0, len(id))
	for _, r := range id {
		if r >= 0x20 && r < 0x7f {
			cleaned = append(cleaned, r)
		}
	}
	if len(cleaned) == 0 {
		return "-"
	}
	return string(cleaned)
}
