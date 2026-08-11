package knowledgesvc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMicrosoft365ClientResolveSiteAndList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/sites/") && !strings.Contains(r.URL.Path, "/drive"):
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "site-1"})
		case strings.Contains(r.URL.Path, "/drive") && !strings.Contains(r.URL.Path, "/items/"):
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "drive-1"})
		case strings.Contains(r.URL.Path, "/root"):
			_ = json.NewEncoder(w).Encode(map[string]string{"id": "folder-root"})
		case strings.Contains(r.URL.Path, "/children"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"value": []map[string]any{
					{"id": "f1", "name": "a.pdf", "eTag": "e1", "size": 10, "file": map[string]string{"mimeType": "application/pdf"}},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	oldBase := graphBaseURL
	graphBaseURL = srv.URL
	defer func() { graphBaseURL = oldBase }()

	conn := &Microsoft365Connection{
		TenantID:     "tenant",
		ClientID:     "client",
		ClientSecret: "secret",
		SiteHostname: "contoso.sharepoint.com",
		SitePath:     "/",
	}
	client := NewMicrosoft365Client(conn)
	client.httpClient = srv.Client()
	client.accessToken = "tok"
	client.tokenExpiry = time.Now().Add(time.Hour)

	siteID, err := client.ResolveSite(context.Background())
	if err != nil {
		t.Fatalf("resolve site: %v", err)
	}
	if siteID != "site-1" {
		t.Fatalf("site id: %q", siteID)
	}
	driveID, err := client.ResolveDefaultDrive(context.Background(), siteID)
	if err != nil {
		t.Fatalf("drive: %v", err)
	}
	folderID, err := client.ResolveFolder(context.Background(), driveID, "")
	if err != nil {
		t.Fatalf("folder: %v", err)
	}
	page, err := client.ListChildrenPage(context.Background(), driveID, folderID, "", 10)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Name != "a.pdf" {
		t.Fatalf("items: %+v", page.Items)
	}
}

func TestParseGraphErrorUnauthorized(t *testing.T) {
	err := parseGraphError(http.StatusUnauthorized, []byte(`{"error":{"message":"bad creds"}}`))
	if err == nil || !strings.Contains(err.Error(), "invalid credentials") {
		t.Fatalf("unexpected: %v", err)
	}
}

func TestParseRetryAfter(t *testing.T) {
	if d := parseRetryAfter(""); d != 0 {
		t.Fatalf("empty → 0, got %v", d)
	}
	if d := parseRetryAfter("2"); d != 2*time.Second {
		t.Fatalf("seconds: got %v", d)
	}
	if d := parseRetryAfter("not-a-date"); d != 0 {
		t.Fatalf("invalid → 0, got %v", d)
	}
}

func TestListChildrenPage_followsNextLink(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		switch {
		case strings.Contains(r.URL.Path, "/children") && r.URL.Query().Get("page") == "":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"value": []map[string]any{
					{"id": "f1", "name": "a.pdf", "eTag": "e1", "size": 1, "file": map[string]string{"mimeType": "application/pdf"}},
				},
				"@odata.nextLink": "http://" + r.Host + "/drives/d1/items/root/children?page=2",
			})
		case r.URL.Query().Get("page") == "2":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"value": []map[string]any{
					{"id": "f2", "name": "b.pdf", "eTag": "e2", "size": 2, "file": map[string]string{"mimeType": "application/pdf"}},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	oldBase := graphBaseURL
	graphBaseURL = srv.URL
	defer func() { graphBaseURL = oldBase }()

	client := NewMicrosoft365Client(&Microsoft365Connection{
		TenantID: "t", ClientID: "c", ClientSecret: "s",
	})
	client.httpClient = srv.Client()
	client.accessToken = "tok"
	client.tokenExpiry = time.Now().Add(time.Hour)

	page1, err := client.ListChildrenPage(context.Background(), "d1", "root", "", 10)
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if len(page1.Items) != 1 || page1.NextLink == "" {
		t.Fatalf("page1=%+v", page1)
	}
	page2, err := client.ListChildrenPage(context.Background(), "d1", "root", page1.NextLink, 10)
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if len(page2.Items) != 1 || page2.Items[0].ID != "f2" {
		t.Fatalf("page2=%+v", page2)
	}
	if hits < 2 {
		t.Fatalf("expected 2 HTTP hits, got %d", hits)
	}
}

func TestDoWithRetry_respects429ThenSucceeds(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"throttle"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"value": []map[string]any{
				{"id": "ok", "name": "ok.pdf", "file": map[string]string{"mimeType": "application/pdf"}},
			},
		})
	}))
	defer srv.Close()

	oldBase := graphBaseURL
	graphBaseURL = srv.URL
	defer func() { graphBaseURL = oldBase }()

	client := NewMicrosoft365Client(&Microsoft365Connection{
		TenantID: "t", ClientID: "c", ClientSecret: "s",
	})
	client.httpClient = srv.Client()
	client.accessToken = "tok"
	client.tokenExpiry = time.Now().Add(time.Hour)

	page, err := client.ListChildrenPage(context.Background(), "d1", "root", "", 10)
	if err != nil {
		t.Fatalf("list after 429: %v", err)
	}
	if hits != 2 {
		t.Fatalf("hits=%d want 2", hits)
	}
	if len(page.Items) != 1 || page.Items[0].ID != "ok" {
		t.Fatalf("page=%+v", page)
	}
}
