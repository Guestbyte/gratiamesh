package datasources

import (
	"context"
	"testing"
)

func TestProbe_unsupportedKind(t *testing.T) {
	r := Probe(context.Background(), "unknown", []byte(`{}`))
	if r.OK {
		t.Fatal("expected failure for unknown kind")
	}
}

func TestProbe_s3Accepted(t *testing.T) {
	r := Probe(context.Background(), "s3", []byte(`{"bucket":"b"}`))
	if !r.OK {
		t.Fatalf("s3 probe: %s", r.Message)
	}
}
