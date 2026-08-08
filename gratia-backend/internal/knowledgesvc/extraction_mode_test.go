package knowledgesvc

import (
	"context"
	"os"
	"strings"
	"testing"

	"gratia/internal/extraction"
)

func TestEnsureModeAvailable_InternalAlwaysOK(t *testing.T) {
	if err := EnsureModeAvailable(context.Background(), extraction.ModeInternal); err != nil {
		t.Fatalf("internal should be available: %v", err)
	}
}

func TestEnsureModeAvailable_TikaUnsetURL(t *testing.T) {
	InvalidateTikaProbe()
	prev, had := os.LookupEnv("TIKA_BASE_URL")
	_ = os.Unsetenv("TIKA_BASE_URL")
	t.Cleanup(func() {
		InvalidateTikaProbe()
		if had {
			_ = os.Setenv("TIKA_BASE_URL", prev)
		} else {
			_ = os.Unsetenv("TIKA_BASE_URL")
		}
	})

	err := EnsureModeAvailable(context.Background(), extraction.ModeTika)
	if err == nil {
		t.Fatal("expected error when TIKA_BASE_URL unset")
	}
	if !strings.Contains(err.Error(), "TIKA_BASE_URL unset") {
		t.Fatalf("unexpected error: %v", err)
	}
}
