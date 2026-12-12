// Package migrations embeds the goose SQL migrations (doc 05).
//
// Rules (D-75): migrations are expand/contract so the previous release keeps
// working against the new schema; production migrations run as a separate,
// controlled job before the new version starts. Every table with a
// restaurant_id column must have row-level security enabled and forced, with at
// least one policy; CI enforces this with cmd/rlscheck.
package migrations

import "embed"

// FS holds the SQL migration files.
//
//go:embed *.sql
var FS embed.FS
