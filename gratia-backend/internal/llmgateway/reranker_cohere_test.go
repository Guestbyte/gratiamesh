package llmgateway_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/llmgateway"

	"github.com/cloudwego/eino/schema"
	"github.com/stretchr/testify/require"
)

func TestNewCohereReranker_NoKeyFallsBackToNoop(t *testing.T) {
	r := llmgateway.NewCohereReranker("", "")
	docs := []*schema.Document{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	out, err := r.Rerank(context.Background(), "q", docs, 2)
	require.NoError(t, err)
	require.Len(t, out, 2, "noop reranker must truncate to topN")
	require.Equal(t, "a", out[0].ID)
	require.Equal(t, "b", out[1].ID)
}

func TestNewCohereRerankerFromEnv_NoKeyNoop(t *testing.T) {
	t.Setenv("COHERE_API_KEY", "")
	t.Setenv("COHERE_RERANK_MODEL", "")
	r := llmgateway.NewCohereRerankerFromEnv()
	docs := []*schema.Document{{ID: "x"}}
	out, err := r.Rerank(context.Background(), "q", docs, 5)
	require.NoError(t, err)
	require.Len(t, out, 1)
}

func TestCohereReranker_Rerank_ParsesResultsAndAnnotatesScores(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/rerank", r.URL.Path)
		require.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))

		var body map[string]interface{}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, "q1", body["query"])
		require.Equal(t, "rerank-v3.5", body["model"])
		require.EqualValues(t, 2, body["top_n"])

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"results":[{"index":2,"relevance_score":0.9},{"index":0,"relevance_score":0.7}]}`)
	}))
	defer srv.Close()

	r := llmgateway.NewCohereRerankerForTest("test-key", "rerank-v3.5", srv.URL)
	docs := []*schema.Document{
		{ID: "a", Content: "doc a"},
		{ID: "b", Content: "doc b"},
		{ID: "c", Content: "doc c"},
	}
	out, err := r.Rerank(context.Background(), "q1", docs, 2)
	require.NoError(t, err)
	require.Len(t, out, 2)
	require.Equal(t, "c", out[0].ID, "first result is the highest-scored doc (index 2)")
	require.Equal(t, "a", out[1].ID, "second result is index 0")
	require.EqualValues(t, 0.9, out[0].MetaData["cohere_score"])
	require.EqualValues(t, 0.7, out[1].MetaData["cohere_score"])
}

func TestCohereReranker_Rerank_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"message":"invalid api key"}`)
	}))
	defer srv.Close()

	r := llmgateway.NewCohereRerankerForTest("bad-key", "rerank-v3.5", srv.URL)
	_, err := r.Rerank(context.Background(), "q", []*schema.Document{{Content: "x"}}, 1)
	require.Error(t, err)
	require.Contains(t, err.Error(), "401")
}

func TestCohereReranker_Rerank_EmptyDocsNoOp(t *testing.T) {
	r := llmgateway.NewCohereRerankerForTest("k", "rerank-v3.5", "http://unused")
	out, err := r.Rerank(context.Background(), "q", nil, 5)
	require.NoError(t, err)
	require.Empty(t, out)
}
