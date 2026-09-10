package dataagent

import "github.com/jackc/pgx/v5/pgtype"

// pgText returns a pgtype.Text that holds msg, or null if msg == "".
func pgText(msg string) pgtype.Text {
	if msg == "" {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: msg, Valid: true}
}

// int64PtrToPgtype wraps a value into a pgtype.Int8 with Valid=true.
// Used to populate data_agent_schemas.row_count.
func int64PtrToPgtype(n int64) pgtype.Int8 {
	return pgtype.Int8{Int64: n, Valid: n > 0}
}
