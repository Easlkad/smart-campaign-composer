// Package migrations embeds the SQL files that define the database schema.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
