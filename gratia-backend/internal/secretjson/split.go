// Package secretjson splits recoverable credentials out of a JSON object
// and seals only those fields. Hosts, buckets, and tenant ids stay in the
// public document so lists and exports can show them without the key.
package secretjson

import (
	"encoding/json"
	"strings"

	"gratia/internal/cryptoenvelope"
)

// secretKeys match datasources.RedactConfigJSON. Nested objects are walked.
var secretKeys = map[string]struct{}{
	"password":              {},
	"passphrase":            {},
	"aws_secret_access_key": {},
	"awssecretaccesskey":    {},
	"user_pat":              {},
	"private_key":           {},
	"secret":                {},
	"client_secret":         {},
	"account_key":           {},
	"sas_token":             {},
	"api_key":               {},
	"access_token":          {},
	"refresh_token":         {},
}

// IsSecretKey reports whether a JSON object key is stored in the sealed blob.
func IsSecretKey(key string) bool {
	_, ok := secretKeys[strings.ToLower(strings.TrimSpace(key))]
	return ok
}

// Split returns the public JSON and, when secret fields are present, the
// AES-GCM blob of those fields only. raw without secrets is returned unchanged
// and enc is nil. Empty raw returns nil, nil.
func Split(raw []byte) (public, enc []byte, err error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil, nil
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return append([]byte(nil), raw...), nil, nil
	}
	pub, sec, has := splitMap(doc)
	out, err := json.Marshal(pub)
	if err != nil {
		return nil, nil, err
	}
	if !has {
		return out, nil, nil
	}
	secJSON, err := json.Marshal(sec)
	if err != nil {
		return nil, nil, err
	}
	sealed, err := cryptoenvelope.Encrypt(string(secJSON))
	if err != nil {
		return nil, nil, err
	}
	return out, sealed, nil
}

// Open merges a sealed secret document back onto public JSON.
// A nil seal returns a copy of public. Legacy rows that still keep secrets
// in public JSON are unchanged when enc is empty.
func Open(public, enc []byte) ([]byte, error) {
	if len(enc) == 0 {
		if len(public) == 0 {
			return nil, nil
		}
		return append([]byte(nil), public...), nil
	}
	plain, err := cryptoenvelope.Decrypt(enc)
	if err != nil {
		return nil, err
	}
	return OpenPlain(public, []byte(plain))
}

// OpenPlain merges an already-opened secret JSON document onto public JSON.
func OpenPlain(public, secretJSON []byte) ([]byte, error) {
	var secrets map[string]any
	if err := json.Unmarshal(secretJSON, &secrets); err != nil {
		return nil, err
	}
	var doc map[string]any
	if len(public) == 0 {
		doc = map[string]any{}
	} else if err := json.Unmarshal(public, &doc); err != nil {
		return nil, err
	}
	mergeMap(doc, secrets)
	return json.Marshal(doc)
}

func splitMap(src map[string]any) (public, secrets map[string]any, has bool) {
	public = map[string]any{}
	secrets = map[string]any{}
	for k, v := range src {
		if IsSecretKey(k) {
			if strings.TrimSpace(stringValue(v)) != "" {
				secrets[k] = v
				has = true
			}
			continue
		}
		child, ok := v.(map[string]any)
		if !ok {
			public[k] = v
			continue
		}
		cp, cs, ch := splitMap(child)
		public[k] = cp
		if ch {
			secrets[k] = cs
			has = true
		}
	}
	return public, secrets, has
}

func mergeMap(dst, src map[string]any) {
	for k, v := range src {
		child, ok := v.(map[string]any)
		if !ok {
			dst[k] = v
			continue
		}
		existing, eok := dst[k].(map[string]any)
		if !eok {
			dst[k] = child
			continue
		}
		mergeMap(existing, child)
		dst[k] = existing
	}
}

func stringValue(v any) string {
	s, ok := v.(string)
	return map[bool]string{true: s}[ok]
}
