// Package testdb gives a test a clean, migrated database from TARE_TEST_DSN
// (the test container on port 5541). It refuses a database whose name does
// not contain "test", through the platform's guard.
package testdb

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/dbtest"

	"github.com/mide-clp/tare/internal/app"
	"github.com/mide-clp/tare/internal/store"
)

// Open drops the app's schema and migrates again. Skips without TARE_TEST_DSN.
func Open(t testing.TB) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TARE_TEST_DSN")
	if dsn == "" {
		t.Skip("TARE_TEST_DSN not set")
	}
	if err := dbtest.Check(dsn); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `drop schema if exists `+app.Slug+` cascade; drop table if exists public.platform_schema_migrations, public.settings, public.loop_runs, public.api_calls, public.console_sessions`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Migrate(ctx, pool, t.Logf); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}
