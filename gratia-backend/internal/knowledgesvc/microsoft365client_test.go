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
