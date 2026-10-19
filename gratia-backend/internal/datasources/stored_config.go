package datasources

import "gratia/internal/secretjson"

// SaveStoredConfig splits secret fields out of a datasource config and seals them.
func SaveStoredConfig(raw []byte) (public, enc []byte, err error) {
	return secretjson.Split(raw)
}

// OpenStoredConfig restores secret fields for a probe or connector.
// Legacy rows that still keep the password in config are returned unchanged
// when enc is empty.
func OpenStoredConfig(public, enc []byte) ([]byte, error) {
	return secretjson.Open(public, enc)
}
