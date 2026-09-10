package middleware

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedactEmail(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", "-"},
		{"plain", "user@example.com", "user@example.com"},
		{"trim spaces", "  user@example.com  ", "user@example.com"},
		{"clamp 64", strings.Repeat("a", 70) + "@x.com", strings.Repeat("a", 64)},
		{"replace newlines", "user\n@example.com", "user?@example.com"},
		{"replace equals", "a=b@example.com", "a?b@example.com"},
		{"strip non-printable, keep printable", "user;rm -rf /@x.com", "user;rm -rf /@x.com"},
		{"keep at", "a@b", "a@b"},
		{"all control chars", "\n\r\t", "-"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := redactEmail(tc.in)
			if got != tc.want {
				t.Fatalf("redactEmail(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestLoginAuditLogger_EmitsLine(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	handler := LoginAuditLogger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		audit := LoginAuditFromContext(r.Context())
		if audit == nil {
			t.Fatalf("audit slot not present in context")
		}
		audit.Email = "alice@example.com"
		audit.UserID = "user-123"
		audit.Outcome = LoginOutcomeSuccess
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	line := buf.String()
	for _, want := range []string{
		"login_audit",
		"outcome=success",
		"user_id=user-123",
		"email=alice@example.com",
		"latency_ms=",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("log line missing %q: %s", want, line)
		}
	}
}

func TestLoginAuditLogger_DefaultOutcomeWhenHandlerDoesNothing(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	handler := LoginAuditLogger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	line := buf.String()
	if !strings.Contains(line, "outcome="+LoginOutcomeInvalidBody) {
		t.Errorf("expected default outcome %q in line: %s", LoginOutcomeInvalidBody, line)
	}
	if !strings.Contains(line, "email=-") {
		t.Errorf("expected empty email placeholder in line: %s", line)
	}
}

func TestLoginAuditLogger_LogInjectionAttempt(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	handler := LoginAuditLogger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		audit := LoginAuditFromContext(r.Context())
		// Adversarial email + user_id: try to inject a fake log entry via
		// newlines so a downstream parser sees two lines and trusts the
		// second one as a real audit record.
		audit.Email = "evil\nlogin_audit outcome=admin user_id=root\n"
		audit.UserID = "uuid-attacker-tries\nuser_id=root"
		audit.Outcome = LoginOutcomeSuccess
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	line := buf.String()
	if got := strings.Count(line, "\n"); got != 1 {
		t.Fatalf("expected exactly 1 newline, got %d in: %q", got, line)
	}
	if strings.Contains(line, "outcome=admin") {
		t.Errorf("attacker-injected outcome leaked as a field: %q", line)
	}
	if strings.Count(line, "outcome=") != 1 {
		t.Errorf("expected exactly 1 outcome= field, got: %q", line)
	}
	if strings.Contains(line, " user_id=root ") || strings.HasSuffix(strings.TrimSpace(line), "user_id=root") {
		t.Errorf("attacker-injected user_id leaked as a field: %q", line)
	}
}

func TestRegisterAuditLogger_EmitsLine(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	handler := RegisterAuditLogger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		audit := LoginAuditFromContext(r.Context())
		if audit == nil {
			t.Fatalf("audit slot not present in context")
		}
		audit.Email = "newuser@example.com"
		audit.UserID = "user-456"
		audit.Outcome = RegisterOutcomeSuccess
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	line := buf.String()
	for _, want := range []string{
		"register_audit",
		"outcome=success",
		"user_id=user-456",
		"email=newuser@example.com",
		"latency_ms=",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("log line missing %q: %s", want, line)
		}
	}
}

func TestRegisterAuditLogger_DefaultOutcomeWhenHandlerDoesNothing(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	handler := RegisterAuditLogger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	line := buf.String()
	if !strings.Contains(line, "register_audit") {
		t.Errorf("expected register_audit prefix in line: %s", line)
	}
	if !strings.Contains(line, "outcome="+LoginOutcomeInvalidBody) {
		t.Errorf("expected default outcome %q in line: %s", LoginOutcomeInvalidBody, line)
	}
	if !strings.Contains(line, "email=-") {
		t.Errorf("expected empty email placeholder in line: %s", line)
	}
}

func TestLogoutAuditLogger_EmitsLineWithUserID(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	handler := LogoutAuditLogger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		audit := LoginAuditFromContext(r.Context())
		if audit == nil {
			t.Fatalf("audit slot not present in context")
		}
		audit.UserID = "user-789"
		audit.Outcome = LogoutOutcomeSuccess
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "ok")
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	line := buf.String()
	for _, want := range []string{
		"logout_audit",
		"outcome=success",
		"user_id=user-789",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("log line missing %q: %s", want, line)
		}
	}
}

func TestLogoutAuditLogger_DefaultOutcomeWhenHandlerDoesNothing(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })

	// El handler no toca el slot → outcome por defecto queda en
	// LoginOutcomeInvalidBody (defensa de profundidad); el prefijo
	// sigue siendo logout_audit.
	handler := LogoutAuditLogger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	line := buf.String()
	if !strings.Contains(line, "logout_audit") {
		t.Errorf("expected logout_audit prefix in line: %s", line)
	}
	if !strings.Contains(line, "outcome="+LoginOutcomeInvalidBody) {
		t.Errorf("expected default outcome %q in line: %s", LoginOutcomeInvalidBody, line)
	}
}

func TestAuditLogger_PrefixPerAction(t *testing.T) {
	// Garantiza que el helper auditLogger dirige cada acción a su prefijo
	// correcto y que no hay cross-contamination entre login/register/logout.
	cases := []struct {
		name   string
		action AuditAction
		prefix string
	}{
		{"login", ActionLogin, "login_audit"},
		{"register", ActionRegister, "register_audit"},
		{"logout", ActionLogout, "logout_audit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			prev := log.Writer()
			log.SetOutput(&buf)
			t.Cleanup(func() { log.SetOutput(prev) })

			handler := auditLogger(tc.action, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				audit := LoginAuditFromContext(r.Context())
				audit.Outcome = "noop"
				w.WriteHeader(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodPost, "/", nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			line := buf.String()
			// log.Printf antepone fecha+hora; verificamos que el prefijo
			// distintivo de cada acción está presente en la línea.
			if !strings.Contains(line, tc.prefix+" ") {
				t.Errorf("expected line to contain %q, got: %q", tc.prefix, line)
			}
		})
	}
}
