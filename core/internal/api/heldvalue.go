package api

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/mide-clp/tare/internal/jupiter"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/pnl"
	"github.com/mide-clp/tare/internal/swaps"
)

// heldFallbacks prices the held tokens that have no reliable price now, so
// they still count in the result: Jupiter's quote for selling the holding,
// else the token's last trade in a pool, else zero when it has no pool. A
// price is kept an hour.
func (s *Server) heldFallbacks(ctx context.Context, id int64) error {
	var solNow float64
	if err := s.DB.QueryRow(ctx, `select price from sol_usd order by minute desc limit 1`).Scan(&solNow); err != nil || solNow <= 0 {
		return err
	}
	type held struct {
		mint     string
		raw, qty float64
		mark     pnl.Mark
		has      bool
	}
	rows, err := s.DB.Query(ctx, `select mint, qty_raw::float8, decimals, mark_usd, coalesce(reserve_usd, 0) from positions
		where wallet_id = $1 and qty_raw > 0 and (fallback_at is null or fallback_at < now() - interval '1 hour')`, id)
	if err != nil {
		return err
	}
	var hs []held
	for rows.Next() {
		var h held
		var dec int
		var mark *float64
		var rsv float64
		if err := rows.Scan(&h.mint, &h.raw, &dec, &mark, &rsv); err != nil {
			rows.Close()
			return err
		}
		h.qty = h.raw / math.Pow10(dec)
		if mark != nil && *mark > 0 {
			h.mark, h.has = pnl.Mark{SOL: *mark / solNow, ReserveUSD: rsv}, true
		}
		hs = append(hs, h)
	}
	rows.Close()
	for _, h := range hs {
		if h.qty <= 0 || pnl.Reliable(h.mark, h.has, h.qty, solNow) {
			// its price now is reliable: nothing else is needed this hour
			if _, err := s.DB.Exec(ctx, `update positions set fallback_sol = null, fallback_by = null, fallback_at = now() where wallet_id = $1 and mint = $2`,
				id, h.mint); err != nil {
				return err
			}
			continue
		}
		unit, by, err := s.fallbackOf(ctx, id, h.mint, h.raw, h.qty, solNow)
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			s.logf("held value of %s for wallet %d: %v", pipeline.Short(h.mint), id, err)
			continue
		}
		if _, err := s.DB.Exec(ctx, `update positions set fallback_sol = $3, fallback_by = $4, fallback_at = now() where wallet_id = $1 and mint = $2`,
			id, h.mint, unit, by); err != nil {
			return err
		}
	}
	return nil
}

// fallbackOf is one held token's price per token in SOL, and where it came from.
func (s *Server) fallbackOf(ctx context.Context, id int64, mint string, raw, qty, solNow float64) (float64, string, error) {
	if s.Jupiter != nil {
		v, err := s.Jupiter.SellValue(ctx, mint, uint64(raw))
		if err == nil && v > 0 {
			return v / qty, pnl.FallbackJupiter, nil
		}
		if err != nil && !errors.Is(err, jupiter.ErrNoRoute) {
			return 0, "", err
		}
	}
	// no route now: the last trade in one of its pools, if it has any
	var pools bool
	if err := s.DB.QueryRow(ctx, `select exists (select 1 from token_pools where mint = $1)
		or exists (select 1 from swaps where wallet_id = $2 and mint = $1 and pool_address is not null)`, mint, id).Scan(&pools); err != nil {
		return 0, "", err
	}
	if !pools {
		return 0, pnl.FallbackNoPool, nil
	}
	var at time.Time
	var usd float64
	err := s.DB.QueryRow(ctx, `select block_time, case when from_token = $1 then price_from_usd else price_to_usd end from cg_trades
		where pool_address in (select pool_address from token_pools where mint = $1
			union select pool_address from swaps where mint = $1 and pool_address is not null)
		and (from_token = $1 or to_token = $1) and not anomalous and coalesce(case when from_token = $1 then price_from_usd else price_to_usd end, 0) > 0
		order by block_time desc limit 1`, mint).Scan(&at, &usd)
	var own time.Time
	var ownSOL float64
	oerr := s.DB.QueryRow(ctx, `select block_time, swap_price from swaps where wallet_id = $1 and mint = $2 and quote_mint = $3 and swap_price > 0
		order by block_time desc limit 1`, id, mint, swaps.WSOL).Scan(&own, &ownSOL)
	switch {
	case oerr == nil && (err != nil || own.After(at)):
		return ownSOL, pnl.FallbackLastTrade, nil
	case err == nil:
		return usd / solNow, pnl.FallbackLastTrade, nil
	}
	return 0, pnl.FallbackNoPool, nil
}
