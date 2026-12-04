package main

import (
	"context"
	"log"
	"time"

	"github.com/mide-clp/tare/internal/accounts"
	"github.com/mide-clp/tare/internal/pipeline"
)

// WatchEvery is how often the live app reads and prices the demo wallet
// again. Other people's trades in a pool reach back about a day, so a trade
// read within 6 hours is priced against real neighbours, not minute candles.
const WatchEvery = 6 * time.Hour

// watchLoop keeps the configured demo wallet fresh in the live database: it
// adds it once as a live report, then every WatchEvery queues
// a read of its new transactions, which the pipeline prices as usual.
func watchLoop(ctx context.Context, e *pipeline.Engine, wake func()) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(2 * time.Minute):
	}
	for {
		if err := watchOnce(ctx, e); err != nil {
			log.Printf("demo wallet read: %v", err)
		} else {
			wake()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(WatchEvery):
		}
	}
}

func watchOnce(ctx context.Context, e *pipeline.Engine) error {
	addr := demoWallet.Get()
	if addr == "" {
		return nil
	}
	// The live report starts 30 days back, never the wallet's whole history
	// (the operator's lifetime result stays private). It is not public;
	// reading it marks it viewed, so retention keeps it.
	from := time.Now().UTC().AddDate(0, 0, -30).Truncate(time.Hour)
	id, err := e.AddWallet(ctx, addr, "", false, &from, nil)
	if err != nil {
		return err
	}
	if _, err := e.DB.Exec(ctx, `update wallets set viewed_at = now(), max_txs = greatest(max_txs, 5000), token = coalesce(token, $2) where id = $1`, id, accounts.NewToken(12)); err != nil {
		return err
	}
	if err := e.Refresh(ctx, id); err != nil {
		return err
	}
	log.Printf("demo wallet read: queued %s (wallet %d); next in %s", pipeline.Short(addr), id, WatchEvery)
	return nil
}
