package jobs

import (
	"errors"
	"testing"
)

func TestClassifyError_Table(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{nil, ""},
		{errors.New("unsupported media type"), "permanent_unsupported"},
		{errors.New("file corrupted"), "permanent_unsupported"},
		{errors.New("context timeout"), "transient_timeout"},
		{errors.New("connection refused"), "transient_connection"},
		{errors.New("ECONNREFUSED"), "transient_connection"},
		{errors.New("429 too many"), "transient_rate_limit"},
		{errors.New("rate limit exceeded"), "transient_rate_limit"},
		{errors.New("status 402 payment required"), "permanent_quota"},
		{errors.New("insufficient credits"), "permanent_quota"},
		{errors.New("mystery failure"), "unknown"},
	}
	for _, tc := range cases {
		got := classifyError(tc.err)
		if got != tc.want {
			t.Fatalf("%v: got %q want %q", tc.err, got, tc.want)
		}
	}
}
