package migrations

import "embed"

// FS holds goose SQL migrations embedded at build time.
// Cache-bust: 2026-06-04T18:30:00Z (force recompile after ghost migration fix)
//
//go:embed *.sql
var FS embed.FS
