package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2Params define la configuración utilizada para generar hashes Argon2id.
type Argon2Params struct {
	Time    uint32
	Memory  uint32
	Threads uint8
	KeyLen  uint32
	SaltLen uint32
}

var defaultParams = Argon2Params{
	Time:    2,
	Memory:  64 * 1024, // 64 MB en KiB
	Threads: 4,
	KeyLen:  32,
	SaltLen: 16,
}

// HashPassword genera un hash Argon2id siguiendo el formato PHC, listo para almacenarse en base de datos.
func HashPassword(password string) (string, error) {
	if password == "" {
		return "", errors.New("password cannot be empty")
	}

	salt := make([]byte, defaultParams.SaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}

	hash := argon2.IDKey([]byte(password), salt, defaultParams.Time, defaultParams.Memory, defaultParams.Threads, defaultParams.KeyLen)
	return encodePHCString(defaultParams, salt, hash), nil
}

// VerifyPassword valida que la contraseña coincida con el hash Argon2id almacenado.
func VerifyPassword(password, encoded string) (bool, error) {
	if password == "" {
		return false, errors.New("password cannot be empty")
	}
	params, salt, expected, err := decodePHCString(encoded)
	if err != nil {
		return false, err
	}

	hash := argon2.IDKey([]byte(password), salt, params.Time, params.Memory, params.Threads, params.KeyLen)
	if len(hash) != len(expected) {
		return false, nil
	}

	if subtle.ConstantTimeCompare(hash, expected) == 1 {
		return true, nil
	}
	return false, nil
}

// PasswordNeedsRehash reports whether a valid PHC hash uses any Argon2id
// parameter below the current policy. It does not reveal the encoded hash.
func PasswordNeedsRehash(encoded string) (bool, error) {
	params, _, _, err := decodePHCString(encoded)
	if err != nil {
		return false, err
	}
	return params.Time < defaultParams.Time ||
		params.Memory < defaultParams.Memory ||
		params.Threads < defaultParams.Threads ||
		params.KeyLen < defaultParams.KeyLen ||
		params.SaltLen < defaultParams.SaltLen, nil
}

func encodePHCString(params Argon2Params, salt, hash []byte) string {
	saltB64 := base64.RawStdEncoding.EncodeToString(salt)
	hashB64 := base64.RawStdEncoding.EncodeToString(hash)
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s", params.Memory, params.Time, params.Threads, saltB64, hashB64)
}

func decodePHCString(encoded string) (Argon2Params, []byte, []byte, error) {
	var params Argon2Params
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 {
		return params, nil, nil, errors.New("invalid argon2 hash format")
	}
	if parts[1] != "argon2id" {
		return params, nil, nil, errors.New("unsupported argon variant")
	}

	params.Time = defaultParams.Time
	params.Memory = defaultParams.Memory
	params.Threads = defaultParams.Threads
	params.KeyLen = defaultParams.KeyLen
	params.SaltLen = defaultParams.SaltLen

	kvPairs := strings.Split(parts[3], ",")
	for _, kv := range kvPairs {
		pair := strings.SplitN(kv, "=", 2)
		if len(pair) != 2 {
			continue
		}
		switch pair[0] {
		case "t":
			params.Time = parseUint32(pair[1], defaultParams.Time)
		case "m":
			params.Memory = parseUint32(pair[1], defaultParams.Memory)
		case "p":
			params.Threads = uint8(parseUint32(pair[1], uint32(defaultParams.Threads)))
		}
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return params, nil, nil, fmt.Errorf("decode salt: %w", err)
	}
	hash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return params, nil, nil, fmt.Errorf("decode hash: %w", err)
	}

	params.SaltLen = uint32(len(salt))
	params.KeyLen = uint32(len(hash))
	return params, salt, hash, nil
}

func parseUint32(value string, fallback uint32) uint32 {
	var parsed uint32
	_, err := fmt.Sscanf(value, "%d", &parsed)
	if err != nil {
		return fallback
	}
	return parsed
}
