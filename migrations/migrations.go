package migrations

import "embed"

// Files contains the numbered, forward-only schema migrations.
//
//go:embed *.sql
var Files embed.FS
