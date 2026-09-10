package configbundle

import (
	"testing"
)

func TestMarshalParseMirrorMeta(t *testing.T) {
	raw := MarshalMirrorMeta(MirrorMeta{
		Requested: MirrorSpec{DatasourceName: "backup-s3", Prefix: "exports/"},
		Status:    "pending",
	})
	got := ParseMirrorMeta(raw)
	if got.Requested.DatasourceName != "backup-s3" || got.Requested.Prefix != "exports/" {
		t.Fatalf("requested = %+v", got.Requested)
	}
	if got.Status != "pending" {
		t.Fatalf("status = %q", got.Status)
	}
	if ParseMirrorMeta(nil).Status != "" {
		t.Fatal("empty raw should be zero value")
	}
}

func TestScheduleEncryptionPassphrase(t *testing.T) {
	t.Run("trim", func(t *testing.T) {
		t.Setenv("GRATIA_EXPORT_PASSPHRASE", "  secret-key  ")
		if got := ScheduleEncryptionPassphrase(); got != "secret-key" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("empty", func(t *testing.T) {
		t.Setenv("GRATIA_EXPORT_PASSPHRASE", "")
		if got := ScheduleEncryptionPassphrase(); got != "" {
			t.Fatalf("got %q", got)
		}
	})
}
