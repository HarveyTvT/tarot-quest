// Package migrations exposes the embedded SQL migration files as an fs.FS.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
