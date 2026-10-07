package storage

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestInlineS3HTTPClientBlocksPrivateEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inlineS3HTTPClient().Do(request); err == nil {
		t.Fatal("inline S3 client must block private targets and DNS rebinding")
	}
}
