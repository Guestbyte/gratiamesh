package httpx

import (
	"net/http/httptest"
	"testing"
)

func TestParsePagination_defaultsAndClamp(t *testing.T) {
	r := httptest.NewRequest("GET", "/?limit=999&offset=-1", nil)
	limit, offset := ParsePagination(r, 50, 200)
	if limit != 50 || offset != 0 {
		t.Fatalf("limit=%d offset=%d want 50,0", limit, offset)
	}

	r2 := httptest.NewRequest("GET", "/?limit=10&offset=5", nil)
	limit2, offset2 := ParsePagination(r2, 50, 200)
	if limit2 != 10 || offset2 != 5 {
		t.Fatalf("limit=%d offset=%d want 10,5", limit2, offset2)
	}
}
