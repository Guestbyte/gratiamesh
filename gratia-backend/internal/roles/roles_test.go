package roles

import (
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want Role
		err  bool
	}{
		{"", RoleAll, false},
		{"api", RoleAPI, false},
		{"worker", RoleWorker, false},
		{"all", RoleAll, false},
		{"API", RoleAPI, false},
		{"Worker", RoleWorker, false},
		{"  api  ", RoleAPI, false},
		{"lite", "", true},
		{"unknown", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := Parse(tc.in)
			if tc.err {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.in, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("Parse(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRoleGetters(t *testing.T) {
	cases := []struct {
		r        Role
		api      bool
		worker   bool
	}{
		{RoleAPI, true, false},
		{RoleWorker, false, true},
		{RoleAll, true, true},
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

func TestMustParsePanicsOnUnknown(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("MustParse should panic on unknown role")
		}
	}()
	_ = MustParse("nope")
}

func TestFromEnvPrecedence(t *testing.T) {
	t.Setenv("GRATIA_ROLE", "api")
	t.Setenv("GRACIA_ROLE", "worker")
	t.Setenv("ROLE", "all")
	got, err := FromEnv()
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if got != RoleAPI {
		t.Fatalf("GRATIA_ROLE should win, got %q", got)
	}

	t.Setenv("GRATIA_ROLE", "")
	got, _ = FromEnv()
	if got != RoleWorker {
		t.Fatalf("GRACIA_ROLE should win when GRATIA_ROLE empty, got %q", got)
	}

	t.Setenv("GRACIA_ROLE", "")
	got, _ = FromEnv()
	if got != RoleAll {
		t.Fatalf("ROLE should win when GRATIA_ROLE and GRACIA_ROLE empty, got %q", got)
	}
}

func TestFromEnvEmptyDefaultsToAll(t *testing.T) {
	t.Setenv("GRATIA_ROLE", "")
	t.Setenv("GRACIA_ROLE", "")
	t.Setenv("ROLE", "")
	got, err := FromEnv()
	if err != nil {
		t.Fatalf("FromEnv: %v", err)
	}
	if got != RoleAll {
		t.Fatalf("empty env should default to RoleAll, got %q", got)
	}
}

func TestFromEnvRejectsUnknown(t *testing.T) {
	t.Setenv("GRATIA_ROLE", "sidecar")
	t.Setenv("GRACIA_ROLE", "")
	t.Setenv("ROLE", "")
	if _, err := FromEnv(); err == nil {
		t.Fatalf("expected error for unknown role")
	}
}
