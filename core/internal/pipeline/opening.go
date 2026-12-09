package pipeline

import (
	"context"
	"time"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/sources"
)

// Where a token's value at a period's start came from (opening_prices.source).
const (
	OpenDay    = "day"    // its top pool's close that day
	OpenBefore = "before" // the last close before it; the pool traded again later, so it still held money
	OpenNone   = "none"   // no market then: it counts at zero
)

// openPools is how many of a token's top pools, and of the pools it was
// traded in, are asked for its value at a start.
const openPools = 3

type openClose struct {
	pool string
	at   time.Time
	usd  float64
}

// Opening reads and keeps mint's value per token in SOL at the close of day
// (a UTC day before today): its top pool's daily close that day, at SOL's
// close; with no trade that day, the last close before it, if the pool traded
// again later; else zero. One call per pool (see openWindow).
func (e *Engine) Opening(ctx context.Context, mint string, day time.Time) error {
	day = day.UTC().Truncate(24 * time.Hour)
	pools, err := e.openingPools(ctx, mint)
	if err != nil {
		return err
	}
	var before *openClose
	for _, p := range pools {
		end := openWindow(day, e.Cfg.Now())
		if err := e.ensureFrame(ctx, p, "day", "usd", mint, end); err != nil {
			if sources.Stopped(err) || ctx.Err() != nil {
				return err
			}
			// a pool the source does not know is not asked again for this block
			e.Logf("value at the start of %s in %s: %v", short(mint), short(p), err)
			if err := e.storeFrame(ctx, p, "day", "usd", end, cg.OHLCV{}); err != nil {
				return err
			}
			continue
		}
		var c openClose
		c.pool = p
		if err := e.DB.QueryRow(ctx, `select ts, close from cg_candles where pool_address = $1 and timeframe = 'day' and currency = 'usd'
			and close > 0 and ts <= $2 and exists (select 1 from cg_candles l where l.pool_address = $1 and l.timeframe = 'day' and l.currency = 'usd' and l.ts >= $2)
			order by ts desc limit 1`, p, day).Scan(&c.at, &c.usd); err != nil {
			continue
		}
		if c.at.Equal(day) {
			return e.keepOpening(ctx, mint, day, OpenDay, &c)
		}
		if before == nil || c.at.After(before.at) {
			before = &c
		}
	}
	return e.keepOpening(ctx, mint, day, OpenBefore, before)
}

// keepOpening stores the value at the start from close c (nil: no market).
func (e *Engine) keepOpening(ctx context.Context, mint string, day time.Time, source string, c *openClose) error {
	var sol, solUSD float64
	var pool *string
	var at *time.Time
	var usd *float64
	if c == nil {
		source = OpenNone
	} else {
		// SOL's close that day: its last hour
		v, err := e.SOLUSDHour(ctx, c.at.Add(23*time.Hour))
		if err != nil {
			return err
		}
		solUSD, sol, pool, at, usd = v, c.usd/v, &c.pool, &c.at, &c.usd
	}
	_, err := e.DB.Exec(ctx, `insert into opening_prices (mint, day, price_sol, source, pool, candle_day, price_usd, sol_usd) values ($1, $2, $3, $4, $5, $6, $7, nullif($8, 0))
		on conflict (mint, day) do update set price_sol = $3, source = $4, pool = $5, candle_day = $6, price_usd = $7, sol_usd = nullif($8, 0), read_at = now()`,
		mint, day, sol, source, pool, at, usd, solUSD)
	return err
}

// openingPools is mint's best pools: its top CoinGecko pools by rank (read
// when none are kept), then the pools wallets traded it in, most trades
// first (a token's top pool now may be newer than the start).
func (e *Engine) openingPools(ctx context.Context, mint string) ([]string, error) {
	q := func() ([]string, error) {
		rows, err := e.DB.Query(ctx, `select pool_address from (
				(select pool_address, 0 k, rank r from token_pools where mint = $1 order by rank limit $2)
				union all (select pool_address, 1, -count(*) from swaps where mint = $1 and pool_address is not null group by pool_address order by 3 limit $2)) x
			group by pool_address order by min(k), min(r)`, mint, openPools)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var p string
			if err := rows.Scan(&p); err != nil {
				return nil, err
			}
			out = append(out, p)
		}
		return out, rows.Err()
	}
	var listed bool
	if err := e.DB.QueryRow(ctx, `select exists (select 1 from token_pools where mint = $1)`, mint).Scan(&listed); err != nil {
		return nil, err
	}
	if !listed && e.CG != nil {
		if _, err := e.TokenPools(ctx, mint); err != nil {
			return nil, err
		}
	}
	return q()
}

// openWindow is where the day candles asked for a start day end: 90 days
// after it, or today when that is sooner. The source answers at most about
// 183 days a call, so this reaches about three months either side of the
// day: its close, the last close before it, and whether the pool traded
// again later.
func openWindow(day, now time.Time) time.Time {
	end := day.UTC().Truncate(24 * time.Hour).Add(openAfter)
	if today := now.UTC().Truncate(24 * time.Hour).Add(24 * time.Hour); end.After(today) {
		return today
	}
	return end
}

// openAfter is how far past the start day the candles asked for reach.
const openAfter = 90 * 24 * time.Hour
