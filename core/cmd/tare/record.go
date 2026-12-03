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
	"strconv"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/fixture"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/recorder"
	"github.com/mide-clp/tare/internal/secret"
	"github.com/mide-clp/tare/internal/synth"
)

var demoWallet = secret.Source{Env: "TARE_DEMO_WALLET"}

func logResult(label string, res recorder.Result, out string) {
	log.Printf("recorded %s: %d swaps, %d priced, %d CoinGecko calls, into %s", label, res.Swaps, res.Priced, res.CGCalls, out)
	for _, v := range res.Venues {
		log.Printf("  %s", v)
	}
}

// rpcPace is the gap between node calls: TARE_RPC_EVERY_MS, else 400 ms
// (free node plans answer 429 quickly; the reader slows further on 429).
func rpcPace() time.Duration {
	if ms, err := strconv.Atoi(os.Getenv("TARE_RPC_EVERY_MS")); err == nil && ms > 0 {
		return time.Duration(ms) * time.Millisecond
	}
	return 400 * time.Millisecond
}

// recordDemo records the configured demo wallet into out from CoinGecko
// and the node, in the scratch database beside dsn.
func recordDemo(ctx context.Context, dsn, out string, days int, create bool) (recorder.Result, error) {
	wallet := demoWallet.Get()
	if wallet == "" {
		return recorder.Result{}, errors.New("no demo wallet configured")
	}
	if !cgKey.Present() {
		return recorder.Result{}, errors.New("no CoinGecko key")
	}
	if _, err := pipeline.CleanAddress(wallet); err != nil {
		return recorder.Result{}, errors.New("the demo wallet is not a Solana address")
	}
	db, err := recorder.Scratch(ctx, dsn, create)
	if err != nil {
		return recorder.Result{}, err
	}
	defer db.Close()
	now := time.Now().UTC().Truncate(time.Minute)
	pool := os.Getenv("TARE_SOLUSD_POOL")
	if pool == "" {
		pool = DefaultSOLUSDPool
	}
	c := cg.NewLive(clients.New(""), cgKey.Get)
	r := chain.NewLiveURL(rpcNow, rpcPace())
	m := fixture.Manifest{
		Label: "Recorded on " + now.Format("2 January 2006"), RecordedOn: now.Format("2006-01-02"), Now: now,
		Wallet: wallet, WalletLabel: "Sample wallet", WindowFrom: now.AddDate(0, 0, -days), WindowTo: now, SOLUSDPool: pool,
	}
	res, err := recorder.Run(ctx, db, c, r, out, m)
	if err == nil {
		logResult(m.Label, res, out)
	}
	return res, err
}

func recordSynthetic(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("record-synthetic", flag.ExitOnError)
	out := fs.String("out", "fixtures/synthetic", "folder to write")
	_ = fs.Parse(args)
	db, err := recorder.Scratch(ctx, os.Getenv("DATABASE_URL"), false)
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
	m := fixture.Manifest{
		Label: "Synthetic data", Synthetic: true, Now: synth.Now,
		Wallet: world.Wallet, WalletLabel: "Synthetic wallet",
		WindowFrom: synth.Start, WindowTo: synth.End, SOLUSDPool: world.SOLPool.Address,
	}
	res, err := recorder.Run(ctx, db, c, r, *out, m)
	if err == nil {
		logResult(m.Label, res, *out)
	}
	return err
}

// recordLive is `tare record`, for developers: DATABASE_URL must name a
// scratch database (its name contains "test" or ends in _recording).
func recordLive(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("record", flag.ExitOnError)
	days := fs.Int("days", 30, "days back to read")
	out := fs.String("out", "", "folder to write (default fixtures/recorded/<date>)")
	_ = fs.Parse(args)
	if !cgKey.Present() || !demoWallet.Present() {
		fmt.Println("NEEDS OPERATOR: a CoinGecko key and TARE_DEMO_WALLET (your own wallet) to record.")
		return errors.New("missing key or demo wallet")
	}
	if *out == "" {
		*out = filepath.Join("fixtures", "recorded", time.Now().UTC().Format("2006-01-02"))
	}
	_, err := recordDemo(ctx, os.Getenv("DATABASE_URL"), *out, *days, false)
	return err
}
