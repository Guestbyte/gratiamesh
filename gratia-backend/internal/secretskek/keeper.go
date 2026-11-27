// Package secretskek loads the Vault KEK keyring and builds Go CDK Keepers in memory.
// base64key:// URLs are never persisted or returned.
package secretskek

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gocloud.dev/secrets"
	"gocloud.dev/secrets/localsecrets"
)

const (
	EnvKEKDir       = "GRATIA_VAULT_KEK_DIR"
	EnvKEKCurrentID = "GRATIA_VAULT_KEK_CURRENT_ID"
	DefaultKeyID    = "local-v1"
	keyLength       = 32 // localsecrets.NewKeeper expects [32]byte
)

var (
	mu       sync.RWMutex
	current  *Keyring
	initOnce sync.Once
)

// Keyring holds opaque key id → keeper mappings.
type Keyring struct {
	CurrentID string
	keepers   map[string]*secrets.Keeper
}

// Status describes whether a write KEK is available.
type Status struct {
	Active    bool   `json:"active"`
	CurrentID string `json:"current_id,omitempty"`
	Mode      string `json:"mode"` // local | missing
}

// LoadFromEnv loads (or reloads) the keyring from GRATIA_VAULT_KEK_* env.
func LoadFromEnv() (*Keyring, error) {
	dir := strings.TrimSpace(os.Getenv(EnvKEKDir))
	id := strings.TrimSpace(os.Getenv(EnvKEKCurrentID))
	if id == "" {
		id = DefaultKeyID
	}
	if dir == "" {
		return nil, errors.New("secretskek: GRATIA_VAULT_KEK_DIR not configured")
	}
	path := filepath.Join(dir, id)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("secretskek: read %s: %w", path, err)
	}
	key, err := decodeKey(raw)
	if err != nil {
		return nil, err
	}
	kr := &Keyring{CurrentID: id, keepers: map[string]*secrets.Keeper{id: localsecrets.NewKeeper(key)}}
	// Load sibling key files for rewrap/read of older versions.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		kid := e.Name()
		if kid == id {
			continue
		}
		b, rerr := os.ReadFile(filepath.Join(dir, kid))
		if rerr != nil {
			continue
		}
		dk, derr := decodeKey(b)
		if derr != nil {
			continue
		}
		kr.keepers[kid] = localsecrets.NewKeeper(dk)
	}
	mu.Lock()
	current = kr
	mu.Unlock()
	return kr, nil
}

// Current returns the cached keyring, loading once from env if needed.
func Current() (*Keyring, error) {
	mu.RLock()
	kr := current
	mu.RUnlock()
	if kr != nil {
		return kr, nil
	}
	var err error
	initOnce.Do(func() {
		kr, err = LoadFromEnv()
	})
	if err != nil {
		return nil, err
	}
	mu.RLock()
	defer mu.RUnlock()
	if current == nil {
		return nil, errors.New("secretskek: master key not configured")
	}
	return current, nil
}

// CurrentStatus reports seal readiness without panicking.
func CurrentStatus() Status {
	kr, err := Current()
	if err != nil || kr == nil {
		return Status{Active: false, Mode: "missing"}
	}
	return Status{Active: true, CurrentID: kr.CurrentID, Mode: "local"}
}

// Encrypt wraps plaintext with the current KEK.
func (k *Keyring) Encrypt(ctx context.Context, plain []byte) (ciphertext []byte, keyID string, err error) {
	keeper := k.keepers[k.CurrentID]
	if keeper == nil {
		return nil, "", fmt.Errorf("secretskek: missing current keeper %q", k.CurrentID)
	}
	ct, err := keeper.Encrypt(ctx, plain)
	if err != nil {
		return nil, "", fmt.Errorf("secretskek: encrypt: %w", err)
	}
	return ct, k.CurrentID, nil
}

// Decrypt unwraps with the named key id (or current).
func (k *Keyring) Decrypt(ctx context.Context, keyID string, ciphertext []byte) ([]byte, error) {
	if keyID == "" {
		keyID = k.CurrentID
	}
	keeper := k.keepers[keyID]
	if keeper == nil {
		return nil, fmt.Errorf("secretskek: unknown key id %q", keyID)
	}
	plain, err := keeper.Decrypt(ctx, ciphertext)
	if err != nil {
		return nil, fmt.Errorf("secretskek: decrypt: %w", err)
	}
	return plain, nil
}

// GenerateLocalKey writes a new 32-byte key file (0400) under dir/id.
func GenerateLocalKey(dir, id string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	id = strings.TrimSpace(id)
	if id == "" {
		id = DefaultKeyID
	}
	path := filepath.Join(dir, id)
	if _, err := os.Stat(path); err == nil {
		return path, nil // already exists
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding.EncodeToString(key)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(enc+"\n"), 0o400); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return path, nil
}

func decodeKey(raw []byte) ([keyLength]byte, error) {
	var out [keyLength]byte
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return out, errors.New("secretskek: empty key file")
	}
	// Accept raw base64url/std or 32 raw bytes written as file.
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil && len(b) == keyLength {
		copy(out[:], b)
		return out, nil
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil && len(b) == keyLength {
		copy(out[:], b)
		return out, nil
	}
	if len(raw) == keyLength {
		copy(out[:], raw)
		return out, nil
	}
	return out, fmt.Errorf("secretskek: key must be %d bytes (got decoded length mismatch)", keyLength)
}
