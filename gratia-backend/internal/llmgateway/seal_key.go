package llmgateway

import (
	"context"
	"strings"

	"gratia/internal/cryptoenvelope"
	"gratia/internal/db"
	"gratia/internal/vaultresolve"

	"github.com/jackc/pgx/v5/pgtype"
)

// SealAPIKey seals a provider credential. The plaintext column is left empty.
func SealAPIKey(plain string) (pgtype.Text, []byte, error) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return pgtype.Text{}, nil, nil
	}
	enc, err := cryptoenvelope.Encrypt(plain)
	if err != nil {
		return pgtype.Text{}, nil, err
	}
	return pgtype.Text{}, enc, nil
}

// OpenAPIKey returns the upstream key. When vault_secret_id is set, Vault is
// the sole source (fail closed). Otherwise the sealed/legacy columns are used.
func OpenAPIKey(ctx context.Context, p db.GratiaLLMProvider) (string, error) {
	if vaultresolve.HasRef(p.VaultSecretID) {
		plain, _, err := vaultresolve.OpenRef(ctx, vaultresolve.Pool(), p.VaultSecretID)
		return plain, err
	}
	if len(p.APIKeyEnc) > 0 {
		return cryptoenvelope.Decrypt(p.APIKeyEnc)
	}
	if p.APIKey.Valid {
		return strings.TrimSpace(p.APIKey.String), nil
	}
	return "", nil
}

// ProviderHasAPIKey reports a vault ref, sealed, or legacy credential without revealing it.
func ProviderHasAPIKey(p db.GratiaLLMProvider) bool {
	if vaultresolve.HasRef(p.VaultSecretID) {
		return true
	}
	if len(p.APIKeyEnc) > 0 {
		return true
	}
	return p.APIKey.Valid && strings.TrimSpace(p.APIKey.String) != ""
}
