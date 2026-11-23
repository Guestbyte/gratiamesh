package azuresearch

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAzureSearchClient_IndexSearch(t *testing.T) {
	var gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/indexes/docs-index/docs/search") {
			http.NotFound(w, r)
			return
		}
		gotAuth = r.Header.Get("api-key")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"value": []map[string]any{
				{
					"@search.score": 4.2,
					"id":            "doc-1",
					"title":         "Hello",
					"content":       "World content",
				},
			},
		})
	}))
	t.Cleanup(srv.Close)

	conn := &AzureSearchConnection{
		Config: &AzureSearchInlineConfig{
			Mode:          AzureSearchModeIndex,
			Endpoint:      srv.URL,
			IndexName:     "docs-index",
			AuthType:      AzureSearchAuthAPIKey,
			APIKey:        "test-key",
			IDField:       "id",
			TitleField:    "title",
			ContentFields: []string{"content"},
		},
	}
	client := NewAzureSearchClient(conn)
	hits, err := client.Search(context.Background(), "hello", 5)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if gotAuth != "test-key" {
		t.Fatalf("api-key header=%q", gotAuth)
	}
	if gotBody["search"] != "hello" {
		t.Fatalf("search body=%v", gotBody)
	}
	if len(hits) != 1 || hits[0].DocumentID != "doc-1" || hits[0].Title != "Hello" {
		t.Fatalf("hits=%+v", hits)
	}
}

func TestAzureSearchClient_TestQuery(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"value": []map[string]any{
				{"@search.score": 1.0, "id": "a", "title": "T", "content": "C"},
			},
		})
	}))
	t.Cleanup(srv.Close)

	conn := &AzureSearchConnection{
		Config: &AzureSearchInlineConfig{
			Mode:          AzureSearchModeIndex,
			Endpoint:      srv.URL,
			IndexName:     "idx",
			AuthType:      AzureSearchAuthAPIKey,
			APIKey:        "k",
			IDField:       "id",
			TitleField:    "title",
			ContentFields: []string{"content"},
		},
	}
	out, err := NewAzureSearchClient(conn).TestQuery(context.Background(), "", 2)
	if err != nil {
		t.Fatalf("TestQuery: %v", err)
	}
	if !out.OK || out.Hits != 1 {
		t.Fatalf("out=%+v", out)
	}
}

func TestAzureSearchClient_KnowledgeBaseRetrieve(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "/knowledgebases(") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"references": []map[string]any{
				{"referenceId": "ref-1", "title": "Policy", "snippet": "30 day returns", "score": 0.9},
			},
		})
	}))
	t.Cleanup(srv.Close)

	conn := &AzureSearchConnection{
		Config: &AzureSearchInlineConfig{
			Mode:              AzureSearchModeKnowledgeBase,
			Endpoint:          srv.URL,
			KnowledgeBaseName: "support-kb",
			AuthType:          AzureSearchAuthAPIKey,
			APIKey:            "k",
			IDField:           "id",
			TitleField:        "title",
			ContentFields:     []string{"content"},
		},
	}
	hits, err := NewAzureSearchClient(conn).Search(context.Background(), "returns", 3)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) != 1 || hits[0].DocumentID != "ref-1" {
		t.Fatalf("hits=%+v", hits)
	}
}
