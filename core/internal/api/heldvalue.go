package api

import (
	"context"
	"errors"
	"math"

	"github.com/mide-clp/tare/internal/jupiter"
	"github.com/mide-clp/tare/internal/pipeline"
	"github.com/mide-clp/tare/internal/pnl"
)

// heldFallbacks prices the held tokens that have no reliable price now, so
// they still count in the result: Jupiter's quote for selling the holding,
// else Jupiter's price or its last trade in a pool, never more than its
// pools could pay now (zero when they hold no money). A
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
	// no route now: its last trade in one of its pools, if it has any
	// (the pools it traded in, then its best known ones)
	var pools []string
	rows, err := s.DB.Query(ctx, `select pool_address from (
			select pool_address, 0 r, max(block_time) t from swaps where wallet_id = $2 and mint = $1 and pool_address is not null group by 1
			union all select pool_address, 1, null from token_pools where mint = $1) x
		group by pool_address order by min(r), max(t) desc nulls last limit 3`, mint, id)
	if err != nil {
		return 0, "", err
	}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			return 0, "", err
		}
		pools = append(pools, p)
	}
	rows.Close()
	if len(pools) == 0 {
		return 0, pnl.FallbackNoPool, nil
	}
	// what its pools could pay now caps any price: a dead pool pays little
	var sides []pnl.PoolSide
	if s.Engine != nil && s.Engine.CG != nil {
		ps, err := s.Engine.CG.PoolsMulti(ctx, pools)
		if err != nil {
			return 0, "", err
		}
		for _, p := range ps {
			tok := p.BasePriceUSD
			if p.BaseMint != mint {
				tok = p.QuotePriceUSD
			}
			if half := p.ReserveUSD / 2; half > 0 && tok > 0 {
				sides = append(sides, pnl.PoolSide{Token: half / tok, SOL: half / solNow})
			}
		}
	}
	if len(sides) == 0 {
		return 0, pnl.FallbackNoPool, nil
	}
	// the price: Jupiter's, else its last trade in a pool
	if s.Jupiter != nil {
		usd, err := s.Jupiter.Price(ctx, mint)
		if err == nil {
			return pnl.HeldWorth(qty, usd/solNow, sides) / qty, pnl.FallbackJupiter, nil
		}
		if !errors.Is(err, jupiter.ErrNoRoute) {
			return 0, "", err
		}
	}
	if s.Engine != nil {
		v, _, ok, err := s.Engine.LastTradeSOL(ctx, mint, pools)
		if err != nil {
			return 0, "", err
		}
		if ok {
			return pnl.HeldWorth(qty, v, sides) / qty, pnl.FallbackLastTrade, nil
		}
	}
	return 0, pnl.FallbackNoPool, nil
}
