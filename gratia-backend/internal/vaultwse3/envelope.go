// Package vaultwse3 implements Vault envelope encryption (WSE3):
// random DEK + AES-256-GCM payload with AAD + KEK-wrapped DEK via secretskek.
package vaultwse3

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"gratia/internal/secretskek"

	"github.com/google/uuid"
)

const (
	NonceLen = 12
	dekLen   = 32
)

// Seal encrypts value with a fresh DEK and wraps the DEK with the current KEK.
// AAD binds secretID + valueVersion + credentialType.
func Seal(ctx context.Context, secretID uuid.UUID, valueVersion int, credentialType string, value []byte) (ciphertext, nonce, wrappedDEK []byte, keyID string, err error) {
	kr, err := secretskek.Current()
	if err != nil {
		return nil, nil, nil, "", err
	}
	dek := make([]byte, dekLen)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return nil, nil, nil, "", fmt.Errorf("vaultwse3: dek: %w", err)
	}
	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, nil, nil, "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, nil, "", err
	}
	nonce = make([]byte, NonceLen)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, nil, "", fmt.Errorf("vaultwse3: nonce: %w", err)
	}
	aad := buildAAD(secretID, valueVersion, credentialType)
	ciphertext = gcm.Seal(nil, nonce, value, aad)
	wrappedDEK, keyID, err = kr.Encrypt(ctx, dek)
	if err != nil {
		return nil, nil, nil, "", err
	}
	// Best-effort zero DEK.
	for i := range dek {
		dek[i] = 0
	}
	return ciphertext, nonce, wrappedDEK, keyID, nil
}

// Open decrypts a WSE3 payload.
func Open(ctx context.Context, secretID uuid.UUID, valueVersion int, credentialType string, ciphertext, nonce, wrappedDEK []byte, keyID string) ([]byte, error) {
	if len(nonce) != NonceLen {
		return nil, errors.New("vaultwse3: invalid nonce length")
	}
	kr, err := secretskek.Current()
	if err != nil {
		return nil, err
	}
	dek, err := kr.Decrypt(ctx, keyID, wrappedDEK)
	if err != nil {
		return nil, err
	}
	defer func() {
		for i := range dek {
			dek[i] = 0
		}
	}()
	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	aad := buildAAD(secretID, valueVersion, credentialType)
	plain, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, fmt.Errorf("vaultwse3: open: %w", err)
	}
	return plain, nil
}

func buildAAD(secretID uuid.UUID, valueVersion int, credentialType string) []byte {
	buf := make([]byte, 0, 16+4+len(credentialType)+1)
	buf = append(buf, secretID[:]...)
	var vb [4]byte
	binary.BigEndian.PutUint32(vb[:], uint32(valueVersion))
	buf = append(buf, vb[:]...)
	buf = append(buf, 0)
	buf = append(buf, []byte(credentialType)...)
	return buf
}
