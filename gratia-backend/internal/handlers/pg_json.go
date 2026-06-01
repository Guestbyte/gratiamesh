package handlers

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

func pgJSONText(t pgtype.Text) any {
	if !t.Valid {
		return nil
	}
	return t.String
}

func pgJSONTime(t pgtype.Timestamptz) any {
	if !t.Valid {
		return nil
	}
	return t.Time.UTC().Format(time.RFC3339)
}
