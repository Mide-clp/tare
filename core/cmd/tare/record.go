package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http/httptest"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mide-clp/longtail-platform/go/clients"
	"github.com/mide-clp/longtail-platform/go/dbtest"

	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/fixture"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/secret"
	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/synth"
)

// scratchDB opens the recording's working database. Recording empties it,
// so its name must contain "test" (the platform's guard).
func scratchDB(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		return nil, errors.New("set DATABASE_URL to a scratch database whose name contains \"test\"")
	}
	if err := dbtest.Check(dsn); err != nil {
		return nil, err
	}
	db, err := store.Open(ctx, dsn)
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

// run reads and prices the set's wallet with both clients saving every reply.
func run(ctx context.Context, db *pgxpool.Pool, c *cg.Client, r *chain.Reader, out string, m fixture.Manifest) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	ents, _ := os.ReadDir(out)
	if len(ents) > 0 {
		return fmt.Errorf("%s is not empty; remove it first", out)
	}
	w := &fixture.Writer{Dir: out}
	w.Hook(c, r)
	if _, err := c.KeyUsage(ctx); err != nil {
		log.Printf("key usage: %v", err)
	}
	e := pipeline.New(db, c, r, store.Hasher{Salt: "recording"}, pipeline.Config{SOLUSDPool: m.SOLUSDPool, Now: func() time.Time { return m.Now }})
	from, to := m.WindowFrom, m.WindowTo
	id, err := e.AddWallet(ctx, m.Wallet, m.WalletLabel, true, &from, &to)
	if err != nil {
		return err
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		return err
	}
	var status string
	var note *string
	var swaps, priced int
	_ = db.QueryRow(ctx, `select status, status_note, swaps_found, (select count(*) from swaps where wallet_id = $1 and status = 'priced')
		from wallets where id = $1`, id).Scan(&status, &note, &swaps, &priced)
	if status != "ready" {
		return fmt.Errorf("the wallet ended %s: %v", status, note)
	}
	if err := w.Err(); err != nil {
		return err
	}
	m.Engine = benchmark.EngineVersion
	if err := fixture.Finish(out, m); err != nil {
		return err
	}
	log.Printf("recorded %s: %d swaps, %d priced, into %s", m.Label, swaps, priced, out)
	return nil
}

func recordSynthetic(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("record-synthetic", flag.ExitOnError)
	out := fs.String("out", "fixtures/synthetic", "folder to write")
	_ = fs.Parse(args)
	db, err := scratchDB(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	world := synth.New()
	srv := httptest.NewServer(world.Server())
	defer srv.Close()
	hc := clients.New("")
	hc.SetRate(srv.Listener.Addr().String(), time.Millisecond)
	c := cg.NewLive(hc, secret.Static("synthetic"))
	c.SetBase(srv.URL)
	r := chain.NewLiveURL(func() string { return srv.URL + "/rpc" }, 0)
	return run(ctx, db, c, r, *out, fixture.Manifest{
		Label: "Synthetic data", Synthetic: true, Now: synth.Now,
		Wallet: world.Wallet, WalletLabel: "Synthetic wallet",
		WindowFrom: synth.Start, WindowTo: synth.End, SOLUSDPool: world.SOLPool.Address,
	})
}

func recordLive(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("record", flag.ExitOnError)
	days := fs.Int("days", 30, "days back to read")
	out := fs.String("out", "", "folder to write (default fixtures/recorded/<date>)")
	_ = fs.Parse(args)
	if !cgKey.Present() {
		fmt.Println("NEEDS OPERATOR: a CoinGecko key in COINGECKO_API_KEY_FILE to record.")
		return errors.New("no CoinGecko key")
	}
	wallet := os.Getenv("TARE_DEMO_WALLET")
	if wallet == "" {
		fmt.Println("NEEDS OPERATOR: TARE_DEMO_WALLET, the address of our own demo wallet (one we control, with 40+ swaps in 30 days across two venues). A stranger's wallet is not recorded into the repo.")
		return errors.New("no demo wallet")
	}
	if _, err := pipeline.CleanAddress(wallet); err != nil {
		return err
	}
	db, err := scratchDB(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	now := time.Now().UTC().Truncate(time.Minute)
	if *out == "" {
		*out = filepath.Join("fixtures", "recorded", now.Format("2006-01-02"))
	}
	c := cg.NewLive(clients.New(""), cgKey.Get)
	every := 120 * time.Millisecond
	if !rpcURL.Present() {
		every = 400 * time.Millisecond
	}
	r := chain.NewLiveURL(rpcNow, every)
	pool := os.Getenv("TARE_SOLUSD_POOL")
	if pool == "" {
		pool = DefaultSOLUSDPool
	}
	return run(ctx, db, c, r, *out, fixture.Manifest{
		Label: "Recorded on " + now.Format("2 January 2006"), RecordedOn: now.Format("2006-01-02"), Now: now,
		Wallet: wallet, WalletLabel: "Demo wallet", WindowFrom: now.AddDate(0, 0, -*days), WindowTo: now, SOLUSDPool: pool,
	})
}
