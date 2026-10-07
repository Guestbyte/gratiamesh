package datasources

import (
	"encoding/json"
	"strings"
)

// secretConfigKeys are wiped from list/get/create/update API responses.
// Matching is case-insensitive on the JSON object key.
var secretConfigKeys = map[string]struct{}{
	"password":              {},
	"aws_secret_access_key": {},
	"awssecretaccesskey":    {},
	"user_pat":              {},
	"private_key":           {},
	"secret":                {},
	"client_secret":         {},
	"api_key":               {},
	"access_token":          {},
	"refresh_token":         {},
}

func isSecretConfigKey(key string) bool {
	_, ok := secretConfigKeys[strings.ToLower(strings.TrimSpace(key))]
	return ok
}

func stringValue(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func redactConfigMap(m map[string]any) {
	for k, v := range m {
		if isSecretConfigKey(k) {
			delete(m, k)
			continue
		}
		switch child := v.(type) {
		case map[string]any:
			redactConfigMap(child)
		case []any:
			for _, item := range child {
				if nested, ok := item.(map[string]any); ok {
					redactConfigMap(nested)
				}
			}
		}
	}
}

// RedactConfigJSON removes secret fields from a datasource config JSON blob.
// Non-object / empty input is returned unchanged.
func RedactConfigJSON(config []byte) []byte {
	if len(config) == 0 {
		return config
	}
	var m map[string]any
	if err := json.Unmarshal(config, &m); err != nil {
		return config
	}
	redactConfigMap(m)
	out, err := json.Marshal(m)
	if err != nil {
		return config
	}
	return out
}

func mergeSecretMaps(incoming, existing map[string]any) {
	for k, ev := range existing {
		iv, has := incoming[k]
		if isSecretConfigKey(k) {
			if !has || stringValue(iv) == "" {
				incoming[k] = ev
			}
			continue
		}
		em, eOK := ev.(map[string]any)
		im, iOK := iv.(map[string]any)
		if eOK && iOK {
			mergeSecretMaps(im, em)
			incoming[k] = im
			continue
		}
		if eOK && (!has || iv == nil) {
			incoming[k] = ev
		}
	}
	// Nested maps present only on incoming still need recursive treatment when
	// existing has the same key as a map (handled above). Secrets unique to
	// incoming stay as provided.
}

var datasourceTargetKeys = map[string]struct{}{
	"host": {}, "port": {}, "database": {}, "dbname": {}, "url": {}, "baseurl": {},
	"endpoint": {}, "endpointurl": {}, "repourl": {}, "repository": {}, "repositoryurl": {}, "siteurl": {},
	"site": {}, "tenant": {}, "tenantid": {}, "driveid": {}, "folderid": {}, "listid": {},
	"bucket": {}, "bucketname": {}, "user": {}, "username": {}, "clientid": {},
	"clientemail": {}, "accesskeyid": {}, "awsaccesskeyid": {},
}

func normalizedConfigKey(key string) string {
	key = strings.ToLower(strings.TrimSpace(key))
	key = strings.ReplaceAll(key, "_", "")
	key = strings.ReplaceAll(key, "-", "")
	return key
}

func collectDatasourceTargetFields(config map[string]any, prefix string, out map[string]string) {
	for key, value := range config {
		normalized := normalizedConfigKey(key)
		path := normalized
		if prefix != "" {
			path = prefix + "." + normalized
		}
		if _, ok := datasourceTargetKeys[normalized]; ok {
			encoded, err := json.Marshal(value)
			if err == nil {
				out[path] = string(encoded)
			}
		}
		if child, ok := value.(map[string]any); ok {
			collectDatasourceTargetFields(child, path, out)
		}
	}
}

// sameDatasourceTarget permits secret reuse only when both configs identify the
// same destination. Missing/changed endpoint identity fails closed.
func sameDatasourceTarget(incoming, existing map[string]any) bool {
	inTargets := make(map[string]string)
	exTargets := make(map[string]string)
	collectDatasourceTargetFields(incoming, "", inTargets)
	collectDatasourceTargetFields(existing, "", exTargets)
	if len(inTargets) == 0 || len(inTargets) != len(exTargets) {
		return false
	}
	for key, value := range inTargets {
		if exTargets[key] != value {
			return false
		}
	}
	return true
}

// MergeSecrets fills blank/missing secret fields from the existing config only
// when both configs identify the same datasource destination. Changing or
// omitting destination identity drops stored credentials.
func MergeSecrets(incoming, existing []byte) ([]byte, error) {
	if len(incoming) == 0 {
		if len(existing) == 0 {
			return incoming, nil
		}
		return append([]byte(nil), existing...), nil
	}
	var inMap map[string]any
	if err := json.Unmarshal(incoming, &inMap); err != nil {
		return nil, err
	}
	if len(existing) == 0 {
		out, err := json.Marshal(inMap)
		return out, err
	}
	var exMap map[string]any
	if err := json.Unmarshal(existing, &exMap); err != nil {
		out, err2 := json.Marshal(inMap)
		return out, err2
	}
	if !sameDatasourceTarget(inMap, exMap) {
		return json.Marshal(inMap)
	}
	mergeSecretMaps(inMap, exMap)
	return json.Marshal(inMap)
}
