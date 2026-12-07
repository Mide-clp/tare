package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/testdb/synth"
)

// Each SOL-quoted buy whose 24 hours have passed gets its price path: 26
// hourly steps, a price at the buy, every step's low at or under its high,
// and the first hour in 13 steps of 5 minutes where the pool traded then.
// The candles are read pool by pool, so the calls stay near two a pool.
func TestExitPathsSynthetic(t *testing.T) {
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
	// again from nothing, counting the calls
	if _, err := e.DB.Exec(ctx, `delete from exit_paths; delete from candle_windows where timeframe = 'hour'`); err != nil {
		t.Fatal(err)
	}
	calls, err := e.exitPaths(ctx, id, 0)
	if err != nil {
		t.Fatal(err)
	}
	var due, ok, bad, short, inverted, heads, badHeads, pools int
	_ = e.DB.QueryRow(ctx, `select count(*) from swaps where wallet_id = $1 and side = 'buy' and quote_mint = 'So11111111111111111111111111111111111111112'
		and pool_address is not null and block_time + interval '24 hours' < $2 and `+NotEarly, id, synth.Now).Scan(&due)
	_ = e.DB.QueryRow(ctx, `select count(*) filter (where x.status = 'ok' and x.ref_sol > 0),
		count(*) filter (where x.status = 'ok' and x.ref_sol is null),
		count(*) filter (where cardinality(x.cl) <> 26 or x.step_s <> 3600),
		count(*) filter (where exists (select 1 from generate_subscripts(x.hi, 1) i where x.hi[i] < x.lo[i]))
		from exit_paths x join swaps s on s.id = x.swap_id where s.wallet_id = $1`, id).Scan(&ok, &bad, &short, &inverted)
	_ = e.DB.QueryRow(ctx, `select count(*) filter (where x.head_cl is not null), count(*) filter (where x.head_cl is not null and cardinality(x.head_cl) <> 13),
		count(distinct s.pool_address) from exit_paths x join swaps s on s.id = x.swap_id where s.wallet_id = $1`, id).Scan(&heads, &badHeads, &pools)
	t.Logf("buys due %d, paths ok %d, with 5-minute first hours %d, pools %d, calls %d", due, ok, heads, pools, calls)
	if heads == 0 || badHeads != 0 {
		t.Fatalf("first hours: %d, %d not 13 steps", heads, badHeads)
	}
	if calls > 4*pools+4 {
		t.Fatalf("%d calls for %d pools", calls, pools)
	}
	p, err := e.ExitsProgress(ctx, id)
	if err != nil || p.Total != due || p.Done != due || p.Running {
		t.Fatalf("progress %+v (%v), want %d of %d done", p, err, due, due)
	}
	if due == 0 || ok == 0 {
		t.Fatalf("no price paths: %d buys due, %d ok", due, ok)
	}
	if bad+short+inverted != 0 {
		t.Fatalf("paths: %d ok without a price at the buy, %d not 26 hourly steps, %d with a low over its high", bad, short, inverted)
	}
	var n int
	_ = e.DB.QueryRow(ctx, `select count(*) from exit_paths x join swaps s on s.id = x.swap_id where s.wallet_id = $1`, id).Scan(&n)
	if n != due {
		t.Fatalf("%d paths for %d buys due", n, due)
	}

	// at the day's limit: no call is made, every buy whose candles are
	// stored still gets its path, and one pool's buys whose hours were never
	// read wait for a later day rather than fail
	var gone string
	if err := e.DB.QueryRow(ctx, `select s.pool_address from swaps s join exit_paths x on x.swap_id = s.id where s.wallet_id = $1
		and s.pool_address <> $2 group by 1 order by count(*) desc limit 1`, id, e.Cfg.SOLUSDPool).Scan(&gone); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`delete from exit_paths where $1::text is not null`, `delete from candle_windows where pool_address = $1`, `delete from cg_candles where pool_address = $1`} {
		if _, err := e.DB.Exec(ctx, q, gone); err != nil {
			t.Fatal(err)
		}
	}
	e.CG.Allow = func(context.Context) error { return sources.ErrWalletDay }
	defer func() { e.CG.Allow = nil }()
	calls, err = e.exitPaths(ctx, id, 0)
	if !sources.Stopped(err) || calls != 0 {
		t.Fatalf("at the limit: %d calls, %v; want none and the limit", calls, err)
	}
	var kept, failed, inGone int
	_ = e.DB.QueryRow(ctx, `select count(*) filter (where x.status = 'ok'), count(*) filter (where x.status = 'failed'),
		count(*) filter (where s.pool_address = $2) from exit_paths x join swaps s on s.id = x.swap_id where s.wallet_id = $1`, id, gone).Scan(&kept, &failed, &inGone)
	t.Logf("at the limit: %d paths from stored candles, %d in the unread pool", kept, inGone)
	if kept == 0 || failed != 0 || inGone != 0 {
		t.Fatalf("at the limit: %d paths kept, %d failed, %d in the pool never read", kept, failed, inGone)
	}
}

// Trades older than a report's first window are compared with their pool's
// hourly prices, read pool by pool: every one is checked to the hour, for
// a few calls a pool rather than a few a trade.
func TestOlderTradesFromHourlyPrices(t *testing.T) {
	e, w := newSynthetic(t)
	e.Cfg.Window = 10 * 24 * time.Hour
	ctx := context.Background()
	from, to := synth.Start, synth.End
	id, err := e.AddWallet(ctx, w.Wallet, "Synthetic wallet", &from, &to)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var older, hour, other, pools int
	if err := e.DB.QueryRow(ctx, `select count(*), count(*) filter (where b.price_exact = 'hour'),
		count(*) filter (where b.grade <> 'none' and b.price_exact is distinct from 'hour' and b.price_exact is distinct from 'day'), count(distinct s.pool_address)
		from swaps s join benchmarks b on b.swap_id = s.id where s.wallet_id = $1 and s.block_time < $2`,
		id, synth.Now.Add(-e.Cfg.Window)).Scan(&older, &hour, &other, &pools); err != nil {
		t.Fatal(err)
	}
	var tradeReads int
	_ = e.DB.QueryRow(ctx, `select count(*) from cg_windows where to_ts < $1`, synth.Now.Add(-e.Cfg.Window-time.Hour)).Scan(&tradeReads)
	t.Logf("older trades checked %d: to the hour %d, other %d, pools %d, trade reads before the window %d", older, hour, other, pools, tradeReads)
	if other != 0 {
		rows, _ := e.DB.Query(ctx, `select coalesce(b.price_exact, '-'), coalesce(b.grade, '-'), coalesce(b.grade_reason, '') from swaps s join benchmarks b on b.swap_id = s.id
			where s.wallet_id = $1 and s.block_time < $2 and b.grade <> 'none' and b.price_exact is distinct from 'hour' and b.price_exact is distinct from 'day'`, id, synth.Now.Add(-e.Cfg.Window))
		for rows.Next() {
			var a, b, c string
			_ = rows.Scan(&a, &b, &c)
			t.Logf("other: %s %s %s", a, b, c)
		}
		rows.Close()
	}
	if older == 0 || hour == 0 || other != 0 {
		t.Fatalf("older trades: %d checked, %d to the hour, %d otherwise", older, hour, other)
	}
}
