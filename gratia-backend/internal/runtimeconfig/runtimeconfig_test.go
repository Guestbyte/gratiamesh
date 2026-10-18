package runtimeconfig

import (
	"errors"
	"testing"

	"gratia/internal/db"
)

func TestExecutionEnabledUsesSafeDatabaseDefault(t *testing.T) {
	enabled, err := ParseEnabled([]byte(`{"enabled":true}`))
	if err != nil || !enabled {
		t.Fatalf("enabled config = %v, %v; want true", enabled, err)
	}

	enabled, err = ParseEnabled([]byte(`{"enabled":false}`))
	if err != nil || enabled {
		t.Fatalf("disabled config = %v, %v; want false", enabled, err)
	}
}

func TestParseEnabledRejectsMissingOrInvalidConfig(t *testing.T) {
	for _, raw := range [][]byte{nil, []byte(`{}`), []byte(`not-json`)} {
		if _, err := ParseEnabled(raw); err == nil {
			t.Fatalf("ParseEnabled(%q) expected fail-closed error", raw)
		}
	}
}

func TestCheckEnabledBlocksDisabledConfig(t *testing.T) {
	if err := CheckEnabled(false); !errors.Is(err, ErrExecutionDisabled) {
		t.Fatalf("CheckEnabled(false) = %v, want ErrExecutionDisabled", err)
	}
	if err := CheckEnabled(true); err != nil {
		t.Fatalf("CheckEnabled(true) = %v, want nil", err)
	}
}

func TestCheckFailsClosedWhenSettingsStoreIsUnavailable(t *testing.T) {
	previous := db.Pool
	db.Pool = nil
	t.Cleanup(func() { db.Pool = previous })
	if err := Check(t.Context()); !errors.Is(err, ErrRuntimeUnavailable) {
		t.Fatalf("Check error = %v, want ErrRuntimeUnavailable", err)
	}
}
