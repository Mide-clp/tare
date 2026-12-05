// Package store opens the database with the app's schema first on the
// search path and applies the platform's base folder, then the app's own.
package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/db"
	platformmig "github.com/mide-clp/longtail-platform/migrations"

	"github.com/mide-clp/tare/internal/app"
	"github.com/mide-clp/tare/migrations"
)

// Open connects with search_path set to the app's schema, then public.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("database url: %w", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = app.Slug + ",public"
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.MaxConns = 12
	return pgxpool.NewWithConfig(ctx, cfg)
}

// OpenSample opens the sample engine's connection: its own copies of the
// market data first (migration 0017), then the app's tables.
func OpenSample(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("database url: %w", err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = app.Slug + "_sample," + app.Slug + ",public"
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.MaxConns = 4
	return pgxpool.NewWithConfig(ctx, cfg)
}

// Migrate applies the platform's base folder, then the app's.
func Migrate(ctx context.Context, pool *pgxpool.Pool, logf func(string, ...any)) ([]string, error) {
	if _, err := pool.Exec(ctx, `create schema if not exists `+pgx.Identifier{app.Slug}.Sanitize()); err != nil {
		return nil, err
	}
	return db.MigrateWith(ctx, pool, db.Options{Logf: logf}, platformmig.Folder, migrations.Folder)
}

// Salt is this database's salt for hashing third-party addresses, made once.
func Salt(ctx context.Context, pool *pgxpool.Pool) (string, error) {
	var s string
	err := pool.QueryRow(ctx, `select value #>> '{}' from app_state where key = 'address_salt'`).Scan(&s)
	if err == nil {
		return s, nil
	}
	if err != pgx.ErrNoRows {
		return "", err
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	if _, err := pool.Exec(ctx, `insert into app_state (key, value) values ('address_salt', to_jsonb($1::text))
		on conflict (key) do nothing`, hex.EncodeToString(b[:])); err != nil {
		return "", err
	}
	err = pool.QueryRow(ctx, `select value #>> '{}' from app_state where key = 'address_salt'`).Scan(&s)
	return s, err
}

// Hasher hashes third-party addresses with the database's salt. The address
// itself is never stored.
type Hasher struct{ Salt string }

// Hash is the first 12 hex of SHA-256(salt + address); "" for "".
func (h Hasher) Hash(addr string) string {
	if addr == "" {
		return ""
	}
	s := sha256.Sum256([]byte(h.Salt + ":" + addr))
	return hex.EncodeToString(s[:])[:12]
}

// GetState reads one app_state value into out; false when absent.
func GetState(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, key string, out any) (bool, error) {
	var b []byte
	err := q.QueryRow(ctx, `select value from app_state where key = $1`, key).Scan(&b)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(b, out)
}

// SetState writes one app_state value.
func SetState(ctx context.Context, pool *pgxpool.Pool, key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, `insert into app_state (key, value) values ($1, $2)
		on conflict (key) do update set value = excluded.value`, key, b)
	return err
}
