package migrations

import "embed"

// FS holds goose SQL migrations embedded at build time.
//
//go:embed *.sql
var FS embed.FS
