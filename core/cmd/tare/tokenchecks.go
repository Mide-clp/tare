package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/mide-clp/longtail-platform/go/clients"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/fixture"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/recorder"
	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/tokencheck"
)

// recordTokenChecks is `tare record-token-checks -set DIR`, for developers:
// it adds to a recorded set the replies Check a token reads for every token
// the set's wallet traded, so the sample answers for them. The wallet is
// replayed from the set in the scratch database beside DATABASE_URL to
// find its tokens. Solana is read live (SOLANA_RPC_URL or its _FILE form;
// the replies are saved with third-party addresses made up, chain.recordScrub).
// CoinGecko's pool replies already in the set are used as they are; a
// token whose pools are missing is read live with the CoinGecko key.
// New recordings (`tare record`) do this on their own.
func recordTokenChecks(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("record-token-checks", flag.ExitOnError)
	dir := fs.String("set", "", "the recorded set to add to, e.g. fixtures/recorded/2026-12-03")
	_ = fs.Parse(args)
	if *dir == "" {
		return errors.New("name the set with -set")
	}
	if !rpcURL.Present() {
		return errors.New("NEEDS OPERATOR: SOLANA_RPC_URL (or SOLANA_RPC_URL_FILE) to read the tokens' accounts")
	}
	m, err := fixture.Load(*dir)
	if err != nil {
		return err
	}
	if m.Synthetic {
		return errors.New("the synthetic set is made with record-synthetic")
	}
	db, err := recorder.Scratch(ctx, os.Getenv("DATABASE_URL"), true)
	if err != nil {
		return err
	}
	defer db.Close()

	// the wallet's tokens, replayed from the set
	now := m.Now
	clock := func() time.Time { return now }
	e := pipeline.New(db, cg.NewReplay(*dir), chain.NewReplay(*dir), store.Hasher{Salt: "recording"},
		pipeline.Config{SOLUSDPool: m.SOLUSDPool, Now: clock, Source: "replay"})
	id, err := fixture.Prepare(ctx, db, e, m)
	if err != nil {
		return err
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		return err
	}
	mints, err := recorder.TradedMints(ctx, db, id)
	if err != nil {
		return err
	}

	w := &fixture.Writer{Dir: *dir}
	live := chain.NewLiveURL(rpcNow, rpcPace())
	live.Recorder = w.Save
	replayCG := cg.NewReplay(*dir)
	var liveCG *cg.Client
	if cgKey.Present() {
		liveCG = cg.NewLive(clients.New(""), cgKey.Get)
		liveCG.Record = w.Save
	}
	n, fromCG := 0, 0
	for _, mint := range mints {
		c := replayCG
		pools := cg.FixtureName(cg.Root + "/api/v3/onchain/networks/" + cg.Network + "/tokens/" + mint + "/pools?page=1")
		if _, err := os.Stat(filepath.Join(*dir, pools)); err != nil && liveCG != nil {
			c, fromCG = liveCG, fromCG+1
		}
		n += tokencheck.RecordAll(ctx, tokencheck.Sources{CG: c, Chain: live, Now: clock}, []string{mint}, log.Printf)
	}
	if err := w.Err(); err != nil {
		return err
	}
	log.Printf("token checks: %d of %d traded tokens answered (%d read from CoinGecko live)", n, len(mints), fromCG)
	return fixture.Finish(*dir, m)
}
