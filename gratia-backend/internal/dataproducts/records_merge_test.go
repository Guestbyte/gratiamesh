package dataproducts

import "testing"

func TestIsEmptyValue(t *testing.T) {
	cases := []struct {
		v    any
		want bool
	}{
		{nil, true},
		{"", true},
		{"  ", true},
		{"-", true},
		{"—", true},
		{"COM-1", false},
		{0, false},
	}
	for _, c := range cases {
		if got := isEmptyValue(c.v); got != c.want {
			t.Fatalf("isEmptyValue(%v)=%v want %v", c.v, got, c.want)
		}
	}
}
