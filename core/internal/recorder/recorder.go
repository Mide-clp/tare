// Package recorder makes a replay set (F7): it reads and prices one wallet
// in a scratch database with every CoinGecko and node reply saved into a
// folder, then writes the manifest. The app runs it on its own for the
// demo wallet a developer configured; `tare record` runs the same code.
package recorder

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/fixture"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/tokencheck"
)

// TradedMints are the tokens a wallet traded.
func TradedMints(ctx context.Context, db *pgxpool.Pool, wallet int64) ([]string, error) {
	rows, err := db.Query(ctx, `select distinct mint from swaps where wallet_id = $1 order by mint`, wallet)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ms []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		ms = append(ms, m)
	}
	return ms, rows.Err()
}

// Result is what a recording made.
type Result struct {
	Swaps, Priced, CGCalls int
	Venues                 []string // "venue / router / status / grade: n", for the log
}

// ScratchName is the scratch database of the main database dbname.
func ScratchName(dbname string) string { return dbname + "_recording" }

// safeScratch is the guard: a recording empties its database, so it only
// runs on one named for recordings or tests.
func safeScratch(name string) bool {
	return strings.HasSuffix(name, "_recording") || strings.Contains(name, "test")
}

// Scratch opens (creating when needed) the scratch database beside the one
// in dsn, migrated and emptied.
func Scratch(ctx context.Context, dsn string, create bool) (*pgxpool.Pool, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return nil, err
	}
	name := strings.TrimPrefix(u.Path, "/")
	if create {
		scratch := ScratchName(name)
		admin, err := pgx.Connect(ctx, dsn)
		if err != nil {
			return nil, err
		}
		var exists bool
		_ = admin.QueryRow(ctx, `select exists (select 1 from pg_database where datname = $1)`, scratch).Scan(&exists)
		if !exists {
			if _, err := admin.Exec(ctx, `create database `+pgx.Identifier{scratch}.Sanitize()); err != nil {
				admin.Close(ctx)
				return nil, fmt.Errorf("scratch database: %w", err)
			}
		}
		admin.Close(ctx)
		u.Path = "/" + scratch
		name = scratch
	}
	if !safeScratch(name) {
		return nil, errors.New("a recording empties its database: use one whose name ends in _recording or contains test")
	}
	db, err := store.Open(ctx, u.String())
	if err != nil {
		return nil, err
	}
	if _, err := store.Migrate(ctx, db, func(string, ...any) {}); err != nil {
		db.Close()
		return nil, err
	}
	if err := fixture.Clear(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Run reads and prices m's wallet with both clients saving every reply
// into out (which must be empty or absent), then writes the manifest.
func Run(ctx context.Context, db *pgxpool.Pool, c *cg.Client, r *chain.Reader, out string, m fixture.Manifest) (Result, error) {
	var res Result
	if err := os.MkdirAll(out, 0o755); err != nil {
		return res, err
	}
	if ents, _ := os.ReadDir(out); len(ents) > 0 {
		return res, fmt.Errorf("%s is not empty", out)
	}
	w := &fixture.Writer{Dir: out}
	w.Hook(c, r)
	sources.Counter{DB: db}.Hook(c, r)
	if _, err := c.KeyUsage(ctx); err != nil {
		log.Printf("recording: key usage: %v", err)
	}
	e := pipeline.New(db, c, r, store.Hasher{Salt: "recording"}, pipeline.Config{SOLUSDPool: m.SOLUSDPool, Now: func() time.Time { return m.Now }})
	e.Logf = func(f string, a ...any) { log.Printf("recording: "+f, a...) }
	from, to := m.WindowFrom, m.WindowTo
	id, err := e.AddWallet(ctx, m.Wallet, m.WalletLabel, true, &from, &to)
	if err != nil {
		return res, err
	}
	if _, err := db.Exec(ctx, `update wallets set max_txs = 100000 where id = $1`, id); err != nil {
		return res, err
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		return res, err
	}
	var status string
	var note *string
	_ = db.QueryRow(ctx, `select status, status_note, swaps_found, (select count(*) from swaps where wallet_id = $1 and status = 'priced')
		from wallets where id = $1`, id).Scan(&status, &note, &res.Swaps, &res.Priced)
	if status != "ready" {
		n := ""
		if note != nil {
			n = *note
		}
		return res, fmt.Errorf("the wallet ended %s: %s", status, n)
	}
	// Check a token answers for the tokens the wallet traded from the set
	if mints, err := TradedMints(ctx, db, id); err == nil {
		now := m.Now
		n := tokencheck.RecordAll(ctx, tokencheck.Sources{CG: c, Chain: r, Now: func() time.Time { return now }}, mints,
			func(f string, a ...any) { log.Printf("recording: "+f, a...) })
		log.Printf("recording: token checks for %d of %d traded tokens", n, len(mints))
	}
	if err := w.Err(); err != nil {
		return res, err
	}
	// how far back the review read, so replay reads the same pages
	var rf *time.Time
	if err := db.QueryRow(ctx, `select review_from from wallets where id = $1`, id).Scan(&rf); err == nil && rf != nil && rf.Before(m.WindowFrom) {
		u := rf.UTC()
		m.ReviewFrom = &u
	}
	m.EarlyBuys = true // a live recording runs every step
	m.Engine = benchmark.EngineVersion
	if err := fixture.Finish(out, m); err != nil {
		return res, err
	}
	rows, err := db.Query(ctx, `select coalesce(s.venue, '?'), coalesce(s.router, '-'), s.status, coalesce(b.grade, '-'), count(*)
		from swaps s left join benchmarks b on b.swap_id = s.id group by 1, 2, 3, 4 order by 5 desc`)
	if err == nil {
		for rows.Next() {
			var v, ro, st, g string
			var n int
			if rows.Scan(&v, &ro, &st, &g, &n) == nil {
				res.Venues = append(res.Venues, fmt.Sprintf("%s / %s / %s / %s: %d", v, ro, st, g, n))
			}
		}
		rows.Close()
	}
	_ = db.QueryRow(ctx, `select coalesce(sum(calls), 0) from source_calls where source = 'coingecko'`).Scan(&res.CGCalls)
	return res, nil
}
