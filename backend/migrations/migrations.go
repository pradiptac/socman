// Package migrations embeds the schema so that every binary carries the lineage it was built with.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
