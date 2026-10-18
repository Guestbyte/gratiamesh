package roles

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want Role
		err  error
	}{
		{"", "", ErrEmpty},
		{"api", RoleAPI, nil},
		{"worker", RoleWorker, nil},
		{"all", "", nil}, // explicit error, see errUnknown case below
		{"API", RoleAPI, nil},
		{"Worker", RoleWorker, nil},
		{"  api  ", RoleAPI, nil},
		{"lite", "", nil}, // explicit error, see errUnknown case below
		{"unknown", "", nil},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := Parse(tc.in)
			switch {
			case tc.err != nil:
				if !errors.Is(err, tc.err) {
					t.Fatalf("Parse(%q) error = %v, want %v", tc.in, err, tc.err)
				}
			case tc.in == "all" || tc.in == "lite" || tc.in == "unknown":
				if err == nil {
					t.Fatalf("Parse(%q) expected error, got %q", tc.in, got)
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error for %q: %v", tc.in, err)
				}
				if got != tc.want {
					t.Fatalf("Parse(%q) = %q, want %q", tc.in, got, tc.want)
				}
			}
		})
	}
}

func TestRoleGetters(t *testing.T) {
	cases := []struct {
		r      Role
		api    bool
		worker bool
	}{
		{RoleAPI, true, false},
		{RoleWorker, false, true},
	}
	for _, tc := range cases {
		t.Run(string(tc.r), func(t *testing.T) {
			if got := tc.r.IsAPI(); got != tc.api {
				t.Fatalf("Role(%q).IsAPI() = %v, want %v", tc.r, got, tc.api)
			}
			if got := tc.r.IsWorker(); got != tc.worker {
				t.Fatalf("Role(%q).IsWorker() = %v, want %v", tc.r, got, tc.worker)
			}
		})
	}
}

func TestFromEnvRejectsEmptyAndUnknown(t *testing.T) {
	t.Setenv("GRATIA_ROLE", "")
	if _, err := FromEnv(); !errors.Is(err, ErrEmpty) {
		t.Fatalf("FromEnv with empty env: want ErrEmpty, got %v", err)
	}

	t.Setenv("GRATIA_ROLE", "sidecar")
	if _, err := FromEnv(); err == nil {
		t.Fatalf("FromEnv with unknown role: want error, got nil")
	}
}

func TestFromEnvIgnoresLegacyEnv(t *testing.T) {
	t.Setenv("GRATIA_ROLE", "")
	t.Setenv("GRACIA_ROLE", "worker")
	t.Setenv("ROLE", "api")
	if _, err := FromEnv(); !errors.Is(err, ErrEmpty) {
		t.Fatalf("FromEnv should ignore GRACIA_ROLE/ROLE fallback (R13), got err=%v", err)
	}

	t.Setenv("GRATIA_ROLE", "api")
	got, err := FromEnv()
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if got != RoleAPI {
		t.Fatalf("FromEnv = %q, want api", got)
	}
}
