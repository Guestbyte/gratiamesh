package knowledgesvc

import "gratia/internal/secretjson"

func openInline(public, enc []byte) ([]byte, error) {
	return secretjson.Open(public, enc)
}

// SealInlineConfig splits secret fields before a knowledge row is stored.
func SealInlineConfig(raw []byte) (public, enc []byte, err error) {
	return sealInline(raw)
}

func sealInline(raw []byte) (public, enc []byte, err error) {
	if len(raw) == 0 {
		return nil, nil, nil
	}
	return secretjson.Split(raw)
}

func openedDatasourceConfig(public, enc []byte) ([]byte, error) {
	return openInline(public, enc)
}
