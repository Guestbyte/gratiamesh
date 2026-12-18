package skills

import "embed"

// FS holds the operator Agent Skills tree (gratia-operate/…).
// Synced from repo skills/ via `make skills-embed`. Do not edit files/ by hand.
//
//go:embed all:files
var FS embed.FS
