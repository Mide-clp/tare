package fixture

import (
	"strings"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/mide-clp/tare/internal/benchmark"
	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/chain"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/planner"
	"github.com/mide-clp/tare/internal/store"
	"github.com/mide-clp/tare/internal/testdb"
	"github.com/mide-clp/tare/internal/tokencheck"
)

// The newest committed replay set replays offline to a ready wallet, with no
// call missing a file.
func TestNewestSetReplays(t *testing.T) {
	dir, err := Pick(filepath.Join("..", "..", "..", "fixtures"))
	if err != nil {
		t.Skip(err)
	}
	m, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	db := testdb.Open(t)
	ctx := context.Background()
	c, r := cg.NewReplay(dir), chain.NewReplay(dir)
	var misses []string
	c.OnCall = func(call cg.Call) {
		if call.Err != nil {
			misses = append(misses, call.Endpoint+": "+call.Err.Error())
		}
	}
	r.OnCall = func(call chain.Call) {
		if call.Err != nil {
			misses = append(misses, call.Method+": "+call.Err.Error())
		}
	}
	now := m.Now
	e := pipeline.New(db, c, r, store.Hasher{Salt: "t"}, pipeline.Config{SOLUSDPool: m.SOLUSDPool, Now: func() time.Time { return now }, Source: "replay", ReviewWindow: m.ReviewWindow(), EarlyBuys: m.EarlyBuys})
	e.Logf = t.Logf
	id, err := Prepare(ctx, db, e, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RunUntilIdle(ctx); err != nil {
		t.Fatal(err)
	}
	var status string
	var priced int
	_ = db.QueryRow(ctx, `select status, (select count(*) from swaps where wallet_id = $1 and status = 'priced') from wallets where id = $1`, id).Scan(&status, &priced)
	if status != "ready" || priced == 0 {
		t.Fatalf("status %s, priced %d", status, priced)
	}
	if len(misses) > 0 {
		by := map[string]int{}
		for _, x := range misses {
			k := x
			if i := strings.Index(x, ": "); i > 0 {
				k = x[:i]
			}
			by[k]++
		}
		t.Logf("misses by endpoint: %v", by)
		t.Fatalf("%d calls had no fixture, first: %s", len(misses), misses[0])
	}
	t.Logf("%s: %d priced", m.Label, priced)
	rows, _ := db.Query(ctx, `select coalesce(s.route_label, '-'), coalesce(p.dex, '-'), s.status, coalesce(b.grade, '-'), count(*)
		from swaps s left join benchmarks b on b.swap_id = s.id left join pools p on p.address = s.pool_address
		group by 1, 2, 3, 4 order by 5 desc`)
	for rows.Next() {
		var r, d, st, g string
		var n int
		_ = rows.Scan(&r, &d, &st, &g, &n)
		t.Logf("  route %-28s pool dex %-14s %-9s %-4s %d", r, d, st, g, n)
	}
	rows.Close()

	// the size planner answers from the recording for the tokens it traded
	mints, _ := db.Query(ctx, `select distinct mint from swaps where status = 'priced'`)
	var ms []string
	for mints.Next() {
		var m string
		_ = mints.Scan(&m)
		ms = append(ms, m)
	}
	mints.Close()
	enough := 0
	for _, mint := range ms {
		d, err := e.PlanTrades(ctx, mint)
		if err != nil {
			continue
		}
		if !d.Recorded {
			t.Fatal("a replay plan not marked recorded")
		}
		if len(planner.Costs(d.Trades, "")) >= planner.MinTrades {
			enough++
		}
	}
	t.Logf("planner: %d of %d traded tokens have enough recorded trades", enough, len(ms))
	if enough == 0 {
		t.Error("the planner can answer for no token in the recording")
	}
	// and for at least one of the wallet's own trades, at its own size: the
	// sample's "Plan a cheaper trade" must open a real estimate
	own, _ := db.Query(ctx, `select mint, side, quote_raw::float8 / power(10, quote_decimals)
		from swaps where status = 'priced' and quote_mint = 'So11111111111111111111111111111111111111112'`)
	within := 0
	for own.Next() {
		var mint, side string
		var size float64
		_ = own.Scan(&mint, &side, &size)
		d, err := e.PlanTrades(ctx, mint)
		if err != nil {
			continue
		}
		if m, err := planner.Fit(planner.Costs(d.Trades, benchmark.Side(side))); err == nil && !m.AllBeyond(size) {
			if a := m.At(size); a.CostBps > m.At(size/8).CostBps {
				within++
			}
		}
	}
	own.Close()
	t.Logf("planner: %d of the wallet's SOL trades can be planned at their own size, with cost rising with size", within)
	if within == 0 && !m.Synthetic {
		t.Error("no trade of the sample wallet can be planned at its own size")
	}

	// Check a token answers for every token the wallet traded, and says
	// sample only for any other
	src := tokencheck.Sources{CG: c, Chain: r, Now: func() time.Time { return now }}
	all, _ := db.Query(ctx, `select distinct mint from swaps where wallet_id = $1`, id)
	var traded []string
	for all.Next() {
		var m string
		_ = all.Scan(&m)
		traded = append(traded, m)
	}
	all.Close()
	verdicts := map[string]int{}
	for _, mint := range traded {
		rep, err := tokencheck.Run(ctx, src, mint)
		if err != nil {
			if !m.Synthetic {
				t.Errorf("token check %s: %v", mint, err)
			}
			continue
		}
		verdicts[rep.Verdict]++
		t.Logf("  %-12s %s | %s", rep.Symbol, rep.Sentence, rep.Tally)
	}
	t.Logf("token checks: %v of %d traded tokens", verdicts, len(traded))
	if _, err := tokencheck.Run(ctx, src, "7777777777777777777777777777777777777777777"); !errors.Is(err, tokencheck.ErrSampleOnly) {
		t.Errorf("a token outside the sample: %v", err)
	}
}
