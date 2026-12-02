// Package migrations is the app's own SQL, applied after the platform's base
// folder. Every table lives in the app's schema (app.Slug); the files name
// no schema, the connection's search_path does.
package migrations

import (
	"embed"

	"github.com/mide-clp/longtail-platform/go/db"

	"github.com/mide-clp/tare/internal/app"
)

// FS is the folder's .sql files.
//
//go:embed *.sql
var FS embed.FS

// Folder is this app's folder for the platform runner.
var Folder = db.Folder{Name: app.Slug, FS: FS, Dir: ".", Schema: app.Slug, Table: app.Slug + ".schema_migrations"}
