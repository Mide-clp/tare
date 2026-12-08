package pipeline

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mide-clp/tare/internal/cg"
	"github.com/mide-clp/tare/internal/sources"
)

// LastTradeSOL is the price in SOL of mint's last trade in any of pools:
// the close of the last day it traded, read once a day per pool, at SOL's
// dollar price that day. ok is false when none of the pools has a trade.
func (e *Engine) LastTradeSOL(ctx context.Context, mint string, pools []string) (sol float64, at time.Time, ok bool, err error) {
	before := e.Cfg.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	var usd float64
	for _, p := range pools {
		if err := e.ensureFrame(ctx, p, "day", "usd", mint, before); err != nil {
			if sources.Stopped(err) || ctx.Err() != nil {
				return 0, time.Time{}, false, err
			}
			// a pool the source does not know is not asked again today
			e.Logf("last trade of %s in %s: %v", short(mint), short(p), err)
			if err := e.storeFrame(ctx, p, "day", "usd", before, cg.OHLCV{}); err != nil {
				return 0, time.Time{}, false, err
			}
			continue
		}
		var ts time.Time
		var c float64
		err := e.DB.QueryRow(ctx, `select ts, close from cg_candles where pool_address = $1 and timeframe = 'day' and currency = 'usd'
			and close > 0 and ts < $2 order by ts desc limit 1`, p, before).Scan(&ts, &c)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, time.Time{}, false, err
		}
		if ts.After(at) {
			at, usd = ts, c
		}
	}
	if usd <= 0 {
		return 0, time.Time{}, false, nil
	}
	solUSD, err := e.SOLUSDHour(ctx, at)
	if err != nil || solUSD <= 0 {
		return 0, time.Time{}, false, err
	}
	return usd / solUSD, at, true, nil
}
