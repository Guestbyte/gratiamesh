package webhooks

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"strings"

	"gratia/internal/auth"
)

// SecretPrefix identifies inbound webhook signing secrets (HMAC).
const SecretPrefix = "whsec_"

const (
	secretRandBytes = 32
	prefixDisplay   = 12 // chars after whsec_ shown in UI
	encMagic        = "WSE1"
	encNonceLen     = 12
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
// Key material: WEBHOOK_SECRET_KEY, else JWT_SECRET (same process as auth).
// Layout: magic(4) || nonce(12) || ciphertext+tag.
func EncryptSecret(plain string) ([]byte, error) {
	key, err := encryptionKey()
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("webhooks: aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("webhooks: gcm: %w", err)
	}
	nonce := make([]byte, encNonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("webhooks: nonce: %w", err)
	}
	ct := gcm.Seal(nil, nonce, []byte(plain), nil)
	out := make([]byte, 0, len(encMagic)+encNonceLen+len(ct))
	out = append(out, encMagic...)
	out = append(out, nonce...)
	out = append(out, ct...)
	return out, nil
}

// DecryptSecret opens a blob from EncryptSecret.
func DecryptSecret(blob []byte) (string, error) {
	key, err := encryptionKey()
	if err != nil {
		return "", err
	}
	minLen := len(encMagic) + encNonceLen + 16
	if len(blob) < minLen {
		return "", fmt.Errorf("webhooks: secret blob too short")
	}
	if string(blob[:len(encMagic)]) != encMagic {
		return "", fmt.Errorf("webhooks: invalid secret blob magic")
	}
	nonce := blob[len(encMagic) : len(encMagic)+encNonceLen]
	ct := blob[len(encMagic)+encNonceLen:]
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("webhooks: aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("webhooks: gcm: %w", err)
	}
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return "", fmt.Errorf("webhooks: decrypt secret: %w", err)
	}
	return string(plain), nil
}

// HashSecret returns SHA-256 hex of the plaintext (same as auth.HashAPIKey).
func HashSecret(plain string) string {
	return auth.HashAPIKey(plain)
}

func encryptionKey() ([]byte, error) {
	raw := strings.TrimSpace(os.Getenv("WEBHOOK_SECRET_KEY"))
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv("JWT_SECRET"))
	}
	if raw == "" {
		return nil, fmt.Errorf("webhooks: WEBHOOK_SECRET_KEY or JWT_SECRET required to seal secrets")
	}
	// Derive a fixed 32-byte key from arbitrary-length material.
	sum := sha256.Sum256([]byte(raw))
	return sum[:], nil
}

// Fingerprint returns a short hex of the secret hash for logs (never the secret).
func Fingerprint(hash string) string {
	if len(hash) < 8 {
		return hash
	}
	return hash[:8]
}
