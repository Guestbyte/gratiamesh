package azuresearch

import (
	"gratia/internal/secretjson"

	"github.com/jackc/pgx/v5/pgtype"
)

func openInline(public, enc []byte) ([]byte, error) {
	return secretjson.Open(public, enc)
}

func openedDatasourceConfig(public, enc []byte) ([]byte, error) {
	return openInline(public, enc)
}

func pgText(t pgtype.Text) string {
	if !t.Valid {
		return ""
	}
	return t.String
}
