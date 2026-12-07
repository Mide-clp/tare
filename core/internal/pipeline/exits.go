package pipeline

import (
	"context"
	"errors"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/mide-clp/tare/internal/callctx"
	"github.com/mide-clp/tare/internal/sources"
	"github.com/mide-clp/tare/internal/swaps"
)

// ExitSpan is how long after a buy its price path runs: the longest exit
// is selling 24 hours after the buy.
const ExitSpan = 24 * time.Hour

// exitHours is an hourly path's length: from the hour of the buy to past
// 24 hours after it.
const exitHours = 26

// HeadStep and headSteps are the 5-minute prices kept for the first hour
// or so after a buy, for the 15-minute and 1-hour exits.
const (
	HeadStep  = 5 * time.Minute
	headSteps = 13
)

// ExitStepCalls is how many calls a round of the pipeline gives a wallet's
// exit paths before its trade prices, so the two go on side by side.
const ExitStepCalls = 40

// ExitPaths keeps, for each of the wallet's SOL-quoted buys whose 24 hours
// have passed, the token's price in SOL over those 24 hours (exit_paths).
// It goes pool by pool: one call of a pool's hourly candles covers about
// 1,000 hours, so every buy in that pool over six weeks shares it. Each
// path is stored as soon as its pool is read, priced to the hour. Then,
// where the pool's minute candles still reach, the first hour after each
// buy is added in 5-minute steps for the short exits. Calls count against
// the wallet's daily share; at a day's limit it stops with what it has.
func (e *Engine) ExitPaths(ctx context.Context, id int64) error {
	_, err := e.exitPaths(ctx, id, 0)
	return err
}

// exitPaths does the work of ExitPaths, stopping once it has made max calls
// (0: no limit). It returns the calls made. One run a wallet at a time.
func (e *Engine) exitPaths(ctx context.Context, id int64, max int) (int, error) {
	if _, busy := e.exitBusy.LoadOrStore(id, true); busy {
		return 0, nil
	}
	defer e.exitBusy.Delete(id)
	ctx = callctx.WithWallet(ctx, id)
	began := time.Now()
	r := exitRun{e: e, max: max}
	hours, err := r.hourly(ctx, id)
	heads := 0
	if err == nil || (r.stopped != nil && errors.Is(err, r.stopped)) {
		heads, err = r.heads(ctx, id)
		if err == nil {
			err = r.stopped
		}
	}
	if hours+heads > 0 || r.calls > 0 {
		e.Logf("exit paths for wallet %d: %d buys to the hour, %d first hours in 5 minutes, %d calls, %s",
			id, hours, heads, r.calls, time.Since(began).Round(time.Second))
	}
	return r.calls, err
}

type exitRun struct {
	e     *Engine
	max   int
	calls int
	// stopped is the day's limit, once reached: from then on only candles
	// already stored are used, so every buy whose pool was read before (by
	// any wallet, on any day) still gets its path
	stopped error
}

func (r *exitRun) full() bool { return r.max > 0 && r.calls >= r.max }

// errNotStored: a block that would need a call, after the day's limit or
// this round's share of calls
var errNotStored = errors.New("candles not stored")

// frame reads one block of a pool's candles, counting the call when one was
// made. Once the limit is reached, or the round's calls are spent, it only
// looks in what is stored.
func (r *exitRun) frame(ctx context.Context, pool, frame, token string, before time.Time) error {
	if r.stopped != nil || r.full() {
		var n int
		if err := r.e.DB.QueryRow(ctx, `select bars from candle_windows where pool_address = $1 and timeframe = $2 and currency = 'usd' and before_ts = $3`,
			pool, frame, before).Scan(&n); err != nil {
			return errNotStored
		}
		return nil
	}
	called, err := r.e.fetchFrame(ctx, pool, frame, "usd", token, before)
	if called {
		r.calls++
	}
	if err != nil && sources.Stopped(err) {
		r.stopped = err
		return r.frame(ctx, pool, frame, token, before)
	}
	return err
}

type exitBuy struct {
	id         int64
	mint, pool string
	at         time.Time
}

