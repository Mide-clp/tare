package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/synth"
)

// The hour still running is read up to now, not to its end: CoinGecko
// refuses a range that ends in the future, and one refusal used to stop a
// whole wallet's pricing (preview, 3 Dec 2026).
func TestEnsureTradesStopsAtNow(t *testing.T) {
	e, w := newSynthetic(t)
	ctx := context.Background()
	pool := w.SOLPool.Address
	if err := e.EnsureTrades(ctx, pool, synth.Now.Add(-20*time.Minute), synth.Now.Add(20*time.Minute)); err != nil {
		t.Fatalf("a window running past now: %v", err)
	}
	var complete bool
	h := synth.Now.Truncate(time.Hour)
	if err := e.DB.QueryRow(ctx, `select complete from cg_windows where pool_address = $1 and from_ts = $2`, pool, h).Scan(&complete); err != nil {
		t.Fatal(err)
	}
	if complete {
		t.Fatal("the running hour is stored as complete, so it would never be read again")
	}
}

func TestCountWords(t *testing.T) {
	for _, c := range []struct {
		n    int
		noun string
		want string
	}{{773, "trade", "773 trades"}, {1, "trade", "1 trade"}, {1000, "trade", "1,000 trades"}, {12, "", "12"}} {
		if got := countWords(c.n, c.noun); got != c.want {
			t.Fatalf("countWords(%d) = %q, want %q", c.n, got, c.want)
		}
	}
}

// A first read cut at max_txs: the report's period starts at the oldest
// transaction read, not 30 days back (product review 3, A6).
func TestWindowFromFollowsTheCut(t *testing.T) {
	e, w := newSynthetic(t)
	e.Cfg.MaxTxs = 20
	ctx := context.Background()
	id, err := e.AddWallet(ctx, w.Wallet, "", false, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var from, oldest time.Time
	if err := e.DB.QueryRow(ctx, `select window_from, (select min(block_time) from txs where wallet_id = $1) from wallets where id = $1`, id).Scan(&from, &oldest); err != nil {
		t.Fatal(err)
	}
	if !from.Equal(oldest) {
		t.Fatalf("window from %s, oldest transaction read %s", from, oldest)
	}
}
