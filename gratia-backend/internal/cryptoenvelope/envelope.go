// Package cryptoenvelope seals recoverable secrets with AES-256-GCM.
//
// WSE1 is the historical layout (magic || nonce || ciphertext) keyed by
// WEBHOOK_SECRET_KEY or, if that is empty, JWT_SECRET. New writes use WSE2
// (magic || key_id || nonce || ciphertext) when GRATIA_DATA_KEY is set.
// Decrypt still opens WSE1 so existing webhook, SMTP, and memory blobs keep
// working, and it tries the previous data key during rotation.
package cryptoenvelope

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	MagicV1 = "WSE1"
	MagicV2 = "WSE2"

	nonceLen = 12

	// KeyIDCurrent is written for GRATIA_DATA_KEY.
	KeyIDCurrent byte = 1
	// KeyIDPrevious is written only by tests; decrypt accepts it for GRATIA_DATA_KEY_PREVIOUS.
	KeyIDPrevious byte = 2
)

const (
	ModeDataKey = "data_key"
	ModeLegacy  = "legacy"
	ModeMissing = "missing"
)

// Status describes which key the process would use for a new seal.
type Status struct {
	Mode   string
	Active bool
}

// CurrentStatus reports whether a seal key is configured.
// Active is true for both the dedicated data key and the legacy webhook/JWT key.
func CurrentStatus() Status {
	if strings.TrimSpace(os.Getenv("GRATIA_DATA_KEY")) != "" {
		return Status{Mode: ModeDataKey, Active: true}
	}
	if legacyMaterial() != "" {
		return Status{Mode: ModeLegacy, Active: true}
	}
	return Status{Mode: ModeMissing, Active: false}
}

// IsEncrypted reports whether blob uses a known seal magic.
func IsEncrypted(blob []byte) bool {
	if len(blob) < 4 {
		return false
	}
	magic := string(blob[:4])
	return magic == MagicV1 || magic == MagicV2
}

// Encrypt seals plain. GRATIA_DATA_KEY produces WSE2 with key id 1.
// Without it, the legacy webhook/JWT material produces WSE1.
func Encrypt(plain string) ([]byte, error) {
	if strings.TrimSpace(os.Getenv("GRATIA_DATA_KEY")) != "" {
		key, err := deriveEnv("GRATIA_DATA_KEY")
		if err != nil {
			return nil, err
		}
		return seal(MagicV2, KeyIDCurrent, key, []byte(plain))
	}
	raw := legacyMaterial()
	if raw == "" {
		return nil, errors.New("cryptoenvelope: GRATIA_DATA_KEY, WEBHOOK_SECRET_KEY, or JWT_SECRET required to seal secrets")
	}
	sum := sha256.Sum256([]byte(raw))
	return seal(MagicV1, 0, sum[:], []byte(plain))
}

// Decrypt opens a WSE1 or WSE2 blob.
// WSE2 uses the key id. WSE1 tries the data key, the previous data key, then the legacy chain.
func Decrypt(blob []byte) (string, error) {
	if len(blob) < 4 {
		return "", errors.New("cryptoenvelope: secret blob too short")
	}
	switch string(blob[:4]) {
	case MagicV2:
		return decryptV2(blob)
	case MagicV1:
		return decryptV1(blob)
	default:
		return "", errors.New("cryptoenvelope: invalid secret blob magic")
	}
}

// Rewrap decrypts blob and seals it with the current write key.
func Rewrap(blob []byte) ([]byte, error) {
	plain, err := Decrypt(blob)
	if err != nil {
		return nil, err
	}
	return Encrypt(plain)
}

func decryptV2(blob []byte) (string, error) {
	minLen := 4 + 1 + nonceLen + 16
	if len(blob) < minLen {
		return "", errors.New("cryptoenvelope: secret blob too short")
	}
	keyID := blob[4]
	nonce := blob[5 : 5+nonceLen]
	ct := blob[5+nonceLen:]
	keys := keysForID(keyID)
	if len(keys) == 0 {
		return "", fmt.Errorf("cryptoenvelope: no key for id %d", keyID)
	}
	var last error
	for _, key := range keys {
		plain, err := open(key, nonce, ct)
		if err == nil {
			return string(plain), nil
		}
		last = err
	}
	if last == nil {
		last = errors.New("decrypt failed")
	}
	return "", fmt.Errorf("cryptoenvelope: decrypt secret: %w", last)
}

func decryptV1(blob []byte) (string, error) {
	minLen := 4 + nonceLen + 16
	if len(blob) < minLen {
		return "", errors.New("cryptoenvelope: secret blob too short")
	}
	nonce := blob[4 : 4+nonceLen]
	ct := blob[4+nonceLen:]
	keys := v1Keys()
	if len(keys) == 0 {
		return "", errors.New("cryptoenvelope: GRATIA_DATA_KEY, WEBHOOK_SECRET_KEY, or JWT_SECRET required to open secrets")
	}
	var last error
	for _, key := range keys {
		plain, err := open(key, nonce, ct)
		if err == nil {
			return string(plain), nil
		}
		last = err
	}
	return "", fmt.Errorf("cryptoenvelope: decrypt secret: %w", last)
}

func keysForID(id byte) [][]byte {
	switch id {
	case KeyIDCurrent:
		return nonNilKeys(deriveOptional("GRATIA_DATA_KEY"), deriveOptional("GRATIA_DATA_KEY_PREVIOUS"))
	case KeyIDPrevious:
		return nonNilKeys(deriveOptional("GRATIA_DATA_KEY_PREVIOUS"), deriveOptional("GRATIA_DATA_KEY"))
	default:
		return nil
	}
}

func v1Keys() [][]byte {
	return nonNilKeys(
		deriveOptional("GRATIA_DATA_KEY"),
		deriveOptional("GRATIA_DATA_KEY_PREVIOUS"),
		deriveOptional("WEBHOOK_SECRET_KEY"),
		deriveOptional("JWT_SECRET"),
	)
}

func nonNilKeys(keys ...[]byte) [][]byte {
	out := make([][]byte, 0, len(keys))
	for _, k := range keys {
		if len(k) == 32 {
			out = append(out, k)
		}
	}
	return out
}

func deriveOptional(name string) []byte {
	key, err := deriveEnv(name)
	if err != nil {
		return nil
	}
	return key
}

func deriveEnv(name string) ([]byte, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return nil, fmt.Errorf("cryptoenvelope: %s is empty", name)
	}
	sum := sha256.Sum256([]byte(raw))
	return sum[:], nil
}

func legacyMaterial() string {
	if raw := strings.TrimSpace(os.Getenv("WEBHOOK_SECRET_KEY")); raw != "" {
		return raw
	}
	return strings.TrimSpace(os.Getenv("JWT_SECRET"))
}

func seal(magic string, keyID byte, key, plain []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("cryptoenvelope: aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("cryptoenvelope: gcm: %w", err)
	}
	nonce := make([]byte, nonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("cryptoenvelope: nonce: %w", err)
	}
	ct := gcm.Seal(nil, nonce, plain, nil)
	out := make([]byte, 0, len(magic)+1+nonceLen+len(ct))
	out = append(out, magic...)
	if magic == MagicV2 {
		out = append(out, keyID)
	}
	out = append(out, nonce...)
	out = append(out, ct...)
	return out, nil
}

func open(key, nonce, ct []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ct, nil)
}
