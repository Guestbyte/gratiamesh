package handlers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestToolHTTPIdempotencyKeyTooLong(t *testing.T) {
	long := strings.Repeat("k", toolHTTPIdempotencyMax+1)
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	if !tryReplayToolHTTPIdempotency(rr, nil, req, uuid.New(), long, []byte(`{}`)) {
		t.Fatal("expected early return for long key")
	}
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestToolHTTPIdempotencyKeyEmptySkips(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	if tryReplayToolHTTPIdempotency(rr, nil, req, uuid.New(), "", []byte(`{}`)) {
		t.Fatal("empty key must not replay")
	}
}

func TestToolHTTPKeyPublic(t *testing.T) {
	id := uuid.New()
	ep := uuid.New()
	row := db.GratiaToolHTTPKey{
		ID:         id,
		EndpointID: ep,
		Name:       "ci",
		KeyPrefix:  "tk_abcdef12",
		CreatedAt:  pgtype.Timestamptz{Time: time.Date(2026, 9, 7, 0, 0, 0, 0, time.UTC), Valid: true},
	}
	m := toolHTTPKeyPublic(row)
	if m["id"] != id.String() || m["name"] != "ci" {
		t.Fatalf("%v", m)
	}
	if m["key_prefix"] != "tk_abcdef12" {
		t.Fatalf("prefix=%v", m["key_prefix"])
	}
	if _, ok := m["api_key"]; ok {
		t.Fatal("public map must not include plaintext")
	}
}
