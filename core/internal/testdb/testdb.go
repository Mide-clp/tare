// Package testdb gives each test its own clean, migrated database.
// The database is on the test server in TARE_TEST_DSN (the test container on port 5541).
// Thus test packages that run at the same time never share tables.
// The platform's guard refuses a database whose name does not contain "test".
package testdb

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/dbtest"

	"github.com/mide-clp/tare/internal/store"
)

var unsafe = regexp.MustCompile(`[^a-z0-9_]+`)

// Open makes (or empties) a database for this test, migrates it and drops
// it when the test ends. Skips without TARE_TEST_DSN.
func Open(t testing.TB) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TARE_TEST_DSN")
	if dsn == "" {
		t.Skip("TARE_TEST_DSN not set")
	}
	if err := dbtest.Check(dsn); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimPrefix(u.Path, "/")
	name := base + "_" + unsafe.ReplaceAllString(strings.ToLower(t.Name()), "_")
	if len(name) > 60 {
		name = name[:60]
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	id := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, `drop database if exists `+id+` with (force)`); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `create database `+id); err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pool, err := store.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Migrate(ctx, pool, func(string, ...any) {}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if c, err := pgx.Connect(context.Background(), dsn); err == nil {
			_, _ = c.Exec(context.Background(), fmt.Sprintf(`drop database if exists %s with (force)`, id))
			c.Close(context.Background())
		}
	})
	return pool
}
