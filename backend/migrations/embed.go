// Package migrations embeds the goose SQL migrations. New file: `make migration name=add_x`.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
