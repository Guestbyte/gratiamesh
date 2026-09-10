package datasources

import (
	"context"
	"strings"
	"testing"
)

func TestProbe_unsupportedKind(t *testing.T) {
	r := Probe(context.Background(), "unknown", []byte(`{}`))
	if r.OK {
		t.Fatal("expected failure for unknown kind")
	}
}

func TestProbe_s3MissingBucket(t *testing.T) {
	r := Probe(context.Background(), "s3", []byte(`{}`))
	if r.OK {
		t.Fatal("expected failure without bucket")
	}
	if !strings.Contains(r.Message, "bucket_name required") {
		t.Fatalf("unexpected message: %s", r.Message)
	}
}

func TestProbe_s3MissingCredentials(t *testing.T) {
	r := Probe(context.Background(), "s3", []byte(`{"bucket_name":"my-bucket"}`))
	if r.OK {
		t.Fatal("expected failure without credentials")
	}
	if !strings.Contains(r.Message, "aws credentials") {
		t.Fatalf("unexpected message: %s", r.Message)
	}
}