// byPool groups buys by pool, pools in the order of their first buy.
func byPool(bs []exitBuy) [][]exitBuy {
	idx := map[string]int{}
	var out [][]exitBuy
	for _, b := range bs {
		i, ok := idx[b.pool]
		if !ok {
			i = len(out)
			idx[b.pool] = i
			out = append(out, nil)
		}
		out[i] = append(out[i], b)
	}
	return out
}

func (r *exitRun) buys(ctx context.Context, q string, args ...any) ([]exitBuy, error) {
	rows, err := r.e.DB.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bs []exitBuy
	for rows.Next() {
		var b exitBuy
		if err := rows.Scan(&b.id, &b.mint, &b.at, &b.pool); err != nil {
			return nil, err
		}
		bs = append(bs, b)
	}
	return bs, rows.Err()
}

// hourly prices every due buy to the hour, pool by pool. It returns how
// many paths it stored.
func (r *exitRun) hourly(ctx context.Context, id int64) (int, error) {
	e := r.e
	now := e.Cfg.Now()
	bs, err := r.buys(ctx, `select s.id, s.mint, s.block_time, s.pool_address from swaps s
		left join exit_paths x on x.swap_id = s.id
		where s.wallet_id = $1 and s.side = 'buy' and s.quote_mint = $2 and s.pool_address is not null
		and s.block_time + interval '24 hours' < $3
		and (x.swap_id is null or (x.status = 'failed' and x.fetched_at < $3 - interval '1 hour'))
		and `+NotEarly+` order by s.block_time`, id, swaps.WSOL, now)
	if err != nil || len(bs) == 0 {
		return 0, err
	}
	// SOL's hourly dollar price over every buy's span: a handful of calls
	// shared by every wallet
	sol := map[time.Time]bool{}
	for _, b := range bs {
		s := b.at.UTC().Truncate(time.Hour)
		sol[frameBlockEnd(s.Add(-time.Hour), "hour")] = true
		sol[frameBlockEnd(s.Add(exitHours*time.Hour), "hour")] = true
	}
	solOK := map[time.Time]bool{}
	for _, end := range sortedTimes(sol) {
		switch err := r.frame(ctx, e.Cfg.SOLUSDPool, "hour", "", end); {
		case err == nil:
			solOK[end] = true
		case errors.Is(err, errNotStored):
		default:
			return 0, err
		}
	}
	stored := 0
	for _, group := range byPool(bs) {
		if ctx.Err() != nil {
			return stored, ctx.Err()
		}
		// a buy needs SOL's price over its span too
		group = slices.DeleteFunc(group, func(b exitBuy) bool {
			s := b.at.UTC().Truncate(time.Hour)
			return !solOK[frameBlockEnd(s.Add(-time.Hour), "hour")] || !solOK[frameBlockEnd(s.Add(exitHours*time.Hour), "hour")]
		})
		if len(group) == 0 {
			continue
		}
		pool := group[0].pool
		blocks := map[time.Time]bool{}
		lo, hi := group[0].at.UTC().Truncate(time.Hour).Add(-time.Hour), time.Time{}
		for _, b := range group {
			s := b.at.UTC().Truncate(time.Hour)
			blocks[frameBlockEnd(s.Add(-time.Hour), "hour")] = true
			blocks[frameBlockEnd(s.Add(exitHours*time.Hour), "hour")] = true
			if end := s.Add(exitHours * time.Hour); end.After(hi) {
				hi = end
			}
		}
		var ferr error
		for _, end := range sortedTimes(blocks) {
			if ferr = r.frame(ctx, pool, "hour", group[0].mint, end); ferr != nil {
				break
			}
		}
		if errors.Is(ferr, errNotStored) {
			// no call to be had: a buy whose 24 hours are all stored, as
			// hours or as minutes read for its trade prices, still gets
			// its path; the rest wait for a later round
			kept := group[:0:0]
			for _, b := range group {
				if ok, err := e.storedSpan(ctx, pool, b.at); err != nil {
					return stored, err
				} else if ok {
					kept = append(kept, b)
				}
			}
			if group, ferr = kept, nil; len(group) == 0 {
				continue
			}
		}
		if ferr != nil {
			if ctx.Err() != nil {
				return stored, ferr
			}
			// this pool's candles could not be read: its buys are tried again in an hour
			e.Logf("exit paths, pool %s: %v", short(pool), ferr)
			for _, b := range group {
				if _, err := e.DB.Exec(ctx, `insert into exit_paths (swap_id, start_at, step_s, status) values ($1, $2, 3600, 'failed')
					on conflict (swap_id) do update set fetched_at = now()`, b.id, b.at.UTC().Truncate(time.Hour)); err != nil {
					return stored, err
				}
			}
			continue
		}
		cs, err := e.hoursSOL(ctx, pool, lo, hi)
		if err != nil {
			return stored, err
		}
		for _, b := range group {
			start := b.at.UTC().Truncate(time.Hour)
			hiP, loP, clP := make([]*float64, exitHours), make([]*float64, exitHours), make([]*float64, exitHours)
			var ref *float64
			for _, c := range cs {
				if c.at.Before(start.Add(-time.Hour)) {
					continue
				}
				if c.at.Before(start) {
					v := c.cl
					ref = &v // the last price before the buy's hour
					continue
				}
				i := int(c.at.Sub(start) / time.Hour)
				if i >= exitHours {
					break
				}
				h, l, cl := c.hi, c.lo, c.cl
				hiP[i], loP[i], clP[i] = &h, &l, &cl
				if i == 0 && ref == nil {
					o := c.op
					ref = &o
				}
			}
			status := "ok"
			if ref == nil {
				status = "no_price"
			}
			if _, err := e.DB.Exec(ctx, `insert into exit_paths (swap_id, start_at, step_s, ref_sol, hi, lo, cl, status) values ($1, $2, 3600, $3, $4, $5, $6, $7)
				on conflict (swap_id) do update set start_at = excluded.start_at, step_s = 3600, ref_sol = excluded.ref_sol, hi = excluded.hi, lo = excluded.lo,
				cl = excluded.cl, status = excluded.status, fetched_at = now()`, b.id, start, ref, hiP, loP, clP, status); err != nil {
				return stored, err
			}
			stored++
		}
	}
	return stored, r.stopped
}

