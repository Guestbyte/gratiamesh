package sbconfig

import (
	"context"
	"fmt"

	"gratia/internal/auth"
	"gratia/internal/cryptoenvelope"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// MintKey creates/rotates sb_* for a sandbox and returns plaintext once.
func MintKey(ctx context.Context, q *db.Queries, sandboxID uuid.UUID) (plain string, sandbox db.GratiaSandbox, err error) {
	plain, prefix, hash, err := auth.GenerateSandboxKey()
	if err != nil {
		return "", db.GratiaSandbox{}, err
	}
	enc, err := cryptoenvelope.Encrypt(plain)
	if err != nil {
		return "", db.GratiaSandbox{}, fmt.Errorf("seal sandbox key: %w", err)
	}
	sandbox, err = q.SetSandboxRuntimeKey(ctx, db.SetSandboxRuntimeKeyParams{
		ID:               sandboxID,
		RuntimeKeyHash:   pgtype.Text{String: hash, Valid: true},
		RuntimeKeyPrefix: pgtype.Text{String: prefix, Valid: true},
		RuntimeKeyEnc:    enc,
	})
	if err != nil {
		return "", db.GratiaSandbox{}, fmt.Errorf("store sandbox key: %w", err)
	}
	return plain, sandbox, nil
}

// PlainKey decrypts the stored sb_* for API→MCP outbound.
func PlainKey(sandbox db.GratiaSandbox) (string, error) {
	if len(sandbox.RuntimeKeyEnc) == 0 {
		return "", fmt.Errorf("sandbox has no runtime key")
	}
	return cryptoenvelope.Decrypt(sandbox.RuntimeKeyEnc)
}
