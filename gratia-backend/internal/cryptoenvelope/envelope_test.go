package cryptoenvelope

import (
	"bytes"
	"testing"
)

func TestRoundTripDataKey(t *testing.T) {
	t.Setenv("GRATIA_DATA_KEY", "data-key-current")
	t.Setenv("GRATIA_DATA_KEY_PREVIOUS", "")
	t.Setenv("WEBHOOK_SECRET_KEY", "")
	t.Setenv("JWT_SECRET", "jwt-should-not-open-wse2")

	blob, err := Encrypt("sk-live")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(blob, []byte(MagicV2)) {
		t.Fatalf("magic = %q", blob[:4])
	}
	if blob[4] != KeyIDCurrent {
		t.Fatalf("key id = %d", blob[4])
	}
	got, err := Decrypt(blob)
	if err != nil {
		t.Fatal(err)
	}
	if got != "sk-live" {
		t.Fatalf("got %q", got)
	}
	if st := CurrentStatus(); st.Mode != ModeDataKey || !st.Active {
		t.Fatalf("status %+v", st)
	}
}

func TestWSE1LegacyStillOpens(t *testing.T) {
	t.Setenv("GRATIA_DATA_KEY", "")
	t.Setenv("GRATIA_DATA_KEY_PREVIOUS", "")
	t.Setenv("WEBHOOK_SECRET_KEY", "")
	t.Setenv("JWT_SECRET", "legacy-jwt")

	blob, err := Encrypt("whsec_abc")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(blob, []byte(MagicV1)) {
		t.Fatalf("magic = %q", blob[:4])
	}
	// Rotating onto a data key must still open the old blob, and rewrap writes WSE2.
	t.Setenv("GRATIA_DATA_KEY", "new-data-key")
	got, err := Decrypt(blob)
	if err != nil {
		t.Fatal(err)
	}
	if got != "whsec_abc" {
		t.Fatalf("got %q", got)
	}
	next, err := Rewrap(blob)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(next, []byte(MagicV2)) {
		t.Fatal("rewrap did not write WSE2")
	}
	// JWT rotation does not matter once the data key sealed the blob.
	t.Setenv("JWT_SECRET", "rotated-jwt")
	got, err = Decrypt(next)
	if err != nil {
		t.Fatal(err)
	}
	if got != "whsec_abc" {
		t.Fatalf("after jwt rotate %q", got)
	}
}

func TestPreviousKeyDecrypts(t *testing.T) {
	t.Setenv("WEBHOOK_SECRET_KEY", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("GRATIA_DATA_KEY", "key-v1")
	t.Setenv("GRATIA_DATA_KEY_PREVIOUS", "")
	blob, err := Encrypt("smtp-pass")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GRATIA_DATA_KEY", "key-v2")
	t.Setenv("GRATIA_DATA_KEY_PREVIOUS", "key-v1")
	got, err := Decrypt(blob)
	if err != nil {
		t.Fatal(err)
	}
	if got != "smtp-pass" {
		t.Fatalf("got %q", got)
	}
}

func TestWrongKey(t *testing.T) {
	t.Setenv("GRATIA_DATA_KEY", "alpha")
	t.Setenv("GRATIA_DATA_KEY_PREVIOUS", "")
	t.Setenv("WEBHOOK_SECRET_KEY", "")
	t.Setenv("JWT_SECRET", "")
	blob, err := Encrypt("secret")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GRATIA_DATA_KEY", "beta")
	if _, err := Decrypt(blob); err == nil {
		t.Fatal("expected decrypt error")
	}
}

func TestMissingKey(t *testing.T) {
	t.Setenv("GRATIA_DATA_KEY", "")
	t.Setenv("GRATIA_DATA_KEY_PREVIOUS", "")
	t.Setenv("WEBHOOK_SECRET_KEY", "")
	t.Setenv("JWT_SECRET", "")
	if _, err := Encrypt("x"); err == nil {
		t.Fatal("expected encrypt error")
	}
	if st := CurrentStatus(); st.Active || st.Mode != ModeMissing {
		t.Fatalf("status %+v", st)
	}
}
