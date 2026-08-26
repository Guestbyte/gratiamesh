package appsettings

import (
	"strings"
	"testing"
)

func TestNormalizeAppName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"trim and keep", "  Acme  ", "Acme"},
		{"empty falls back to default", "   ", DefaultAppName},
		{"truncates to max length", strings.Repeat("a", AppNameMaxLen+10), strings.Repeat("a", AppNameMaxLen)},
		{"exact max length passes through", strings.Repeat("b", AppNameMaxLen), strings.Repeat("b", AppNameMaxLen)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NormalizeAppName(tt.in); got != tt.want {
				t.Fatalf("NormalizeAppName(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestNormalizeLogLevel(t *testing.T) {
	cases := map[string]string{
		"debug":   "DEBUG",
		"DEBUG":   "DEBUG",
		" debug ": "DEBUG",
		"info":    "INFO",
		"warn":    "INFO",
		"":        "INFO",
		"oops":    "INFO",
	}
	for in, want := range cases {
		if got := NormalizeLogLevel(in); got != want {
			t.Errorf("NormalizeLogLevel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClampInt32(t *testing.T) {
	tests := []struct {
		v, min, max, want int32
	}{
		{5, 1, 10, 5},
		{-1, 0, 10, 0},
		{100, 0, 10, 10},
		{0, 0, 10, 0},
		{10, 0, 10, 10},
	}
	for _, tt := range tests {
		if got := ClampInt32(tt.v, tt.min, tt.max); got != tt.want {
			t.Errorf("ClampInt32(%d, %d, %d) = %d, want %d", tt.v, tt.min, tt.max, got, tt.want)
		}
	}
}

func TestClampInt64(t *testing.T) {
	tests := []struct {
		v, min, max, want int64
	}{
		{5, 1, 10, 5},
		{-1, 0, 10, 0},
		{100, 0, 10, 10},
		{0, 0, 10, 0},
		{10, 0, 10, 10},
	}
	for _, tt := range tests {
		if got := ClampInt64(tt.v, tt.min, tt.max); got != tt.want {
			t.Errorf("ClampInt64(%d, %d, %d) = %d, want %d", tt.v, tt.min, tt.max, got, tt.want)
		}
	}
}

func TestNormalizeJobRetentionDays(t *testing.T) {
	tests := []struct {
		in, want int32
	}{
		{0, JobRetentionDaysDefault},
		{-1, JobRetentionDaysDefault},
		{1, 1},
		{60, 60},
		{3650, 3650},
		{3651, JobRetentionDaysMax},
	}
	for _, tt := range tests {
		if got := NormalizeJobRetentionDays(tt.in); got != tt.want {
			t.Errorf("NormalizeJobRetentionDays(%d) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

func TestNormalizeExtractionMode(t *testing.T) {
	cases := map[string]string{
		"tika":     "tika",
		"Tika":     "tika",
		" tika ":   "tika",
		"internal": "internal",
		"Internal": "internal",
		"auto":     "auto",
		"Auto":     "auto",
		"":         "tika",
		"unknown":  "tika",
	}
	for in, want := range cases {
		if got := NormalizeExtractionMode(in); got != want {
			t.Errorf("NormalizeExtractionMode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBrandThemeDefaults(t *testing.T) {
	if got := string(normalizeBrandTheme(nil)); got != "{}" {
		t.Errorf("normalizeBrandTheme(nil) = %s, want {}", got)
	}
	if got := string(normalizeBrandTheme([]byte("null"))); got != "{}" {
		t.Errorf("normalizeBrandTheme(null) = %s, want {}", got)
	}
	if got := string(normalizeBrandTheme([]byte("garbage"))); got != "{}" {
		t.Errorf("normalizeBrandTheme(garbage) = %s, want {}", got)
	}
}

func TestBrandThemeNormalization(t *testing.T) {
	raw := []byte(`{"accent":"#0F766E","primary":"#000000","radius":"lg","evil":"x","inject":"#zzz"}`)
	got := string(normalizeBrandTheme(raw))
	if !strings.Contains(got, `"accent":"#0f766e"`) {
		t.Errorf("expected lowercased accent, got %s", got)
	}
	if !strings.Contains(got, `"primary":"#000000"`) {
		t.Errorf("expected primary kept, got %s", got)
	}
	if !strings.Contains(got, `"radius":"lg"`) {
		t.Errorf("expected radius lg, got %s", got)
	}
	if strings.Contains(got, "evil") || strings.Contains(got, "inject") {
		t.Errorf("unexpected keys kept: %s", got)
	}
}

func TestBrandThemeRejectsBadColor(t *testing.T) {
	got := string(normalizeBrandTheme([]byte(`{"accent":"notacolor","radius":"xl"}`)))
	if got != "{}" {
		t.Errorf("expected empty theme for bad color+radius, got %s", got)
	}
}
