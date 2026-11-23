package alerts

import "testing"

func TestShouldWarnQuota(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name                  string
		used, reserved, limit int64
		pct                   int32
		want                  bool
	}{
		{"below", 70, 0, 100, 80, false},
		{"at_warn", 80, 0, 100, 80, true},
		{"above_warn", 90, 0, 100, 80, true},
		{"at_hard", 100, 0, 100, 80, false},
		{"with_reserved", 70, 15, 100, 80, true},
		{"no_limit", 90, 0, 0, 80, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ShouldWarnQuota(tc.used, tc.reserved, tc.limit, tc.pct)
			if got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestNormalizeNotifySpec(t *testing.T) {
	t.Parallel()
	n := NormalizeNotifySpec(NotifySpec{
		Enabled: true,
		Roles:   []string{" Admin ", "admin", ""},
		Emails:  []string{"A@B.com", "bad", "a@b.com"},
	})
	if len(n.Roles) != 1 || n.Roles[0] != "admin" {
		t.Fatalf("roles=%v", n.Roles)
	}
	if len(n.Emails) != 1 || n.Emails[0] != "a@b.com" {
		t.Fatalf("emails=%v", n.Emails)
	}
}

func TestSMTPConfigured(t *testing.T) {
	t.Parallel()
	if SMTPConfigured("", "a@b.com") {
		t.Fatal("empty host")
	}
	if SMTPConfigured("smtp.example", "") {
		t.Fatal("empty from")
	}
	if !SMTPConfigured("smtp.example", "a@b.com") {
		t.Fatal("expected configured")
	}
}

func TestClampWarnPercent(t *testing.T) {
	t.Parallel()
	if ClampWarnPercent(0) != 80 {
		t.Fatal()
	}
	if ClampWarnPercent(100) != 99 {
		t.Fatal()
	}
	if ClampWarnPercent(75) != 75 {
		t.Fatal()
	}
}
