package pipeline

import (
	"context"
	"time"

	"github.com/mide-clp/tare/internal/swaps"
)

// What Tare already holds for a pool, hour by hour, so a buy's 24 hours are
// built from stored data before any call: the pool's hourly candles, its
// minute candles rolled up into hours, the pool's trades Tare read for
// trade prices, and the wallet's own trades of the token in that pool.
// An hour is covered when a stored read spans all of it (an hourly block,
// minute blocks, or a whole hour of the pool's trades): an empty covered
// hour had no trade. The wallet's own trades are price points only.

type usdBar struct{ op, hi, lo, cl float64 }

func (b *usdBar) add(p float64) {
	if b.op == 0 {
		b.op, b.hi, b.lo = p, p, p
	}
	b.hi, b.lo, b.cl = max(b.hi, p), min(b.lo, p), p
}

func (b *usdBar) merge(o usdBar) {
	if b.op == 0 {
		*b = o
		return
	}
	b.hi, b.lo, b.cl = max(b.hi, o.hi), min(b.lo, o.lo), o.cl
}

type poolHours struct {
	bars    map[time.Time]*usdBar // dollars per token
	covered map[time.Time]bool
	sol     map[time.Time]float64 // SOL's dollar price in the hour
	hourly  bool                  // an hourly block of the pool is stored over the span
	empty   bool                  // ... and it held no candle at all: hourly candles are not served for it
}

// storedHours reads what is stored for pool over [from, to), by hour.
func (e *Engine) storedHours(ctx context.Context, wallet int64, pool, mint string, from, to time.Time) (*poolHours, error) {
	from, to = from.UTC().Truncate(time.Hour), to.UTC().Truncate(time.Hour).Add(time.Hour)
	ph := &poolHours{bars: map[time.Time]*usdBar{}, covered: map[time.Time]bool{}, sol: map[time.Time]float64{}}
	bar := func(h time.Time) *usdBar {
		if ph.bars[h] == nil {
			ph.bars[h] = &usdBar{}
		}
		return ph.bars[h]
	}
	// coverage: stored blocks of the pool's candles and whole hours of its trades
	type win struct {
		from, to time.Time
		frame    string
		bars     int
	}
	var wins []win
	rows, err := e.DB.Query(ctx, `select timeframe, before_ts, bars from candle_windows where pool_address = $1 and currency = 'usd'
		and timeframe in ('minute', 'hour') and before_ts > $2 and before_ts - case when timeframe = 'hour' then interval '1000 hours' else interval '1000 minutes' end < $3`,
		pool, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var w win
		if err := rows.Scan(&w.frame, &w.to, &w.bars); err != nil {
			rows.Close()
			return nil, err
		}
		w.from = w.to.Add(-1000 * frameUnit(w.frame))
		wins = append(wins, w)
	}
	rows.Close()
	rows, err = e.DB.Query(ctx, `select from_ts, to_ts from cg_windows where pool_address = $1 and complete and to_ts > $2 and from_ts < $3`, pool, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var w win
		if err := rows.Scan(&w.from, &w.to); err != nil {
			rows.Close()
			return nil, err
		}
		w.frame = "trades"
		wins = append(wins, w)
	}
	rows.Close()
	in := func(t time.Time) bool {
		for _, w := range wins {
			if !t.Before(w.from) && t.Before(w.to) {
				return true
			}
		}
		return false
	}
	for h := from; h.Before(to); h = h.Add(time.Hour) {
		// blocks lie on a grid, so the hour's first and last minute inside
		// stored blocks means all of it is
		ph.covered[h] = in(h) && in(h.Add(59*time.Minute))
	}
	for _, w := range wins {
		if w.frame == "hour" && !w.from.After(from) && !w.to.Before(to) {
			ph.hourly = true
			ph.empty = w.bars == 0
		}
	}

	// prices: hourly candles first, then minutes rolled up, then the pool's
	// trades, then the wallet's own trades of the token
	rows, err = e.DB.Query(ctx, `select timeframe, ts, open, high, low, close from cg_candles where pool_address = $1 and currency = 'usd'
		and timeframe in ('hour', 'minute') and ts >= $2 and ts < $3 and close > 0 order by timeframe, ts`, pool, from, to)
	if err != nil {
		return nil, err
	}
	fromHour := map[time.Time]bool{}
	for rows.Next() {
		var tf string
		var at time.Time
		var c usdBar
		if err := rows.Scan(&tf, &at, &c.op, &c.hi, &c.lo, &c.cl); err != nil {
			rows.Close()
			return nil, err
		}
		h := at.UTC().Truncate(time.Hour)
		if tf == "hour" {
			*bar(h) = c
			fromHour[h] = true
		} else if !fromHour[h] {
			bar(h).merge(c)
		}
	}
	rows.Close()
	rows, err = e.DB.Query(ctx, `select block_time, case when from_token = $2 then price_from_usd else price_to_usd end from cg_trades
		where pool_address = $1 and (from_token = $2 or to_token = $2) and not anomalous and block_time >= $3 and block_time < $4
		order by block_time`, pool, mint, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var at time.Time
		var p *float64
		if err := rows.Scan(&at, &p); err != nil {
			rows.Close()
			return nil, err
		}
		if h := at.UTC().Truncate(time.Hour); p != nil && *p > 0 && !fromHour[h] {
			bar(h).add(*p)
		}
	}
	rows.Close()

	// SOL's dollar price by hour: its minute prices, else its pool's hourly
	// candles, else CoinGecko's hourly price of the coin (which reaches
	// further back than the pool's candles)
	rows, err = e.DB.Query(ctx, `select h, p from (select distinct on (date_trunc('hour', minute)) date_trunc('hour', minute) h, price p from sol_usd
			where minute >= $1 and minute < $2 and price > 0 order by date_trunc('hour', minute), minute desc) m
		union all select ts, close from cg_candles where pool_address = $3 and timeframe = 'hour' and currency = 'usd' and close > 0 and ts >= $1 and ts < $2
		union all select date_trunc('hour', ts), close from cg_candles where pool_address = $4 and timeframe = 'hour' and currency = 'usd' and close > 0 and ts >= $1 and ts < $2`,
		from.Add(-time.Hour), to, e.Cfg.SOLUSDPool, SOLCoin)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h time.Time
		var p float64
		if err := rows.Scan(&h, &p); err != nil {
			rows.Close()
			return nil, err
		}
		if _, ok := ph.sol[h.UTC()]; !ok {
			ph.sol[h.UTC()] = p
		}
	}
	rows.Close()

	// the wallet's own trades of the token in this pool, in SOL: points in their hour
	rows, err = e.DB.Query(ctx, `select block_time, swap_price from swaps where wallet_id = $1 and pool_address = $2 and mint = $3
		and quote_mint = $4 and swap_price > 0 and block_time >= $5 and block_time < $6`, wallet, pool, mint, swaps.WSOL, from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var at time.Time
		var p float64
		if err := rows.Scan(&at, &p); err != nil {
			rows.Close()
			return nil, err
		}
		h := at.UTC().Truncate(time.Hour)
		if s := ph.solAt(h); s > 0 && !fromHour[h] {
			bar(h).add(p * s)
		}
	}
	rows.Close()
	return ph, nil
}

