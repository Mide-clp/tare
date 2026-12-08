package pipeline

import (
	"context"
	"errors"
	"math"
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
	// SOL's hourly coin prices read for the paths may let trades left out
	// for want of SOL's price be priced now
	if n, rerr := e.retrySOLPrice(ctx, id); rerr != nil {
		e.Logf("wallet %d: trades without SOL's price: %v", id, rerr)
	} else if n > 0 {
		e.Logf("wallet %d: %d trades left out for want of SOL's price go back to pricing", id, n)
	}
	if hours+heads+r.noPool > 0 || r.calls > 0 {
		e.Logf("exit paths for wallet %d: %d buys (%d from stored prices, %d after hourly calls, %d to the day, %d with no SOL pool), %d first hours in 5 minutes, %d calls, %s",
			id, hours, r.fromStore, r.fromHourly, r.fromDaily, r.noPool, heads, r.calls, time.Since(began).Round(time.Second))
	}
	return r.calls, err
}

type exitRun struct {
	e     *Engine
	max   int
	calls int
	// stopped holds the day's limit after the run reaches it.
	// After that, the run uses only stored candles.
	// A buy whose pool was read before, by any wallet, still gets its path.
	stopped error
	// how the paths were made: from stored data alone, after hourly calls, to the day
	fromStore, fromHourly, fromDaily int
	// buys of a token with no SOL pool
	noPool int
	// pools found for buys with none of their own, by token
	pools map[string]string
}

// solCoin reads SOL's hourly coin prices for the block ending at end, once:
// one call covers 80 days. Once the limit is reached, or the round's calls
// are spent, it reads nothing.
func (r *exitRun) solCoin(ctx context.Context, end time.Time) error {
	var n int
	if err := r.e.DB.QueryRow(ctx, `select bars from candle_windows where pool_address = $1 and timeframe = 'hour' and currency = 'usd' and before_ts = $2`,
		SOLCoin, end).Scan(&n); err == nil {
		return nil
	}
	if r.stopped != nil || r.full() {
		return nil // the buys wait for SOL's prices
	}
	r.calls++
	_, err := r.e.coinSOL(ctx, end.Add(-time.Hour))
	if err != nil && sources.Stopped(err) {
		r.stopped = err
		return nil
	}
	return err
}

// coinBlockEnd is the end of the block of SOL's coin prices holding t.
func coinBlockEnd(t time.Time) time.Time {
	b := int64(coinBlock / time.Second)
	return time.Unix((t.Unix()/b+1)*b, 0).UTC()
}

