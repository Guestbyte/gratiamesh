package jobcontrol

import (
	"errors"
	"testing"
)

func TestIsProviderQuotaError(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{"embeddings: status 403: key limit", true},
		{"textgraphsvc.httpLLMClient: client error 402: payment required", true},
		{"upstream status 429: rate limit", false},
		{"forbidden: missing permission jobs.manage", false},
		{"status 503 unavailable", false},
	}
	for _, tc := range cases {
		got := IsProviderQuotaError(errors.New(tc.msg))
		if got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.msg, got, tc.want)
		}
	}
	if IsProviderQuotaError(nil) {
		t.Fatal("nil should be false")
	}
}
