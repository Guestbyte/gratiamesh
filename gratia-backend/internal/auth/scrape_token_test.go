package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestScrapeTokenAuthorized(t *testing.T) {
	t.Setenv(EnvMetricsScrapeToken, "scrape-secret-token")

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	if ScrapeTokenAuthorized(req) {
		t.Fatal("expected false without Authorization")
	}

	req.Header.Set("Authorization", "Bearer wrong")
	if ScrapeTokenAuthorized(req) {
		t.Fatal("expected false for wrong token")
	}

	req.Header.Set("Authorization", "Bearer scrape-secret-token")
	if !ScrapeTokenAuthorized(req) {
		t.Fatal("expected true for matching token")
	}
}

func TestScrapeTokenAuthorized_EmptyEnv(t *testing.T) {
	t.Setenv(EnvMetricsScrapeToken, "")
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer anything")
	if ScrapeTokenAuthorized(req) {
		t.Fatal("empty env must not authorize")
	}
}
