package webhooks

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/cryptoenvelope"
)

// SecretPrefix identifies inbound webhook signing secrets (HMAC).
const SecretPrefix = "whsec_"

const (
	secretRandBytes = 32
	prefixDisplay   = 12 // chars after whsec_ shown in UI
)

// GeneratedSecret holds plaintext (show-once) plus at-rest material.
type GeneratedSecret struct {
	Plain  string // whsec_… — return only on create/rotate
	Hash   string // SHA-256 hex (audit)
	Prefix string // whsec_ + first ~12 chars of body
	Enc    []byte // AES-256-GCM ciphertext for HMAC verify
}

// GenerateSecret creates a new whsec_ secret and seals it for storage.
func GenerateSecret() (GeneratedSecret, error) {
	buf := make([]byte, secretRandBytes)
	if _, err := rand.Read(buf); err != nil {
		return GeneratedSecret{}, fmt.Errorf("webhooks: generate secret: %w", err)
	}
	plain := SecretPrefix + base64.RawURLEncoding.EncodeToString(buf)
	enc, err := EncryptSecret(plain)
	if err != nil {
		return GeneratedSecret{}, err
	}
	return GeneratedSecret{
		Plain:  plain,
		Hash:   auth.HashAPIKey(plain),
		Prefix: SecretUIPrefix(plain),
		Enc:    enc,
	}, nil
}

// SecretUIPrefix returns a short non-secret prefix for UI (whsec_ab12…).
func SecretUIPrefix(plain string) string {
	body := strings.TrimPrefix(plain, SecretPrefix)
	if len(body) > prefixDisplay {
		body = body[:prefixDisplay]
	}
	return SecretPrefix + body + "…"
}

// EncryptSecret seals the plaintext secret with AES-256-GCM.
// GRATIA_DATA_KEY writes WSE2. Otherwise WEBHOOK_SECRET_KEY, else JWT_SECRET, writes WSE1.
func EncryptSecret(plain string) ([]byte, error) {
	blob, err := cryptoenvelope.Encrypt(plain)
	if err != nil {
		return nil, fmt.Errorf("webhooks: %w", err)
	}
	return blob, nil
}

// DecryptSecret opens a blob from EncryptSecret, including historical WSE1 blobs.
func DecryptSecret(blob []byte) (string, error) {
	plain, err := cryptoenvelope.Decrypt(blob)
	if err != nil {
		return "", fmt.Errorf("webhooks: %w", err)
	}
	return plain, nil
}

// HashSecret returns SHA-256 hex of the plaintext (same as auth.HashAPIKey).
func HashSecret(plain string) string {
	return auth.HashAPIKey(plain)
}

// Fingerprint returns a short hex of the secret hash for logs (never the secret).
func Fingerprint(hash string) string {
	if len(hash) < 8 {
		return hash
	}
	return hash[:8]
}