// heads adds the first hour after each hourly-priced buy in 5-minute
// steps, where the pool's minute candles still reach. It returns how many
// it added.
func (r *exitRun) heads(ctx context.Context, id int64) (int, error) {
	e := r.e
	now := e.Cfg.Now()
	bs, err := r.buys(ctx, `select s.id, s.mint, s.block_time, s.pool_address from swaps s join exit_paths x on x.swap_id = s.id
		where s.wallet_id = $1 and x.status = 'ok' and x.step_s = 3600 and x.head_at is null and s.block_time > $2
		order by s.block_time`, id, now.Add(-MinuteReach))
	if err != nil || len(bs) == 0 {
		return 0, err
	}
	done := 0
	for _, group := range byPool(bs) {
		if ctx.Err() != nil {
			return done, ctx.Err()
		}
		pool := group[0].pool
		blocks := map[time.Time]bool{}
		for _, b := range group {
			m := b.at.UTC().Truncate(time.Minute)
			blocks[frameBlockEnd(m.Add(-30*time.Minute), "minute")] = true
			blocks[frameBlockEnd(m.Add(headSteps*HeadStep), "minute")] = true
		}
		var ferr error
		for _, end := range sortedTimes(blocks) {
			if ferr = r.frame(ctx, pool, "minute", group[0].mint, end); ferr != nil {
				break
			}
		}
		if errors.Is(ferr, errNotStored) {
			continue // left for a later round, when there are calls again
		}
		if ferr != nil && ctx.Err() != nil {
			return done, ferr
		}
		if ferr != nil {
			// no minute prices to be had: these stay priced to the hour
			e.Logf("exit paths, first hours in pool %s: %v", short(pool), ferr)
		}
		lo := group[0].at.UTC().Truncate(time.Minute).Add(-30 * time.Minute)
		hi := group[len(group)-1].at.UTC().Truncate(time.Minute).Add(headSteps * HeadStep)
		var cs []solCandle
		if ferr == nil {
			if cs, err = e.candlesSOL(ctx, pool, "minute", lo, hi); err != nil {
				return done, err
			}
		}
		for _, b := range group {
			start := b.at.UTC().Truncate(time.Minute)
			head := make([]*float64, headSteps)
			var ref *float64
			got := false
			for _, c := range cs {
				if c.at.Before(start.Add(-30 * time.Minute)) {
					continue
				}
				if !c.at.After(start) {
					v := c.cl
					ref = &v
					if c.at.Before(start) {
						continue
					}
				}
				i := int(c.at.Sub(start) / HeadStep)
				if i >= headSteps {
					break
				}
				v := c.cl
				head[i], got = &v, true
			}
			if !got {
				// no trade in the pool in that first hour: the hourly path stands
				if _, err := e.DB.Exec(ctx, `update exit_paths set head_at = now() where swap_id = $1`, b.id); err != nil {
					return done, err
				}
				continue
			}
			if _, err := e.DB.Exec(ctx, `update exit_paths set head_start = $2, head_cl = $3, head_at = now(), ref_sol = coalesce($4, ref_sol) where swap_id = $1`,
				b.id, start, head, ref); err != nil {
				return done, err
			}
			done++
		}
	}
	return done, nil
}

