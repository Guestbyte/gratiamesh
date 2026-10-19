package llmgateway

import (
	"strings"

	"gratia/internal/cryptoenvelope"
	"gratia/internal/db"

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

// OpenAPIKey returns the upstream key from the sealed column, or the legacy
// plaintext column when the row has not been backfilled yet.
func OpenAPIKey(p db.GratiaLLMProvider) (string, error) {
	if len(p.APIKeyEnc) > 0 {
		return cryptoenvelope.Decrypt(p.APIKeyEnc)
	}
	if p.APIKey.Valid {
		return strings.TrimSpace(p.APIKey.String), nil
	}
	return "", nil
}

// ProviderHasAPIKey reports a sealed or legacy credential without revealing it.
func ProviderHasAPIKey(p db.GratiaLLMProvider) bool {
	if len(p.APIKeyEnc) > 0 {
		return true
	}
	return p.APIKey.Valid && strings.TrimSpace(p.APIKey.String) != ""
}
