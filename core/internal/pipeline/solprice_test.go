package pipeline

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/testdb/synth"
)

// A trade older than the SOL/USDC pool's candles reach (about 180 days, seen
// on 7 Dec 2026) still gets SOL's dollar price, from CoinGecko's SOL prices.
// Before, 21 trades of a year-long report were stored as checked with zero
// dollars, and the year's total left them out without a word.
func TestSOLPriceReachesPastThePoolCandles(t *testing.T) {
	e, w := newSynthetic(t)
	ctx := context.Background()
	at := synth.Start.Add(-280*24*time.Hour + 17*time.Minute)
	v, err := e.SOLUSD(ctx, at)
	if err != nil {
		t.Fatalf("no SOL price for a trade 280 days back: %v", err)
	}
	if want := w.SOLUSD(at); math.Abs(v/want-1) > 0.01 {
		t.Fatalf("SOL price %v, want about %v", v, want)
	}
	// the block is read once
	var n int
	if err := e.DB.QueryRow(ctx, `select count(*) from candle_windows where pool_address = $1`, SOLCoin).Scan(&n); err != nil || n != 1 {
		t.Fatalf("SOL price blocks %d (%v)", n, err)
	}
}

// With no SOL dollar price at all, a trade is left out with its reason,
// never stored as checked at zero dollars.
func TestNoSOLPriceIsLeftOutNotZero(t *testing.T) {
	e, w := newSynthetic(t)
	e.Cfg.SOLUSDPool = "NoSuchPoo1111111111111111111111111111111111"
	w.NoCoinChart = true
	ctx := context.Background()
	from, to := synth.Start, synth.End
	id, err := e.AddWallet(ctx, w.Wallet, "", &from, &to)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var zero, noSOL int
	if err := e.DB.QueryRow(ctx, `select count(*) filter (where s.status = 'priced' and (coalesce(b.sol_usd, 0) <= 0 or coalesce(b.notional_usd, 0) <= 0)),
		count(*) filter (where s.left_out_reason = 'no_sol_price')
		from swaps s left join benchmarks b on b.swap_id = s.id where s.wallet_id = $1`, id).Scan(&zero, &noSOL); err != nil {
		t.Fatal(err)
	}
	if zero != 0 {
		t.Fatalf("%d trades stored as checked with zero dollars", zero)
	}
	if noSOL == 0 {
		t.Fatal("no trade left out for want of SOL's dollar price")
	}
}