// solCandle is one candle of a token in SOL.
// storedSpan: every hour from the one before the buy to 25 hours after it
// lies in a block of the pool's candles already stored, hourly or by the
// minute. A path from those is complete: an empty hour had no trade.
func (e *Engine) storedSpan(ctx context.Context, pool string, at time.Time) (bool, error) {
	var ok bool
	err := e.DB.QueryRow(ctx, `select coalesce(bool_and(exists (select 1 from candle_windows w where w.pool_address = $1
			and w.currency = 'usd' and w.timeframe in ('minute', 'hour') and k.at < w.before_ts
			and k.at >= w.before_ts - case when w.timeframe = 'hour' then interval '1000 hours' else interval '1000 minutes' end)), false)
		from generate_series($2::timestamptz - interval '1 hour', $2::timestamptz + interval '25 hours', interval '1 hour') k(at)`,
		pool, at.UTC().Truncate(time.Hour)).Scan(&ok)
	return ok, err
}

// hoursSOL is the pool's hourly candles in SOL from from to to, with any
// hour that has no hourly candle made up from its stored minute candles.
func (e *Engine) hoursSOL(ctx context.Context, pool string, from, to time.Time) ([]solCandle, error) {
	hs, err := e.candlesSOL(ctx, pool, "hour", from, to)
	if err != nil {
		return nil, err
	}
	ms, err := e.candlesSOL(ctx, pool, "minute", from, to.Add(time.Hour))
	if err != nil || len(ms) == 0 {
		return hs, err
	}
	have := map[time.Time]bool{}
	for _, c := range hs {
		have[c.at] = true
	}
	agg := map[time.Time]*solCandle{}
	for _, c := range ms {
		h := c.at.Truncate(time.Hour)
		if have[h] {
			continue
		}
		if a := agg[h]; a == nil {
			agg[h] = &solCandle{at: h, op: c.op, hi: c.hi, lo: c.lo, cl: c.cl}
		} else {
			a.hi, a.lo, a.cl = max(a.hi, c.hi), min(a.lo, c.lo), c.cl
		}
	}
	for _, a := range agg {
		hs = append(hs, *a)
	}
	slices.SortFunc(hs, func(a, b solCandle) int { return a.at.Compare(b.at) })
	return hs, nil
}

type solCandle struct {
	at             time.Time
	op, hi, lo, cl float64
}

