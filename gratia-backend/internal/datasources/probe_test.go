package datasources

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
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

func TestPostgresDSNEscapesConnectionFields(t *testing.T) {
	cfg := sqlConfig{
		Host:     "db.example",
		Database: "reports sslmode=disable",
		User:     "reader host=127.0.0.1 port=6543",
		Password: "p sslmode=disable",
	}
	parsed, err := pgx.ParseConfig(postgresDSN(cfg, 5432, "verify-full"))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Host != "db.example" || parsed.Port != 5432 {
		t.Fatalf("connection target was overridden: host=%q port=%d", parsed.Host, parsed.Port)
	}
	if parsed.User != cfg.user() || parsed.Password != cfg.Password || parsed.Database != cfg.Database {
		t.Fatalf("connection fields changed: user=%q database=%q", parsed.User, parsed.Database)
	}
}
