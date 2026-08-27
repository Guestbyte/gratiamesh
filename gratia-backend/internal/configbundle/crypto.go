package configbundle

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"
)

const (
	encMagic     = "GBE1"
	encSaltLen   = 16
	encNonceLen  = 12
	encKeyLen    = 32
	argonTime    = 1
	argonMemory  = 64 * 1024 // KiB
	argonThreads = 4
)

// EncryptBundle seals a .tar.gz with AES-256-GCM using a passphrase-derived key.
// Output layout: magic(4) || salt(16) || nonce(12) || ciphertext+tag.
func EncryptBundle(tarGz []byte, passphrase string) ([]byte, error) {
	if len(tarGz) == 0 {
		return nil, fmt.Errorf("configbundle: encrypt empty payload")
	}
	if passphrase == "" {
		return nil, fmt.Errorf("configbundle: passphrase required for encrypted export")
	}
	salt := make([]byte, encSaltLen)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("configbundle: salt: %w", err)
	}
	key := argon2.IDKey([]byte(passphrase), salt, argonTime, argonMemory, argonThreads, encKeyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("configbundle: aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("configbundle: gcm: %w", err)
	}
	nonce := make([]byte, encNonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("configbundle: nonce: %w", err)
	}
	if gcm.NonceSize() != encNonceLen {
		return nil, fmt.Errorf("configbundle: unexpected nonce size %d", gcm.NonceSize())
	}
	ct := gcm.Seal(nil, nonce, tarGz, nil)
	out := make([]byte, 0, len(encMagic)+encSaltLen+encNonceLen+len(ct))
	out = append(out, encMagic...)
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, ct...)
	return out, nil
}

// DecryptBundle opens a blob produced by EncryptBundle.
func DecryptBundle(blob []byte, passphrase string) ([]byte, error) {
	minLen := len(encMagic) + encSaltLen + encNonceLen + 16 // + GCM tag
	if len(blob) < minLen {
		return nil, fmt.Errorf("configbundle: encrypted blob too short")
	}
	if string(blob[:len(encMagic)]) != encMagic {
		return nil, fmt.Errorf("configbundle: not a gratia encrypted bundle")
	}
	if passphrase == "" {
		return nil, fmt.Errorf("configbundle: passphrase required")
	}
	off := len(encMagic)
	salt := blob[off : off+encSaltLen]
	off += encSaltLen
	nonce := blob[off : off+encNonceLen]
	off += encNonceLen
	ct := blob[off:]
	key := argon2.IDKey([]byte(passphrase), salt, argonTime, argonMemory, argonThreads, encKeyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("configbundle: aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("configbundle: gcm: %w", err)
	}
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return nil, fmt.Errorf("configbundle: decrypt failed (wrong passphrase or tampered): %w", err)
	}
	return plain, nil
}

// IsEncryptedBundle reports whether data starts with the GBE1 magic.
func IsEncryptedBundle(data []byte) bool {
	return len(data) >= len(encMagic) && string(data[:len(encMagic)]) == encMagic
}
