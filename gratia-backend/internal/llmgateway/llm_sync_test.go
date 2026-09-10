package llmgateway

import (
	"net/http"
	"testing"
)

func TestBifrostKeySyncNeedsCreate(t *testing.T) {
	tests := []struct {
		status int
		body   string
		want   bool
	}{
		{http.StatusNotFound, `{"error":{"message":"Provider key not found"}}`, true},
		{http.StatusInternalServerError, `{"error":{"message":"Failed to get created provider key: not found"}}`, true},
		{http.StatusInternalServerError, `{"error":{"message":"a record with this id already exists"}}`, false},
		{http.StatusOK, `{}`, false},
	}
	for _, tc := range tests {
		if got := bifrostKeySyncNeedsCreate(tc.status, []byte(tc.body)); got != tc.want {
			t.Fatalf("bifrostKeySyncNeedsCreate(%d, %q) = %v, want %v", tc.status, tc.body, got, tc.want)
		}
	}
}

func TestBifrostKeySyncAlreadyExists(t *testing.T) {
	body := []byte(`{"error":{"message":"a record with this id already exists"}}`)
	if !bifrostKeySyncAlreadyExists(body) {
		t.Fatal("expected already-exists detection")
	}
}
