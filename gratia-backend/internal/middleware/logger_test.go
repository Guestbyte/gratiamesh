package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// countingLogger returns a chi-style middleware that records how many times
// it was invoked. We use it in place of middleware.Logger so the test stays
// independent of chi's internal log format and we can assert on the call count
// directly.
func countingLogger(counter *int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			*counter++
			next.ServeHTTP(w, r)
		})
	}
}

func TestConditionalLogger_SilencesExcludedPaths(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		path   string
		excl   []string
		expect int
	}{
		{
			name:   "exact match is silenced",
			path:   "/api/v1/ready",
			excl:   []string{"/api/v1/ready"},
			expect: 0,
		},
		{
			name:   "child path under excluded prefix is silenced",
			path:   "/api/v1/ready/sub",
			excl:   []string{"/api/v1/ready"},
			expect: 0,
		},
		{
			name:   "unrelated path with shared prefix is NOT silenced",
			path:   "/api/v1/readiness",
			excl:   []string{"/api/v1/ready"},
			expect: 1,
		},
		{
			name:   "path not in list is logged",
			path:   "/api/v1/playground",
			excl:   []string{"/health", "/api/v1/ready"},
			expect: 1,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			counter := 0
			mw := ConditionalLogger(countingLogger(&counter), tc.excl...)

			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			})).ServeHTTP(rec, req)

			if counter != tc.expect {
				t.Fatalf("inner logger invocations = %d, want %d", counter, tc.expect)
			}
		})
	}
}
