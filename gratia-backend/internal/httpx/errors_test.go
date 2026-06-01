package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteJSON_SetsContentTypeAndStatus(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusCreated, map[string]string{"id": "abc"})

	if got := rec.Code; got != http.StatusCreated {
		t.Fatalf("status: got %d, want %d", got, http.StatusCreated)
	}
	if ct := rec.Header().Get("Content-Type"); ct != contentTypeJSON {
		t.Fatalf("Content-Type: got %q, want %q", ct, contentTypeJSON)
	}
	if nosniff := rec.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Fatalf("X-Content-Type-Options: got %q, want %q", nosniff, "nosniff")
	}

	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["id"] != "abc" {
		t.Fatalf("body: %+v", body)
	}
}

func TestWriteError_EscapesMessage(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteError(rec, http.StatusBadRequest, `bad "quoted" thing`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status: %d", rec.Code)
	}
	var body ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v (body=%q)", err, rec.Body.String())
	}
	if body.Error != `bad "quoted" thing` {
		t.Fatalf("error: %q", body.Error)
	}
}

func TestWriteInternalError_DoesNotLeakErr(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteInternalError(rec, "test", errors.New("pq: secret column users.password not found"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status: %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret column") {
		t.Fatalf("internal err leaked to client: %s", rec.Body.String())
	}
	var body ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Error != "internal error" {
		t.Fatalf("expected generic msg, got %q", body.Error)
	}
}

func TestShortcuts(t *testing.T) {
	cases := []struct {
		name string
		fn   func(http.ResponseWriter, string)
		code int
	}{
		{"BadRequest", WriteBadRequest, http.StatusBadRequest},
		{"NotFound", WriteNotFound, http.StatusNotFound},
		{"Unauthorized", WriteUnauthorized, http.StatusUnauthorized},
		{"Forbidden", WriteForbidden, http.StatusForbidden},
		{"Conflict", WriteConflict, http.StatusConflict},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c.fn(rec, "msg")
			if rec.Code != c.code {
				t.Fatalf("status: got %d, want %d", rec.Code, c.code)
			}
		})
	}
}
