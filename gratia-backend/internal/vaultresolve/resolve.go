// Package vaultresolve opens product secrets via Vault when a FK is set (fail closed).
// Kept free of vaultsvc/audit/webhooks imports to avoid cycles.
package vaultresolve

import (
	"context"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/vaultwse3"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OpenRef resolves a vault_secret_id. When id is null, ok=false and callers use legacy seal.
// When id is set, Vault is the sole source: any error fails closed (no legacy fallback).
func OpenRef(ctx context.Context, pool *pgxpool.Pool, id uuid.NullUUID) (plain string, ok bool, err error) {
	if !id.Valid {
		return "", false, nil
	}
	if pool == nil {
		return "", true, fmt.Errorf("vaultresolve: database unavailable")
	}
	q := db.New(pool)
	sec, err := q.GetVaultSecretByID(ctx, id.UUID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return "", true, fmt.Errorf("vaultresolve: secret not found")
		}
		return "", true, err
	}
	if sec.Status != "active" {
		return "", true, fmt.Errorf("vaultresolve: secret disabled")
	}
	ver, err := q.GetActiveVaultSecretVersion(ctx, id.UUID)
	if err != nil {
		return "", true, fmt.Errorf("vaultresolve: no active version: %w", err)
	}
	b, err := vaultwse3.Open(ctx, sec.ID, int(ver.ValueVersion), sec.CredentialType, ver.Ciphertext, ver.Nonce, ver.WrappedDek, ver.WrappedByKeyID)
	if err != nil {
		return "", true, err
	}
	_ = q.TouchVaultSecretUsed(ctx, id.UUID)
	return string(b), true, nil
}

// HasRef reports whether a FK is present (configured via Vault).
func HasRef(id uuid.NullUUID) bool { return id.Valid }

// Pool is the process pool used by helpers that lack an explicit pool argument.
func Pool() *pgxpool.Pool { return db.Pool }
