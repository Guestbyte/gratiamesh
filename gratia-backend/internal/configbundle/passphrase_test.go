package configbundle

import (
	"testing"
	"time"
)

func resetPassphrases() {
	passMu.Lock()
	passByID = map[string]pendingPass{}
	passMu.Unlock()
}

func TestTakePassphraseRoundtrip(t *testing.T) {
	resetPassphrases()
	RememberPassphrase("export-1", "s3cret")
	if v, ok := TakePassphrase("export-1"); !ok || v != "s3cret" {
		t.Fatalf("expected roundtrip, got %q %v", v, ok)
	}
	if _, ok := TakePassphrase("export-1"); ok {
		t.Fatal("second take must miss (deleted)")
	}
}

func TestTakePassphraseExpiredUntakes(t *testing.T) {
	resetPassphrases()
	passMu.Lock()
	passByID["export-1"] = pendingPass{value: "old", expiresAt: time.Now().Add(-time.Minute)}
	passMu.Unlock()

	if _, ok := TakePassphrase("export-1"); ok {
		t.Fatal("expired passphrase must not be returned")
	}
	if len(passByID) != 0 {
		t.Fatalf("expired passphrase must be deleted on take, got %d", len(passByID))
	}
}

func TestRememberPassphraseSweepsExpired(t *testing.T) {
	resetPassphrases()
	passMu.Lock()
	passByID["stale-1"] = pendingPass{value: "a", expiresAt: time.Now().Add(-time.Hour)}
	passByID["stale-2"] = pendingPass{value: "b", expiresAt: time.Now().Add(-time.Minute)}
	passMu.Unlock()

	RememberPassphrase("fresh-1", "c")

	if len(passByID) != 1 {
		t.Fatalf("expected only fresh-1 after sweep, got %d", len(passByID))
	}
}
