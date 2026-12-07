package pipeline

import (
	"context"
	"math"
	"time"

	"github.com/mide-clp/tare/internal/callctx"
	"github.com/mide-clp/tare/internal/swaps"
)

// ExitSpan is how long after a buy its price path runs: the longest exit
// replayed is selling 24 hours after the buy.
const ExitSpan = 24 * time.Hour

// ExitStep is a path's step from the minute candles; a buy older than they
// reach steps by the hour.
const ExitStep = 5 * time.Minute

// ExitPaths keeps, for each of the wallet's SOL-quoted buys whose 24 hours
// have passed, the token's price in SOL over those 24 hours (exit_paths),
// from the candles of the pool the buy went through. Candles are fetched in
// blocks of 1,000 shared by every buy in the pool, so buys close together
// cost one or two calls between them; the calls count against the wallet's
// daily share. It stops at the first error and goes on next time.
func (e *Engine) ExitPaths(ctx context.Context, id int64) error {
	ctx = callctx.WithWallet(ctx, id)
	rows, err := e.DB.Query(ctx, `select s.id, s.mint, s.block_time, s.pool_address from swaps s
		where s.wallet_id = $1 and s.side = 'buy' and s.quote_mint = $2 and s.pool_address is not null
		and s.block_time + interval '24 hours' < $3
		and not exists (select 1 from exit_paths x where x.swap_id = s.id)
		and `+NotEarly+` order by s.block_time`, id, swaps.WSOL, e.Cfg.Now())
	if err != nil {
		return err
	}
	type buy struct {
		id         int64
		mint, pool string
		at         time.Time
	}
	var bs []buy
	for rows.Next() {
		var b buy
		if err := rows.Scan(&b.id, &b.mint, &b.at, &b.pool); err != nil {
			rows.Close()
			return err
		}
		bs = append(bs, b)
	}
	rows.Close()
	for _, b := range bs {
		if err := e.exitPath(ctx, b.id, b.pool, b.mint, b.at); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) exitPath(ctx context.Context, swapID int64, pool, mint string, at time.Time) error {
	frame, step := "minute", ExitStep
	if e.Cfg.Now().Sub(at) > MinuteReach {
		frame, step = "hour", time.Hour
	}
	unit := frameUnit(frame)
	start := at.UTC().Truncate(unit)
	end := start.Add(ExitSpan)
	// every block of 1,000 candles the 24 hours touch, and SOL's own
	for t := start; ; t = t.Add(1000 * unit) {
		if t.After(end) {
			t = end
		}
		if err := e.ensureFrame(ctx, pool, frame, "usd", mint, frameBlockEnd(t, frame)); err != nil {
			return err
		}
		if _, err := e.SOLUSD(ctx, t); err != nil {
			return err
		}
		if !t.Before(end) {
			break
		}
	}
	// SOL's dollar price over the span, nearest minute before each candle
	sol := map[int64]float64{}
	sr, err := e.DB.Query(ctx, `select minute, price from sol_usd where minute between $1 and $2 and price > 0 order by minute`,
		start.Add(-time.Hour), end.Add(time.Hour))
	if err != nil {
		return err
	}
	var solTimes []time.Time
	for sr.Next() {
		var m time.Time
		var v float64
		if err := sr.Scan(&m, &v); err != nil {
			sr.Close()
			return err
		}
		sol[m.Unix()] = v
		solTimes = append(solTimes, m)
	}
	sr.Close()
	solAt := func(t time.Time) float64 {
		// the latest minute at or before t; else the first after
		lo, hi := 0, len(solTimes)
		for lo < hi {
			mid := (lo + hi) / 2
			if solTimes[mid].After(t) {
				hi = mid
			} else {
				lo = mid + 1
			}
		}
		if lo > 0 {
			return sol[solTimes[lo-1].Unix()]
		}
		if len(solTimes) > 0 {
			return sol[solTimes[0].Unix()]
		}
		return 0
	}
	if len(solTimes) == 0 {
		// older than SOL's minute prices: one price for the whole span
		v, err := e.SOLUSD(ctx, start)
		if err != nil {
			return err
		}
		solAt = func(time.Time) float64 { return v }
	}
	n := int(ExitSpan / step)
	hi, lo, cl := make([]*float64, n), make([]*float64, n), make([]*float64, n)
	var ref *float64
	cr, err := e.DB.Query(ctx, `select ts, high, low, close from cg_candles where pool_address = $1 and timeframe = $2 and currency = 'usd'
		and ts >= $3 and ts < $4 and close is not null order by ts`, pool, frame, start.Add(-30*time.Minute), end)
	if err != nil {
		return err
	}
	for cr.Next() {
		var ts time.Time
		var h, l, c *float64
		if err := cr.Scan(&ts, &h, &l, &c); err != nil {
			cr.Close()
			return err
		}
		s := solAt(ts)
		if s <= 0 || c == nil {
			continue
		}
		cv := *c / s
		if !ts.After(start) {
			ref = &cv // the price in the minute of the buy, or the last before it
			if ts.Before(start) {
				continue
			}
		}
		i := int(ts.Sub(start) / step)
		if i < 0 || i >= n {
			continue
		}
		hv, lv := cv, cv
		if h != nil {
			hv = math.Max(cv, *h/s)
		}
		if l != nil && *l > 0 {
			lv = math.Min(cv, *l/s)
		}
		if hi[i] == nil || hv > *hi[i] {
			hi[i] = &hv
		}
		if lo[i] == nil || lv < *lo[i] {
			lo[i] = &lv
		}
		cl[i] = &cv
	}
	cr.Close()
	status := "ok"
	if ref == nil {
		for _, c := range cl {
			if c != nil {
				ref = c
				break
			}
		}
	}
	if ref == nil {
		status = "no_price"
	}
	_, err = e.DB.Exec(ctx, `insert into exit_paths (swap_id, start_at, step_s, ref_sol, hi, lo, cl, status) values ($1, $2, $3, $4, $5, $6, $7, $8)
		on conflict (swap_id) do nothing`, swapID, start, int(step/time.Second), ref, hi, lo, cl, status)
	return err
}
