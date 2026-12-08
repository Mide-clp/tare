package pipeline

import (
	"context"
	"math"
	"testing"
	"time"
)

// A held token with no price now counts at its last trade: the close of
// the last day its pool traded, in SOL at that day's SOL price, not an
// older trade.
func TestLastTradeIsThePoolsLatestClose(t *testing.T) {
	e, _ := newSynthetic(t)
	ctx := context.Background()
	before := e.Cfg.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	pool, mint := "PoolLastTrade1111", "MintLastTrade1111"
	old, last := before.Add(-200*24*time.Hour), before.Add(-30*24*time.Hour)
	for _, q := range []struct {
		ts    time.Time
		close float64
	}{{old, 0.5}, {last, 0.001}} {
		if _, err := e.DB.Exec(ctx, `insert into cg_candles (pool_address, timeframe, currency, ts, open, high, low, close, volume)
			values ($1, 'day', 'usd', $2, $3, $3, $3, $3, 1)`, pool, q.ts, q.close); err != nil {
			t.Fatal(err)
		}
	}
	// today's read of the pool is already done
	if _, err := e.DB.Exec(ctx, `insert into candle_windows (pool_address, timeframe, currency, before_ts, bars) values ($1, 'day', 'usd', $2, 2)`, pool, before); err != nil {
		t.Fatal(err)
	}
	sol, at, ok, err := e.LastTradeSOL(ctx, mint, []string{"PoolWithNoTrades111", pool})
	if err != nil || !ok || !at.Equal(last) {
		t.Fatalf("got %v at %v, ok %v, %v", sol, at, ok, err)
	}
	solUSD, err := e.SOLUSDHour(ctx, last)
	if err != nil || math.Abs(sol-0.001/solUSD) > 1e-12 {
		t.Fatalf("got %v SOL, want %v (%v)", sol, 0.001/solUSD, err)
	}
}
