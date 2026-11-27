package datasources

import (
	"context"

	"gratia/internal/secretjson"
	"gratia/internal/vaultresolve"

	"github.com/google/uuid"
)

// SaveStoredConfig splits secret fields out of a datasource config and seals them.
func SaveStoredConfig(raw []byte) (public, enc []byte, err error) {
	return secretjson.Split(raw)
}

// OpenStoredConfig restores secret fields for a probe or connector.
// Legacy rows that still keep the password in config are returned unchanged
// when enc is empty.
func OpenStoredConfig(public, enc []byte) ([]byte, error) {
	return secretjson.Open(public, enc)
}

// OpenStoredConfigRef prefers Vault when vault_secret_id is set (fail closed).
func OpenStoredConfigRef(ctx context.Context, public, enc []byte, vaultID uuid.NullUUID) ([]byte, error) {
	if vaultresolve.HasRef(vaultID) {
		plain, _, err := vaultresolve.OpenRef(ctx, vaultresolve.Pool(), vaultID)
		if err != nil {
			return nil, err
		}
		return secretjson.OpenPlain(public, []byte(plain))
	}
	return secretjson.Open(public, enc)
}