// solAt is SOL's dollar price in hour h, or the nearest hour within 3.
func (ph *poolHours) solAt(h time.Time) float64 {
	for d := time.Duration(0); d <= 3*time.Hour; d += time.Hour {
		if v := ph.sol[h.Add(-d)]; v > 0 {
			return v
		}
		if v := ph.sol[h.Add(d)]; v > 0 {
			return v
		}
	}
	return 0
}

// path builds a buy's 26 hourly steps in SOL from what is stored, with the
// last price before the buy's hour. full: every hour from the one before
// the buy to 25 hours after is covered, and each priced hour has SOL's price.
func (ph *poolHours) path(at time.Time) (ref *float64, hi, lo, cl []*float64, full bool) {
	start := at.UTC().Truncate(time.Hour)
	hi, lo, cl = make([]*float64, exitHours), make([]*float64, exitHours), make([]*float64, exitHours)
	full = true
	for i := -1; i < exitHours; i++ {
		h := start.Add(time.Duration(i) * time.Hour)
		if !ph.covered[h] {
			full = false
		}
		b := ph.bars[h]
		if b == nil || b.op == 0 {
			continue
		}
		s := ph.solAt(h)
		if s <= 0 {
			full = false
			continue
		}
		if i < 0 {
			v := b.cl / s
			ref = &v
			continue
		}
		h1, l1, c1 := b.hi/s, b.lo/s, b.cl/s
		hi[i], lo[i], cl[i] = &h1, &l1, &c1
		if i == 0 && ref == nil {
			o := b.op / s
			ref = &o
		}
	}
	return ref, hi, lo, cl, full
}
