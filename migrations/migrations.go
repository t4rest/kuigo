// Package migrations embeds the versioned SQL migrations run at startup.
package migrations

import "embed"

// FS contains all *.sql migration files, applied in filename order by Goose.
//
//go:embed *.sql
var FS embed.FS
