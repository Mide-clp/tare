package pipeline

import (
	"context"
	"math"
	"testing"
	"time"
)

// A token's value at a period's start is its top pool's close that day; with
// no trade that day, the last close before it when the pool traded again
// later; else zero (no market then). Each is kept with where it came from.
func TestOpeningValue(t *testing.T) {
	e, _ := newSynthetic(t)
	ctx := context.Background()
	day := e.Cfg.Now().UTC().Truncate(24 * time.Hour).Add(-20 * 24 * time.Hour)
	end := openWindow(day, e.Cfg.Now())
	put := func(pool, mint string, rank int, cs map[time.Time]float64) {
		t.Helper()
		if _, err := e.DB.Exec(ctx, `insert into pools (address, fetched_at) values ($1, now()) on conflict do nothing`, pool); err != nil {
			t.Fatal(err)
		}
		// the pool's days are already read
		if _, err := e.DB.Exec(ctx, `insert into candle_windows (pool_address, timeframe, currency, before_ts, bars) values ($1, 'day', 'usd', $2, 1)`, pool, end); err != nil {
			t.Fatal(err)
		}
		if _, err := e.DB.Exec(ctx, `insert into token_pools (mint, pool_address, rank, fetched_at) values ($1, $2, $3, now())`, mint, pool, rank); err != nil {
			t.Fatal(err)
		}
		for ts, c := range cs {
			if _, err := e.DB.Exec(ctx, `insert into cg_candles (pool_address, timeframe, currency, ts, open, high, low, close, volume)
				values ($1, 'day', 'usd', $2, $3, $3, $3, $3, 1)`, pool, ts, c); err != nil {
				t.Fatal(err)
			}
		}
	}
	d := func(n int) time.Time { return day.Add(time.Duration(n) * 24 * time.Hour) }
	// A: its top pool has no trade that day, its second does
	put("PoolOpenA1", "MintOpenA", 1, map[time.Time]float64{d(-3): 9})
	put("PoolOpenA2", "MintOpenA", 2, map[time.Time]float64{d(-1): 3, d(0): 2, d(1): 1})
	// B: last traded 5 days before, and again 10 days after
	put("PoolOpenB1", "MintOpenB", 1, map[time.Time]float64{d(-5): 4, d(10): 0.5})
	// C: last traded 5 days before, never again: no market then
	put("PoolOpenC1", "MintOpenC", 1, map[time.Time]float64{d(-5): 4})
	for _, m := range []string{"MintOpenA", "MintOpenB", "MintOpenC"} {
		if err := e.Opening(ctx, m, day.Add(18*time.Hour)); err != nil {
			t.Fatalf("%s: %v", m, err)
		}
	}
	type row struct {
		price  float64
		source string
		pool   *string
		on     *time.Time
	}
	get := func(m string) row {
		var r row
		if err := e.DB.QueryRow(ctx, `select price_sol, source, pool, candle_day from opening_prices where mint = $1 and day = $2`, m, day).Scan(&r.price, &r.source, &r.pool, &r.on); err != nil {
			t.Fatalf("%s: %v", m, err)
		}
		return r
	}
	sol := func(at time.Time) float64 {
		v, err := e.SOLUSDHour(ctx, at.Add(23*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if a := get("MintOpenA"); a.source != OpenDay || *a.pool != "PoolOpenA2" || !a.on.Equal(day) || math.Abs(a.price-2/sol(day)) > 1e-12 {
		t.Fatalf("A: %+v", a)
	}
	if b := get("MintOpenB"); b.source != OpenBefore || !b.on.Equal(d(-5)) || math.Abs(b.price-4/sol(d(-5))) > 1e-12 {
		t.Fatalf("B: %+v", b)
	}
	if c := get("MintOpenC"); c.source != OpenNone || c.price != 0 || c.pool != nil {
		t.Fatalf("C: %+v", c)
	}
}

// The candles asked for a start day reach past it by 90 days, never past
// today: the source answers about 183 days a call, so a call ending today
// would miss a start a year back.
func TestOpenWindow(t *testing.T) {
	now := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	if w := openWindow(time.Date(2025, 12, 8, 18, 14, 0, 0, time.UTC), now); !w.Equal(time.Date(2026, 3, 8, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("a year back: %v", w)
	}
	if w := openWindow(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), now); !w.Equal(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("last week: %v", w)
	}
}