// poolFor gives the pool for a buy that has no pool of its own.
// It uses the pool of the wallet's nearest SOL trade of the token.
// Else it uses the token's first SOL pool. Reading the pool list costs one call.
// It returns "" when the token has no SOL pool.
func (r *exitRun) poolFor(ctx context.Context, id int64, b exitBuy) (string, error) {
	e := r.e
	var pool string
	err := e.DB.QueryRow(ctx, `select pool_address from swaps where wallet_id = $1 and mint = $2 and quote_mint = $3 and pool_address is not null
		order by abs(extract(epoch from block_time - $4)) limit 1`, id, b.mint, swaps.WSOL, b.at).Scan(&pool)
	if err == nil {
		return pool, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if p, ok := r.pools[b.mint]; ok {
		return p, nil
	}
	var listed bool
	if err := e.DB.QueryRow(ctx, `select exists (select 1 from token_pools_read where mint = $1)`, b.mint).Scan(&listed); err != nil {
		return "", err
	}
	if !listed {
		if r.stopped != nil || r.full() {
			return "", errNotStored
		}
		r.calls++
		if _, err := e.TokenPools(ctx, b.mint); err != nil {
			if sources.Stopped(err) {
				r.stopped = err
				return "", errNotStored
			}
			return "", err
		}
	}
	err = e.DB.QueryRow(ctx, `select tp.pool_address from token_pools tp join pools p on p.address = tp.pool_address
		where tp.mint = $1 and (p.quote_mint = $2 or p.base_mint = $2) order by tp.rank limit 1`, b.mint, swaps.WSOL).Scan(&pool)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if r.pools == nil {
		r.pools = map[string]string{}
	}
	r.pools[b.mint] = pool
	return pool, nil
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

// hourly gives each due buy its 24 hours, pool by pool.
// First it uses stored data (storedHours).
// For the hours that stay missing, it reads the pool's hourly candles.
// One call covers about 1,000 hours.
// When CoinGecko serves no hourly candles, it uses daily candles ("to the day").
// It returns how many paths it stored.
func (r *exitRun) hourly(ctx context.Context, id int64) (int, error) {
	e := r.e
	now := e.Cfg.Now()
	all, err := r.buys(ctx, `select s.id, s.mint, s.block_time, coalesce(s.pool_address, '') from swaps s
		left join exit_paths x on x.swap_id = s.id
		where s.wallet_id = $1 and s.side = 'buy' and s.quote_mint = $2
		and s.block_time + interval '24 hours' < $3
		and (x.swap_id is null or (x.status = 'failed' and x.fetched_at < $3 - interval '1 hour'))
		and `+NotEarly+` order by s.block_time`, id, swaps.WSOL, now)
	if err != nil || len(all) == 0 {
		return 0, err
	}
	stored := 0
	// A buy across several pools, or with no known pool, uses the token's pool (poolFor).
	// A token with no SOL pool has no prices to compare.
	var bs []exitBuy
	for _, b := range all {
		if b.pool == "" {
			pool, err := r.poolFor(ctx, id, b)
			if errors.Is(err, errNotStored) {
				continue // its pools are read once there are calls again
			}
			if err != nil {
				if ctx.Err() != nil {
					return stored, err
				}
				e.Logf("exit paths, pools of %s: %v", short(b.mint), err)
				continue
			}
			if pool == "" {
				if _, err := e.DB.Exec(ctx, `insert into exit_paths (swap_id, start_at, step_s, status) values ($1, $2, 3600, 'no_price')
					on conflict (swap_id) do update set status = 'no_price', fetched_at = now()`, b.id, b.at.UTC().Truncate(time.Hour)); err != nil {
					return stored, err
				}
				r.noPool++
				continue
			}
			b.pool = pool
		}
		bs = append(bs, b)
	}
	if len(bs) == 0 {
		return 0, r.stopped
	}
	save := func(b exitBuy, start time.Time, step time.Duration, ref *float64, hiP, loP, clP []*float64) error {
		status := "ok"
		if ref == nil {
			status = "no_price"
		}
		if _, err := e.DB.Exec(ctx, `insert into exit_paths (swap_id, start_at, step_s, ref_sol, hi, lo, cl, status, pool_address) values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			on conflict (swap_id) do update set start_at = excluded.start_at, step_s = excluded.step_s, ref_sol = excluded.ref_sol, hi = excluded.hi, lo = excluded.lo,
			cl = excluded.cl, status = excluded.status, pool_address = excluded.pool_address, fetched_at = now()`, b.id, start, int(step/time.Second), ref, hiP, loP, clP, status, b.pool); err != nil {
			return err
		}
		stored++
		return nil
	}
	// fromStore builds what it can from stored data; it returns the buys still missing hours
	fromStore := func(group []exitBuy) ([]exitBuy, *poolHours, error) {
		lo := group[0].at.Add(-time.Hour)
		hi := group[len(group)-1].at.Add((exitHours + 1) * time.Hour)
		ph, err := e.storedHours(ctx, id, group[0].pool, group[0].mint, lo, hi)
		if err != nil {
			return nil, nil, err
		}
		var rest []exitBuy
		for _, b := range group {
			ref, hiP, loP, clP, full := ph.path(b.at)
			if !full {
				rest = append(rest, b)
				continue
			}
			if err := save(b, b.at.UTC().Truncate(time.Hour), time.Hour, ref, hiP, loP, clP); err != nil {
				return nil, nil, err
			}
		}
		return rest, ph, nil
	}
	for _, group := range byPool(bs) {
		if ctx.Err() != nil {
			return stored, ctx.Err()
		}
		before := stored
		rest, ph0, err := fromStore(group)
		if err != nil {
			return stored, err
		}
		r.fromStore += stored - before
		if len(rest) == 0 {
			continue
		}
		// the hours still missing: the pool's hourly blocks over them, and SOL's
		pool := rest[0].pool
		blocks, sol := map[time.Time]bool{}, map[time.Time]bool{}
		for _, b := range rest {
			s := b.at.UTC().Truncate(time.Hour)
			for _, t := range []time.Time{s.Add(-time.Hour), s.Add(exitHours * time.Hour)} {
				blocks[frameBlockEnd(t, "hour")] = true
			}
			// SOL's hourly candles only where no SOL price is stored
			for h := s.Add(-time.Hour); h.Before(s.Add(exitHours * time.Hour)); h = h.Add(time.Hour) {
				if ph0.solAt(h) == 0 {
					sol[coinBlockEnd(h)] = true
				}
			}
		}
		var ferr error
		for _, end := range sortedTimes(sol) {
			if err := r.solCoin(ctx, end); err != nil {
				ferr = err
				break
			}
		}
		for _, end := range sortedTimes(blocks) {
			if ferr != nil {
				break
			}
			ferr = r.frame(ctx, pool, "hour", rest[0].mint, end)
		}
		if errors.Is(ferr, errNotStored) {
			continue // left for a later round, when there are calls again
		}
		if ferr != nil {
			if ctx.Err() != nil {
				return stored, ferr
			}
			// this pool's candles could not be read: its buys are tried again in an hour
			e.Logf("exit paths, pool %s: %v", short(pool), ferr)
			for _, b := range rest {
				if _, err := e.DB.Exec(ctx, `insert into exit_paths (swap_id, start_at, step_s, status) values ($1, $2, 3600, 'failed')
					on conflict (swap_id) do update set fetched_at = now()`, b.id, b.at.UTC().Truncate(time.Hour)); err != nil {
					return stored, err
				}
			}
			continue
		}
		before = stored
		still, ph, err := fromStore(rest)
		if err != nil {
			return stored, err
		}
		r.fromHourly += stored - before
		if len(still) == 0 {
			continue
		}
		if !ph.empty {
			// hourly candles are served but an hour lacks SOL's price: waits
			continue
		}
		// no hourly candles for this pool: its daily ones, to the day
		n, err := r.daily(ctx, still, save)
		r.fromDaily += n
		if err != nil {
			if errors.Is(err, errNotStored) {
				continue
			}
			return stored, err
		}
	}
	return stored, r.stopped
}

// daily prices buys from their pool's daily candles: two steps, the day of
// the buy and the day after, so the price exits can be compared to the day.
func (r *exitRun) daily(ctx context.Context, bs []exitBuy, save func(exitBuy, time.Time, time.Duration, *float64, []*float64, []*float64, []*float64) error) (int, error) {
	e := r.e
	const day = 24 * time.Hour
	pool := bs[0].pool
	blocks := map[time.Time]bool{}
	for _, b := range bs {
		d := b.at.UTC().Truncate(day)
		blocks[frameBlockEnd(d.Add(-day), "day")] = true
		blocks[frameBlockEnd(d.Add(day), "day")] = true
	}
	for _, end := range sortedTimes(blocks) {
		if err := r.frame(ctx, pool, "day", bs[0].mint, end); err != nil {
			return 0, err
		}
	}
	lo, hi := bs[0].at.UTC().Truncate(day).Add(-day), bs[len(bs)-1].at.UTC().Truncate(day).Add(2*day)
	cs, err := e.candlesSOL(ctx, pool, "day", lo, hi)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, b := range bs {
		start := b.at.UTC().Truncate(day)
		hiP, loP, clP := make([]*float64, 2), make([]*float64, 2), make([]*float64, 2)
		var ref *float64
		for _, c := range cs {
			switch d := c.at.Sub(start); {
			case d == -day:
				v := c.cl
				ref = &v
			case d == 0 || d == day:
				i := int(d / day)
				h, l, cl := c.hi, c.lo, c.cl
				hiP[i], loP[i], clP[i] = &h, &l, &cl
				if i == 0 && ref == nil {
					o := c.op
					ref = &o
				}
			}
		}
		if err := save(b, start, day, ref, hiP, loP, clP); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// heads adds the first hour after each hourly-priced buy in 5-minute
// steps, where the pool's minute candles still reach. It returns how many
// it added.
func (r *exitRun) heads(ctx context.Context, id int64) (int, error) {
	e := r.e
	now := e.Cfg.Now()
	bs, err := r.buys(ctx, `select s.id, s.mint, s.block_time, coalesce(x.pool_address, s.pool_address) from swaps s join exit_paths x on x.swap_id = s.id
		where s.wallet_id = $1 and x.status = 'ok' and x.step_s = 3600 and x.head_at is null and s.block_time > $2
		and coalesce(x.pool_address, s.pool_address) is not null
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
type solCandle struct {
	at             time.Time
	op, hi, lo, cl float64
}

// candlesSOL gives a pool's stored dollar candles of one length over [from, to).
// It changes each candle into SOL at SOL's price at that time.
// It uses sol_usd within 30 minutes, else SOL's hourly price.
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

// ExitProgress shows the progress of a wallet's exit paths.
// Total counts the buys whose 24 hours have passed.
// Done counts those that have all the prices they can get.
// Running is true while a run continues.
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
		where s.wallet_id = $1 and s.side = 'buy' and s.quote_mint = $2
		and s.block_time + interval '24 hours' < $3 and `+NotEarly, id, swaps.WSOL, now, now.Add(-MinuteReach)).Scan(&p.Total, &p.Done)
	if err == pgx.ErrNoRows {
		err = nil
	}
	_, p.Running = e.exitBusy.Load(id)
	return p, err
}
