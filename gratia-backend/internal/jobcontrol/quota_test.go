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
		{"client error 403: key limit exceeded", true},
		{"Payment Required", true},
		{"insufficient credits on key", true},
		{"credit limit reached", true},
		{"quota exceeded for model", true},
		{"upstream status 429: rate limit", false},
		{"forbidden: missing permission jobs.manage", false},
		{"rbac 403 denial", false}, // bare 403 without status/client error prefix
		{"status 503 unavailable", false},
		{"", false},
	}
	for _, tc := range cases {
		var err error
		if tc.msg != "" {
			err = errors.New(tc.msg)
		}
		got := IsProviderQuotaError(err)
		if got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.msg, got, tc.want)
		}
	}
}