// candlesSOL is a pool's stored dollar candles of one length over [from,
// to), each turned into SOL at SOL's price at that time: the minute's from
// sol_usd when there is one within 30 minutes, else SOL's hour.
func (e *Engine) candlesSOL(ctx context.Context, pool, frame string, from, to time.Time) ([]solCandle, error) {
	solH := map[time.Time]float64{}
	var hs []time.Time
	rows, err := e.DB.Query(ctx, `select ts, close from cg_candles where pool_address = $1 and timeframe = 'hour' and currency = 'usd'
		and ts between $2 and $3 and close > 0 order by ts`, e.Cfg.SOLUSDPool, from.Add(-24*time.Hour), to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var t time.Time
		var v float64
		if err := rows.Scan(&t, &v); err != nil {
			rows.Close()
			return nil, err
		}
		solH[t.UTC()] = v
		hs = append(hs, t.UTC())
	}
	rows.Close()
	solM := map[time.Time]float64{}
	var ms []time.Time
	if frame == "minute" {
		rows, err := e.DB.Query(ctx, `select minute, price from sol_usd where minute between $1 and $2 and price > 0 order by minute`,
			from.Add(-30*time.Minute), to.Add(30*time.Minute))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var t time.Time
			var v float64
			if err := rows.Scan(&t, &v); err != nil {
				rows.Close()
				return nil, err
			}
			solM[t.UTC()] = v
			ms = append(ms, t.UTC())
		}
		rows.Close()
	}
	solAt := func(t time.Time) float64 {
		if len(ms) > 0 {
			i := sort.Search(len(ms), func(i int) bool { return ms[i].After(t) })
			for _, j := range []int{i - 1, i} {
				if j >= 0 && j < len(ms) && math.Abs(ms[j].Sub(t).Minutes()) <= 30 {
					return solM[ms[j]]
				}
			}
		}
		i := sort.Search(len(hs), func(i int) bool { return hs[i].After(t) })
		if i > 0 {
			return solH[hs[i-1]]
		}
		if len(hs) > 0 {
			return solH[hs[0]]
		}
		return 0
	}
	rows, err = e.DB.Query(ctx, `select ts, open, high, low, close from cg_candles where pool_address = $1 and timeframe = $2 and currency = 'usd'
		and ts >= $3 and ts < $4 and close > 0 order by ts`, pool, frame, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []solCandle
	for rows.Next() {
		var t time.Time
		var o, h, l *float64
		var c float64
		if err := rows.Scan(&t, &o, &h, &l, &c); err != nil {
			return nil, err
		}
		s := solAt(t.UTC())
		if s <= 0 {
			continue
		}
		x := solCandle{at: t.UTC(), op: c / s, hi: c / s, lo: c / s, cl: c / s}
		if o != nil && *o > 0 {
			x.op = *o / s
		}
		if h != nil {
			x.hi = math.Max(x.cl, *h/s)
		}
		if l != nil && *l > 0 {
			x.lo = math.Min(x.cl, *l/s)
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func sortedTimes(m map[time.Time]bool) []time.Time {
	out := make([]time.Time, 0, len(m))
	for t := range m {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// ExitProgress is how far a wallet's exit paths have come: Total buys whose
// 24 hours have passed, Done of them priced as far as they can be (to 5
// minutes where the minute candles reach, else to the hour, or found to
// have no price). Running is whether a run is under way now.
type ExitProgress struct {
	Total   int  `json:"total"`
	Done    int  `json:"done"`
	Running bool `json:"running"`
}

// ExitsRunning reports whether a wallet's exit paths are being read now.
func (e *Engine) ExitsRunning(id int64) bool {
	_, busy := e.exitBusy.Load(id)
	return busy
}

// ExitsProgress reads a wallet's ExitProgress.
func (e *Engine) ExitsProgress(ctx context.Context, id int64) (ExitProgress, error) {
	var p ExitProgress
	now := e.Cfg.Now()
	err := e.DB.QueryRow(ctx, `select count(*)::int, count(*) filter (where x.swap_id is not null and (x.status <> 'ok' or x.step_s < 3600
			or x.head_at is not null or s.block_time <= $4))::int
		from swaps s left join exit_paths x on x.swap_id = s.id
		where s.wallet_id = $1 and s.side = 'buy' and s.quote_mint = $2 and s.pool_address is not null
		and s.block_time + interval '24 hours' < $3 and `+NotEarly, id, swaps.WSOL, now, now.Add(-MinuteReach)).Scan(&p.Total, &p.Done)
	if err == pgx.ErrNoRows {
		err = nil
	}
	_, p.Running = e.exitBusy.Load(id)
	return p, err
}
