package dataagent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"gratia/internal/db"
)

func TestHealthz_BeforeBootReturns503(t *testing.T) {
	r := NewRegistry(&fakeQueries{})
	h := Healthz(r)
	rr := serve(h)
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rr.Code)
	}
	var st HealthStatus
	if err := json.Unmarshal(rr.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Status != "loading" {
		t.Fatalf("status: %q", st.Status)
	}
}

func TestHealthz_AfterBootEmptyReturns200(t *testing.T) {
	r := NewRegistry(&fakeQueries{})
	r.SetBooted()
	h := Healthz(r)
	rr := serve(h)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	var st HealthStatus
	_ = json.Unmarshal(rr.Body.Bytes(), &st)
	if st.Status != "empty" {
		t.Fatalf("status: %q", st.Status)
	}
	if st.Agents != 0 {
		t.Fatalf("agents: %d", st.Agents)
	}
}

func TestHealthz_AfterBootWithAgentsReturns200Ready(t *testing.T) {
	t.Setenv("GRATIA_DATA_AGENT_BACKEND", "memory")
	q := &fakeQueries{
		listEnabled: []db.GratiaDataAgent{{
			ID: uuid.New(), Indicator: "x", SourceType: "parquet", Enabled: true,
		}},
	}
	r := NewRegistry(q)
	if err := r.LoadAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := Healthz(r)
	rr := serve(h)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (%s)", rr.Code, rr.Body.String())
	}
	var st HealthStatus
	_ = json.Unmarshal(rr.Body.Bytes(), &st)
	if st.Status != "ready" {
		t.Fatalf("status: %q", st.Status)
	}
	if st.Agents != 1 {
		t.Fatalf("agents: %d", st.Agents)
	}
}

func TestHealthz_LastErrorSurfaced(t *testing.T) {
	r := NewRegistry(&fakeQueries{})
	r.SetLastError("db down")
	h := Healthz(r)
	rr := serve(h)
	var st HealthStatus
	_ = json.Unmarshal(rr.Body.Bytes(), &st)
	if st.LastError == "" {
		t.Fatal("expected last error in body")
	}
}

func serve(h http.HandlerFunc) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	h(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	return rr
}
