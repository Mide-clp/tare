package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/testdb/synth"
)

// A trade left out for want of SOL's dollar price goes back to pricing once
// that price is stored, and comes out priced, with its cost basis row.
func TestNoSOLPriceIsRetried(t *testing.T) {
	e, w := newSynthetic(t)
	ctx := context.Background()
	from, to := synth.Start, synth.End
	id, err := e.AddWallet(ctx, w.Wallet, "Synthetic wallet", &from, &to)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var sid int64
	var sig string
	if err := e.DB.QueryRow(ctx, `select id, signature from swaps where wallet_id = $1 and status = 'priced' order by block_time limit 1`, id).Scan(&sid, &sig); err != nil {
		t.Fatal(err)
	}
	// as a read before SOL's price was stored would have left it
	for _, q := range []string{
		`update swaps set status = 'left_out', left_out_reason = 'no_sol_price' where id = $1`,
		`update position_log set usd = null where signature = (select signature from swaps where id = $1)`,
	} {
		if _, err := e.DB.Exec(ctx, q, sid); err != nil {
			t.Fatal(err)
		}
	}
	n, err := e.RetrySOLPrice(ctx, id)
	if err != nil || n != 1 {
		t.Fatalf("went back: %d, %v (want 1)", n, err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var status string
	var usd *float64
	if err := e.DB.QueryRow(ctx, `select s.status, p.usd from swaps s left join position_log p on p.wallet_id = s.wallet_id and p.signature = s.signature
		where s.id = $1`, sid).Scan(&status, &usd); err != nil {
		t.Fatal(err)
	}
	if status != "priced" || usd == nil {
		t.Fatalf("after the retry: %s, cost basis %v", status, usd)
	}
	if again, err := e.RetrySOLPrice(ctx, id); err != nil || again != 0 {
		t.Fatalf("asked again: %d, %v", again, err)
	}
}

// Pricing reads the SOL prices the retry counts: with no SOL/USDC pool
// candle near the trade, the stored hourly SOL coin price is used.
func TestHourSOLPriceFallsBackToTheCoin(t *testing.T) {
	e, _ := newSynthetic(t)
	ctx := context.Background()
	at := synth.Start.Add(-400 * 24 * time.Hour).Truncate(time.Hour)
	if _, err := e.DB.Exec(ctx, `insert into cg_candles (pool_address, timeframe, currency, ts, open, high, low, close, volume)
		values ($1, 'hour', 'usd', $2, 150, 150, 150, 150, 0)`, SOLCoin, at); err != nil {
		t.Fatal(err)
	}
	if _, err := e.DB.Exec(ctx, `delete from cg_candles where pool_address = $1 and ts between $2::timestamptz - interval '3 days' and $2::timestamptz + interval '3 days'`, e.Cfg.SOLUSDPool, at); err != nil {
		t.Fatal(err)
	}
	v, err := e.SOLUSDHour(ctx, at.Add(40*time.Minute))
	if err != nil || v != 150 {
		t.Fatalf("got %v, %v (want 150 from the coin)", v, err)
	}
}
